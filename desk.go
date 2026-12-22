package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type Channel interface {
	Sessions(context.Context) ([]Conversation, error)
	History(context.Context, string) ([]ChatLine, error)
	Send(context.Context, string, string) (Delivery, error)
}
type Feed interface {
	Events(context.Context, string) ([]BusEvent, error)
}
type Job struct {
	ID           string `json:"id"`
	Engine       string `json:"engine"`
	Prompt       string `json:"prompt"`
	Source       string `json:"source"`
	Created      int64  `json:"created"`
	Status       string `json:"status"`
	Result       string `json:"result"`
	Write        bool   `json:"write"`
	Conversation string `json:"conversation,omitempty"`
	owner        string
	cancel       context.CancelFunc
}
type Desk struct {
	mu                   sync.Mutex
	root                 string
	machine              string
	pollInterval         time.Duration
	background           sync.WaitGroup
	handoff              func(context.Context, string, string, string) (string, error)
	ctx                  context.Context
	channel              Channel
	bus                  *Bus
	source               string
	jobs                 []*Job
	engines              []Engine
	watchKey, watchError string
	watchCancel          context.CancelFunc
	generation           int
	run                  func(context.Context, string, string, string, bool) (string, error)
	lan                  *LAN
	sendLock             sync.Mutex
}

func randomID() string {
	var p [24]byte
	if _, err := rand.Read(p[:]); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(p[:])
}
func newDesk(ctx context.Context, root string) *Desk {
	b := &Bus{}
	d := &Desk{ctx: ctx, pollInterval: 4 * time.Second, machine: machineLabel(), handoff: Handoff, root: root, bus: b, channel: b, source: "adb", engines: Engines(), run: RunTask}
	data, e := os.ReadFile(filepath.Join(root, "tasks.json"))
	if e == nil && json.Unmarshal(data, &d.jobs) == nil {
		valid := d.jobs[:0]
		for _, j := range d.jobs {
			if j == nil || !safeID.MatchString(j.ID) {
				continue
			}
			if j.Status == "running" {
				j.Status = "failed"
				j.Result = "上次执行已中断，请核对工作目录。"
			}
			valid = append(valid, j)
		}
		d.jobs = valid
	} else {
		d.jobs = nil
	}
	return d
}

var safeID = regexp.MustCompile("^[A-Za-z0-9_-]{32}$")

func (d *Desk) save() error {
	data, err := json.Marshal(d.jobs)
	if err != nil {
		return err
	}
	tmp, e := os.CreateTemp(d.root, ".tasks-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(data)
	ce := tmp.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(tmp.Name(), filepath.Join(d.root, "tasks.json"))
}
func (d *Desk) submit(engine, prompt, source, owner string) (Job, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.add(engine, prompt, source, owner)
}
func (d *Desk) add(engine, prompt, source, owner string) (Job, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || utf8.RuneCountInString(prompt) > 8000 || strings.ContainsRune(prompt, 0) {
		return Job{}, errors.New("任务需要 1 到 8000 个字")
	}
	ready := false
	for _, en := range d.engines {
		if en.ID == engine && en.Available {
			ready = true
		}
	}
	if !ready {
		return Job{}, errors.New("这台 Mac 暂时无法使用所选工具")
	}
	n := 0
	for _, j := range d.jobs {
		if j.Status == "pending" {
			n++
		}
	}
	if n >= 25 {
		return Job{}, errors.New("已有 25 个待确认任务，请先在 Mac 处理")
	}
	j := &Job{ID: randomID(), Prompt: prompt, Source: source, Engine: engine, Created: time.Now().UnixMilli(), Status: "pending", owner: owner}
	if source == "Amoo" {
		j.Conversation = d.watchKey
	}
	d.jobs = append([]*Job{j}, d.jobs...)
	if err := d.save(); err != nil {
		d.jobs = d.jobs[1:]
		return Job{}, errors.New("无法写入任务记录，请检查 Mac 磁盘空间与权限")
	}
	return *j, nil
}
func (d *Desk) jobsFor(owner string) []Job {
	out := []Job{}
	for _, j := range d.jobs {
		if owner == "" || j.owner == owner {
			out = append(out, *j)
		}
	}
	return out
}
func (d *Desk) folder(id string) string { return filepath.Join(d.root, "工作文件", id) }
func (d *Desk) action(id, action string, write bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, j := range d.jobs {
		if id != j.ID {
			continue
		}
		switch action {
		case "open":
			if _, e := os.Stat(d.folder(id)); e != nil {
				return errors.New("工作目录尚未创建")
			}
			return exec.Command("/usr/bin/open", d.folder(id)).Run()
		case "remove":
			if j.Status == "running" {
				return errors.New("先停止正在执行的任务")
			}
			d.jobs = append(d.jobs[:i], d.jobs[i+1:]...)
		case "cancel":
			if j.Status != "pending" && j.Status != "running" {
				return errors.New("任务已结束")
			}
			if j.cancel != nil {
				j.cancel()
			}
			j.Status = "canceled"
			j.Result = "已由 Mac 取消"
		case "approve":
			if j.Status != "pending" {
				return errors.New("该任务已处理")
			}
			for _, other := range d.jobs {
				if other.Status == "running" {
					return errors.New("请等待上一项任务结束")
				}
			}
			if write && j.Engine != "codex" && j.Engine != "dsh" {
				return errors.New("仅 Codex 和 DSH 支持写入工作目录")
			}
			dir := d.folder(id)
			if err := os.MkdirAll(dir, 0700); err != nil {
				return errors.New("工作目录无法创建")
			}
			ctx, cancel := context.WithTimeout(d.ctx, 12*time.Minute)
			j.Write = write
			j.Status = "running"
			j.cancel = cancel
			if d.save() != nil {
				cancel()
				j.Status = "pending"
				return errors.New("无法保存任务状态")
			}
			d.background.Add(1)
			go func() {
				defer d.background.Done()
				var result string
				var err error
				handed := j.Engine != "codex" && j.Engine != "dsh"
				if handed {
					result, err = d.handoff(ctx, j.Engine, j.Prompt, dir)
				} else {
					result, err = d.run(ctx, j.Engine, j.Prompt, dir, write)
				}
				d.mu.Lock()
				defer d.mu.Unlock()
				defer cancel()
				if j.Status != "running" {
					return
				}
				j.Status = "done"
				if handed {
					j.Status = "handed"
				}
				j.Result = result
				if err != nil {
					j.Status = "failed"
					j.Result = err.Error()
				}
				if ctx.Err() == context.DeadlineExceeded {
					j.Status = "failed"
					j.Result = "运行超过 12 分钟，任务已停止"
				}
				j.cancel = nil
				_ = d.save()
			}()
			return nil
		default:
			return errors.New("不支持此操作")
		}
		return d.save()
	}
	return errors.New("没有找到任务")
}

// A command is recognized only at the start of a newly received user turn.
var command = regexp.MustCompile(`(?is)^(?:请\s*)?(?:(?:让|叫|交给|用|请|帮我叫|帮我让|帮我用)\s*)?(?:(?:电脑|mac)(?:上)?(?:的)?\s*)?[/@]?(codex|work\s*buddy|豆包工作|豆包|dsh|deepseek\s*harness)(.*)$`)
var computerCmd = regexp.MustCompile(`(?is)^(?:电脑执行|电脑帮我|电脑上执行|让电脑|派给电脑|电脑任务|/mac)[\s,，:：、。]*(.+)$`)

func parseCommand(line string) (string, string) {
	line = strings.TrimSpace(line)
	if m := command.FindStringSubmatch(line); len(m) == 3 {
		text := strings.TrimLeft(m[2], " \t\n\r,，:：、。")
		if text == m[2] && !strings.HasPrefix(text, "帮我") && !strings.HasPrefix(text, "请") && !strings.HasPrefix(text, "给我") {
			return "", ""
		}
		engine := strings.ToLower(strings.Join(strings.Fields(m[1]), ""))
		switch engine {
		case "豆包工作", "豆包":
			engine = "doubao"
		case "deepseekharness":
			engine = "dsh"
		}
		return engine, strings.TrimSpace(text)
	}
	if m := computerCmd.FindStringSubmatch(line); len(m) == 2 {
		return "codex", strings.TrimSpace(m[1])
	}
	return "", ""
}

func machineLabel() string {
	raw, err := exec.Command("/usr/sbin/scutil", "--get", "ComputerName").Output()
	if err == nil {
		lower := strings.ToLower(string(raw))
		for _, s := range []string{"MacBook Pro", "MacBook Air", "Mac mini", "Mac Studio", "iMac", "Mac Pro", "MacBook"} {
			if strings.Contains(lower, strings.ToLower(s)) {
				return s
			}
		}
	}
	return "Mac"
}
func (d *Desk) stop() {
	if d.watchCancel != nil {
		d.watchCancel()
	}
	d.watchCancel = nil
	d.generation++
	d.watchKey = ""
	d.watchError = ""
}
func (d *Desk) watch(ctx context.Context, key string) error {
	d.mu.Lock()
	d.stop()
	f, ok := d.channel.(Feed)
	generation := d.generation
	d.mu.Unlock()
	if key == "" {
		return nil
	}
	if !ok {
		return errors.New("请切换到无线调试直连后再开启派单")
	}
	baseline, err := f.Events(ctx, key)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range baseline {
		seen[e.ID] = true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if generation != d.generation {
		return errors.New("会话选择已更改")
	}
	wc, cancel := context.WithCancel(d.ctx)
	d.watchKey = key
	d.watchCancel = cancel
	d.background.Add(1)
	go func() {
		defer d.background.Done()
		for {
			select {
			case <-wc.Done():
				return
			case <-time.After(d.pollInterval):
			}
			rows, e := f.Events(wc, key)
			d.mu.Lock()
			if d.generation != generation {
				d.mu.Unlock()
				return
			}
			if e != nil {
				d.watchError = "手机连接中断，正在重试"
				if errors.Is(e, phoneSleeping) {
					d.watchError = phoneSleeping.Error()
				}
				d.mu.Unlock()
				continue
			}
			d.watchError = ""
			for _, m := range rows {
				if m.ID == "" || seen[m.ID] || m.Role != "user" {
					continue
				}
				seen[m.ID] = true
				tool, text := parseCommand(m.Text)
				if tool != "" && text != "" {
					if _, e := d.add(tool, text, "Amoo", ""); e != nil {
						d.watchError = e.Error()
					}
				}
			}
			d.mu.Unlock()
		}
	}()
	return nil
}
