// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func selectionModel(keys ...string) *Model {
	rows := make([]Row, 0, len(keys))
	for _, key := range keys {
		rows = append(rows, Row{Key: key, Verdict: "working", Idle: "1s", Step: "step-1"})
	}
	model := &Model{Root: "/srv/registry", Rows: rows}
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	return model
}

// Moving the cursor across rows faster than the debounce settles issues one
// request: the row the cursor actually lands on. Superseded requests are
// canceled, not left queued behind the final one.
func TestSelectionLoaderDebouncesCursorMovesToFinalSelection(t *testing.T) {
	model := selectionModel("job-a", "job-b", "job-c")
	var mu sync.Mutex
	var asked []string
	details := func(ctx context.Context, key string) Record {
		mu.Lock()
		asked = append(asked, key)
		mu.Unlock()
		return Record{Whole: []string{"record for " + key}}
	}
	loader := newSelectionLoaderWith(model, details, nil, nil, nil, 40*time.Millisecond, time.Minute)
	defer loader.close()

	model.key("down")
	loader.sync(selectionForces{})
	time.Sleep(5 * time.Millisecond)
	model.key("down")
	loader.sync(selectionForces{})
	select {
	case res := <-loader.recordFetch.results:
		if res.id != "job-c" {
			t.Fatalf("result id = %q, want the settled selection job-c", res.id)
		}
		loader.applyRecord(res)
	case <-time.After(time.Second):
		t.Fatal("the settled record read produced no result")
	}
	select {
	case res := <-loader.recordFetch.results:
		t.Fatalf("an extra record result arrived for %q", res.id)
	case <-time.After(100 * time.Millisecond):
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || asked[0] != "job-c" {
		t.Fatalf("details asked for %v, want only job-c", asked)
	}
	if !strings.Contains(strings.Join(model.Records.Whole, "\n"), "record for job-c") {
		t.Fatalf("the settled record was not adopted: %v", model.Records.Whole)
	}
}

// Returning to a recently read job paints from the freshness cache with no
// reader call; the cache is keyed by selection and does not re-ask Eland.
func TestSelectionLoaderServesFreshCacheWithoutReader(t *testing.T) {
	model := selectionModel("job-a", "job-b")
	var mu sync.Mutex
	calls := map[string]int{}
	details := func(ctx context.Context, key string) Record {
		mu.Lock()
		calls[key]++
		mu.Unlock()
		return Record{Whole: []string{"record for " + key}}
	}
	loader := newSelectionLoaderWith(model, details, nil, nil, nil, 10*time.Millisecond, time.Minute)
	defer loader.close()

	awaitRecord := func() {
		select {
		case res := <-loader.recordFetch.results:
			loader.applyRecord(res)
		case <-time.After(time.Second):
			t.Fatal("record read produced no result")
		}
	}

	loader.sync(selectionForces{})
	awaitRecord()
	model.key("down")
	loader.sync(selectionForces{})
	awaitRecord()
	model.key("up")
	loader.sync(selectionForces{})
	for i := 0; i < 5; i++ {
		loader.sync(selectionForces{})
	}
	select {
	case res := <-loader.recordFetch.results:
		t.Fatalf("a fresh cache hit still asked Eland: %+v", res)
	case <-time.After(40 * time.Millisecond):
	}
	mu.Lock()
	defer mu.Unlock()
	if calls["job-a"] != 1 || calls["job-b"] != 1 {
		t.Fatalf("reader calls = %v, want one per job and none on return", calls)
	}
	if model.RecordKey != "job-a" {
		t.Fatalf("returned selection did not paint its cached record: RecordKey = %q", model.RecordKey)
	}
}

// Rendering and key handling only read cached state. A reader that would block
// the network is never called from either path, so the cursor moves and the
// frame draws immediately while a read is still outstanding.
func TestRenderAndKeyNeverCallReaders(t *testing.T) {
	model := jobModel()
	model.Rows = append(model.Rows, Row{Key: "job-2", Verdict: "working", Idle: "1s", Step: "step-2"})
	model.Graphic = true
	model.Records = Record{
		Whole: []string{"history   1 instance(s), newest first"},
	}
	model.Focus = FocusDetails
	release := make(chan struct{})
	calls := make(chan string, 3)
	model.Analyse = func(ctx context.Context, key string) []AnalysisLine {
		calls <- "analysis"
		<-release
		return nil
	}
	model.GraphFor = func(ctx context.Context, key string, width int, now time.Time) []AnalysisLine {
		calls <- "graph"
		<-release
		return nil
	}
	model.MCPFor = func(ctx context.Context, key, step string) []string {
		calls <- "mcp"
		<-release
		return nil
	}
	done := make(chan struct{})
	go func() {
		model.key("down")
		_ = model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(200 * time.Millisecond):
		close(release)
		t.Fatal("key handling or Render blocked on a reader")
	}
	close(release)
	select {
	case got := <-calls:
		t.Fatalf("Render/key called the %s reader", got)
	default:
	}
}

// A pending read is stated as such instead of showing another job's data or a
// false absence.
func TestPendingReadersRenderAsReading(t *testing.T) {
	model := jobModel()
	model.Analyse = func(context.Context, string) []AnalysisLine { return nil }
	model.analysisKey, model.analysisPending = "job-1", true
	frame := model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.Contains(frame, "Reading progress analysis") {
		t.Fatalf("pending analysis is not stated:\n%s", frame)
	}
	model.Graphic = true
	model.GraphFor = func(context.Context, string, int, time.Time) []AnalysisLine { return nil }
	model.graphKey, model.graphWidth, model.graphPending = "job-1", 1, true
	frame = model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.Contains(frame, "reading route graph") {
		t.Fatalf("pending graph is not stated:\n%s", frame)
	}
}

// The progress analysis and the history row's MCP list follow the same
// off-loop path: the loader fetches them, applies the result, and serves the
// next selection from cache without another reader call.
func TestSelectionLoaderFetchesDerivedViewsOffLoopAndCaches(t *testing.T) {
	model := selectionModel("job-a")
	calls := 0
	model.Analyse = func(ctx context.Context, key string) []AnalysisLine {
		calls++
		return []AnalysisLine{{Text: "analysis for " + key}}
	}
	model.MCPFor = func(ctx context.Context, key, step string) []string {
		calls++
		return []string{"api-check"}
	}
	model.Records = Record{Whole: []string{
		"history   1 instance(s), newest first",
		"          feature-reviewed-5  reviewer  running",
	}}
	model.Focus = FocusDetails
	loader := newSelectionLoaderWith(model, nil, nil, nil, nil, 5*time.Millisecond, time.Minute)
	defer loader.close()

	loader.sync(selectionForces{})
	select {
	case res := <-loader.analysisFetch.results:
		loader.applyAnalysis(res)
	case <-time.After(time.Second):
		t.Fatal("the analysis read produced no result")
	}
	if model.analysisKey != "job-a" || len(model.analysis) != 1 || model.analysis[0].Text != "analysis for job-a" {
		t.Fatalf("the analysis was not adopted: key=%q lines=%v", model.analysisKey, model.analysis)
	}

	// Move the details cursor onto the history row and let the loader notice
	// the step it names.
	model.Render(160, 40, sampleStats(), &hostSampler{}, time.Now(), false)
	model.DetailCursor = 1
	loader.sync(selectionForces{})
	select {
	case res := <-loader.mcpFetch.results:
		loader.applyMCP(res)
	case <-time.After(time.Second):
		t.Fatal("the MCP list read produced no result")
	}
	if !model.mcpLoaded || len(model.mcpServers) != 1 || model.mcpServers[0] != "api-check" {
		t.Fatalf("the MCP list was not adopted: loaded=%v servers=%v", model.mcpLoaded, model.mcpServers)
	}

	// A second sync at the same selection is a cache hit for both.
	for i := 0; i < 3; i++ {
		loader.sync(selectionForces{})
	}
	select {
	case res := <-loader.analysisFetch.results:
		t.Fatalf("a fresh analysis cache hit still called the reader: %+v", res)
	case <-time.After(30 * time.Millisecond):
	}
	select {
	case res := <-loader.mcpFetch.results:
		t.Fatalf("a fresh MCP cache hit still called the reader: %+v", res)
	case <-time.After(30 * time.Millisecond):
	}
	if calls != 2 {
		t.Fatalf("reader calls = %d, want one analysis and one MCP read", calls)
	}
}
