package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Engine struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Info      string `json:"info"`
	Handoff   bool   `json:"handoff"`
}

// A Finder launch has a minimal PATH. Never resolve executables from a task directory.
func runnerDirs(home string) []string {
	dirs := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"}
	if filepath.IsAbs(home) {
		dirs = append([]string{filepath.Join(home, ".local/bin")}, dirs...)
	}
	return dirs
}

func runnerTool(home, id string) string {
	if id != "codex" && id != "dsh" {
		return ""
	}
	for _, dir := range runnerDirs(home) {
		if p := filepath.Join(dir, id); runnerExecutable(p) {
			return p
		}
	}
	if id == "dsh" {
		return ""
	}
	for _, p := range []string{"/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex", "/Applications/Codex.app/Contents/Resources/codex"} {
		if runnerExecutable(p) {
			return p
		}
	}
	return ""
}

func runnerExecutable(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular() && fi.Mode()&0111 != 0
}

type desktopTarget struct {
	id, name, app, executable string
}

// Only these exact app bundles can receive a handoff. No task data goes into
// the application path, arguments, working directory, URLs or shell commands.
var desktopTargets = [...]desktopTarget{
	{"workbuddy", "WorkBuddy", "/Applications/WorkBuddy.app", "Electron"},
	{"doubao", "豆包工作", "/Applications/DoubaoWork.app", "DoubaoWork"},
}

func (t desktopTarget) installed() bool {
	return runnerExecutable(filepath.Join(t.app, "Contents/MacOS", t.executable))
}

func Engines() []Engine {
	home, _ := os.UserHomeDir()
	codex := Engine{ID: "codex", Name: "Codex", Available: runnerTool(home, "codex") != "", Info: "使用本机 Codex 登录，支持只读或工作区写入"}
	if !codex.Available {
		codex.Info = "未找到 Codex 命令行工具"
	}
	dsh := Engine{ID: "dsh", Name: "DSH", Available: runnerTool(home, "dsh") != "" && runnerExecutable("/usr/bin/sandbox-exec"), Info: "DeepSeek Harness · 直接执行，默认只读，可选工作目录写入"}
	if !dsh.Available {
		dsh.Info = "未找到 dsh 命令行工具或系统沙箱"
	}
	engines := []Engine{codex, dsh}
	for _, app := range desktopTargets {
		e := Engine{ID: app.id, Name: app.name, Available: app.installed(), Handoff: true,
			Info: "Mac 确认后打开应用并复制任务，需手动粘贴发送"}
		if !e.Available {
			e.Info = "未找到 " + app.name + " 桌面应用"
		}
		engines = append(engines, e)
	}
	return engines
}

var handoffMu sync.Mutex

// Handoff requires explicit approval on the Mac. It only launches an app
// and copies plain task text; the user decides whether to paste and send it.
func Handoff(ctx context.Context, engine, prompt, dir string) (string, error) {
	handoffMu.Lock()
	defer handoffMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return handoffDesktop(ctx, engine, prompt, desktopTargets[:], func(ctx context.Context, program, input string, args ...string) error {
		cmd := exec.CommandContext(ctx, program, args...)
		cmd.Stdin = strings.NewReader(input)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8"}
		return cmd.Run()
	})
}

func handoffDesktop(ctx context.Context, engine, prompt string, targets []desktopTarget, run func(context.Context, string, string, ...string) error) (string, error) {
	if strings.TrimSpace(prompt) == "" || strings.IndexByte(prompt, 0) >= 0 || len(prompt) > 65536 {
		return "", errors.New("请填写有效任务，长度不超过 64 KB")
	}
	for _, t := range targets {
		if t.id != engine {
			continue
		}
		if !t.installed() {
			return "", errors.New("未找到 " + t.name + " 桌面应用")
		}
		if ctx.Err() != nil {
			return "", errors.New("交接已取消")
		}
		if err := run(ctx, "/usr/bin/open", "", t.app); err != nil {
			return "", errors.New("无法打开 " + t.name + "，请检查 Mac 上的应用")
		}
		if err := run(ctx, "/usr/bin/pbcopy", prompt); err != nil {
			return "", errors.New("已打开 " + t.name + "，复制任务失败，请在 Mac 上手动复制")
		}
		return "已在 Mac 上打开 " + t.name + " 并复制任务。请在应用输入框按 ⌘V，核对后手动发送。", nil
	}
	return "", errors.New("此工具不支持桌面交接")
}

const maxRunnerReply = 64 * 1024

type runnerBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *runnerBuffer) Write(p []byte) (int, error) {
	if left := b.max - b.buf.Len(); left > 0 {
		b.buf.Write(p[:min(left, len(p))])
	}
	return len(p), nil
}

// RunTask must only be called after desktop approval. The service supplies
// dir, never the mobile request. Only a final answer may cross back to LAN.
func RunTask(ctx context.Context, engine, prompt, dir string, write bool) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", errors.New("找不到 Mac 用户目录")
	}
	if engine != "codex" && engine != "dsh" {
		return "", errors.New("当前工具未开放任务执行")
	}
	if strings.TrimSpace(prompt) == "" || strings.IndexByte(prompt, 0) >= 0 || len(prompt) > 65536 {
		return "", errors.New("请填写有效任务，长度不超过 64 KB")
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("需要 Mac 上的专用工作目录")
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil || dir == "/" || dir == filepath.Clean(home) {
		return "", errors.New("请使用现有的专用工作目录")
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", errors.New("工作目录不可用")
	}
	cli := runnerTool(home, engine)
	if cli == "" {
		return "", errors.New("找不到本机命令行工具")
	}
	base, err := os.MkdirTemp("", "amoodesk-run-")
	if err != nil {
		return "", errors.New("无法创建任务临时目录")
	}
	defer os.RemoveAll(base)
	tmp, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", errors.New("任务临时目录不可用")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	answer := filepath.Join(tmp, "answer.txt")
	out := &runnerBuffer{max: maxRunnerReply + 1}
	diag := &runnerBuffer{max: 8192}
	mode := "read-only"
	if write {
		mode = "workspace-write"
	}
	var cmd *exec.Cmd
	if engine == "codex" {
		cmd = exec.CommandContext(ctx, cli, "exec", "--ephemeral", "--ignore-user-config", "--sandbox", mode,
			"--skip-git-repo-check", "--cd", dir, "--color", "never", "--output-last-message", answer, "-")
		cmd.Stdout = io.Discard
	} else {
		args, e := dshArguments(cli, home, tmp, dir, write)
		if e != nil {
			return "", e
		}
		cmd = exec.CommandContext(ctx, "/usr/bin/sandbox-exec", args...)
		cmd.Stdout = out
	}
	cmd.Stdin = strings.NewReader("仅在指定工作目录中处理以下任务。不要读取或输出工作目录外的文件、密钥、环境变量或登录信息。\n" + prompt)
	cmd.Stderr = diag
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + home, "TMPDIR=" + tmp, "PATH=" + strings.Join(runnerDirs(home), string(os.PathListSeparator)), "LANG=en_US.UTF-8", "TERM=dumb", "NO_COLOR=1"}
	if engine == "dsh" {
		cmd.Env = []string{"HOME=" + tmp, "DSH_HOME=" + filepath.Join(tmp, ".dsh"), "DSH_TELEMETRY_DISABLED=1", "DSH_PERMISSION_MODE=" + mode, "TMPDIR=" + tmp, "PATH=" + strings.Join(runnerDirs(home), ":"), "LANG=en_US.UTF-8", "NO_COLOR=1"}
		if key := os.Getenv("DEEPSEEK_API_KEY"); key != "" {
			cmd.Env = append(cmd.Env, "DEEPSEEK_API_KEY="+key)
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", errors.New("任务执行超时，已停止")
	}
	if ctx.Err() != nil {
		return "", errors.New("任务已取消")
	}
	if err != nil {
		// stderr can include prompts, filenames and credentials. Never forward it.
		s := strings.ToLower(diag.buf.String())
		if strings.Contains(s, "login") || strings.Contains(s, "unauthorized") || strings.Contains(s, "sign in") || strings.Contains(s, "401") {
			return "", errors.New("请在 Mac 上登录对应的命令行工具后重试")
		}
		if engine == "dsh" {
			if strings.Contains(s, "permission") || strings.Contains(s, "not permitted") {
				return "", errors.New("DSH 需要额外的权限。请检查登录和任务目录。")
			}
			return "", errors.New("DSH 调用失败，请检查 headless 配置、账号和网络")
		}
		return "", errors.New("Codex 调用失败，请检查本机 CLI 版本、登录、额度和网络")
	}
	if engine == "codex" {
		file, err := os.OpenFile(answer, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
		if err != nil {
			return "", errors.New("Codex 未返回最终答复")
		}
		defer file.Close()
		st, err := file.Stat()
		if err != nil || !st.Mode().IsRegular() {
			return "", errors.New("Codex 返回格式异常")
		}
		if _, err = io.CopyN(out, file, int64(maxRunnerReply)+1); err != nil && !errors.Is(err, io.EOF) {
			return "", errors.New("读取 Codex 答复失败")
		}
	}
	text := runnerCleanReply(out.buf.Bytes())
	if text == "" {
		return "", errors.New("未收到有效答复，请检查命令行工具的登录状态")
	}
	return text, nil
}

var runnerSecrets = []*regexp.Regexp{
	regexp.MustCompile(`(?s)-----BEGIN [^-]*PRIVATE KEY-----.*?(?:-----END [^-]*PRIVATE KEY-----|$)`),
	regexp.MustCompile(`(?im)^.*(?:api[ _-]?key|authorization|secret|password|access[ _-]?token|refresh[ _-]?token|masterkey|密钥|令牌)["' ]*[:=].*$`),
	regexp.MustCompile(`(?i)\b(?:sk-[a-z0-9_-]{12,}|gh[pousr]_[a-z0-9_]{12,}|github_pat_[a-z0-9_]{12,}|Bearer\s+\S+|eyJ[\w-]+\.[\w-]+\.[\w-]+)`),
}

func runnerCleanReply(data []byte) string {
	truncated := len(data) > maxRunnerReply
	text := strings.TrimSpace(strings.ToValidUTF8(string(data[:min(len(data), maxRunnerReply)]), ""))
	for _, re := range runnerSecrets {
		text = re.ReplaceAllString(text, "[敏感内容已隐藏]")
	}
	if truncated {
		text += "\n…（答复过长，已截断）"
	}
	return text
}

// Run the installed headless CLI with a fresh profile. DSH resolves its own
// existing, read-only credential store without copying it into the task.
func dshArguments(cli, home, tmp, dir string, write bool) ([]string, error) {
	writable := tmp
	if write {
		writable = dir
	}
	realHome, e := filepath.EvalSymlinks(home)
	if e != nil {
		return nil, errors.New("找不到 DSH 用户目录")
	}
	credentials := filepath.Join(realHome, ".dsh", ".credentials.yaml")
	overlay := filepath.Join(tmp, "desk.yml")
	patch := "- id: session-title-llm\n  disabled: true\n"
	if _, err := os.Stat(credentials); err == nil && os.Getenv("DEEPSEEK_API_KEY") == "" {
		quoted, _ := json.Marshal(credentials)
		patch += "- id: credentials\n  disabled: false\n  config:\n    path: " + string(quoted) + "\n"
	}
	if err := os.WriteFile(overlay, []byte(patch), 0600); err != nil {
		return nil, errors.New("无法创建临时 DSH 配置")
	}
	profile := `(version 1)
 (allow default)
 (deny file-read-data (subpath "/Users") (subpath "/Volumes") (subpath "/private/var/folders") (subpath "/private/tmp"))
 (allow file-read-data (subpath (param "JOB")) (literal (param "CREDENTIALS")) (subpath (param "TMP"))
     (subpath (param "RUNTIME")) (subpath (param "NODE")) (subpath (param "BIN")))
 (deny file-write*)
 (allow file-write* (literal "/dev/null") (subpath (param "WRITE")) (subpath (param "TMP")))`
	return []string{"-D", "JOB=" + dir, "-D", "WRITE=" + writable,
		"-D", "CREDENTIALS=" + credentials, "-D", "TMP=" + tmp, "-D", "RUNTIME=" + filepath.Join(realHome, ".local", "lib", "node_modules", "@deepseek-ai"),
		"-D", "BIN=" + filepath.Join(realHome, ".local/bin"), "-D", "NODE=" + filepath.Join(realHome, ".hermes/node"),
		"-p", profile, cli, "headless", "--patch", overlay, "-"}, nil
}
