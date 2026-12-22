package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Tests always install a fake tool into an isolated HOME and check resolution
// before running it. They never require an account or submit a model request.
func fakeRunner(t *testing.T, id, body string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := filepath.Join(home, ".local/bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(bin, id)
	err := os.WriteFile(cli, []byte("#!/bin/sh\nset -eu\n"+body), 0700)
	if err != nil {
		t.Fatal(err)
	}
	if runnerTool(home, id) != cli {
		t.Fatal("fake runner not selected")
	}
	return t.TempDir()
}

const fakeCodexPrelude = `
[ "$1" = exec ]
[ -z "${AMOO_TEST_SECRET-}" ]
shift
while [ "$#" -gt 0 ]; do
    case "$1" in
        --sandbox) mode=$2; shift ;;
        --cd) [ "$2" = "$PWD" ]; shift ;;
        --output-last-message) dest=$2; shift ;;
        --ephemeral|--ignore-user-config|--skip-git-repo-check|--color|never|-) ;;
        *) exit 11 ;;
    esac
    shift
done
printf 'this diagnostic must never be returned' >&2
echo also-private
`

func TestRunnerCodexFlagsAndStream(t *testing.T) {
	t.Setenv("AMOO_TEST_SECRET", "TEST-NOT-A-REAL-KEY")
	dir := fakeRunner(t, "codex", fakeCodexPrelude+`
printf '%s\n' "$mode" > "$dest"
cat >> "$dest"
`)
	prompt := "--approval\n整理 ‘两块屏幕’ $(touch marker) 与 `touch marker`"
	for _, write := range []bool{false, true} {
		got, err := RunTask(context.Background(), "codex", prompt, dir, write)
		if err != nil {
			t.Fatal(err)
		}
		expected := "read-only"
		if write {
			expected = "workspace-write"
		}
		if !strings.HasPrefix(got, expected+"\n") || !strings.HasSuffix(got, prompt) || strings.Contains(got, "diagnostic") || strings.Contains(got, "private") {
			t.Errorf("bad output: %q", got)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "marker")); !os.IsNotExist(err) {
		t.Fatal("prompt was interpreted")
	}
}

func TestRunnerNoDiagnosticsOrRedirect(t *testing.T) {
	for _, body := range []string{`echo 'must-not-leak' >&2; exit 1`, `echo 'must-not-leak unauthorized' >&2; exit 1`, `ln -s "$HOME/.local/bin/codex" "$dest"`, `exit 0`} {
		dir := fakeRunner(t, "codex", fakeCodexPrelude+body)
		out, err := RunTask(context.Background(), "codex", "text", dir, false)
		if err == nil || out != "" || strings.Contains(err.Error(), "must-not-leak") {
			t.Fatalf("unexpected output: %q, %v", out, err)
		}
	}
}

func TestRunnerStopGroup(t *testing.T) {
	dir := fakeRunner(t, "codex", fakeCodexPrelude+`
sleep 15 &
echo "$!" > child.pid
wait
`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := RunTask(ctx, "codex", "text", dir, false); done <- err }()
	deadline := time.Now().Add(3 * time.Second)
	var pid int
	for time.Now().Before(deadline) {
		data, _ := os.ReadFile(filepath.Join(dir, "child.pid"))
		pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		if pid > 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if pid <= 1 {
		t.Fatal("fake child did not start")
	}
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "取消") {
			t.Fatalf("cancellation error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("did not stop on cancellation")
	}
	for i := 0; i < 100; i++ {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("child is still running")
}

func TestRunnerRejectsUnapprovedModes(t *testing.T) {
	dir := fakeRunner(t, "codex", `exit 0`)
	for _, id := range []string{"workbuddy", "doubao", "sh", "../codex"} {
		if _, err := RunTask(context.Background(), id, "test", dir, true); err == nil {
			t.Errorf("did not reject %q", id)
		}
	}
	for _, dir := range []string{"", ".", "/", os.Getenv("HOME")} {
		if _, err := RunTask(context.Background(), "codex", "test", dir, false); err == nil {
			t.Error("rejected directory expected")
		}
	}
}

func TestRunnerCleanReply(t *testing.T) {
	text := runnerCleanReply([]byte("API_KEY = hidden-value\n\nAuthorization: Bearer hidden-value\n-----BEGIN PRIVATE KEY-----\nhidden-value\n-----END PRIVATE KEY-----\n完成" + strings.Repeat("文", maxRunnerReply)))
	if strings.Contains(text, "hidden-value") || !strings.Contains(text, "完成") || !strings.Contains(text, "截断") {
		t.Fatal("redaction or output limit failed")
	}
	b := &runnerBuffer{max: 8}
	n, err := b.Write(make([]byte, 32768))
	if n != 32768 || err != nil || b.buf.Len() != 8 {
		t.Fatal("unbounded buffer")
	}
}

func TestRunnerEngines(t *testing.T) {
	_ = fakeRunner(t, "codex", "exit 1")
	engines := Engines()
	want := []string{"codex", "dsh", "workbuddy", "doubao"}
	if len(engines) != len(want) {
		t.Fatal(engines)
	}
	for i, e := range engines {
		if e.ID != want[i] || e.Handoff != (i > 1) {
			t.Error(e)
		}
	}
}

func TestRunnerHandoff(t *testing.T) {
	prompt := "--dispatch\n整理中文 $(touch marker) 和 '内容'"
	for _, target := range desktopTargets {
		t.Run(target.id, func(t *testing.T) {
			target.app = filepath.Join(t.TempDir(), filepath.Base(target.app))
			bin := filepath.Join(target.app, "Contents/MacOS")
			if err := os.MkdirAll(bin, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bin, target.executable), nil, 0700); err != nil {
				t.Fatal(err)
			}
			for _, failAt := range []int{0, 1, 2} {
				calls := 0
				mock := func(ctx context.Context, program, input string, args ...string) error {
					calls++
					switch calls {
					case 1:
						if program != "/usr/bin/open" || input != "" || len(args) != 1 || args[0] != target.app {
							t.Fatal(program, args)
						}
					case 2:
						if program != "/usr/bin/pbcopy" || input != prompt || len(args) != 0 {
							t.Fatal(program, args, input)
						}
					default:
						t.Fatal("unexpected process")
					}
					if calls == failAt {
						return errors.New("private diagnostic")
					}
					return nil
				}
				got, err := handoffDesktop(context.Background(), target.id, prompt, []desktopTarget{target}, mock)
				if failAt > 0 {
					if calls != failAt || err == nil || got != "" || strings.Contains(err.Error(), "private") {
						t.Fatal(got, err)
					}
				} else if calls != 2 || err != nil || !strings.Contains(got, "手动发送") {
					t.Fatal(got, err)
				}
			}
		})
	}
}

func TestRunnerHandoffRejectsInvalid(t *testing.T) {
	targets := []desktopTarget{{"dsh", "DSH", filepath.Join(t.TempDir(), "Missing.app"), "Missing"}}
	for _, tc := range []struct{ engine, prompt string }{{"codex", "hi"}, {"sh", "hi"}, {"dsh", "hi"}, {"dsh", " "}, {"dsh", "x\x00y"}} {
		_, err := handoffDesktop(context.Background(), tc.engine, tc.prompt, targets, func(context.Context, string, string, ...string) error {
			t.Fatal("invalid handoff triggered a process")
			return nil
		})
		if err == nil {
			t.Fatal("expected error")
		}
	}
}

func TestDSHRestrictedJob(t *testing.T) {
	dir := fakeRunner(t, "dsh", `
 [ "$1" = headless ]
 [ "$2" = --patch ]
 [ "$4" = - ]
 cat >/dev/null
 if (echo ok > "$PWD/output.txt") 2>/dev/null; then echo written; else echo locked; fi`)
	for _, write := range []bool{false, true} {
		result, err := RunTask(context.Background(), "dsh", "local test", dir, write)
		if err != nil || (!write && result != "locked") || (write && result != "written") {
			t.Fatalf("write=%v: %s %v", write, result, err)
		}
	}
}
