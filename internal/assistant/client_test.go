// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package assistant

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/render"
)

func TestManagerUsesElandAssistantAPIOnly(t *testing.T) {
	var mu sync.Mutex
	calls := map[string][]map[string]any{}
	messages := []Message{{ID: "msg_1", Role: "assistant", Text: "Choose.", Options: []Option{
		{Label: "One", Answer: "Answer one", Rationale: "First."},
		{Label: "Two", Answer: "Answer two"},
	}}}
	stepped := false
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		var rpc struct {
			Method string `json:"method"`
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if err := json.Unmarshal(body, &rpc); err != nil {
			t.Errorf("request: %v", err)
			return
		}
		mu.Lock()
		name := rpc.Params.Name
		calls[name] = append(calls[name], rpc.Params.Arguments)
		var structured any
		switch name {
		case "assistant_start":
			structured = Status{SessionID: "sess-1", Ticket: 7, Issue: "owner/project#1", State: "thinking", Pending: "waiting for the assistant's first answer…"}
		case "assistant_status":
			if stepped && len(messages) == 1 {
				messages = append(messages, Message{ID: "msg_2", Role: "assistant", Text: "After the follow-up.",
					Options: []Option{{Label: "Go", Answer: "Go ahead"}}})
			}
			structured = Status{SessionID: "sess-1", State: "idle", Messages: append([]Message(nil), messages...)}
		case "assistant_send":
			stepped = true
			structured = Status{SessionID: "sess-1", State: "thinking", Pending: "assistant is thinking…", Messages: append([]Message(nil), messages...)}
		case "assistant_select":
			structured = map[string]any{"sessionId": "sess-1"}
		case "assistant_stop":
			structured = Status{SessionID: "sess-1", State: "stopped"}
		default:
			t.Errorf("unexpected tool %q", name)
		}
		mu.Unlock()
		raw, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1,
			"result": map[string]any{
				"content":           []map[string]any{{"type": "text", "text": "ok"}},
				"structuredContent": structured,
			},
		})
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write(raw)
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	manager, err := NewManager(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	question := render.Question{Issue: "owner/project#1", Ticket: 7, CorrelationID: "esc-1", Step: "selected-1"}
	if err := manager.Start(question); err != nil {
		t.Fatal(err)
	}
	first := waitEvent(t, manager.Events())
	if first.Err != "" || first.Message.Text != "Choose." || len(first.Message.Options) != 2 {
		t.Fatalf("first event = %+v", first)
	}
	if err := manager.Send(question, "Why?"); err != nil {
		t.Fatal(err)
	}
	second := waitEvent(t, manager.Events())
	if second.Err != "" || second.Message.Text != "After the follow-up." || second.Message.Options[0].Answer != "Go ahead" {
		t.Fatalf("second event = %+v", second)
	}
	manager.RecordSelection(question, Option{Label: "Go", Answer: "Go ahead"})
	manager.Stop(question)

	mu.Lock()
	defer mu.Unlock()
	if len(calls["assistant_start"]) != 1 {
		t.Fatalf("assistant_start calls = %+v", calls["assistant_start"])
	}
	start := calls["assistant_start"][0]
	if start["ticket"] != float64(7) || start["correlation_id"] != "esc-1" || start["issue"] != "owner/project#1" {
		t.Fatalf("assistant_start args = %+v", start)
	}
	for _, forbidden := range []string{"launch_file", "config", "klipspringer", "role", "model", "access"} {
		if _, present := start[forbidden]; present {
			t.Fatalf("assistant_start carried %q: %+v", forbidden, start)
		}
	}
	if len(calls["assistant_send"]) != 1 || calls["assistant_send"][0]["text"] != "Why?" {
		t.Fatalf("assistant_send calls = %+v", calls["assistant_send"])
	}
	if len(calls["assistant_select"]) != 1 || calls["assistant_select"][0]["answer"] != "Go ahead" {
		t.Fatalf("assistant_select calls = %+v", calls["assistant_select"])
	}
	if len(calls["assistant_stop"]) != 1 || calls["assistant_stop"][0]["session_id"] != "sess-1" {
		t.Fatalf("assistant_stop calls = %+v", calls["assistant_stop"])
	}
}

func TestManagerSurfacesAnElandRefusal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"assistant_start failed: ticket 38 is not an answerable question"}],"isError":true}}`))
	}))
	defer server.Close()
	manager, err := NewManager(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	question := render.Question{Issue: "owner/project#1", Ticket: 38}
	if err := manager.Start(question); err != nil {
		t.Fatal(err)
	}
	event := waitEvent(t, manager.Events())
	if event.Err == "" || !strings.Contains(event.Err, "not an answerable question") {
		t.Fatalf("event = %+v, want the Eland refusal", event)
	}
}

func TestManagerRefusesANonLoopbackEndpoint(t *testing.T) {
	if _, err := NewManager("http://192.0.2.1:18090/mcp"); err == nil || !strings.Contains(err.Error(), "loopback") {
		t.Fatalf("NewManager = %v, want loopback refusal", err)
	}
}

func waitEvent(t *testing.T, events <-chan Event) Event {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case event := <-events:
			if event.Message.Role != "" || event.Err != "" {
				return event
			}
		case <-deadline:
			t.Fatal("timed out waiting for assistant event")
		}
	}
}
