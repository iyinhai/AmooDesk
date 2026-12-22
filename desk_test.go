package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// No listener, device, CLI, or desktop handoff is needed. Every test starts
// with a private LAN fixture, isolated disk storage, and fail-closed runners.
const deskAdmin = "mock-local-admin"

type deskAPI struct {
	handler    http.Handler
	addr, peer string
}

func deskFixture(t *testing.T) (*Desk, deskAPI, deskAPI) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	d := newDesk(ctx, t.TempDir())
	d.pollInterval = 3 * time.Millisecond
	d.engines = []Engine{{ID: "codex", Available: true}, {ID: "workbuddy", Available: true, Handoff: true}, {ID: "doubao", Available: true, Handoff: true}, {ID: "dsh", Available: true, Handoff: false}}
	d.channel = nil
	d.run = func(context.Context, string, string, string, bool) (string, error) {
		t.Error("unexpected execution")
		return "", errors.New("disabled")
	}
	d.handoff = func(context.Context, string, string, string) (string, error) {
		t.Error("unexpected handoff")
		return "", errors.New("disabled")
	}
	t.Cleanup(func() { cancel(); d.background.Wait() })
	const mac = "127.0.0.1:12000"
	const lan = "192.168.1.20:12001"
	_, subnet, _ := net.ParseCIDR("192.168.1.0/24")
	d.lan = &LAN{lanIP: subnet, devices: map[string]bool{}, base: "http://" + lan + "/#", server: &http.Server{}}
	return d, deskAPI{d.handler(mac, deskAdmin, nil), mac, "127.0.0.1:52100"}, deskAPI{d.handler(lan, "", d.lan), lan, "192.168.1.36:52200"}
}

func (api deskAPI) call(path, token string, body any) *httptest.ResponseRecorder {
	method := "POST"
	if body == nil {
		method = "GET"
	}
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "http://"+api.addr+"/api/"+path, strings.NewReader(string(raw)))
	r.RemoteAddr = api.peer
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	api.handler.ServeHTTP(w, r)
	return w
}
func (api deskAPI) expect(t *testing.T, path, token string, body any, status int, dst any) {
	t.Helper()
	w := api.call(path, token, body)
	if w.Code != status {
		t.Fatalf("%s HTTP %d, want %d: %.180s", path, w.Code, status, w.Body.String())
	}
	if dst != nil {
		if err := json.Unmarshal(w.Body.Bytes(), dst); err != nil {
			t.Fatal(err)
		}
	}
}

func deskPairCode(t *testing.T, mac deskAPI) string {
	t.Helper()
	var qr struct{ URL string }
	mac.expect(t, "lan", deskAdmin, request{}, 200, &qr)
	_, code, ok := strings.Cut(qr.URL, "#")
	if !ok || !safeID.MatchString(code) {
		t.Fatal("missing pairing code")
	}
	return code
}
func deskPair(t *testing.T, mac, phone deskAPI) string {
	t.Helper()
	var token struct{ Token string }
	phone.expect(t, "pair", "", request{Code: deskPairCode(t, mac)}, 200, &token)
	if token.Token == "" {
		t.Fatal("no token")
	}
	return token.Token
}

func TestDeskHTTPAuthentication(t *testing.T) {
	_, mac, phone := deskFixture(t)
	mac.expect(t, "state", "", nil, 401, nil)
	phone.expect(t, "state", deskAdmin, nil, 401, nil)
	mac.expect(t, "jobs", "bad", request{Engine: "codex", Prompt: "x"}, 401, nil)
	mac.expect(t, "state", deskAdmin, request{}, 405, nil)
	mac.expect(t, "jobs", deskAdmin, nil, 405, nil)
	mac.expect(t, "jobs", deskAdmin, request{Prompt: strings.Repeat("x", 100<<10)}, 400, nil)
	for _, tc := range []struct {
		api                deskAPI
		host, peer, origin string
	}{
		{mac, mac.addr, phone.peer, ""},
		{mac, "invalid.example", mac.peer, ""},
		{mac, mac.addr, mac.peer, "http://invalid.example"},
		{phone, phone.addr, "192.168.8.30:51234", ""},
		{phone, phone.addr, "203.0.113.3:51555", ""},
	} {
		r := httptest.NewRequest("GET", "http://"+tc.host+"/api/state", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Authorization", "Bearer "+deskAdmin)
		w := httptest.NewRecorder()
		tc.api.handler.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Errorf("unexpected HTTP %d for %s from %s", w.Code, tc.host, tc.peer)
		}
	}
}

func TestDeskSingleUsePairing(t *testing.T) {
	d, mac, phone := deskFixture(t)
	code := deskPairCode(t, mac)
	d.lan.expiry = time.Now().Add(-time.Second)
	phone.expect(t, "pair", "", request{Code: code}, 403, nil)
	old := deskPairCode(t, mac)
	fresh := deskPairCode(t, mac)
	phone.expect(t, "pair", "", request{Code: old}, 403, nil)
	replies := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { replies <- phone.call("pair", "", request{Code: fresh}) }()
	}
	a, b := <-replies, <-replies
	if a.Code != 200 {
		a, b = b, a
	}
	if a.Code != 200 || b.Code != 403 {
		t.Fatalf("pairing race: %d %d", a.Code, b.Code)
	}
	var token struct{ Token string }
	if json.Unmarshal(a.Body.Bytes(), &token) != nil || token.Token == "" || token.Token == fresh {
		t.Fatal("invalid device credential")
	}
	mac.expect(t, "state", token.Token, nil, 401, nil)
	phone.expect(t, "state", token.Token, nil, 200, nil)
	mac.expect(t, "stop-lan", deskAdmin, request{}, 200, nil)
	phone.expect(t, "state", token.Token, nil, 403, nil)
}

func TestDeskPhoneIsolationAndApproval(t *testing.T) {
	d, mac, phone := deskFixture(t)
	owner := deskPair(t, mac, phone)
	other := deskPair(t, mac, phone)
	var calls atomic.Int32
	d.run = func(_ context.Context, engine, prompt, dir string, write bool) (string, error) {
		calls.Add(1)
		if engine != "codex" || prompt != "我的任务" || !write || filepath.Dir(dir) != filepath.Join(d.root, "工作文件") {
			t.Error("incorrect runner arguments")
		}
		return "专属结果", nil
	}
	var job Job
	phone.expect(t, "jobs", owner, request{Engine: "codex", Prompt: "我的任务", Write: true, Action: "approve"}, 200, &job)
	if job.Write || job.Status != "pending" || job.Source != "扫码手机" || calls.Load() != 0 {
		t.Fatalf("accepted unapproved job: %+v", job)
	}
	phone.expect(t, "jobs", other, request{Engine: "codex", Prompt: "另一部手机"}, 200, nil)
	mac.expect(t, "jobs", deskAdmin, request{Engine: "codex", Prompt: "本机任务"}, 200, nil)
	approve := request{Action: "approve", ID: job.ID, Write: true}
	for _, path := range []string{"action", "watch", "send", "sessions", "history", "channel", "lan", "stop-lan"} {
		phone.expect(t, path, owner, approve, 403, nil)
	}
	if calls.Load() != 0 {
		t.Fatal("phone initiated execution")
	}
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- mac.call("action", deskAdmin, approve).Code }()
	}
	a, b := <-results, <-results
	if a != 200 {
		a, b = b, a
	}
	d.background.Wait()
	if a != 200 || b != 400 || calls.Load() != 1 {
		t.Fatalf("unexpected approvals: %d %d calls=%d", a, b, calls.Load())
	}
	for _, tc := range []struct{ token, want string }{{owner, "我的任务"}, {other, "另一部手机"}} {
		w := phone.call("state", tc.token, nil)
		var state struct{ Jobs []Job }
		if json.Unmarshal(w.Body.Bytes(), &state) != nil || len(state.Jobs) != 1 || state.Jobs[0].Prompt != tc.want {
			t.Fatalf("cross-device state: %s", w.Body)
		}
		if tc.token == owner && (state.Jobs[0].Status != "done" || state.Jobs[0].Result != "专属结果") {
			t.Fatal("missing result")
		}
		for _, secret := range []string{owner, other, deskAdmin, "本机任务", `"watch"`, `"pairing"`} {
			if strings.Contains(w.Body.String(), secret) {
				t.Error("state contains private field")
			}
		}
	}
	var local struct{ Jobs []Job }
	mac.expect(t, "state", deskAdmin, nil, 200, &local)
	if len(local.Jobs) != 3 {
		t.Fatal("Mac cannot see all tasks")
	}
}

func TestDeskCancelAndPersistence(t *testing.T) {
	d, mac, phone := deskFixture(t)
	owner := deskPair(t, mac, phone)
	var job, pending Job
	phone.expect(t, "jobs", owner, request{Prompt: "运行中", Engine: "codex"}, 200, &job)
	phone.expect(t, "jobs", owner, request{Prompt: "未批准", Engine: "codex"}, 200, &pending)
	started := make(chan struct{})
	d.run = func(ctx context.Context, _, _, _ string, _ bool) (string, error) {
		close(started)
		<-ctx.Done()
		return "取消后返回的结果", nil
	}
	mac.expect(t, "action", deskAdmin, request{ID: job.ID, Action: "approve"}, 200, nil)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("runner stalled")
	}
	mac.expect(t, "action", deskAdmin, request{ID: pending.ID, Action: "approve"}, 400, nil)
	mac.expect(t, "action", deskAdmin, request{ID: job.ID, Action: "remove"}, 400, nil)
	file := filepath.Join(d.root, "tasks.json")
	raw, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(raw), owner) {
		t.Fatalf("persistence error or saved mobile credential: %v", err)
	}
	st, err := os.Stat(file)
	if err != nil || st.Mode().Perm()&0077 != 0 {
		t.Fatal("task file must be private")
	}
	restarted := newDesk(context.Background(), d.root)
	if len(restarted.jobs) != 2 || restarted.jobs[0].Status != "pending" || restarted.jobs[1].Status != "failed" || len(restarted.jobsFor(owner)) != 0 {
		t.Fatal("incorrect recovery of interrupted task")
	}
	for _, id := range []string{job.ID, pending.ID} {
		mac.expect(t, "action", deskAdmin, request{ID: id, Action: "cancel"}, 200, nil)
		mac.expect(t, "action", deskAdmin, request{ID: id, Action: "approve"}, 400, nil)
	}
	d.background.Wait()
	for _, j := range newDesk(context.Background(), d.root).jobs {
		if j.Status != "canceled" || strings.Contains(j.Result, "取消后返回") {
			t.Fatal("late result replaced cancellation")
		}
	}
}

func TestDeskHandoffStatus(t *testing.T) {
	d, mac, _ := deskFixture(t)
	var calls atomic.Int32
	d.handoff = func(ctx context.Context, engine, prompt, dir string) (string, error) {
		calls.Add(1)
		if engine == "doubao" {
			return "", errors.New("模拟启动失败")
		}
		return "请手动粘贴", nil
	}
	for _, engine := range []string{"workbuddy", "doubao"} {
		var job Job
		mac.expect(t, "jobs", deskAdmin, request{Engine: engine, Prompt: "请处理文稿"}, 200, &job)
		mac.expect(t, "action", deskAdmin, request{ID: job.ID, Action: "approve", Write: true}, 400, nil)
		mac.expect(t, "action", deskAdmin, request{ID: job.ID, Action: "approve"}, 200, nil)
		d.background.Wait()
		got := newDesk(context.Background(), d.root).jobs[0]
		if engine == "doubao" {
			if got.Status != "failed" || got.Result != "模拟启动失败" {
				t.Fatal(got)
			}
		} else if got.Status != "handed" || got.Result != "请手动粘贴" {
			t.Fatal(got)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("unexpected handoffs")
	}
}

func TestDeskParseCommands(t *testing.T) {
	for _, tc := range []struct{ line, tool, prompt string }{
		{"请让电脑上的 Codex，整理素材", "codex", "整理素材"},
		{"/codex 写摘要\n保留标题", "codex", "写摘要\n保留标题"},
		{"@Work Buddy：复盘会议", "workbuddy", "复盘会议"},
		{"豆包工作帮我写三句", "doubao", "帮我写三句"},
		{"请用豆包，写文案", "doubao", "写文案"},
		{"DSH 请检查", "dsh", "请检查"},
		{"DeepSeek Harness：写作", "dsh", "写作"},
		{"电脑执行：写总结", "codex", "写总结"},
		{"这个问题适合 Codex 吗", "", ""},
		{"CodexXYZ 查资料", "", ""},
		{"今天很忙\nCodex 写总结", "", ""},
		{"", "", ""},
	} {
		if tool, prompt := parseCommand(tc.line); tool != tc.tool || prompt != tc.prompt {
			t.Errorf("%q: got %q %q", tc.line, tool, prompt)
		}
	}
}

type mockDeskFeed struct {
	Channel
	events func(context.Context, string) ([]BusEvent, error)
}

func (f mockDeskFeed) Events(ctx context.Context, key string) ([]BusEvent, error) {
	return f.events(ctx, key)
}

func TestDeskWatchNewUserTurnsOnly(t *testing.T) {
	d, _, _ := deskFixture(t)
	events := []BusEvent{
		{ID: "old", Role: "user", Text: "Codex 旧任务"},
		{ID: "assistant", Role: "assistant", Text: "Codex 助手建议"},
		{ID: "plain", Role: "user", Text: "讨论一下 Codex"},
		{ID: "", Role: "user", Text: "Codex 缺少 ID"},
		{ID: "new", Role: "user", Text: "Codex，写总结"},
		{ID: "new", Role: "user", Text: "Codex，写总结"},
	}
	polled := make(chan struct{})
	var n atomic.Int32
	d.channel = mockDeskFeed{events: func(ctx context.Context, key string) ([]BusEvent, error) {
		if key != "selected" {
			t.Error("incorrect session")
		}
		switch n.Add(1) {
		case 1:
			return events[:1], nil
		case 2:
			return nil, errors.New("短暂离线")
		case 5:
			close(polled)
		}
		return events, nil
	}}
	if err := d.watch(context.Background(), "selected"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-polled:
	case <-time.After(2 * time.Second):
		t.Fatal("no repeated poll")
	}
	if err := d.watch(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	d.background.Wait()
	if len(d.jobs) != 1 {
		t.Fatalf("expected only one new task, got %d", len(d.jobs))
	}
	job := d.jobs[0]
	if job.Source != "Amoo" || job.Conversation != "selected" || job.Prompt != "写总结" || job.Status != "pending" || job.Engine != "codex" {
		t.Fatalf("incorrect task: %+v", job)
	}
}

func TestDSHAutomationAndPresentation(t *testing.T) {
	d, mac, mobile := deskFixture(t)
	owner := deskPair(t, mac, mobile)
	mobile.expect(t, "presentation", owner, request{Action: "on"}, 403, nil)
	mac.expect(t, "presentation", deskAdmin, request{Action: "on"}, 200, nil)
	if enabled, _ := d.state("")["presentation"].(bool); !enabled {
		t.Fatal("preference forgotten")
	}
	d.run = func(ctx context.Context, id, prompt, dir string, write bool) (string, error) {
		if id != "dsh" || prompt != "DSH 测试" || !write {
			t.Error("unexpected DSH invocation")
		}
		return "ack", nil
	}
	var job Job
	mobile.expect(t, "jobs", owner, request{Engine: "dsh", Prompt: "DSH 测试"}, 200, &job)
	if job.Status != "pending" {
		t.Fatal("missing approval")
	}
	mac.expect(t, "action", deskAdmin, request{ID: job.ID, Action: "approve", Write: true}, 200, nil)
	d.background.Wait()
	var reply struct{ Jobs []Job }
	mobile.expect(t, "state", owner, nil, 200, &reply)
	if len(reply.Jobs) != 1 || reply.Jobs[0].Status != "done" || reply.Jobs[0].Result != "ack" {
		t.Fatal("missing mobile DSH result")
	}
	mac.expect(t, "presentation", deskAdmin, request{Action: "off"}, 200, nil)
}
