// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/render"
	"github.com/ayode-institute/oribi/internal/tui"
)

// fixtureRun writes one run record: a journal, two plan reviews, and a feature
// review that blocked. The last routing decision decides whether the block is
// still open, so the caller supplies it.
func fixtureRun(t *testing.T, lastRoute string, blockedIDs ...string) string {
	t.Helper()
	issueDir := filepath.Join(t.TempDir(), "project", "1")
	runDir := filepath.Join(issueDir, "logs", "20261210T000000Z-test")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	journal := []string{
		`{"at":"2026-12-10T00:00:00Z","stepId":"planned-1","outcome":"completed"}`,
		`{"at":"2026-12-10T00:05:00Z","stepId":"plan-reviewed-1","outcome":"completed"}`,
		`{"at":"2026-12-10T00:10:00Z","stepId":"plan-reviewed-2","outcome":"completed"}`,
		`{"at":"2026-12-10T00:15:00Z","stepId":"implemented-1","outcome":"completed"}`,
		`{"at":"2026-12-10T00:18:00Z","stepId":"feature-reviewed-1","outcome":"stopped","reason":"handoff refused"}`,
		`{"at":"2026-12-10T00:20:00Z","stepId":"feature-reviewed-2","outcome":"completed"}`,
	}
	if lastRoute != "" {
		journal = append(journal, `{"at":"2026-12-10T00:25:00Z","outcome":"routed","reason":`+lastRoute+`}`)
	}
	write(filepath.Join(runDir, "journal.jsonl"), strings.Join(journal, "\n"))
	// The route declares the servers each state requires, which is what a step
	// launches: the analysis reads the declaration, not a catalogue.
	write(filepath.Join(runDir, "route.accepted.json"), `{"version":2,"steps":{`+
		`"feature-reviewed":{"agent":"reviewer","objective":"review","mcp":["api-check"]},`+
		`"implemented":{"agent":"implementer","objective":"build","mcp":["api-check"]},`+
		`"disposition":{"agent":"dispatcher","objective":"dispose","mcp":["api-check"]}}}`)
	write(filepath.Join(runDir, "steps", "plan-reviewed-1", "plan-review.verdict.json"),
		`{"step":"plan-reviewed-1","verdict":"request_changes","findings":[{"id":"G1"}]}`)
	write(filepath.Join(runDir, "steps", "plan-reviewed-2", "plan-review.verdict.json"),
		`{"step":"plan-reviewed-2","verdict":"approve","findings":[]}`)

	// Two feature reviews recording the same id: a loop still running.
	ids := ""
	for _, id := range blockedIDs {
		if ids != "" {
			ids += ","
		}
		ids += `{"id":"` + id + `"}`
	}
	write(filepath.Join(runDir, "steps", "feature-reviewed-1", "feature-review.verdict"),
		`{"step":"feature-reviewed-1","verdict":"blocked","summary":"reads like an approval",`+
			`"blockers":[{"id":"REVIEW-CONTINUITY-1","failure":"the prior review record is not present"}],`+
			`"findings":[`+ids+`]}`)
	write(filepath.Join(runDir, "steps", "feature-reviewed-2", "feature-review.verdict"),
		`{"step":"feature-reviewed-2","verdict":"blocked","summary":"also reads like an approval",`+
			`"blockers":[{"id":"REVIEW-CONTINUITY-1","failure":"still not present"}],`+
			`"findings":[`+ids+`]}`)
	return issueDir
}

// A run whose route has moved on reports where it is, not what it once hit: the
// blocked reviews are spent, so they are absent.
func TestAnalyseRunReportsThePresent(t *testing.T) {
	lines := analyseRun(fixtureRun(t, `"plan-review.verdict.routing equals \"approve\""`, "IMPLEMENTED1-APICHECK-MCP-UNAVAILABLE"), "owner/project#1")
	joined := textsOf(lines)
	for _, want := range []string{
		"owner/project#1",
		"now       feature-reviewed-2",
		`routed by plan-review.verdict.routing equals "approve"`,
		"plan      approved at plan-reviewed-2 after 1 revision",
		"cycle     plan-reviewed×2",
		"5 completed · 1 stopped",
		"implemented-1",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("analysis lacks %q:\n%s", want, joined)
		}
	}
	// A run that is moving is not adverse: only a stop, a block or a loop is.
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line.Text), "now") && line.Adverse {
			t.Fatalf("a running step is marked adverse: %q", line.Text)
		}
		if strings.HasPrefix(strings.TrimSpace(line.Text), "plan") && line.Adverse {
			t.Fatalf("the plan's standing is marked adverse: %q", line.Text)
		}
	}
	for _, unwanted := range []string{
		"blocked",                // the block is spent
		"BLOCKED",                // no section of history
		"reads like an approval", // the summary is not the reason
	} {
		if strings.Contains(joined, unwanted) {
			t.Fatalf("analysis reports %q, which is not the present:\n%s", unwanted, joined)
		}
	}
}

// While the block is the open question — the current step was chosen by a
// blocked verdict — the analysis states it, with its id, failure and source.
func TestAnalyseRunReportsAnOpenBlock(t *testing.T) {
	lines := analyseRun(fixtureRun(t, `"feature-review.verdict.verdict equals \"blocked\""`, "REVIEW-CONTINUITY-1"), "owner/project#1")
	joined := textsOf(lines)
	for _, want := range []string{
		`now       feature-reviewed-2`,
		`routed by feature-review.verdict.verdict equals "blocked"`,
		"blocked   feature-reviewed-2 · blocked · 1 blocker",
		"REVIEW-CONTINUITY-1: still not present",
		"loop      REVIEW-CONTINUITY-1 · 2 reviews",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("analysis lacks %q:\n%s", want, joined)
		}
	}
}

// A loop that stopped appearing is answered, not repeated.
func TestAnalyseRunDropsAFinishedLoop(t *testing.T) {
	issueDir := fixtureRun(t, `"plan-review.verdict.routing equals \"approve\""`)
	runDir := filepath.Join(issueDir, "logs", "20261210T000000Z-test")
	// The newest review no longer records the finding the first one did.
	if err := os.WriteFile(filepath.Join(runDir, "steps", "feature-reviewed-2", "feature-review.verdict"),
		[]byte(`{"step":"feature-reviewed-2","verdict":"request_changes","findings":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	joined := textsOf(analyseRun(issueDir, "owner/project#1"))
	if strings.Contains(joined, "loop") {
		t.Fatalf("a finding absent from the newest review was reported as a loop:\n%s", joined)
	}
}

// An issue with no run record says so rather than rendering an empty pane.
func TestAnalyseRunWithoutARecordSaysSo(t *testing.T) {
	lines := analyseRun(t.TempDir(), "owner/project#1")
	if len(lines) < 2 || !strings.Contains(textsOf(lines), "no run record") {
		t.Fatalf("analysis = %q, want a stated absence", textsOf(lines))
	}
}

// A run that stopped says so, with the reason the record gives, and a blocked
// verdict that records findings states them: the summary can read like an
// approval, so it is only a last resort.
func TestAnalyseRunStatesWhyItStopped(t *testing.T) {
	issueDir := t.TempDir()
	runDir := filepath.Join(issueDir, "logs", "20261210T010000Z-stopped")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(runDir, "journal.jsonl"), strings.Join([]string{
		`{"at":"2026-12-10T01:00:00Z","stepId":"implemented-1","outcome":"completed"}`,
		`{"at":"2026-12-10T01:10:00Z","stepId":"feature-reviewed-1","outcome":"completed"}`,
		`{"at":"2026-12-10T01:10:01Z","outcome":"routed","reason":"feature-review.verdict.verdict equals \"blocked\""}`,
		`{"at":"2026-12-10T01:10:02Z","stepId":"disposition-1","outcome":"stopped","reason":"state \"disposition\" has used 6 of its 6 visits (4 completed, 2 stopped)"}`,
	}, "\n"))
	write(filepath.Join(runDir, "steps", "feature-reviewed-1", "feature-review.verdict"),
		`{"step":"feature-reviewed-1","verdict":"blocked","summary":"reads like an approval",`+
			`"findings":[{"id":"BVT-1","failure":"no authorized free partition was established"}]}`)

	lines := analyseRun(issueDir, "owner/project#1")
	joined := textsOf(lines)
	for _, want := range []string{
		"now       disposition-1 · stopped",
		`has used 6 of its 6 visits`,
		"blocked   feature-reviewed-1 · blocked · 1 finding",
		"BVT-1: no authorized free partition was established",
	} {
		var matched []bool
		for _, line := range lines {
			if strings.Contains(line.Text, want) {
				matched = append(matched, line.Adverse)
			}
		}
		if len(matched) == 0 {
			t.Fatalf("analysis lacks %q:\n%s", want, joined)
		}
		for _, adverse := range matched {
			if !adverse {
				t.Fatalf("%q is not marked adverse:\n%s", want, joined)
			}
		}
	}
	if strings.Contains(joined, "reads like an approval") {
		t.Fatalf("the analysis quoted a blocked verdict's summary as its reason:\n%s", joined)
	}
}

// textsOf joins an analysis for assertion. Every line is present, adverse or
// not: the colour is a presentation of the same text.
func textsOf(lines []tui.AnalysisLine) string {
	texts := make([]string, 0, len(lines))
	for _, line := range lines {
		texts = append(texts, line.Text)
	}
	return strings.Join(texts, "\n")
}

// adverseOf reports which lines are marked adverse, by index.
func adverseOf(lines []tui.AnalysisLine) []int {
	var out []int
	for index, line := range lines {
		if line.Adverse {
			out = append(out, index)
		}
	}
	return out
}

// writeToolCalls puts the run's telemetry in place: one row per tool call.
func writeToolCalls(t *testing.T, runDir string, tools ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(runDir, "telemetry"), 0o700); err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, tool := range tools {
		rows = append(rows, `{"v":1,"tool":"`+tool+`"}`)
	}
	if err := os.WriteFile(filepath.Join(runDir, "telemetry", "tools.jsonl"), []byte(strings.Join(rows, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The analysis names the MCP tools the run actually called, so a blocker that
// says "unavailable" can be told apart from one that says "blocked".
func TestAnalyseRunNamesTheToolsItUsed(t *testing.T) {
	issueDir := fixtureRun(t, `"plan-review.verdict.routing equals \"approve\""`)
	runDir := filepath.Join(issueDir, "logs", "20261210T000000Z-test")
	writeToolCalls(t, runDir, "api-check_list_suites", "api-check_list_suites", "api-check_list_suites",
		"api-check_list_suites", "shell", "read")

	joined := textsOf(analyseRun(issueDir, "owner/project#1"))
	if !strings.Contains(joined, "tools     declared [api-check] · used api-check_list_suites×4") {
		t.Fatalf("analysis does not name the MCP tool it used:\n%s", joined)
	}
	if strings.Contains(joined, "tools     shell") {
		t.Fatalf("a built-in tool was reported as an MCP tool:\n%s", joined)
	}
}

// When the run called none, the analysis says what it was offered: an unused
// tool is not a missing one.
func TestAnalyseRunStatesTheServersItWasOffered(t *testing.T) {
	issueDir := fixtureRun(t, `"plan-review.verdict.routing equals \"approve\""`)
	joined := textsOf(analyseRun(issueDir, "owner/project#1"))
	if !strings.Contains(joined, "tools     declared [api-check] · none used") {
		t.Fatalf("analysis does not state the offered servers:\n%s", joined)
	}
}

// A finding id that persists with different substance is a reused label, not a
// loop: the reviewer narrowed the blocker, and calling it a repeat would deny
// that.
func TestAnalyseRunDoesNotCallAChangedFindingALoop(t *testing.T) {
	issueDir := fixtureRun(t, `"feature-review.verdict.verdict equals \"blocked\""`, "BVT-1")
	runDir := filepath.Join(issueDir, "logs", "20261210T000000Z-test")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(runDir, "steps", "feature-reviewed-1", "feature-review.verdict"),
		`{"step":"feature-reviewed-1","verdict":"blocked","findings":[{"id":"BVT-1","failure":"no tools"}]}`)
	write(filepath.Join(runDir, "steps", "feature-reviewed-2", "feature-review.verdict"),
		`{"step":"feature-reviewed-2","verdict":"blocked","findings":[{"id":"BVT-1","failure":"no free partition"}]}`)

	joined := textsOf(analyseRun(issueDir, "owner/project#1"))
	if strings.Contains(joined, "loop") {
		t.Fatalf("a narrowed finding was reported as a loop:\n%s", joined)
	}
	if !strings.Contains(joined, "no free partition") {
		t.Fatalf("the current blocker is missing:\n%s", joined)
	}
}

// The run record can name a step the agent has stopped inside: only the
// liveness rows say so, and a stalled instance must be stated as adverse.
func TestLiveLinesStateAStall(t *testing.T) {
	lines := liveLines(render.Instance{
		Verdict: "stalled", State: "idle", Idle: "24m59s",
		Refusal:             "agent declared stalled — idle 24m59s since 03:25:57Z",
		InterventionVerdict: "delivered", Subject: "agent",
	})
	if len(lines) != 3 {
		t.Fatalf("live lines = %+v", lines)
	}
	joined := textsOf(lines)
	for _, want := range []string{
		"live      idle 24m59s",
		"agent declared stalled",
		"wake delivered · the refusal is about the agent",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("live lines lack %q:\n%s", want, joined)
		}
	}
	for _, line := range lines {
		if !line.Adverse {
			t.Fatalf("a stalled instance reported a line that is not adverse: %q", line.Text)
		}
	}

	working := liveLines(render.Instance{Verdict: "working", State: "tool_input", Idle: "0s"})
	if len(working) != 1 || working[0].Adverse {
		t.Fatalf("a working instance = %+v", working)
	}
}

// A call open with no arguments is a broken stream, and the analysis says so;
// a call that is streaming arguments or has ended is not adverse.
func TestCallLinesSeparateABrokenStreamFromWork(t *testing.T) {
	stalled := callLinesFor(&records.Tools{
		Tool: "api-check_run_specs", Phase: records.ToolStart,
		TS: time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339Nano),
	}, time.Now())
	joined := textsOf(stalled)
	for _, want := range []string{"call      api-check_run_specs · start", "open 5m", "the call never reached the tool"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("stalled call lacks %q:\n%s", want, joined)
		}
	}
	for _, line := range stalled {
		if !line.Adverse {
			t.Fatalf("a stalled call reported a line that is not adverse: %q", line.Text)
		}
	}

	streaming := callLinesFor(&records.Tools{
		Tool: "run_specs", Phase: records.ToolInput, InputCharsSoFar: 4200,
		TS: time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339Nano),
	}, time.Now())
	if len(streaming) != 1 || streaming[0].Adverse {
		t.Fatalf("a streaming call = %+v", streaming)
	}
	if !strings.Contains(streaming[0].Text, "4,200 chars") {
		t.Fatalf("the argument count is not stated: %q", streaming[0].Text)
	}

	ended := callLinesFor(&records.Tools{Tool: "edit", Phase: records.ToolEnd,
		TS: time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)}, time.Now())
	if len(ended) != 1 || ended[0].Adverse || strings.Contains(ended[0].Text, "open ") {
		t.Fatalf("an ended call = %+v", ended)
	}
}

// The server line names the binary and its CPU share, and says when the process
// is gone.
func TestServerLinesNameTheProcessAndItsWork(t *testing.T) {
	runDir := t.TempDir()
	stepDir := filepath.Join(runDir, "steps", "implemented-1")
	if err := os.MkdirAll(stepDir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"servers":[{"name":"api-check","commit":"c45acfd44deadbeef","pid":` + strconv.Itoa(os.Getpid()) + `}]}`
	if err := os.WriteFile(filepath.Join(stepDir, "mcp.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := serverLines(runDir, "implemented-1")
	if len(lines) != 1 || lines[0].Adverse {
		t.Fatalf("server lines = %+v", lines)
	}
	if !strings.Contains(lines[0].Text, "api-check@c45acfd4") || !strings.Contains(lines[0].Text, "cpu ") {
		t.Fatalf("server line = %q", lines[0].Text)
	}

	gone := `{"servers":[{"name":"api-check","commit":"c45acfd44","pid":999999}]}`
	if err := os.WriteFile(filepath.Join(stepDir, "mcp.json"), []byte(gone), 0o600); err != nil {
		t.Fatal(err)
	}
	lines = serverLines(runDir, "implemented-1")
	if len(lines) != 1 || !lines[0].Adverse || !strings.Contains(lines[0].Text, "gone") {
		t.Fatalf("a gone server = %+v", lines)
	}
}

// A final answer with a call still open is a contradiction the record itself
// states: the turn is done, so the call cannot be running.
func TestTurnLinesNameAnOrphanedCall(t *testing.T) {
	now := time.Now()
	provider := &records.Provider{Kind: records.ProviderFinish, Common: records.Common{
		TS: now.UTC().Format(time.RFC3339Nano)},
		Terminal: &records.Terminal{Kind: "done", Source: "gateway"}}
	open := &records.Tools{Tool: "api-check_run_specs", Phase: records.ToolStart, Common: records.Common{
		TS: now.Add(-time.Minute).UTC().Format(time.RFC3339Nano)}}

	lines := turnLinesFor(provider, open)
	if len(lines) != 2 || !lines[0].Adverse || !lines[1].Adverse {
		t.Fatalf("a final turn with an open call = %+v", lines)
	}
	joined := textsOf(lines)
	if !strings.Contains(joined, "turn      final-answer — terminal{kind:done, source:gateway}") ||
		!strings.Contains(joined, "orphaned, not running") {
		t.Fatalf("turn lines = %s", joined)
	}

	// A turn boundary under a call is the normal shape: the call is the work the
	// boundary hands to the tools, and a healthy turn is not stated at all.
	boundary := &records.Provider{Kind: records.ProviderFinish, Common: records.Common{
		TS: now.Add(-2 * time.Minute).UTC().Format(time.RFC3339Nano)},
		Terminal: &records.Terminal{Kind: "tool_calls", Source: "gateway"}}
	lines = turnLinesFor(boundary, open)
	if len(lines) != 0 {
		t.Fatalf("a boundary turn = %+v", lines)
	}

	// A final answer older than the open call is the shape of a step still
	// working: the call belongs to a turn that has not finished yet.
	finalOld := &records.Provider{Kind: records.ProviderFinish, Common: records.Common{
		TS: now.Add(-3 * time.Minute).UTC().Format(time.RFC3339Nano)},
		Terminal: &records.Terminal{Kind: "done", Source: "gateway"}}
	if lines = turnLinesFor(finalOld, &records.Tools{Tool: "patch", Phase: records.ToolInput, Common: records.Common{
		TS: now.UTC().Format(time.RFC3339Nano)}}); len(lines) != 0 {
		t.Fatalf("a call newer than the finished turn = %+v", lines)
	}

	// A turn that was cut short explains the step without any call to blame.
	lines = turnLinesFor(&records.Provider{Kind: records.ProviderFinish,
		Terminal: &records.Terminal{Kind: "length", Source: "provider"}}, nil)
	if len(lines) != 1 || !lines[0].Adverse || !strings.Contains(lines[0].Text, "truncated") {
		t.Fatalf("a truncated turn = %+v", lines)
	}

	// Ended work under a final answer is the ordinary end of a step, and says
	// nothing.
	lines = turnLinesFor(provider, &records.Tools{Tool: "edit", Phase: records.ToolEnd})
	if len(lines) != 0 {
		t.Fatalf("an ended call = %+v", lines)
	}
}
