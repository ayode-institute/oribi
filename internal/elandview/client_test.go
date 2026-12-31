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
		queuesSchema := map[string]any{
			"$schema":  "https://json-schema.org/draft/2020-12/schema",
			"type":     "object",
			"required": []any{"enabled", "readAt", "queues"},
			"properties": map[string]any{
				"enabled": map[string]any{"type": "boolean"}, "readAt": map[string]any{"type": "string"},
				"storeRoot": map[string]any{"type": "string"}, "error": map[string]any{"type": "string"},
				"queues": map[string]any{"type": "array"},
			},
		}
		queueMessagesSchema := map[string]any{
			"$schema":  "https://json-schema.org/draft/2020-12/schema",
			"type":     "object",
			"required": []any{"queue", "readAt", "messages"},
			"properties": map[string]any{
				"queue": map[string]any{"type": "object"}, "readAt": map[string]any{"type": "string"},
				"messages": map[string]any{"type": "array"},
			},
		}
		serverLimitCgroupProperties := map[string]any{
			"memoryHigh": map[string]any{"type": "string"}, "memoryMax": map[string]any{"type": "string"},
			"memorySwapMax": map[string]any{"type": "string"}, "cpuQuotaPercent": map[string]any{"type": "number"},
			"tasksMax": map[string]any{"type": "number"},
		}
		serverLimitWorkloadProperties := map[string]any{"name": map[string]any{"type": "string"}}
		for name, property := range serverLimitCgroupProperties {
			serverLimitWorkloadProperties[name] = property
		}
		serverLimitsSchema := map[string]any{
			"$schema":  "https://json-schema.org/draft/2020-12/schema",
			"type":     "object",
			"required": []any{"present", "enabled", "configPath", "version", "host", "workloadCGroups", "concurrency", "hostSlice", "hostScopeActive"},
			"properties": map[string]any{
				"present": map[string]any{"type": "boolean"}, "enabled": map[string]any{"type": "boolean"},
				"configPath": map[string]any{"type": "string"}, "version": map[string]any{"type": "number"},
				"host": map[string]any{"type": "object"},
				"workloadCGroups": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type":       "object",
						"required":   []any{"name", "memoryHigh", "memoryMax", "memorySwapMax", "cpuQuotaPercent", "tasksMax"},
						"properties": serverLimitWorkloadProperties,
					},
				},
				"concurrency": map[string]any{
					"type":     "object",
					"required": []any{"maxActiveRoutes", "limitGroups"},
					"properties": map[string]any{
						"maxActiveRoutes": map[string]any{"type": "number"},
						"limitGroups": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type":     "object",
								"required": []any{"name", "maxActive"},
								"properties": map[string]any{
									"name": map[string]any{"type": "string"}, "maxActive": map[string]any{"type": "number"},
								},
							},
						},
					},
				},
				"hostSlice": map[string]any{"type": "string"}, "hostScopeActive": map[string]any{"type": "boolean"},
			},
		}
		var structured any
		switch rpc.Params.Name {
		case "view_schemas":
			structured = map[string]any{
				"version": version,
				"schemas": map[string]any{
					"get_live_view": schema, "get_models_view": modelsSchema,
					"list_queues": queuesSchema, "get_queue_messages": queueMessagesSchema,
					"get_server_limits": serverLimitsSchema,
				},
			}
		case "list_queues":
			if mutable.Load() {
				structured = map[string]any{"enabled": true, "readAt": "now", "queues": "not-an-array"}
				break
			}
			structured = map[string]any{
				"enabled": true, "storeRoot": "/queue", "readAt": "2026-12-30T12:00:00Z",
				"queues": []any{map[string]any{
					"id": "queue:board", "kind": "work", "name": "board", "depth": float64(2),
					"inflight": float64(1), "deadLetter": float64(1),
				}},
			}
		case "get_queue_messages":
			structured = map[string]any{
				"queue":  map[string]any{"id": "queue:board", "kind": "work", "name": "board"},
				"readAt": "2026-12-30T12:00:00Z",
				"messages": []any{map[string]any{
					"index": float64(0), "seq": float64(1), "id": "board#1",
					"kind": "board-transition", "state": "queued",
					"message": map[string]any{"z": float64(1), "a": "hello"},
				}},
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
		case "get_server_limits":
			structured = map[string]any{
				"present": true, "enabled": true, "configPath": "/home/operator/.config/server-limits.json", "version": float64(1),
				"host": map[string]any{
					"cgroup":             map[string]any{"memoryHigh": "40G", "memoryMax": "48G", "memorySwapMax": "8G", "cpuQuotaPercent": float64(0), "tasksMax": float64(0)},
					"minAvailableMemory": "12G",
				},
				"workloadCGroups": []any{
					map[string]any{"name": "builder", "memoryHigh": "8G", "memoryMax": "12G", "memorySwapMax": "2G", "cpuQuotaPercent": float64(400), "tasksMax": float64(512)},
					map[string]any{"name": "default", "memoryHigh": "5G", "memoryMax": "7G", "memorySwapMax": "1G", "cpuQuotaPercent": float64(400), "tasksMax": float64(512)},
				},
				"concurrency": map[string]any{
					"maxActiveRoutes": float64(8),
					"limitGroups": []any{
						map[string]any{"name": "compute", "maxActive": float64(4)},
						map[string]any{"name": "standard", "maxActive": float64(8)},
					},
				},
				"hostSlice":       "eland.slice",
				"hostScopeActive": true,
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

func TestClientServerLimitsValidatesResponse(t *testing.T) {
	var mutable, fail atomic.Bool
	server := fakeEland(t, &mutable, &fail, "")
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	limits, err := client.ServerLimits(context.Background())
	if err != nil {
		t.Fatalf("ServerLimits: %v", err)
	}
	if !limits.Present || !limits.Enabled || limits.Version != 1 ||
		limits.ConfigPath != "/home/operator/.config/server-limits.json" ||
		limits.Host.Cgroup.MemoryHigh != "40G" || limits.Host.Cgroup.MemoryMax != "48G" ||
		limits.Host.Cgroup.MemorySwapMax != "8G" || limits.Host.MinAvailableMemory != "12G" ||
		len(limits.WorkloadCGroups) != 2 ||
		limits.WorkloadCGroups[0].Name != "builder" || limits.WorkloadCGroups[0].MemoryMax != "12G" ||
		limits.WorkloadCGroups[1].Name != "default" || limits.WorkloadCGroups[1].CPUQuotaPercent != 400 ||
		limits.Concurrency.MaxActiveRoutes != 8 || len(limits.Concurrency.LimitGroups) != 2 ||
		limits.Concurrency.LimitGroups[0].Name != "compute" || limits.Concurrency.LimitGroups[0].MaxActive != 4 ||
		limits.Concurrency.LimitGroups[1].Name != "standard" || limits.Concurrency.LimitGroups[1].MaxActive != 8 ||
		limits.HostSlice != "eland.slice" || !limits.HostScopeActive {
		t.Fatalf("limits = %+v", limits)
	}
}

func TestClientQueuesAndMessages(t *testing.T) {
	var mutable, fail atomic.Bool
	server := fakeEland(t, &mutable, &fail, "")
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	queues, err := client.Queues(context.Background())
	if err != nil {
		t.Fatalf("Queues: %v", err)
	}
	if !queues.Enabled || len(queues.Queues) != 1 || queues.Queues[0].ID != "queue:board" || queues.Queues[0].DeadLetter != 1 {
		t.Fatalf("queues = %+v", queues)
	}
	messages, err := client.QueueMessages(context.Background(), "queue:board")
	if err != nil {
		t.Fatalf("QueueMessages: %v", err)
	}
	if len(messages.Messages) != 1 || messages.Messages[0].ID != "board#1" || !strings.Contains(string(messages.Messages[0].Message), `"z"`) {
		t.Fatalf("messages = %+v", messages)
	}
	mutable.Store(true)
	if _, err := client.Queues(context.Background()); err == nil || !strings.Contains(err.Error(), "violates Eland schema") {
		t.Fatalf("queue schema violation was accepted: %v", err)
	}
}
