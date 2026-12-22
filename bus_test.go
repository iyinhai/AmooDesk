package main

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestBusDeviceSelection(t *testing.T) {
	const connected = "serial device model:PZ261A transport_id:9\n"
	for _, test := range []struct{ data, want string }{
		{"List of devices attached\n" + connected, "serial"},
		{"serial unauthorized model:PZ261A\nother device model:another\n", ""},
		{connected + "second device model:PZ261A\n", ""},
	} {
		got, err := stepXDevice(test.data)
		if got != test.want || (err == nil) != (test.want != "") {
			t.Errorf("unwanted device selection %q, err=%v", got, err)
		}
	}
}

func TestBusFilterAndDeduplicate(t *testing.T) {
	messages := []busMessage{
		{ID: "ignored", Role: "system", Text: "internal"},
		{ID: "ignored2", Role: "tool", Text: "internal"},
		{ID: "one", Role: "user", Text: "任务", Timestamp: 10},
		{ID: "one", Role: "user", Text: "任务", Timestamp: 10},
		{ID: "empty", Role: "assistant", Text: "  "},
		{Role: "assistant", Text: "你好", Timestamp: 11},
		{Role: "assistant", Text: "你好", Timestamp: 11},
		{Role: "assistant", Text: "你好", Timestamp: 12},
	}
	a := busEvents("s", messages)
	b := busEvents("s", messages[2:])
	if !reflect.DeepEqual(a, b) || len(a) != 3 || a[0].ID != "one" || a[1].ID == a[2].ID || a[2].Millis != 12 {
		t.Fatalf("unexpected events %v vs %v", a, b)
	}
}

func TestBusIgnoresUnrelatedFrames(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	client.SetDeadline(time.Now().Add(2 * time.Second))
	go func() {
		var in busFrame
		if busRead(server, &in) != nil {
			return
		}
		busWrite(server, map[string]any{"type": "req", "id": in.ID, "method": "node.event"})
		busWrite(server, map[string]any{"type": "res", "id": "unrelated", "ok": false})
		busWrite(server, map[string]any{"type": "res", "id": in.ID, "ok": true, "payload": map[string]any{"messages": []map[string]any{{"role": "user", "id": "s", "timestamp": 1790000000000, "text": "你好"}}}})
	}()
	var result struct{ Messages []busMessage }
	if err := busCall(client, "chat.history", map[string]string{"sessionId": "x"}, &result); err != nil || len(result.Messages) != 1 || result.Messages[0].Text != "你好" {
		t.Errorf("bad payload %v: %v", result, err)
	}
}

func TestBusRejectsLargeFrame(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	client.SetDeadline(time.Now().Add(2 * time.Second))
	go binary.Write(server, binary.BigEndian, uint32(busMaxFrame+1))
	if busRead(client, &busFrame{}) == nil {
		t.Error("oversized frame accepted")
	}
}

// Explicit, read-only smoke test for one already authorized StepX device.
// Never print session IDs, titles, messages or other user content.
func TestBusReadOnlyStepX(t *testing.T) {
	if os.Getenv("AMOODESK_TEST_STEPX") != "1" {
		t.Skip("requires an authorized StepX phone")
	}
	b := &Bus{}
	ctx := context.Background()
	sessions, err := b.Sessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sessions = %d", len(sessions))
	if len(sessions) > 0 {
		events, err := b.Events(ctx, sessions[0].Key)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("events = %d", len(events))
	}
}

func TestBusReportsSleepingDevice(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	client.SetDeadline(time.Now().Add(2 * time.Second))
	go func() {
		var req busFrame
		if busRead(server, &req) != nil {
			return
		}
		busWrite(server, map[string]any{"type": "res", "id": req.ID, "ok": false, "error": map[string]string{"message": "device screen off and cloud link parked"}})
	}()
	if busCall(client, "sessions.list", nil, nil) != phoneSleeping {
		t.Fatal("missing screen-off indication")
	}
}
