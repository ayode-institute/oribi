// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package answer

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewNormalizesOnlyTheMPCEndpoint(t *testing.T) {
	for _, tc := range []struct {
		name   string
		input  string
		want   string
		refuse string
	}{
		{"default", "", "http://127.0.0.1:18090/mcp", ""},
		{"base", "http://127.0.0.1:18090", "http://127.0.0.1:18090/mcp", ""},
		{"mcp", "http://localhost:18090/mcp", "http://localhost:18090/mcp", ""},
		{"other path", "http://127.0.0.1:18090/other", "", "/mcp"},
		{"remote", "http://192.0.2.1:18090/mcp", "", "loopback"},
		{"credentials", "http://operator:secret@127.0.0.1:18090/mcp", "", "credentials"},
		{"scheme", "file:///tmp/mcp", "", "http or https"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := New(tc.input)
			if tc.refuse != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refuse) {
					t.Fatalf("New(%q) = %v, want %q", tc.input, err, tc.refuse)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if client.endpoint != tc.want {
				t.Fatalf("endpoint = %q, want %q", client.endpoint, tc.want)
			}
		})
	}
}

func TestAnswerSubmitsTheToolCallAndReturnsTheTicket(t *testing.T) {
	var received map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/mcp" {
			t.Errorf("path = %q, want /mcp", request.URL.Path)
		}
		if request.Header.Get("MCP-Protocol-Version") != ProtocolVersion {
			t.Errorf("protocol header = %q", request.Header.Get("MCP-Protocol-Version"))
		}
		body, _ := io.ReadAll(request.Body)
		if err := json.Unmarshal(body, &received); err != nil {
			t.Errorf("request body: %v", err)
		}
		writer.Header().Set("Content-Type", "application/json")
		io.WriteString(writer, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"ticket 7 queued"}],"structuredContent":{"ticket":7,"status":"queued"}}}`)
	}))
	defer server.Close()

	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Answer(context.Background(), Request{
		Ticket: 7, Decision: "answer", Answer: "Use the narrow path.",
		CorrelationID: "esc-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "ticket 7 queued" || !strings.Contains(string(result.Structured), `"ticket":7`) {
		t.Fatalf("result = %+v", result)
	}
	method, _ := received["method"].(string)
	if method != "tools/call" {
		t.Fatalf("method = %q", method)
	}
	params, _ := received["params"].(map[string]any)
	if params["name"] != "answer_queue_entry" {
		t.Fatalf("params = %+v", params)
	}
	arguments, _ := params["arguments"].(map[string]any)
	if arguments["ticket"] != float64(7) || arguments["decision"] != "answer" ||
		arguments["answer"] != "Use the narrow path." || arguments["correlation_id"] != "esc-1" {
		t.Fatalf("arguments = %+v", arguments)
	}
	if _, present := arguments["outcome"]; present {
		t.Fatalf("empty outcome was sent: %+v", arguments)
	}
}

func TestAnswerSurfacesAToolRefusal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		io.WriteString(writer, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"answer failed: correlationId does not match"}],"isError":true}}`)
	}))
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Answer(context.Background(), Request{Ticket: 7, Decision: "answer", Answer: "A"}); err == nil ||
		!strings.Contains(err.Error(), "does not match") {
		t.Fatalf("answer = %v, want the tool refusal", err)
	}
}

func TestAnswerSurfacesAnHTTPRefusal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Error(writer, "forbidden origin", http.StatusForbidden)
	}))
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Answer(context.Background(), Request{Ticket: 7, Decision: "answer", Answer: "A"}); err == nil ||
		!strings.Contains(err.Error(), "HTTP 403") || !strings.Contains(err.Error(), "forbidden origin") {
		t.Fatalf("answer = %v, want the HTTP refusal", err)
	}
}
