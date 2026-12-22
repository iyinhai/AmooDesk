package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// Calls are synchronous through deskAPI's in-memory HTTP handler.
type mobileChatStub struct {
	history            map[string]string
	sendKeys, readKeys []string
	delivery           Delivery
	sendErr, readErr   error
}

func (*mobileChatStub) Sessions(context.Context) ([]Conversation, error) {
	panic("a personal pairing cannot list desktop conversations")
}
func (s *mobileChatStub) Send(_ context.Context, key, text string) (Delivery, error) {
	s.sendKeys = append(s.sendKeys, key)
	return s.delivery, s.sendErr
}
func (s *mobileChatStub) History(_ context.Context, key string) ([]ChatLine, error) {
	s.readKeys = append(s.readKeys, key)
	if s.readErr != nil {
		return nil, s.readErr
	}
	return []ChatLine{{Role: "assistant", Text: s.history[key]}}, nil
}
func personalPair(t *testing.T, mac, phone deskAPI) string {
	t.Helper()
	var qr struct{ URL string }
	mac.expect(t, "lan", deskAdmin, request{Action: "personal"}, 200, &qr)
	_, code, ok := strings.Cut(qr.URL, "#")
	if !ok || code == "" {
		t.Fatal("missing personal QR code")
	}
	var auth struct{ Token string }
	phone.expect(t, "pair", "", request{Code: code}, 200, &auth)
	if auth.Token == "" {
		t.Fatal("no personal token")
	}
	return auth.Token
}
func checkMobileState(t *testing.T, phone deskAPI, token string, allowed, hasChat bool) {
	t.Helper()
	var state data
	phone.expect(t, "state", token, nil, 200, &state)
	if state["amoo"] != allowed || state["hasChat"] != hasChat || state["key"] != nil || state["watch"] != nil {
		t.Fatalf("unexpected mobile state %+v", state)
	}
}

func TestMobileChatPermissionBoundary(t *testing.T) {
	d, mac, phone := deskFixture(t)
	stub := &mobileChatStub{}
	d.channel = stub
	personal := personalPair(t, mac, phone)
	tasks := deskPair(t, mac, phone)
	checkMobileState(t, phone, personal, true, false)
	checkMobileState(t, phone, tasks, false, false)
	for _, route := range []string{"mobile-chat", "mobile-history", "mobile-new"} {
		phone.expect(t, route, "", request{Prompt: "hello"}, 401, nil)
		phone.expect(t, route, tasks, request{Prompt: "hello", Action: "personal"}, 403, nil)
		phone.expect(t, route, personal, request{Key: "private-session", Prompt: "hello"}, 400, nil)
	}
	for _, route := range []string{"sessions", "history", "send", "watch", "channel"} {
		phone.expect(t, route, personal, request{Key: "private-session"}, 403, nil)
	}
	if len(stub.sendKeys)+len(stub.readKeys) != 0 {
		t.Fatal("unauthorized upstream call")
	}
	var desktop struct{ Devices, ChatDevices int }
	mac.expect(t, "state", deskAdmin, nil, 200, &desktop)
	if desktop.Devices != 2 || desktop.ChatDevices != 1 {
		t.Fatalf("device counts %+v", desktop)
	}
}

func TestMobileChatPrivateHistoryAndReset(t *testing.T) {
	d, mac, phone := deskFixture(t)
	stub := &mobileChatStub{history: map[string]string{"server-A": "甲回复", "server-B": "乙回复"}}
	d.channel = stub
	a, b := personalPair(t, mac, phone), personalPair(t, mac, phone)
	var history []ChatLine
	phone.expect(t, "mobile-history", a, request{}, 200, &history)
	if history == nil || len(history) != 0 || len(stub.readKeys) != 0 {
		t.Fatal("empty history should be local")
	}
	for _, tt := range []struct {
		token, key string
		queued     bool
	}{{a, "server-A", true}, {b, "server-B", false}} {
		stub.delivery = Delivery{Key: tt.key, Queued: tt.queued}
		var sent data
		phone.expect(t, "mobile-chat", tt.token, request{Prompt: "测试消息"}, 200, &sent)
		if sent["queued"] != tt.queued || sent["key"] != nil {
			t.Fatal("unexpected delivery", sent)
		}
		checkMobileState(t, phone, tt.token, true, true)
		phone.expect(t, "mobile-history", tt.token, request{}, 200, &history)
		if len(history) != 1 || history[0].Text != stub.history[tt.key] {
			t.Fatal("wrong pairing history", history)
		}
	}
	phone.expect(t, "mobile-history", b, request{Key: "server-A"}, 400, nil)
	phone.expect(t, "mobile-new", a, request{Key: "server-B"}, 400, nil)
	phone.expect(t, "mobile-new", a, request{}, 200, nil)
	checkMobileState(t, phone, a, true, false)
	checkMobileState(t, phone, b, true, true)
	phone.expect(t, "mobile-history", a, request{}, 200, &history)
	if len(history) != 0 || len(stub.readKeys) != 2 {
		t.Fatal("cleared pairing still has history")
	}
	phone.expect(t, "mobile-history", b, request{}, 200, &history)
	if len(history) != 1 || history[0].Text != "乙回复" {
		t.Fatal("other chat was cleared")
	}
	// Advance the fixture past the sending cooldown without a wall-clock sleep.
	d.lan.chats[a].last = time.Time{}
	stub.delivery = Delivery{Key: "server-C"}
	phone.expect(t, "mobile-chat", a, request{Prompt: "新对话"}, 200, nil)
	if len(stub.sendKeys) != 3 || strings.Join(stub.sendKeys, "") != "" {
		t.Fatal("new conversations reused an existing key", stub.sendKeys)
	}
	checkMobileState(t, phone, a, true, true)
}

func TestMobileChatUpstreamErrorsAndContinuity(t *testing.T) {
	d, mac, phone := deskFixture(t)
	stub := &mobileChatStub{}
	d.channel = stub
	owner := personalPair(t, mac, phone)
	for _, invalid := range []string{" ", "x\x00y", strings.Repeat("字", 8001)} {
		phone.expect(t, "mobile-chat", owner, request{Prompt: invalid}, 400, nil)
	}
	if len(stub.sendKeys) != 0 {
		t.Fatal("invalid text sent")
	}
	text := request{Prompt: "验证消息"}
	stub.sendErr = errors.New("模拟设备断线")
	phone.expect(t, "mobile-chat", owner, text, 400, nil)
	stub.sendErr = nil
	phone.expect(t, "mobile-chat", owner, text, 400, nil) // no key returned
	checkMobileState(t, phone, owner, true, false)
	stub.delivery = Delivery{Key: "original"}
	phone.expect(t, "mobile-chat", owner, text, 200, nil)
	stub.readErr = errors.New("模拟读取失败")
	phone.expect(t, "mobile-history", owner, request{}, 400, nil)
	d.lan.chats[owner].last = time.Time{}
	stub.delivery.Key = "another"
	phone.expect(t, "mobile-chat", owner, text, 400, nil)
	checkMobileState(t, phone, owner, true, true)
	stub.readErr = nil
	phone.expect(t, "mobile-history", owner, request{}, 200, nil)
	if len(stub.sendKeys) != 4 || stub.sendKeys[3] != "original" || strings.Join(stub.readKeys, ",") != "original,original" {
		t.Fatal("upstream error switched conversation")
	}
}
