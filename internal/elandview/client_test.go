// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package elandview

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func jsonText(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func fakeEland(t *testing.T, mutable *atomic.Bool, fail *atomic.Bool, version string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if fail.Load() {
			http.Error(writer, "down", http.StatusServiceUnavailable)
			return
		}
		var rpc struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(request.Body).Decode(&rpc); err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		if version == "" {
			version = SupportedContractVersion
		}
		schema := map[string]any{
			"$schema":  "https://json-schema.org/draft/2020-12/schema",
			"type":     "object",
			"required": []any{"document", "rows", "questions"},
			"properties": map[string]any{
				"document":  map[string]any{"type": "object"},
				"rows":      map[string]any{"type": "array"},
				"questions": map[string]any{"type": "array"},
			},
		}
		var structured any
		switch rpc.Params.Name {
		case "view_schemas":
			structured = map[string]any{
				"version": version,
				"schemas": map[string]any{"get_live_view": schema},
			}
		case "get_live_view":
			structured = map[string]any{
				"document":  map[string]any{"root": "eland", "readAt": "now", "links": 0, "instances": []any{}},
				"rows":      []any{},
				"questions": []any{},
			}
			if mutable.Load() {
				structured = map[string]any{
					"document":  map[string]any{"root": "eland", "readAt": "now", "links": 0, "instances": []any{}},
					"rows":      "not-an-array",
					"questions": []any{},
				}
			}
		default:
			structured = map[string]any{}
		}
		response := map[string]any{
			"jsonrpc": "2.0", "id": rpc.ID,
			"result": map[string]any{
				"content":           []map[string]any{{"type": "text", "text": "ok"}},
				"structuredContent": structured,
			},
		}
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(response)
	}))
}

func TestClientFetchesSchemasOnceAndValidatesStructuredContent(t *testing.T) {
	var mutable, fail atomic.Bool
	server := fakeEland(t, &mutable, &fail, "")
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := client.Live(context.Background())
	if err != nil {
		t.Fatalf("Live: %v", err)
	}
	if payload.Rows == nil || payload.Questions == nil {
		t.Fatalf("payload = %+v", payload)
	}
	if _, err := client.Live(context.Background()); err != nil {
		t.Fatalf("second Live: %v", err)
	}
	mutable.Store(true)
	if _, err := client.Live(context.Background()); err == nil || !strings.Contains(err.Error(), "violates Eland schema") {
		t.Fatalf("schema violation was accepted: %v", err)
	}
}

func TestClientDegradesAndRetriesWhenElandReturns(t *testing.T) {
	var mutable, fail atomic.Bool
	fail.Store(true)
	server := fakeEland(t, &mutable, &fail, "")
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Live(context.Background()); err == nil {
		t.Fatal("Live accepted an unavailable Eland")
	}
	fail.Store(false)
	if _, err := client.Live(context.Background()); err != nil {
		t.Fatalf("Live did not recover after Eland returned: %v", err)
	}
}

func TestClientRefusesUnsupportedContractVersion(t *testing.T) {
	var mutable, fail atomic.Bool
	server := fakeEland(t, &mutable, &fail, "999")
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Live(context.Background()); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("unsupported contract was accepted: %v", err)
	}
}
