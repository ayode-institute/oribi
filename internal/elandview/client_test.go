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
		modelsSchema := map[string]any{
			"$schema": "https://json-schema.org/draft/2020-12/schema",
			"type":    "array",
			"items": map[string]any{
				"type":     "object",
				"required": []any{"provider", "model", "inputTokens", "outputTokens", "cachedTokens", "reasoningTokens", "toolCalls", "instances", "usageKnown"},
				"properties": map[string]any{
					"provider": map[string]any{"type": "string"}, "model": map[string]any{"type": "string"},
					"inputTokens": map[string]any{"type": "number"}, "outputTokens": map[string]any{"type": "number"},
					"cachedTokens": map[string]any{"type": "number"}, "reasoningTokens": map[string]any{"type": "number"},
					"toolCalls": map[string]any{"type": "number"}, "instances": map[string]any{"type": "number"},
					"usageKnown": map[string]any{"type": "boolean"},
				},
			},
		}
		var structured any
		switch rpc.Params.Name {
		case "view_schemas":
			structured = map[string]any{
				"version": version,
				"schemas": map[string]any{"get_live_view": schema, "get_models_view": modelsSchema},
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
		case "get_models_view":
			structured = []any{
				map[string]any{
					"provider": "Vercel", "creator": "OpenAI", "model": "GPT-6 Luna",
					"effort": "High", "inputTokens": float64(100), "outputTokens": float64(20),
					"cachedTokens": float64(10), "reasoningTokens": float64(5), "toolCalls": float64(2),
					"instances": float64(1), "usageKnown": true, "selectionReason": "cost",
					"issues": []any{map[string]any{"issue": "org/repo#1", "agent": "agent-reviewer"}},
					"alternatives": []any{map[string]any{
						"provider": "Vercel", "model": "GPT-6 Luna", "selected": true, "reason": "cost",
						"inputCostPerToken": float64(0.0000002),
					}},
				},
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

func TestClientModelsValidatesModelRows(t *testing.T) {
	var mutable, fail atomic.Bool
	server := fakeEland(t, &mutable, &fail, "")
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := client.Models(context.Background())
	if err != nil {
		t.Fatalf("Models: %v", err)
	}
	if len(rows) != 1 || rows[0].Provider != "Vercel" || rows[0].Creator != "OpenAI" ||
		rows[0].Model != "GPT-6 Luna" || rows[0].Effort != "High" ||
		rows[0].InputTokens != 100 || rows[0].OutputTokens != 20 ||
		rows[0].CachedTokens != 10 || rows[0].ReasoningTokens != 5 ||
		rows[0].ToolCalls != 2 || rows[0].Instances != 1 || !rows[0].UsageKnown ||
		rows[0].SelectionReason != "cost" || len(rows[0].Issues) != 1 ||
		rows[0].Issues[0].Issue != "org/repo#1" || len(rows[0].Alternatives) != 1 ||
		!rows[0].Alternatives[0].Selected || rows[0].Alternatives[0].Reason != "cost" {
		t.Fatalf("models = %+v", rows)
	}
}
