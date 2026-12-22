//go:build live

package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRealDesk(t *testing.T) {
	if os.Getenv("AMOO_ALLOW_LIVE") != "yes" {
		t.Skip("需要明确授权真实发送")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	d := newDesk(ctx, t.TempDir())
	s, err := d.bus.Sessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("StepX initial session count", len(s))
	delivery, err := d.bus.Send(ctx, "", "Amoo Desk 局域网连通性测试，请只回复 AMOO_OK，不要使用任何工具或修改数据。")
	if err != nil {
		t.Fatal(err)
	}
	t.Log("new test session accepted")
	if file := os.Getenv("AMOO_TEST_KEY_FILE"); file != "" {
		_ = os.WriteFile(file, []byte(delivery.Key), 0600)
	}
	got := false
	for i := 0; i < 18; i++ {
		time.Sleep(3 * time.Second)
		lines, e := d.bus.History(ctx, delivery.Key)
		if e != nil {
			t.Log(e)
			continue
		}
		t.Log("new session history length", len(lines))
		for _, l := range lines {
			if l.Role == "assistant" && strings.Contains(l.Text, "AMOO_OK") {
				got = true
				break
			}
		}
		if got {
			break
		}
	}
	if !got {
		t.Fatal("Amoo reply not confirmed")
	}
	t.Log("AMOO_OK found in assistant reply")
	if err = d.watch(ctx, delivery.Key); err != nil {
		t.Fatal(err)
	}
	defer func() { d.mu.Lock(); d.stop(); d.mu.Unlock() }()
	_, err = d.bus.Send(ctx, delivery.Key, "Codex，请只回复 CODEX_OK。这是纯文字回显测试，请勿使用工具、读取文件或执行其他操作。")
	if err != nil {
		t.Fatal(err)
	}
	var j Job
	for i := 0; i < 10; i++ {
		time.Sleep(2 * time.Second)
		d.mu.Lock()
		if len(d.jobs) > 0 {
			j = *d.jobs[0]
		}
		d.mu.Unlock()
		if j.ID != "" {
			break
		}
	}
	if j.ID == "" || j.Status != "pending" || j.Engine != "codex" || j.Source != "Amoo" || j.Prompt != "请只回复 CODEX_OK。这是纯文字回显测试，请勿使用工具、读取文件或执行其他操作。" {
		t.Fatal("expected pending exact test request")
	}
	t.Log("new user turn detected, pending approval")
	if err = d.action(j.ID, "approve", false); err != nil {
		t.Fatal(err)
	}
	for ctx.Err() == nil {
		time.Sleep(time.Second)
		d.mu.Lock()
		j = *d.jobs[0]
		d.mu.Unlock()
		if j.Status != "running" {
			break
		}
	}
	if j.Status == "failed" {
		t.Fatal(j.Result)
	}
	if j.Status != "done" || !strings.Contains(j.Result, "CODEX_OK") {
		t.Fatal("Codex reply not confirmed")
	}
	t.Log("CODEX_OK found, approval-to-result successful")
}
