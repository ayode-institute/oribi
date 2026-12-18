// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/address"
	"github.com/ayode-institute/oribi/internal/corpus"
	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/registry"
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
	}, time.Now(), "5m")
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
	}, time.Now(), "5m")
	if len(streaming) != 1 || streaming[0].Adverse {
		t.Fatalf("a streaming call = %+v", streaming)
	}
	if !strings.Contains(streaming[0].Text, "4,200 chars") {
		t.Fatalf("the argument count is not stated: %q", streaming[0].Text)
	}

	ended := callLinesFor(&records.Tools{Tool: "edit", Phase: records.ToolEnd,
		TS: time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)}, time.Now(), "1m")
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

// The newest finished turn lags the turn in flight, and this gateway records an
// ordinary message end as `done` even when the message asked for a tool: a
// healthy turn must say nothing, whatever call is open beside it.
func TestTurnLinesSpeakOnlyForTrouble(t *testing.T) {
	final := &records.Provider{Kind: records.ProviderFinish,
		Terminal: &records.Terminal{Kind: "done", Source: "gateway"}}
	if lines := turnLinesFor(final); len(lines) != 0 {
		t.Fatalf("a final answer on a running step = %+v", lines)
	}
	boundary := &records.Provider{Kind: records.ProviderFinish,
		Terminal: &records.Terminal{Kind: "tool_calls", Source: "gateway"}}
	if lines := turnLinesFor(boundary); len(lines) != 0 {
		t.Fatalf("a turn boundary = %+v", lines)
	}

	// A turn that was cut short explains the step and is stated in red.
	lines := turnLinesFor(&records.Provider{Kind: records.ProviderFinish,
		Terminal: &records.Terminal{Kind: "length", Source: "provider"}})
	if len(lines) != 1 || !lines[0].Adverse || !strings.Contains(lines[0].Text, "truncated") {
		t.Fatalf("a truncated turn = %+v", lines)
	}
	lines = turnLinesFor(&records.Provider{Kind: records.ProviderFinish,
		Terminal: &records.Terminal{Kind: "error", Source: "upstream"}})
	if len(lines) != 1 || !lines[0].Adverse || !strings.Contains(lines[0].Text, "provider-failure") {
		t.Fatalf("an upstream failure = %+v", lines)
	}
}

// The recent list leads with the step that just happened: an operator reads the
// present first, and the rows under it are what led there.
func TestRecentStepsLeadWithTheNewest(t *testing.T) {
	rows := []journalRow{
		{At: "2026-12-10T03:31:41Z", StepID: "triaged-1", Outcome: "completed"},
		{At: "2026-12-10T03:43:02Z", StepID: "planned-1", Outcome: "completed"},
		{At: "2026-12-10T03:50:39Z", StepID: "plan-reviewed-1", Outcome: "completed"},
		{At: "2026-12-10T03:56:56Z", StepID: "implemented-1", Outcome: "completed"},
	}
	steps := recentSteps(rows, 3)
	if len(steps) != 3 {
		t.Fatalf("recent = %+v", steps)
	}
	want := []string{"implemented-1", "plan-reviewed-1", "planned-1"}
	for index, step := range steps {
		if step.StepID != want[index] {
			t.Fatalf("recent[%d] = %q, want %q", index, step.StepID, want[index])
		}
	}
}

// A quiet call under a live instance is not lost: the model may still be
// thinking, and the stream that will feed the call is open. Only silence in
// both the call and the instance is a broken stream.
func TestCallLinesNeedInstanceSilence(t *testing.T) {
	call := &records.Tools{Tool: "api-check_run_specs", Phase: records.ToolStart,
		TS: time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339Nano)}
	if lines := callLinesFor(call, time.Now(), "20s"); lines[0].Adverse {
		t.Fatalf("a call under a working instance = %+v", lines)
	}
	if lines := callLinesFor(call, time.Now(), "5m"); !lines[0].Adverse {
		t.Fatalf("a call under a silent instance = %+v", lines)
	}
}

// The running step's servers are stated from the route the moment it starts,
// before any process is recorded: "which servers does this step have?" must
// have an answer even when the launcher has written nothing yet.
func TestServerLinesStateTheDeclaration(t *testing.T) {
	runDir := t.TempDir()
	route := `{"steps":{"feature-reviewed":{"mcp":["api-check","infra"]},"implemented":{"mcp":[]}}}`
	if err := os.WriteFile(filepath.Join(runDir, "route.accepted.json"), []byte(route), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := serverLines(runDir, "feature-reviewed-1")
	joined := textsOf(lines)
	for _, want := range []string{
		"server    api-check · declared, no process recorded",
		"server    infra · declared, no process recorded",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("server lines lack %q:\n%s", want, joined)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("server lines = %+v", lines)
	}

	// A step that declares nothing says so, rather than showing no block at all.
	none := serverLines(runDir, "implemented-2")
	if len(none) != 1 || none[0].Text != "server    none declared" {
		t.Fatalf("a step that declares nothing = %+v", none)
	}

	// With a launch record the process is stated instead of the placeholder.
	stepDir := filepath.Join(runDir, "steps", "feature-reviewed-1")
	if err := os.MkdirAll(stepDir, 0o700); err != nil {
		t.Fatal(err)
	}
	launch := `{"servers":[{"name":"api-check","commit":"c45acfd4deadbeef","pid":` + strconv.Itoa(os.Getpid()) + `}]}`
	if err := os.WriteFile(filepath.Join(stepDir, "mcp.json"), []byte(launch), 0o600); err != nil {
		t.Fatal(err)
	}
	lines = serverLines(runDir, "feature-reviewed-1")
	joined = textsOf(lines)
	if !strings.Contains(joined, "server    api-check@c45acfd4 · pid ") ||
		!strings.Contains(joined, "server    infra · declared, no process recorded") {
		t.Fatalf("server lines = %s", joined)
	}

	// A route that cannot be read is not a declaration of nothing.
	empty := t.TempDir()
	if lines := serverLines(empty, "feature-reviewed-1"); len(lines) != 0 {
		t.Fatalf("a run with no route = %+v", lines)
	}
}

// The process state is stated in words: an operator should not have to know that
// `S` means sleeping.
func TestStateWord(t *testing.T) {
	for letter, want := range map[string]string{"R": "running", "S": "sleeping", "D": "waiting", "I": "idle", "Z": "zombie", "T": "stopped", "X": "dead"} {
		if got := stateWord(letter); got != want {
			t.Fatalf("stateWord(%q) = %q, want %q", letter, got, want)
		}
	}
	if got := stateWord("?"); got != "?" {
		t.Fatalf("an unknown state = %q", got)
	}
}

// A call whose input was submitted is the tool's work, not a broken stream: the
// row carries the size and digest of the arguments, and a suite may run for
// many minutes.
func TestCallLinesSpareASubmittedCall(t *testing.T) {
	call := &records.Tools{Tool: "api-check_run_specs", Phase: records.ToolStart, InputBytes: 1076,
		TS: time.Now().Add(-20 * time.Minute).UTC().Format(time.RFC3339Nano)}
	lines := callLinesFor(call, time.Now(), "20m")
	if len(lines) != 1 || lines[0].Adverse {
		t.Fatalf("a submitted call = %+v", lines)
	}
	if !strings.Contains(lines[0].Text, "1,076 bytes") {
		t.Fatalf("the input size is not stated: %q", lines[0].Text)
	}
}

// The server line states the statistics that show whether the process is doing
// anything: state, the share it averaged, the share it is using now, the bytes it
// is writing and the system calls it is making. Without a previous reading the
// rates are omitted rather than invented.
func TestServerLineTextStatesMovement(t *testing.T) {
	line := serverLineText("api-check@c45acfd4", 771268, processStats{
		State: "sleeping", Percent: 0.4, CPUNow: 12.4, Written: 49152, Calls: 120,
	})
	for _, want := range []string{
		"server    api-check@c45acfd4 · pid 771268 · sleeping",
		"cpu 12.4% now · 0.4% avg",
		"io 48 KiB/s",
		"sys 120/s",
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("server line lacks %q:\n%s", want, line)
		}
	}

	first := serverLineText("api-check", 42, processStats{State: "sleeping", Percent: 0.4, CPUNow: -1, Written: -1, Calls: -1})
	if strings.Contains(first, "now") || strings.Contains(first, "io ") || strings.Contains(first, "sys ") {
		t.Fatalf("a first reading invented movement: %s", first)
	}
	if !strings.Contains(first, "cpu 0.4%") {
		t.Fatalf("the lifetime share is missing: %s", first)
	}
}

// A second reading of a live process produces movement rather than a negative
// rate: the counters are read from /proc and compared with the previous reading.
func TestProcessUsageMeasuresMovement(t *testing.T) {
	pid := os.Getpid()
	if _, ok := processUsage(pid); !ok {
		t.Fatal("the test process has no usage")
	}
	// Burn a little CPU so the second reading has something to see.
	// The sample window is a fifth of a second; burn CPU across it so the second
	// reading has a share to report.
	deadline := time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) {
	}
	stats, ok := processUsage(pid)
	if !ok {
		t.Fatal("the test process lost its usage")
	}
	if stats.CPUNow < 0 || stats.Calls < 0 || stats.Written < 0 {
		t.Fatalf("the second reading has no rates: %+v", stats)
	}
	if stats.CPUNow == 0 && stats.Calls == 0 {
		t.Fatalf("a busy process was reported motionless: %+v", stats)
	}
}

// leaseAnalysis states the writer's snapshot, including the three distinct
// absences: held keys, no lease, and no record at all.
func TestLeaseAnalysisStatesTheWriterSnapshot(t *testing.T) {
	text := func(lines []tui.AnalysisLine) string {
		parts := make([]string, len(lines))
		for index, line := range lines {
			parts[index] = line.Text
		}
		return strings.Join(parts, "\n")
	}
	if got := text(leaseAnalysis(nil)); got != "not recorded" {
		t.Fatalf("no record = %q, want not recorded", got)
	}
	if got := text(leaseAnalysis(&records.Lease{State: records.LeaseNone})); got != "no lease held" {
		t.Fatalf("none = %q, want no lease held", got)
	}
	held := &records.Lease{
		State: records.LeaseHeld, LeaseID: "lse_1",
		Keys: []string{"build:global"}, AcquiredAt: "05:22:52Z", ExpiresAt: "05:37:52Z",
	}
	got := text(leaseAnalysis(held))
	for _, want := range []string{"lse_1   held", "build:global", "acquired 05:22:52Z", "expires 05:37:52Z"} {
		if !strings.Contains(got, want) {
			t.Errorf("held analysis lacks %q:\n%s", want, got)
		}
	}
	pending := &records.Lease{
		State: records.LeasePending,
		Pending: &records.LeasePendingDetail{
			Keys: []string{"build:global"},
			Blockers: []records.LeaseBlocker{{
				Resource: "build:global", LeaseID: "lse_2", Producer: "hartebeest",
				ExpiresAt: "05:52:52Z",
			}},
			Attempt: 3, Deadline: "06:00:00Z",
		},
	}
	got = text(leaseAnalysis(pending))
	for _, want := range []string{"lease pending", "build:global held by hartebeest", "lse_2", "attempt 3", "deadline 06:00:00Z"} {
		if !strings.Contains(got, want) {
			t.Errorf("pending analysis lacks %q:\n%s", want, got)
		}
	}
	noKey := text(leaseAnalysis(&records.Lease{State: records.LeasePending, Pending: &records.LeasePendingDetail{Attempt: 1}}))
	if !strings.Contains(noKey, "no pending key recorded") {
		t.Fatalf("a pending row without a key must say so, got %q", noKey)
	}
}

// A Hartebeest job's analysis carries the LEASES section the selection pane
// shows, read from the writer's snapshot rather than from Kudu.
func TestAnalyseIssueCarriesTheLeaseSection(t *testing.T) {
	storage := t.TempDir()
	registryRoot := filepath.Join(storage, "registry")
	leafDir := filepath.Join(registryRoot, "proj", "00", "00", "00", "01", "proj-00000001")
	if err := os.MkdirAll(leafDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leafDir, "@liveness"),
		[]byte(`{"v":1,"ts":"2026-12-18T05:00:00Z","state":"thinking","verdict":"working","idleMs":1}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(registryRoot, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := registry.Open(registryRoot)
	if err != nil {
		t.Fatal(err)
	}
	issue, err := address.Parse("o/proj#1")
	if err != nil {
		t.Fatal(err)
	}
	leaf, found, err := root.Leaf(issue)
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	lines := analyseIssue(leaf, "job-1", "o/proj#1", render.Instance{
		Issue: "o/proj#1",
		Lease: &records.Lease{
			State: records.LeaseHeld, LeaseID: "lse_1",
			Keys: []string{"build:global"}, ExpiresAt: "05:37:52Z",
		},
	})
	text := ""
	for _, line := range lines {
		text += line.Text + "\n"
	}
	for _, want := range []string{"LEASES", "lse_1   held", "build:global", "expires 05:37:52Z"} {
		if !strings.Contains(text, want) {
			t.Errorf("analysis lacks %q:\n%s", want, text)
		}
	}
}

// The corpus's held-lease fixture reaches the selection pane through the same
// reader path the fleet uses: fixture -> Current -> analysis, with no Kudu read.
func TestCorpusHeldLeaseAppearsInSelectionDetails(t *testing.T) {
	dir := t.TempDir()
	if err := corpus.Write(dir); err != nil {
		t.Fatal(err)
	}
	root, err := registry.Open(corpus.RegistryRoot(dir))
	if err != nil {
		t.Fatal(err)
	}
	issue, err := address.Parse(fmt.Sprintf("ayode-institute/%s#%d", corpus.Project, corpus.Issues.LeaseHeld))
	if err != nil {
		t.Fatal(err)
	}
	leaf, found, err := root.Leaf(issue)
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	current, err := leaf.Current()
	if err != nil {
		t.Fatal(err)
	}
	lines := analyseIssue(leaf, "job-1", current.Lease.Issue, render.Instance{
		Issue: current.Lease.Issue, Lease: current.Lease,
	})
	text := ""
	for _, line := range lines {
		text += line.Text + "\n"
	}
	for _, want := range []string{"LEASES", "lse_ours", "build:global", "acquired 2026-12-05T00:00:00Z", "expires 2026-12-05T00:30:00Z"} {
		if !strings.Contains(text, want) {
			t.Errorf("selection details lack %q:\n%s", want, text)
		}
	}
}

// An unreadable lease snapshot is a refused lease, not a dead instance. The
// liveness row stays the answer, and the lease question is reported beside it.
func TestAnUnreadableLeaseDoesNotMakeAWorkingInstanceDead(t *testing.T) {
	storage := t.TempDir()
	registryRoot := filepath.Join(storage, "registry")
	leafDir := filepath.Join(registryRoot, "proj", "00", "00", "00", "01", "proj-00000001")
	if err := os.MkdirAll(leafDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeCollection(t, leafDir, "@session",
		`{"v":1,"ts":"2026-12-18T05:00:00Z","kind":"ready","issue":"o/proj#1"}`)
	if err := os.MkdirAll(filepath.Join(registryRoot, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(storage, "proj", "1", "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "liveness.json"),
		[]byte(`{"v":1,"ts":"2026-12-18T05:00:00Z","state":"thinking","verdict":"working","idleMs":1}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "lease.json"), []byte(`{"v":1,"state":"paused"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := registry.Open(registryRoot)
	if err != nil {
		t.Fatal(err)
	}
	issue, err := address.Parse("o/proj#1")
	if err != nil {
		t.Fatal(err)
	}
	leaf, found, err := root.Leaf(issue)
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	decision, _, err := concludeLeaf(leaf)
	if err != nil {
		t.Fatalf("concludeLeaf: %v", err)
	}
	if decision.Verdict != records.VerdictWorking {
		t.Fatalf("verdict = %s, want the liveness answer to stand", decision.Verdict)
	}
	if !strings.Contains(decision.LeaseError, "not recognized") {
		t.Fatalf("LeaseError = %q, want the refused state", decision.LeaseError)
	}
}

// An unreadable lease is shown as refused in the selection pane; the liveness
// analysis above it is untouched.
func TestLeaseAnalysisReportsAnUnreadableSnapshot(t *testing.T) {
	text := ""
	for _, line := range leaseAnalysisError(`decode lease: state "paused" is not recognized`) {
		text += line.Text + "\n"
	}
	if !strings.Contains(text, "refused") || !strings.Contains(text, "not recognized") {
		t.Fatalf("analysis = %q, want the refused lease", text)
	}
}

// Queue analysis cites Eland's ticket, resources and blockers, and never invents
// a position the writer did not record.
func TestQueueAnalysisStatesTheTicketAndBlockers(t *testing.T) {
	text := ""
	for _, line := range queueAnalysis(&records.PendingLease{
		Ticket: 9, State: records.PendingLeasePending,
		RequiredResources: []string{"build:global"},
		Blockers:          []string{"build:global"},
		Attempts:          2, LastError: "held",
	}) {
		text += line.Text + "\n"
	}
	for _, want := range []string{"ticket 9 · pending", "build:global", "blocked by", "attempt 2", "held"} {
		if !strings.Contains(text, want) {
			t.Errorf("queue analysis lacks %q:\n%s", want, text)
		}
	}
}
