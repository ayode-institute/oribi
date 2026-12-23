// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package action

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecideCallsDecideQueueEntry(t *testing.T) {
	var received map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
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
		if rpc.Params.Name != "decide_queue_entry" {
			t.Errorf("tool = %q", rpc.Params.Name)
		}
		received = rpc.Params.Arguments
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"ticket 38 queued"}],"structuredContent":{"ticket":38,"status":"queued"}}}`))
	}))
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Decide(context.Background(), Request{
		Ticket: 38, Action: "accept", AuthorizedBy: "human:operator", Reason: "approved plan may proceed",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "ticket 38 queued" || !strings.Contains(string(result.Structured), `"ticket":38`) {
		t.Fatalf("result = %+v", result)
	}
	if received["ticket"] != float64(38) || received["action"] != "accept" ||
		received["authorized_by"] != "human:operator" || received["reason"] != "approved plan may proceed" {
		t.Fatalf("arguments = %+v", received)
	}
	for _, absent := range []string{"outcome", "instructions", "decided_at"} {
		if _, present := received[absent]; present {
			t.Fatalf("empty %s was sent: %+v", absent, received)
		}
	}
}

func TestDecideSurfacesAnElandRefusal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"decide failed: ticket 1 has an escalation record; use answer_queue_entry"}],"isError":true}}`))
	}))
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Decide(context.Background(), Request{Ticket: 1, Action: "accept", AuthorizedBy: "human:operator", Reason: "x"}); err == nil ||
		!strings.Contains(err.Error(), "answer_queue_entry") {
		t.Fatalf("Decide = %v, want the Eland refusal", err)
	}
}
