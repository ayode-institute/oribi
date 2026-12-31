// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

// Package elandview is Oribi's typed client for Eland's view MCP surface.
// Oribi reads no registry or storage tree files: every view model, log,
// journal, question history and registry mutation is fetched from Eland as
// JSON structuredContent, validated against the JSON Schemas Eland serves.
package elandview

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/ayode-institute/oribi/internal/elandmcp"
	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/render"
	"github.com/ayode-institute/oribi/internal/tui"
)

const SupportedContractVersion = "1"

type Client struct {
	mcp *elandmcp.Client

	// schemaMu serialises the first schema fetch: concurrent selection reads
	// that arrive before the contract is loaded wait for that one call instead
	// of each issuing view_schemas.
	schemaMu sync.Mutex

	mu      sync.Mutex
	schemas map[string]map[string]any
	version string
}

func New(endpoint string) (*Client, error) {
	mcp, err := elandmcp.New(endpoint)
	if err != nil {
		return nil, err
	}
	return &Client{mcp: mcp}, nil
}

func (c *Client) Endpoint() string { return c.mcp.Endpoint() }

// EnsureSchemas fetches Eland's view schema contract and remembers it. It is
// idempotent and safe to retry after Eland starts or recovers.
func (c *Client) EnsureSchemas(ctx context.Context) error {
	c.schemaMu.Lock()
	defer c.schemaMu.Unlock()
	c.mu.Lock()
	ready := len(c.schemas) > 0
	c.mu.Unlock()
	if ready {
		return nil
	}
	result, err := c.mcp.Call(ctx, "view_schemas", map[string]any{})
	if err != nil {
		return err
	}
	var document struct {
		Version string                    `json:"version"`
		Schemas map[string]map[string]any `json:"schemas"`
	}
	if err := json.Unmarshal(result.Structured, &document); err != nil {
		return fmt.Errorf("decode Eland view schemas: %w", err)
	}
	if strings.TrimSpace(document.Version) == "" || len(document.Schemas) == 0 {
		return fmt.Errorf("Eland view schemas are empty")
	}
	if document.Version != SupportedContractVersion {
		return fmt.Errorf("Eland view contract %q is not supported (want %s)", document.Version, SupportedContractVersion)
	}
	c.mu.Lock()
	c.schemas = document.Schemas
	c.version = document.Version
	c.mu.Unlock()
	return nil
}

func (c *Client) call(ctx context.Context, tool string, arguments map[string]any, target any) error {
	if err := c.EnsureSchemas(ctx); err != nil {
		return err
	}
	result, err := c.mcp.Call(ctx, tool, arguments)
	if err != nil {
		return err
	}
	c.mu.Lock()
	schemas := c.schemas
	c.mu.Unlock()
	schema, ok := schemas[tool]
	if !ok {
		return fmt.Errorf("Eland view schema is missing tool %q", tool)
	}
	var value any
	if err := json.Unmarshal(result.Structured, &value); err != nil {
		return fmt.Errorf("%s: decode structuredContent: %w", tool, err)
	}
	if err := validateValue(schema, value, "$"); err != nil {
		return fmt.Errorf("%s: structuredContent violates Eland schema: %w", tool, err)
	}
	if err := json.Unmarshal(result.Structured, target); err != nil {
		return fmt.Errorf("%s: decode response: %w", tool, err)
	}
	return nil
}

// validateValue implements the JSON Schema subset Eland's view contract uses:
// type, required, properties, items, enum and additionalProperties.
func validateValue(schema map[string]any, value any, path string) error {
	if schema == nil {
		return nil
	}
	if rawType, ok := schema["type"]; ok {
		if !matchesType(rawType, value) {
			return fmt.Errorf("%s: value has type %T, schema requires %v", path, value, rawType)
		}
	}
	if enum, ok := schema["enum"].([]any); ok {
		found := false
		for _, candidate := range enum {
			if fmt.Sprint(candidate) == fmt.Sprint(value) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%s: value %v is not in enum %v", path, value, enum)
		}
	}
	switch typed := value.(type) {
	case map[string]any:
		if required, ok := schema["required"].([]any); ok {
			for _, item := range required {
				name, _ := item.(string)
				if _, present := typed[name]; !present {
					return fmt.Errorf("%s: required property %q is missing", path, name)
				}
			}
		}
		properties, _ := schema["properties"].(map[string]any)
		for name, property := range properties {
			child, present := typed[name]
			if !present {
				continue
			}
			if childSchema, ok := property.(map[string]any); ok {
				if err := validateValue(childSchema, child, path+"."+name); err != nil {
					return err
				}
			}
		}
		if additional, ok := schema["additionalProperties"].(bool); ok && !additional {
			for name := range typed {
				if _, declared := properties[name]; !declared {
					return fmt.Errorf("%s: additional property %q is not allowed", path, name)
				}
			}
		}
	case []any:
		if itemSchema, ok := schema["items"].(map[string]any); ok {
			for index, item := range typed {
				if err := validateValue(itemSchema, item, fmt.Sprintf("%s[%d]", path, index)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func matchesType(rawType any, value any) bool {
	check := func(kind string) bool {
		switch kind {
		case "object":
			_, ok := value.(map[string]any)
			return ok
		case "array":
			_, ok := value.([]any)
			return ok
		case "string":
			_, ok := value.(string)
			return ok
		case "boolean":
			_, ok := value.(bool)
			return ok
		case "number", "integer":
			_, ok := value.(float64)
			return ok
		case "null":
			return value == nil
		default:
			return false
		}
	}
	switch typed := rawType.(type) {
	case string:
		return check(typed)
	case []any:
		for _, item := range typed {
			if kind, ok := item.(string); ok && check(kind) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

type LivePayload struct {
	Document  render.Live       `json:"document"`
	Rows      []tui.Row         `json:"rows"`
	Questions []render.Question `json:"questions"`
}

func (c *Client) Live(ctx context.Context) (LivePayload, error) {
	var payload LivePayload
	err := c.call(ctx, "get_live_view", map[string]any{}, &payload)
	return payload, err
}

func (c *Client) Show(ctx context.Context, issue string) (render.Show, error) {
	var document render.Show
	err := c.call(ctx, "get_issue_view", map[string]any{"issue": issue}, &document)
	return document, err
}

type CheckResult struct {
	Found   bool   `json:"found"`
	Verdict string `json:"verdict,omitempty"`
	Refusal string `json:"refusal,omitempty"`
	Summary string `json:"summary,omitempty"`
}

func (c *Client) Check(ctx context.Context, issue string) (CheckResult, error) {
	var result CheckResult
	err := c.call(ctx, "check_issue", map[string]any{"issue": issue}, &result)
	return result, err
}

func (c *Client) Models(ctx context.Context) ([]render.ModelUsage, error) {
	var rows []render.ModelUsage
	err := c.call(ctx, "get_models_view", map[string]any{}, &rows)
	return rows, err
}

// ServerLimits returns Eland's current server-limits configuration and host
// slice state.
func (c *Client) ServerLimits(ctx context.Context) (render.ServerLimitsView, error) {
	var view render.ServerLimitsView
	err := c.call(ctx, "get_server_limits", map[string]any{}, &view)
	return view, err
}

// Queues lists every queue in use by the Eland instance.
func (c *Client) Queues(ctx context.Context) (render.QueueListView, error) {
	var view render.QueueListView
	err := c.call(ctx, "list_queues", map[string]any{}, &view)
	return view, err
}

// QueueMessages returns every message in one queue in queue order.
func (c *Client) QueueMessages(ctx context.Context, queue string) (render.QueueMessagesView, error) {
	var view render.QueueMessagesView
	err := c.call(ctx, "get_queue_messages", map[string]any{"queue": queue}, &view)
	return view, err
}

// ScheduledJobs queries Eland's operator-scheduled jobs and executions.
func (c *Client) ScheduledJobs(ctx context.Context, job string, limit, offset int) (render.ScheduledJobsView, error) {
	arguments := map[string]any{}
	if strings.TrimSpace(job) != "" {
		arguments["job"] = job
	}
	if limit > 0 {
		arguments["limit"] = limit
	}
	if offset > 0 {
		arguments["offset"] = offset
	}
	var view render.ScheduledJobsView
	err := c.call(ctx, "get_scheduled_jobs", arguments, &view)
	return view, err
}

// ScheduledJobLogs returns the stdout and stderr logs for one execution of one
// scheduled job.
func (c *Client) ScheduledJobLogs(ctx context.Context, job, execution string) (render.JobExecutionLogs, error) {
	var logs render.JobExecutionLogs
	err := c.call(ctx, "get_scheduled_job_logs", map[string]any{"job": job, "execution": execution}, &logs)
	return logs, err
}

func (c *Client) Questions(ctx context.Context) ([]render.Question, error) {
	var rows []render.Question
	err := c.call(ctx, "get_questions", map[string]any{}, &rows)
	return rows, err
}

func (c *Client) QuestionHistory(ctx context.Context) ([]render.Question, error) {
	var rows []render.Question
	err := c.call(ctx, "get_question_history", map[string]any{}, &rows)
	return rows, err
}

func (c *Client) Agents(ctx context.Context) (render.Index, error) {
	var document render.Index
	err := c.call(ctx, "list_agents", map[string]any{}, &document)
	return document, err
}

func (c *Client) Runs(ctx context.Context) (render.Index, error) {
	var document render.Index
	err := c.call(ctx, "list_runs", map[string]any{}, &document)
	return document, err
}

func (c *Client) Interventions(ctx context.Context, issue string, limit int) (render.Interventions, error) {
	var document render.Interventions
	err := c.call(ctx, "list_interventions", map[string]any{"issue": issue, "limit": limit}, &document)
	return document, err
}

func (c *Client) Record(ctx context.Context, key, issue string) (tui.Record, error) {
	var record tui.Record
	err := c.call(ctx, "get_issue_record", map[string]any{"key": key, "issue": issue}, &record)
	return record, err
}

func (c *Client) Log(ctx context.Context, key, issue, collection string) ([]string, error) {
	var payload struct {
		Lines []string `json:"lines"`
	}
	err := c.call(ctx, "get_log", map[string]any{"key": key, "issue": issue, "collection": collection}, &payload)
	return payload.Lines, err
}

func (c *Client) HistoryStat(ctx context.Context, key, issue, instance string) (tui.HistoryStat, error) {
	var stat tui.HistoryStat
	err := c.call(ctx, "get_history_stat", map[string]any{"key": key, "issue": issue, "instance": instance}, &stat)
	return stat, err
}

func (c *Client) JournalEntry(ctx context.Context, key, issue, instance, callID string) ([]string, error) {
	var payload struct {
		Lines []string `json:"lines"`
	}
	err := c.call(ctx, "get_journal_entry", map[string]any{"key": key, "issue": issue, "instance": instance, "call_id": callID}, &payload)
	return payload.Lines, err
}

func (c *Client) Analysis(ctx context.Context, key, issue string) ([]tui.AnalysisLine, error) {
	var lines []tui.AnalysisLine
	err := c.call(ctx, "get_issue_analysis", map[string]any{"key": key, "issue": issue}, &lines)
	return lines, err
}

func (c *Client) Graph(ctx context.Context, key, issue string, width int) ([]tui.AnalysisLine, error) {
	var lines []tui.AnalysisLine
	err := c.call(ctx, "get_issue_graph", map[string]any{"key": key, "issue": issue, "width": width}, &lines)
	return lines, err
}

func (c *Client) MCPServers(ctx context.Context, key, issue, step string) ([]string, error) {
	var payload struct {
		Servers []string `json:"servers"`
	}
	err := c.call(ctx, "get_mcp_servers", map[string]any{"key": key, "issue": issue, "step": step}, &payload)
	return payload.Servers, err
}

type AnswerContext struct {
	Entry      records.PendingLease `json:"entry"`
	Escalation *records.Escalation  `json:"escalation,omitempty"`
	Reference  string               `json:"reference,omitempty"`
}

func (c *Client) AnswerContext(ctx context.Context, ticket uint64, issue string) (AnswerContext, error) {
	arguments := map[string]any{}
	if ticket != 0 {
		arguments["ticket"] = ticket
	}
	if issue != "" {
		arguments["issue"] = issue
	}
	var context AnswerContext
	err := c.call(ctx, "get_answer_context", arguments, &context)
	return context, err
}

func (c *Client) RemoveTerminalLink(ctx context.Context, bucket, key string) error {
	var result struct {
		Removed bool   `json:"removed"`
		Bucket  string `json:"bucket"`
		Key     string `json:"key"`
	}
	return c.call(ctx, "remove_terminal_link", map[string]any{"bucket": bucket, "key": key}, &result)
}
