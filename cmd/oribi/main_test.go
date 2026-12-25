// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayode-institute/oribi/internal/address"
	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/registry"
	"github.com/ayode-institute/oribi/internal/render"
	"github.com/ayode-institute/oribi/internal/tui"
)

// TestRecordsCallbackSeesEveryRefresh pins the wiring defect that left the details
// pane empty: a method value taken from a value receiver captures a COPY, so a
// callback bound before the first read kept answering from the zero state.
func TestRecordsCallbackSeesEveryRefresh(t *testing.T) {
	current := liveState{}
	details := recordsFunc(&current)
	if record := details("job"); len(record.Whole) != 0 {
		t.Fatalf("an empty state must yield no record, got %+v", record)
	}
	current = liveState{instances: map[string]render.Instance{"job": {Key: "job", Issue: "o/p#9", Error: "boom"}}}
	record := details("job")
	if len(record.Whole) == 0 || record.Whole[0] != "unreadable: boom" {
		t.Fatalf("the callback must see the refreshed state, got %+v", record.Whole)
	}
	// A row whose leaf is absent still carries the facts its own instance
	// recorded, so the one-line board does not lose the issue it serves.
	if !strings.Contains(strings.Join(record.Whole, "\n"), "issue     o/p#9") {
		t.Fatalf("a leaf-less row lost its issue: %+v", record.Whole)
	}
}

// TestBlesbokRecordDoesNotRepeatTheCollections pins that the record does not list
// the leaf's collections: the log strip above it is that list, and a second copy
// reused the "leaf" label for something that is not the leaf's address.
func TestBlesbokRecordDoesNotRepeatTheCollections(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir(), Rel: "proj/00/00/00/01/proj-00000001"}
	for _, line := range blesbokRecord(leaf, render.Instance{}) {
		if strings.HasPrefix(line, "leaf ") {
			t.Fatalf("record repeats the leaf's collections: %q", line)
		}
	}
}

// TestHartebeestRecordStillNamesTheLeaf pins that removing the collections line did
// not remove the leaf's address, which is an identity rather than a list.
func TestHartebeestRecordStillNamesTheLeaf(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir(), Rel: "proj/00/00/00/01/proj-00000001"}
	found := false
	for _, line := range hartebeestRecord(leaf, render.Instance{Issue: "proj#1"}) {
		if line == "leaf      proj/00/00/00/01/proj-00000001" {
			found = true
		}
	}
	if !found {
		t.Fatal("the record must still print the leaf's address")
	}
}

// TestBlesbokRecordReadsLocalTelemetry pins the storage v2 detail: the selected
// job's turn, summary and tool come from the run's telemetry directory, not from
// the legacy collections that a new leaf does not have.
func TestBlesbokRecordReadsLocalTelemetry(t *testing.T) {
	storage := t.TempDir()
	registryRoot := filepath.Join(storage, "registry")
	leafDir := filepath.Join(registryRoot, "proj", "00", "00", "00", "01", "proj-00000001")
	telemetryDir := filepath.Join(storage, "proj", "1", "logs", "run1", "telemetry")
	if err := os.MkdirAll(leafDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(telemetryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	session := `{"v":1,"ts":"2026-12-08T00:00:00Z","kind":"ready","issue":"o/proj#1",` +
		`"storage":{"root":"` + storage + `","issueDir":"` + filepath.Join(storage, "proj", "1") + `",` +
		`"logDir":"` + telemetryDir + `","stateDir":"` + filepath.Join(storage, "proj", "1", "state") + `"}}` +
		"\n" + `{"_metadata":{"fileVersion":"0000000000000000000000000000000000000000000000000000000000000000"}}` + "\n"
	if err := os.WriteFile(filepath.Join(leafDir, "@session"), []byte(session), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"provider.jsonl": `{"v":1,"ts":"2026-12-08T00:00:20Z","kind":"finish","reqId":"gen","outcome":"success","finishReason":"stop","chars":{"reasoning":0,"content":10,"toolArgs":0},"terminal":{"kind":"stop","source":"upstream"}}`,
		"summary.jsonl":  `{"v":1,"ts":"2026-12-08T00:00:20Z","turns":2,"modelCalls":3,"toolCalls":4}`,
		"tools.jsonl":    `{"v":1,"ts":"2026-12-08T00:00:20Z","callId":"c","tool":"read","phase":"end"}`,
	} {
		if err := os.WriteFile(filepath.Join(telemetryDir, name), []byte(body+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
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
	lines := strings.Join(blesbokRecord(leaf, render.Instance{}), "\n")
	for _, want := range []string{"turn      final-answer", "summary   turns=2", "tools     read phase=end"} {
		if !strings.Contains(lines, want) {
			t.Errorf("record must contain %q:\n%s", want, lines)
		}
	}
}

// A bucket row is classified by the recorded status, not by the state name or
// state kind: a question suspended at `closed` is still suspended, and a
// terminal row needs status terminal plus its terminal object.
func TestWorkflowBucketInstanceReadsStatus(t *testing.T) {
	rootDir, leafDir, stateDir := attemptRoot(t)
	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"o/proj#1","step":"closed-1","instance":"i","state":"closed","stateKind":"terminal","status":"suspended","suspension":{"reason":"question","since":"2026-12-20T00:00:00Z","question":"continue?"}}`+"\n")
	writeAttemptCollection(t, leafDir, "@liveness",
		`{"v":1,"ts":"2026-12-21T03:00:00Z","issue":"o/proj#1","run":"r","host":"h","step":"s","instance":"i","agent":"a","state":"thinking","verdict":"working","idleMs":1}`)
	leaf := openAttemptRoot(t, rootDir)
	issue, err := address.Parse("o/proj#1")
	if err != nil {
		t.Fatal(err)
	}
	resolved, found, err := leaf.Leaf(issue)
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	instance, counted := workflowBucketInstance("proj-00000001", "_attention", resolved, nil)
	if !counted || instance.Verdict != render.SuspendedVerdict ||
		instance.Workflow == nil || instance.Workflow.Status != records.StatusSuspended ||
		instance.Workflow.StateKind != records.StateKindTerminal ||
		instance.WorkflowError != "" {
		t.Fatalf("suspended terminal state = %+v counted=%t", instance, counted)
	}

	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#1","state":"closed","stateKind":"terminal","status":"terminal","terminal":{"outcome":"delivered","delivered":true}}`+"\n")
	instance, counted = workflowBucketInstance("proj-00000001", "_succeeded", resolved, nil)
	if !counted || instance.Verdict != render.SucceededVerdict || instance.WorkflowError != "" {
		t.Fatalf("delivered = %+v counted=%t", instance, counted)
	}

	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#1","state":"closed","stateKind":"terminal","status":"terminal","terminal":{"outcome":"superseded","delivered":false,"authorizedBy":"human:operator","reason":"replaced","decidedAt":"2026-12-21T02:00:00Z"}}`+"\n")
	instance, counted = workflowBucketInstance("proj-00000001", "_closed", resolved, nil)
	if !counted || instance.Verdict != render.ClosedVerdict || instance.WorkflowError != "" {
		t.Fatalf("authorised non-delivery = %+v counted=%t", instance, counted)
	}

	// A bucket that disagrees with the record is reported, never obeyed.
	instance, counted = workflowBucketInstance("proj-00000001", "_succeeded", resolved, nil)
	if !counted || instance.Verdict != render.ClosedVerdict ||
		!strings.Contains(instance.WorkflowError, "linked in _succeeded") {
		t.Fatalf("mismatch = %+v counted=%t", instance, counted)
	}

	// A running record in a finished index is stale, not a terminal.
	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#1","state":"implemented","stateKind":"work","status":"running"}`+"\n")
	instance, counted = workflowBucketInstance("proj-00000001", "_succeeded", resolved, nil)
	if counted || instance.Reason != "stale-finished-link" ||
		!strings.Contains(instance.WorkflowError, "running") {
		t.Fatalf("stale = %+v counted=%t", instance, counted)
	}

	// A missing record is refused as stale; no status is invented.
	if err := os.Remove(filepath.Join(stateDir, "workflow.json")); err != nil {
		t.Fatal(err)
	}
	instance, counted = workflowBucketInstance("proj-00000001", "_attention", resolved, nil)
	if counted || instance.Workflow != nil || !strings.Contains(instance.WorkflowError, "no version-2 workflow") {
		t.Fatalf("missing = %+v counted=%t", instance, counted)
	}
}

// TestScanLiveKeepsSuspendedAndFinishedRoutesOnTheBoard pins the bucket contract:
// _attention and _waiting hold suspensions, _succeeded holds delivered
// terminals, _closed holds authorised non-delivery terminals, and a leaf appears
// once. A retired _suspended link is not read at all.
func TestScanLiveKeepsSuspendedAndFinishedRoutesOnTheBoard(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"_live", "_attention", "_waiting", "_succeeded", "_closed", "_suspended", "_abandoned"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(number, body string) string {
		leaf := filepath.Join(root, "proj", "00", "00", "00", number, "proj-000000"+number)
		stateDir := filepath.Join(root, "state-"+number)
		if err := os.MkdirAll(leaf, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"), body+"\n")
		// The leaf's @session names the local state directory.
		session := `{"v":1,"ts":"2026-12-21T03:00:00Z","kind":"ready","issue":"proj#` + strings.TrimLeft(number, "0") + `",` +
			`"storage":{"root":"` + root + `","issueDir":"` + stateDir + `","stateDir":"` + stateDir + `"}}`
		writeAttemptCollection(t, leaf, "@session", session)
		return leaf
	}
	link := func(bucket, name, target string) {
		if err := os.Symlink(target, filepath.Join(root, bucket, name)); err != nil {
			t.Fatal(err)
		}
	}
	rel := func(number string) string {
		return "../proj/00/00/00/" + number + "/proj-000000" + number
	}
	// Suspended work in _attention.
	write("01", `{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#1","state":"implemented","stateKind":"work","status":"suspended","suspension":{"reason":"question","since":"2026-12-20T00:00:00Z","question":"which?"}}`)
	link("_attention", "proj-00000001", rel("01"))
	// A question suspended at a terminal state stays in _attention.
	write("02", `{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#2","state":"closed","stateKind":"terminal","status":"suspended","suspension":{"reason":"question","since":"2026-12-20T00:00:00Z","question":"confirm?"}}`)
	link("_attention", "proj-00000002", rel("02"))
	// Suspended lease in _waiting.
	write("03", `{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#3","state":"pull-request","stateKind":"work","status":"suspended","suspension":{"reason":"lease","since":"2026-12-20T00:00:00Z","lease":{"pending":["build:global"]}}}`)
	link("_waiting", "proj-00000003", rel("03"))
	// Delivered terminal in _succeeded.
	write("04", `{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#4","state":"closed","stateKind":"terminal","status":"terminal","terminal":{"outcome":"delivered","delivered":true}}`)
	link("_succeeded", "proj-00000004", rel("04"))
	// Authorised non-delivery terminal in _closed.
	write("05", `{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#5","state":"closed","stateKind":"terminal","status":"terminal","terminal":{"outcome":"withdrawn","delivered":false,"authorizedBy":"human:operator","reason":"withdrawn","decidedAt":"2026-12-21T02:00:00Z"}}`)
	link("_closed", "proj-00000005", rel("05"))
	// A leaf in both attention and succeeded appears once, as attention.
	write("06", `{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#6","state":"disposition","stateKind":"holding","status":"suspended","suspension":{"reason":"decision","since":"2026-12-20T00:00:00Z"}}`)
	link("_attention", "proj-00000006", rel("06"))
	link("_succeeded", "proj-00000006", rel("06"))
	// A retired _suspended link is not read.
	write("07", `{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#7","state":"implemented","stateKind":"work","status":"suspended","suspension":{"reason":"failure","since":"2026-12-20T00:00:00Z"}}`)
	link("_suspended", "proj-00000007", rel("07"))
	// A live claim wins over a stale finished link.
	live := write("08", `{"v":2,"ts":"2026-12-21T03:00:00Z","run":"r","issue":"proj#8","state":"implemented","stateKind":"work","status":"running"}`)
	writeAttemptCollection(t, live, "@liveness",
		`{"v":1,"ts":"2026-12-21T03:00:00Z","issue":"proj#8","run":"r","host":"h","step":"implemented-1","instance":"i","agent":"implementer","state":"thinking","verdict":"working","idleMs":1}`)
	link("_live", "proj-00000008", rel("08"))
	link("_succeeded", "proj-00000008", rel("08"))

	opened, err := registry.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	document, leaves, err := scanLive(opened)
	if err != nil {
		t.Fatal(err)
	}
	if document.Links != 1 || document.Suspended != 4 || document.Attention != 3 ||
		document.Waiting != 1 || document.Succeeded != 1 || document.Closed != 1 ||
		document.Stale != 0 {
		t.Fatalf("counts = %+v", document)
	}
	if len(document.Instances) != 7 {
		t.Fatalf("instances = %+v, want one row per leaf", document.Instances)
	}
	seen := map[string]int{}
	for _, instance := range document.Instances {
		seen[instance.Key]++
	}
	if seen["proj-00000006"] != 1 || seen["proj-00000008"] != 1 {
		t.Fatalf("a duplicated bucket produced %d/%d rows", seen["proj-00000006"], seen["proj-00000008"])
	}
	if _, ok := seen["proj-00000007"]; ok {
		t.Fatal("a leaf in the retired _suspended index was read")
	}
	if liveRow, ok := documentInstance(document, "proj-00000008"); !ok || liveRow.Verdict != "working" {
		t.Fatalf("the live claim did not win over the stale finished link: %+v", liveRow)
	}
	instance, ok := documentInstance(document, "proj-00000002")
	if !ok || instance.Verdict != render.SuspendedVerdict ||
		instance.Workflow == nil || instance.Workflow.StateKind != records.StateKindTerminal {
		t.Fatalf("terminal-state suspension = %+v", instance)
	}
	if leaves["proj-00000002"] == nil {
		t.Fatal("the suspended leaf was not retained for the details pane")
	}
}

// documentInstance finds a row in a live document.
func documentInstance(document render.Live, key string) (render.Instance, bool) {
	for _, instance := range document.Instances {
		if instance.Key == key {
			return instance, true
		}
	}
	return render.Instance{}, false
}

func writeState(t *testing.T, leafDir, row string) {
	t.Helper()
	if err := os.MkdirAll(leafDir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := row + "\n" + `{"_metadata":{"fileVersion":"` + strings.Repeat("0", 64) + `"}}` + "\n"
	if err := os.WriteFile(filepath.Join(leafDir, "@state"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The history is one record: every instance is present, and the step, agent,
// instance and outcome columns start at the same place on every row.
func TestHistoryLinesAlignEveryRow(t *testing.T) {
	spans := []registry.SessionSpan{
		{Step: "fixing-3", Agent: "fixer", Instance: "inst-3", Stopped: true, StopReason: "shutdown", WallMs: 411000},
		{Step: "feature-reviewed-10", Agent: "reviewer", Instance: "inst-10", Stopped: true, StopReason: "shutdown", WallMs: 1200000},
		{Step: "planned-1", Agent: "planner", Instance: "inst-1", Stopped: true, StopReason: "shutdown", WallMs: 60000},
	}
	lines := historyLines(spans, len(spans), render.Instance{}, nil)
	if len(lines) != len(spans)+1 {
		t.Fatalf("lines = %d, want the header and every span (%d)", len(lines), len(spans)+1)
	}
	if !strings.Contains(lines[0], "3 instance(s), newest first") {
		t.Fatalf("header = %q", lines[0])
	}
	agentColumn := strings.Index(lines[1], "fixer")
	outcomeColumn := strings.Index(lines[1], "stopped")
	if agentColumn < 0 || outcomeColumn < 0 {
		t.Fatalf("row = %q", lines[1])
	}
	for at, line := range lines[1:] {
		if strings.Contains(line, "older") {
			t.Fatalf("the history was truncated: %q", line)
		}
		if got := strings.Index(line, spans[at].Agent); got != agentColumn {
			t.Fatalf("agent column is not aligned: %q vs %q", lines[1], line)
		}
		if strings.Index(line, "stopped") != outcomeColumn {
			t.Fatalf("outcome column is not aligned: %q vs %q", lines[1], line)
		}
	}
	wall := strings.Index(lines[1], "wall=")
	if wall < 0 {
		t.Fatalf("row = %q, want a wall time", lines[1])
	}
	rest := lines[1][wall:]
	minutes, seconds := strings.Index(rest, "m"), strings.Index(rest, "s")
	for _, line := range lines[2:] {
		otherWall := strings.Index(line, "wall=")
		if otherWall != wall {
			t.Fatalf("wall column is not aligned: %q vs %q", lines[1], line)
		}
		otherRest := line[otherWall:]
		if strings.Index(otherRest, "m") != minutes || strings.Index(otherRest, "s") != seconds {
			t.Fatalf("wall units are not aligned: %q vs %q", lines[1], line)
		}
	}
}

// A record with an hour-long span reserves an hours column for every row, so the
// minutes and seconds units still line up.
func TestHistoryWallAlignsTheUnitsWithHours(t *testing.T) {
	spans := []registry.SessionSpan{
		{Step: "a", Agent: "x", Instance: "i1", Stopped: true, StopReason: "shutdown", WallMs: 3661000},
		{Step: "b", Agent: "x", Instance: "i2", Stopped: true, StopReason: "shutdown", WallMs: 61000},
	}
	lines := historyLines(spans, 2, render.Instance{}, nil)
	first, second := lines[1], lines[2]
	wall := strings.Index(first, "wall=")
	rest := first[wall:]
	minutes, seconds := strings.Index(rest, "m"), strings.Index(rest, "s")
	otherWall := strings.Index(second, "wall=")
	otherRest := second[otherWall:]
	if otherWall != wall || strings.Index(otherRest, "m") != minutes || strings.Index(otherRest, "s") != seconds {
		t.Fatalf("hour walls are not aligned: %q vs %q", first, second)
	}
	if !strings.Contains(first, "1h 1m 1s") || !strings.Contains(second, "0h 1m 1s") {
		t.Fatalf("hour walls = %q / %q", first, second)
	}
}

func writeCollection(t *testing.T, leafDir, name string, rows ...string) {
	t.Helper()
	if err := os.MkdirAll(leafDir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := strings.Join(rows, "\n") + "\n" +
		`{"_metadata":{"fileVersion":"` + strings.Repeat("0", 64) + `"}}` + "\n"
	if err := os.WriteFile(filepath.Join(leafDir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The process table is optional; the history is not. A finished route with no
// supervision row still shows every instance that worked the issue.
func TestKlipspringerRecordKeepsHistoryWithoutSupervision(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir()}
	writeCollection(t, leaf.Path, "@session",
		`{"v":1,"ts":"2026-12-08T15:00:00Z","kind":"ready","instance":"inst-1","agent":"fixer","step":"fixing-1"}`,
		`{"v":1,"ts":"2026-12-08T15:05:00Z","kind":"stop","instance":"inst-1","reason":"shutdown","wallMs":300000}`)
	lines := klipspringerRecord(leaf, render.Instance{Key: "proj-00000001", Instance: "inst-1",
		Agent: "fixer", Step: "fixing-2"})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "process   (no @supervision row)") {
		t.Fatalf("record = %q, want the absent process stated", joined)
	}
	if !strings.Contains(joined, "history   1 instance(s), newest first") || !strings.Contains(joined, "fixing-1") {
		t.Fatalf("record = %q, want the history below the process", joined)
	}
	marker, history := -1, -1
	for index, line := range lines {
		if line == tui.LogStripMarker {
			marker = index
		}
		if strings.HasPrefix(line, "history   ") {
			history = index
		}
	}
	if marker < 0 || history < 0 || marker > history {
		t.Fatalf("record = %q, want the strip immediately above the history line", joined)
	}
	if strings.Contains(joined, "inst-1") {
		t.Fatalf("record = %q, the history row must not repeat the instance", joined)
	}
}

// The instance remains the row's hidden key: historyLines does not print it,
// but the record still carries it for the log selection.
func TestHistoryLinesOmitTheInstance(t *testing.T) {
	spans := []registry.SessionSpan{
		{Step: "planned-1", Agent: "planner", Instance: "20261221T211345Z-planner-1", Stopped: true, StopReason: "shutdown", WallMs: 61000},
		{Step: "planned-2", Agent: "planner", Instance: "20261221T211415Z-planner-2", Stopped: true, StopReason: "shutdown", WallMs: 62000},
	}
	joined := strings.Join(historyLines(spans, len(spans), render.Instance{}, nil), "\n")
	for _, span := range spans {
		if strings.Contains(joined, span.Instance) {
			t.Fatalf("history = %q, the instance must not be a displayed column", joined)
		}
	}
}

// A finished route keeps the last supervision the leaf recorded: the process
// table is part of the record, not a live-only measurement.
func TestFinishedInstanceCarriesTheLastSupervision(t *testing.T) {
	rootDir, leafDir, stateDir := attemptRoot(t)
	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-08T15:00:00Z","run":"r","issue":"o/proj#1","state":"fixing","stateKind":"work","status":"suspended","suspension":{"reason":"failure","since":"2026-12-08T15:00:00Z","finding":"reply refused"}}`+"\n")
	writeCollection(t, leafDir, "@supervision",
		`{"v":1,"ts":"2026-12-08T15:00:00Z","alive":false,"pid":4242,"agent":"fixer",`+
			`"step":"fixing-2","instance":"inst-2","rssBytes":1048576,"cpuTicks":100,`+
			`"openFiles":7,"lastJournalSeq":11,"lastJournalAgeMs":3000}`)
	issue, err := address.Parse("o/proj#1")
	if err != nil {
		t.Fatal(err)
	}
	resolved, found, err := openAttemptRoot(t, rootDir).Leaf(issue)
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	instance, counted := workflowBucketInstance("proj-00000001", "_attention", resolved, nil)
	if !counted || instance.Process == nil || instance.Process.PID != 4242 || instance.Process.Alive {
		t.Fatalf("instance = %+v", instance)
	}
}

// A finished route's last instance completed without a stop row; it is the last
// instance, not a running one.
func TestHistoryMarksTheLastInstanceOfAFinishedRoute(t *testing.T) {
	spans := []registry.SessionSpan{{Step: "abandoned-2", Agent: "archivist", Instance: "inst-2"}}
	finished := historyLines(spans, 1, render.Instance{Instance: "inst-2", Verdict: render.SuspendedVerdict}, nil)
	if !strings.Contains(finished[1], "last instance") || strings.Contains(finished[1], "running") {
		t.Fatalf("finished row = %q", finished[1])
	}
	live := historyLines(spans, 1, render.Instance{Instance: "inst-2", Verdict: "working"}, nil)
	if !strings.Contains(live[1], "running") {
		t.Fatalf("live row = %q", live[1])
	}
}

// A complete history must not push the gateway's status off the record pane. The
// whole record leads with the verdict and state Blesbok reports and ends with the
// instance history Klipspringer carries.
func TestWholeRecordLeadsWithTheGatewayStatus(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir()}
	writeCollection(t, leaf.Path, "@session",
		`{"v":1,"ts":"2026-12-08T15:00:00Z","kind":"ready","instance":"inst-1","agent":"fixer","step":"fixing-1"}`,
		`{"v":1,"ts":"2026-12-08T15:05:00Z","kind":"stop","instance":"inst-1","reason":"shutdown","wallMs":300000}`)
	key := "proj-00000001"
	state := liveState{
		leaves:    map[string]*registry.Leaf{key: leaf},
		instances: map[string]render.Instance{key: {Key: key, Instance: "inst-1", Verdict: "suspended", Reason: "stopped"}},
	}
	record := state.recordsOf(key)
	if len(record.Whole) == 0 || !strings.HasPrefix(record.Whole[0], "state     suspended") {
		t.Fatalf("whole record must lead with the verdict, got %+v", record.Whole)
	}
	history := -1
	for index, line := range record.Whole {
		if strings.HasPrefix(line, "history ") {
			history = index
		}
	}
	if history < 0 {
		t.Fatalf("whole record lost the history: %+v", record.Whole)
	}
	for _, line := range record.Whole[history+1:] {
		if !strings.HasPrefix(line, "          ") {
			t.Fatalf("history must end the whole record, got %q after the header", line)
		}
		if strings.Contains(line, "inst-1") {
			t.Fatalf("history row repeats the instance the log pane names: %q", line)
		}
	}
	if len(record.History) != 1 || record.History[0] != (tui.HistoryEntry{Step: "fixing-1", Agent: "fixer", Instance: "inst-1"}) {
		t.Fatalf("history metadata = %+v, want the row's hidden instance", record.History)
	}
}

// A synthetic queue row has no leaf at all. Its record still names the issue
// the row serves and the ticket it waits on, so the one-line board keeps what
// the old Hartebeest line said.
func TestLeafLessQueueRowKeepsItsIssueAndTicket(t *testing.T) {
	key := "queue-7"
	state := liveState{instances: map[string]render.Instance{key: {
		Key: key, Issue: "o/p#9", Verdict: "unmeasured", State: "pull-request", Idle: "-",
		Queue: &records.PendingLease{Ticket: 7, Status: records.StatusSuspended,
			State: "pull-request", StateKind: records.StateKindWork,
			Suspension: &records.Suspension{Reason: records.ReasonLease, Since: "2026-12-20T07:30:00Z"}},
	}}}
	joined := strings.Join(state.recordsOf(key).Whole, "\n")
	for _, want := range []string{"issue     o/p#9", "queue     ticket 7", "suspended", "reason lease"} {
		if !strings.Contains(joined, want) {
			t.Errorf("a leaf-less queue row lost %q:\n%s", want, joined)
		}
	}
}

// The board's STEP is the first field of the record's history: the step the
// newest instance served. The liveness row supplies it, with the supervisor's
// row as the fallback when the liveness row recorded none.
func TestRowStepIsTheHistoryStep(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir()}
	writeCollection(t, leaf.Path, "@session",
		`{"v":1,"ts":"2026-12-08T15:00:00Z","kind":"ready","instance":"inst-1","agent":"fixer","step":"api-checked-1"}`)
	key := "proj-00000001"
	instance := render.Instance{Key: key, Instance: "inst-1", Verdict: "working", Step: "api-checked-1"}
	state := liveState{
		document:  render.Live{Instances: []render.Instance{instance}},
		leaves:    map[string]*registry.Leaf{key: leaf},
		instances: map[string]render.Instance{key: instance},
	}
	rows := state.rowsOf()
	if len(rows) != 1 || rows[0].Step != "api-checked-1" {
		t.Fatalf("rows = %+v, want the instance's step", rows)
	}
	historyStep := ""
	inHistory := false
	for _, line := range state.recordsOf(key).Whole {
		if strings.HasPrefix(line, "history ") {
			inHistory = true
			continue
		}
		if inHistory && strings.HasPrefix(line, "          ") {
			historyStep = strings.Fields(line)[0]
			break
		}
	}
	if historyStep != rows[0].Step {
		t.Fatalf("row step = %q, history's first field = %q", rows[0].Step, historyStep)
	}

	// The supervisor's row fills a step the liveness row did not record.
	fallback := liveState{document: render.Live{Instances: []render.Instance{{
		Key: "job-2", Verdict: "working", Process: &render.Process{Step: "planning-1"},
	}}}}
	if got := fallback.rowsOf()[0].Step; got != "planning-1" {
		t.Fatalf("fallback step = %q, want the supervisor's step", got)
	}
}

// The board is one line per job, so the record pane carries the facts the old
// producer lines named: the issue, the session's role and step, and the
// gateway's verdict, state and idle time.
func TestWholeRecordCarriesEveryProducerFact(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir()}
	writeCollection(t, leaf.Path, "@session",
		`{"v":1,"ts":"2026-12-08T15:00:00Z","kind":"ready","instance":"inst-1","agent":"fixer","step":"fixing-1"}`)
	key := "proj-00000001"
	state := liveState{
		leaves: map[string]*registry.Leaf{key: leaf},
		instances: map[string]render.Instance{key: {
			Key: key, Instance: "inst-1", Verdict: "working", Reason: "verdict-working",
			Issue: "proj#1", Agent: "fixer", Step: "fixing-1", State: "tool_input", Idle: "5s",
		}},
	}
	joined := strings.Join(state.recordsOf(key).Whole, "\n")
	for _, want := range []string{
		"issue     proj#1",
		"role      fixer",
		"step      fixing-1",
		"state     executing",
		"state     tool_input · idle 5s",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("whole record lost %q:\n%s", want, joined)
		}
	}
}

// A suspended route states the state, reason, question and finding the
// version-2 record carries, and says that elapsed time never closes it.
func TestSuspensionExplanationStatesTheRecord(t *testing.T) {
	got := suspensionExplanation(render.Instance{
		State: "disposition", Agent: "disposition-agent",
		Workflow: &records.Workflow{
			State: "disposition", StateKind: records.StateKindHolding, Status: records.StatusSuspended,
			Suspension: &records.Suspension{
				Reason: records.ReasonDecision, Since: "2026-12-19T12:00:00Z",
				Question: "Continue or close?", Finding: "The work outgrew the issue.",
				DecisionRef: "state/decision.json",
			},
		},
	})
	for _, want := range []string{
		"suspended", "holding: disposition", "disposition-agent", "Reason: decision",
		"Question: Continue or close?", "Finding: The work outgrew the issue.",
		"Decision: state/decision.json", "elapsed time never closes the route",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("explanation = %q, want %q", got, want)
		}
	}
}

// An instance without a workflow record still carries the reason the board
// recorded. The pane states it rather than showing no explanation.
func TestSuspensionExplanationFallsBackToTheInstance(t *testing.T) {
	got := suspensionExplanation(render.Instance{
		State: "fixing", Agent: "fixer", Reason: "reply refused: no JSON object"})
	for _, want := range []string{"fixing", "fixer", "reply refused"} {
		if !strings.Contains(got, want) {
			t.Fatalf("explanation = %q, want %q", got, want)
		}
	}
}

// A run that has gone review → fixing twice is already a loop; the record says
// so while it is still developing, not only after it is archived.
func TestHartebeestRecordShowsTheReviewCycle(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir(), Rel: "proj/00/00/00/01/proj-00000001"}
	writeCollection(t, leaf.Path, "@state",
		`{"v":1,"ts":"2026-12-08T10:00:00Z","run":"run-1","seq":1,"from":"feature-reviewed","to":"fixing","outcome":"completed","decision":"request_changes","reason":"r"}`,
		`{"v":1,"ts":"2026-12-08T10:01:00Z","run":"run-1","seq":2,"from":"fixing","to":"feature-reviewed","outcome":"completed","reason":"unconditional"}`,
		`{"v":1,"ts":"2026-12-08T10:02:00Z","run":"run-1","seq":3,"from":"feature-reviewed","to":"fixing","outcome":"completed","decision":"request_changes","reason":"r"}`)
	lines := hartebeestRecord(leaf, render.Instance{Issue: "proj#1"})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "cycle     2 review rounds · latest request_changes") {
		t.Fatalf("record = %q, want the review cycle", joined)
	}
}

// A history row names the MCP servers its step was meant to have, so a reader
// looking for the step that ran a tool reads it from the row itself.
func TestHistoryLinesNameTheStepServers(t *testing.T) {
	spans := []registry.SessionSpan{
		{Step: "pull-request-2", Agent: "deliverer", Instance: "inst-2", Stopped: true, StopReason: "shutdown"},
		{Step: "implemented-2", Agent: "implementer", Instance: "inst-1", Stopped: true, StopReason: "shutdown"},
	}
	lines := historyLines(spans, 2, render.Instance{}, map[string][]string{
		"inst-2": {"api-check", "infra"},
	})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "mcp  api-check  infra") {
		t.Fatalf("the row does not name its servers:\n%s", joined)
	}
	if strings.Count(joined, "mcp ") != 1 {
		t.Fatalf("a step that names none gained a server list:\n%s", joined)
	}
}

// The MCP node is a log, not a summary: the server's own captured output is the
// reason to walk to it, and it is read from the tail of the step's journal.
func TestServerOutputReadsTheCapturedLines(t *testing.T) {
	runDir := t.TempDir()
	instance := "043911s523788Z-556837-deliverer"
	journal := filepath.Join(runDir, "steps", "pull-request-2", "klipspringer", "raw", "host", "20261210", instance, "journal")
	if err := os.MkdirAll(journal, 0o700); err != nil {
		t.Fatal(err)
	}
	rows := strings.Join([]string{
		`{"kind":"process.output","timestamp":"2026-12-10T05:03:30Z","data":{"name":"api-check","channel":"stderr","text":"api-check: started\n"}}`,
		`{"kind":"process.output","timestamp":"2026-12-10T05:03:31Z","data":{"name":"blesbok","channel":"stderr","text":"not this server\n"}}`,
		`{"kind":"process.output","timestamp":"2026-12-10T05:03:32Z","data":{"name":"api-check","channel":"stdout","text":"DONE scenario 12\n"}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(journal, "s000000000000.jsonl"), []byte(rows), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := serverOutput(runDir, "pull-request-2", instance, "api-check", 10)
	if len(lines) != 2 {
		t.Fatalf("output = %v", lines)
	}
	if !strings.Contains(lines[0], "DONE scenario 12") || !strings.Contains(lines[1], "api-check: started") {
		t.Fatalf("output order = %v", lines)
	}
	if forServer := serverOutput(runDir, "pull-request-2", instance, "infra", 10); len(forServer) != 0 {
		t.Fatalf("another server's output = %v", forServer)
	}
}

// A pending launch with no live or finished row still belongs on the board as a
// queued issue, citing Eland's writer row rather than inventing a liveness state.
func TestScanLiveAddsQueuedIssuesWithoutALiveRow(t *testing.T) {
	rootDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(rootDir, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(rootDir, "_index"), 0o755); err != nil {
		t.Fatal(err)
	}
	row := `{"version":2,"ticket":9,"issue":"o/p#1","status":"queued","requiredResources":["build:global"],"blockers":["build:global"],"action":"enqueue"}`
	body := row + "\n" + `{"_metadata":{"fileVersion":"` + strings.Repeat("0", 64) + `"}}` + "\n"
	if err := os.WriteFile(filepath.Join(rootDir, "_index", "@pendingLeases"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := registry.Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	document, _, err := scanLive(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Instances) != 1 {
		t.Fatalf("instances = %+v", document.Instances)
	}
	instance := document.Instances[0]
	if instance.Key != "queue-9" || instance.Queue == nil || instance.Workflow == nil ||
		instance.Workflow.Status != records.StatusQueued || instance.Workflow.State != "" {
		t.Fatalf("queued instance = %+v", instance)
	}
	if instance.Queue.Ticket != 9 || len(instance.Queue.Blockers) != 1 {
		t.Fatalf("queue = %+v", instance.Queue)
	}
}

// Eland's queue table is live-only: a settled ticket that remains in a
// transitional table must not be invented as a board row, while an active
// failed ticket still shows its ticket note.
func TestScanLiveIgnoresSettledQueueRows(t *testing.T) {
	rootDir := t.TempDir()
	for _, name := range []string{"_live", "_index"} {
		if err := os.MkdirAll(filepath.Join(rootDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	meta := `{"_metadata":{"fileVersion":"` + strings.Repeat("0", 64) + `"}}` + "\n"
	rows := []string{
		`{"version":2,"ticket":4,"issue":"o/p#1","status":"terminal","state":"closed","stateKind":"terminal","terminal":{"outcome":"delivered","delivered":true},"action":"done"}`,
		`{"version":2,"ticket":5,"issue":"o/p#2","status":"suspended","state":"implemented","stateKind":"work","suspension":{"reason":"failure","since":"2026-12-21T02:00:00Z","finding":"context canceled"},"action":"failed","lastError":"context canceled"}`,
	}
	body := strings.Join(rows, "\n") + "\n" + meta
	if err := os.WriteFile(filepath.Join(rootDir, "_index", "@pendingLeases"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := registry.Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	document, _, err := scanLive(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Instances) != 1 {
		t.Fatalf("instances = %+v, want the active suspension only", document.Instances)
	}
	instance := document.Instances[0]
	if instance.Issue != "o/p#2" || instance.Queue == nil || instance.Queue.Ticket != 5 ||
		instance.State != "implemented" || instance.Workflow == nil ||
		instance.Workflow.Status != records.StatusSuspended {
		t.Fatalf("instance = %+v, want the active suspended ticket", instance)
	}
}

// A queue row attaches to the live issue row instead of creating a second row.
func TestScanLiveAttachesTheQueueRowToTheLiveIssue(t *testing.T) {
	rootDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(rootDir, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(rootDir, "_index"), 0o755); err != nil {
		t.Fatal(err)
	}
	leafDir := filepath.Join(rootDir, "proj", "00", "00", "00", "01", "proj-00000001")
	if err := os.MkdirAll(leafDir, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := `{"_metadata":{"fileVersion":"` + strings.Repeat("0", 64) + `"}}` + "\n"
	liveness := `{"v":1,"ts":"2026-12-18T18:00:00Z","issue":"o/p#1","run":"r","host":"h","step":"s","instance":"i","agent":"a","state":"thinking","verdict":"working","idleMs":1}` + "\n" + meta
	if err := os.WriteFile(filepath.Join(leafDir, "@liveness"), []byte(liveness), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(rootDir, "_live", "proj-00000001")); err != nil {
		t.Fatal(err)
	}
	queue := `{"version":2,"ticket":4,"issue":"o/p#1","status":"suspended","state":"pull-request","stateKind":"work","suspension":{"reason":"lease","since":"2026-12-18T18:00:00Z","lease":{"pending":["build:global"]}},"requiredResources":["build:global"],"blockers":["build:global"],"action":"lease-pending"}` + "\n" + meta
	if err := os.WriteFile(filepath.Join(rootDir, "_index", "@pendingLeases"), []byte(queue), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := registry.Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	document, _, err := scanLive(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Instances) != 1 {
		t.Fatalf("instances = %+v", document.Instances)
	}
	if document.Instances[0].Key != "proj-00000001" || document.Instances[0].Queue == nil || document.Instances[0].Queue.Ticket != 4 {
		t.Fatalf("live instance = %+v", document.Instances[0])
	}
}

// Lease and dependency waits live in _waiting; every other suspension reason
// needs attention. The classification is the record's reason, not a state name.
func TestSuspensionIsWaitingByReason(t *testing.T) {
	for reason, want := range map[records.SuspensionReason]bool{
		records.ReasonLease:      true,
		records.ReasonDependency: true,
		records.ReasonQuestion:   false,
		records.ReasonDecision:   false,
		records.ReasonFailure:    false,
		records.ReasonCompletion: false,
	} {
		if got := suspensionIsWaiting(reason); got != want {
			t.Errorf("suspensionIsWaiting(%s) = %t, want %t", reason, got, want)
		}
	}
	for reason, want := range map[records.SuspensionReason]string{
		records.ReasonLease:      registry.WaitingDirectory,
		records.ReasonDependency: registry.WaitingDirectory,
		records.ReasonQuestion:   registry.AttentionDirectory,
		records.ReasonDecision:   registry.AttentionDirectory,
		records.ReasonFailure:    registry.AttentionDirectory,
		records.ReasonCompletion: registry.AttentionDirectory,
	} {
		workflow := &records.Workflow{Status: records.StatusSuspended,
			Suspension: &records.Suspension{Reason: reason, Since: "2026-12-20T00:00:00Z"}}
		if got := workflowBucket(workflow); got != want {
			t.Errorf("workflowBucket(%s) = %s, want %s", reason, got, want)
		}
	}
}

// A lease wait is a suspension, not a separate blocked status: it displays as
// suspended and counts in the waiting bucket.
func TestSuspensionExplanationStatesTheLeaseWait(t *testing.T) {
	got := suspensionExplanation(render.Instance{
		State: "pull-request", Agent: "agent-delivery",
		Workflow: &records.Workflow{
			State: "pull-request", StateKind: records.StateKindWork, Status: records.StatusSuspended,
			Suspension: &records.Suspension{
				Reason: records.ReasonLease, Since: "2026-12-20T07:30:00Z",
				Finding: "build:global is held",
				Lease:   &records.LeaseSuspension{Pending: []string{"build:global"}, HeldBy: "hartebeest"},
			},
		},
	})
	for _, want := range []string{"suspended", "pull-request", "agent-delivery", "Reason: lease", "Pending lease: build:global", "Held by hartebeest"} {
		if !strings.Contains(got, want) {
			t.Fatalf("explanation = %q, want %q", got, want)
		}
	}
	if strings.Contains(got, "blocked") {
		t.Fatalf("a lease wait was described with the retired blocked vocabulary: %q", got)
	}
}

// A parked lease wait is counted in the waiting bucket and keeps its writer row
// on the board.
func TestScanLiveCountsLeaseWaitAsWaiting(t *testing.T) {
	rootDir, _, stateDir := attemptRoot(t)
	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-18T17:49:44Z","run":"r","issue":"o/proj#1","state":"pull-request","stateKind":"work","status":"suspended","suspension":{"reason":"lease","since":"2026-12-18T17:49:44Z","finding":"build:global is held","lease":{"pending":["build:global"],"heldBy":"hartebeest"}}}`+"\n")
	if err := os.MkdirAll(filepath.Join(rootDir, "_waiting"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(rootDir, "_waiting", "proj-00000001")); err != nil {
		t.Fatal(err)
	}
	opened, err := registry.Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	document, _, err := scanLive(opened)
	if err != nil {
		t.Fatal(err)
	}
	if document.Suspended != 1 || document.Waiting != 1 || document.Attention != 0 || len(document.Instances) != 1 {
		t.Fatalf("document = %+v", document)
	}
	if document.Instances[0].Workflow == nil || document.Instances[0].Workflow.Status != records.StatusSuspended {
		t.Fatalf("instance = %+v, want suspended workflow", document.Instances[0])
	}
}

// A suspended route keeps its liveness row, while Eland's queue row supplies the
// canonical workflow state when the leaf has no writer workflow snapshot.
func TestScanLiveAttachesTheQueueWorkflowToASuspendedIssue(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"_live", "_attention", "_succeeded", "_index"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	leafDir := filepath.Join(root, "proj", "00", "00", "00", "01", "proj-00000001")
	if err := os.MkdirAll(leafDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeAttemptCollection(t, leafDir, "@liveness",
		`{"v":1,"ts":"2026-12-18T17:49:44Z","issue":"o/proj#1","run":"r","host":"h","step":"s","instance":"i","agent":"a","state":"thinking","verdict":"working","idleMs":1}`)
	if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(root, "_attention", "proj-00000001")); err != nil {
		t.Fatal(err)
	}
	meta := `{"_metadata":{"fileVersion":"` + strings.Repeat("0", 64) + `"}}` + "\n"
	queue := `{"version":2,"ticket":9,"issue":"o/proj#1","status":"suspended","state":"feature-reviewed","stateKind":"work","suspension":{"reason":"question","since":"2026-12-18T17:49:44Z","question":"continue?"},"requiredResources":[],"blockers":[],"action":"lease-pending"}` + "\n" + meta
	if err := os.WriteFile(filepath.Join(root, "_index", "@pendingLeases"), []byte(queue), 0o644); err != nil {
		t.Fatal(err)
	}
	opened, err := registry.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	document, _, err := scanLive(opened)
	if err != nil {
		t.Fatal(err)
	}
	if document.Suspended != 1 || document.Attention != 1 || document.Waiting != 0 || len(document.Instances) != 1 {
		t.Fatalf("document = %+v", document)
	}
	instance := document.Instances[0]
	if instance.Workflow == nil || instance.Workflow.Status != records.StatusSuspended ||
		instance.WorkflowSource != "queue" || instance.Queue == nil || instance.Queue.Ticket != 9 {
		t.Fatalf("instance = %+v, want the queue's suspension", instance)
	}
}

func TestScanLiveAddsOneQueuedRowPerIssue(t *testing.T) {
	rootDir := t.TempDir()
	for _, name := range []string{"_live", "_index"} {
		if err := os.MkdirAll(filepath.Join(rootDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	rows := []string{
		`{"version":2,"ticket":7,"issue":"o/p#1","status":"queued","requiredResources":["build:global"],"blockers":["build:global"],"action":"enqueue"}`,
		`{"version":2,"ticket":8,"issue":"o/p#1","status":"suspended","state":"pull-request","stateKind":"work","suspension":{"reason":"lease","since":"2026-12-18T18:00:00Z","lease":{"pending":["build:global"]}},"requiredResources":["build:global"],"blockers":["build:global"],"action":"lease-pending"}`,
	}
	body := strings.Join(rows, "\n") + "\n" + `{"_metadata":{"fileVersion":"` + strings.Repeat("0", 64) + `"}}` + "\n"
	if err := os.WriteFile(filepath.Join(rootDir, "_index", "@pendingLeases"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := registry.Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	document, _, err := scanLive(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Instances) != 1 {
		t.Fatalf("instances = %+v, want exactly one", document.Instances)
	}
	instance := document.Instances[0]
	if instance.Key != "queue-7" || instance.Issue != "o/p#1" || instance.Queue == nil ||
		instance.Queue.Ticket != 7 || instance.Workflow == nil || instance.Workflow.Status != records.StatusQueued {
		t.Fatalf("queued instance = %+v, want ticket 7 for o/p#1", instance)
	}
}

// Active tickets for distinct issues retain one queued row per issue.
func TestScanLiveAddsOneQueuedRowPerIssueForDistinctIssues(t *testing.T) {
	rootDir := t.TempDir()
	for _, name := range []string{"_live", "_index"} {
		if err := os.MkdirAll(filepath.Join(rootDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	rows := []string{
		`{"version":2,"ticket":7,"issue":"o/p#1","status":"queued","requiredResources":["build:global"],"blockers":["build:global"],"action":"enqueue"}`,
		`{"version":2,"ticket":8,"issue":"o/p#2","status":"suspended","state":"pull-request","stateKind":"work","suspension":{"reason":"lease","since":"2026-12-18T18:00:00Z","lease":{"pending":["build:global"]}},"requiredResources":["build:global"],"blockers":["build:global"],"action":"lease-pending"}`,
	}
	body := strings.Join(rows, "\n") + "\n" + `{"_metadata":{"fileVersion":"` + strings.Repeat("0", 64) + `"}}` + "\n"
	if err := os.WriteFile(filepath.Join(rootDir, "_index", "@pendingLeases"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := registry.Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	document, _, err := scanLive(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Instances) != 2 {
		t.Fatalf("instances = %+v, want exactly two", document.Instances)
	}
	got := map[string]string{}
	for _, instance := range document.Instances {
		got[instance.Key] = instance.Issue
	}
	want := map[string]string{"queue-7": "o/p#1", "queue-8": "o/p#2"}
	if len(got) != len(want) {
		t.Fatalf("key to issue = %v, want %v", got, want)
	}
	for key, issue := range want {
		if got[key] != issue {
			t.Errorf("key to issue = %v, want %v", got, want)
		}
	}
}

// The board rows carry the queue kind/status and workflow state kind the ST
// letter needs; a nil leaf still yields the row.
func TestRowsCarryTheStatusLetterInputs(t *testing.T) {
	state := liveState{document: render.Live{Instances: []render.Instance{
		{Key: "queued", Verdict: "queued", Queue: &records.PendingLease{Kind: "author", Status: records.StatusQueued}},
		{Key: "authoring", Verdict: "working", Queue: &records.PendingLease{Kind: "author", Status: records.StatusRunning}},
		{Key: "holding", Verdict: "working", Workflow: &records.Workflow{Status: records.StatusRunning, StateKind: records.StateKindHolding}},
		{Key: "terminal", Verdict: "succeeded", Workflow: &records.Workflow{Status: records.StatusTerminal, StateKind: records.StateKindTerminal, Terminal: &records.TerminalCompletion{Outcome: records.TerminalDelivered, Delivered: true}}},
	}}}
	rows := state.rowsOf()
	if len(rows) != 4 {
		t.Fatalf("rows = %+v", rows)
	}
	byKey := map[string]tui.Row{}
	for _, row := range rows {
		byKey[row.Key] = row
	}
	if byKey["queued"].Kind != "author" || byKey["queued"].QueueStatus != "queued" {
		t.Fatalf("queued row = %+v", byKey["queued"])
	}
	if byKey["authoring"].Kind != "author" || byKey["authoring"].QueueStatus != "running" {
		t.Fatalf("authoring row = %+v", byKey["authoring"])
	}
	if byKey["holding"].StateKind != "holding" {
		t.Fatalf("holding row = %+v", byKey["holding"])
	}
	if byKey["terminal"].Outcome != "delivered" {
		t.Fatalf("terminal row = %+v", byKey["terminal"])
	}
}

// A suspended row carries its reason into the ST code, and the record's first
// line is the full suspension phrase.
func TestSuspensionRowsCarryReasonAndFullPhrase(t *testing.T) {
	reasons := map[records.SuspensionReason]string{
		records.ReasonQuestion:   "sq",
		records.ReasonFailure:    "sf",
		records.ReasonLease:      "sl",
		records.ReasonDecision:   "sd",
		records.ReasonDependency: "se",
	}
	for reason, code := range reasons {
		instance := render.Instance{
			Key: "k", Issue: "o/p#1", Verdict: render.SuspendedVerdict,
			Workflow: &records.Workflow{
				Status:     records.StatusSuspended,
				Suspension: &records.Suspension{Reason: reason, Since: "2026-12-22T10:00:00Z"},
			},
		}
		state := liveState{document: render.Live{Instances: []render.Instance{instance}}}
		rows := state.rowsOf()
		if rows[0].SuspensionReason != string(reason) {
			t.Fatalf("row reason = %q, want %q", rows[0].SuspensionReason, reason)
		}
		record := gatewayRecord(instance)
		want := "state     " + render.SuspensionPhrase(string(reason))
		if len(record) == 0 || record[0] != want {
			t.Fatalf("top line = %q, want %q", record, want)
		}
		_ = code
	}
	if got := render.SuspensionCode("decision"); got != "sd" {
		t.Fatalf("decision code = %q, want sd", got)
	}
	if got := render.SuspensionPhrase("decision"); got != "suspended because of decision" {
		t.Fatalf("decision phrase = %q", got)
	}
}

// The Workflow pane's first column is sorted by instance key, independent of
// how the scan collected the instances.
func TestRowsOfSortsByKey(t *testing.T) {
	state := liveState{document: render.Live{Instances: []render.Instance{
		{Key: "proj-00000003", Issue: "o/p#3", Verdict: "working"},
		{Key: "proj-00000001", Issue: "o/p#1", Verdict: "working"},
		{Key: "proj-00000002", Issue: "o/p#2", Verdict: "working"},
	}}}
	rows := state.rowsOf()
	if len(rows) != 3 || rows[0].Key != "proj-00000001" || rows[1].Key != "proj-00000002" || rows[2].Key != "proj-00000003" {
		t.Fatalf("rows = %+v, want key order", rows)
	}
}

// Completed terminal rows form a second group sorted by key beneath the first;
// a closed non-delivery outcome is a completed terminal row and belongs there.
func TestRowsOfGroupsCompletedLastByKey(t *testing.T) {
	delivered := func() *records.Workflow {
		return &records.Workflow{
			Status: records.StatusTerminal, StateKind: records.StateKindTerminal,
			Terminal: &records.TerminalCompletion{Outcome: records.TerminalDelivered, Delivered: true},
		}
	}
	state := liveState{document: render.Live{Instances: []render.Instance{
		{Key: "proj-00000003", Issue: "o/p#3", Verdict: "succeeded", Workflow: delivered()},
		{Key: "proj-00000005", Issue: "o/p#5", Verdict: "suspended",
			Workflow: &records.Workflow{Status: records.StatusSuspended, StateKind: records.StateKindWork, Suspension: &records.Suspension{Reason: records.ReasonDecision, Since: "2026-12-23T00:00:00Z"}}},
		{Key: "proj-00000001", Issue: "o/p#1", Verdict: "succeeded", Workflow: delivered()},
		{Key: "proj-00000004", Issue: "o/p#4", Verdict: "closed",
			Workflow: &records.Workflow{Status: records.StatusTerminal, StateKind: records.StateKindTerminal,
				Terminal: &records.TerminalCompletion{Outcome: records.TerminalSuperseded, Delivered: false, AuthorizedBy: "human:operator", Reason: "replaced", DecidedAt: "2026-12-23T00:00:00Z"}}},
		{Key: "proj-00000006", Issue: "o/p#6", Verdict: "closed",
			Workflow: &records.Workflow{Status: records.StatusTerminal, StateKind: records.StateKindTerminal,
				Terminal: &records.TerminalCompletion{Outcome: records.TerminalNotReproducible, Delivered: false, AuthorizedBy: "policy:issue-delivery-verification-only", Reason: "does not reproduce", DecidedAt: "2026-12-24T23:29:20Z"}}},
		{Key: "proj-00000002", Issue: "o/p#2", Verdict: "working",
			Workflow: &records.Workflow{Status: records.StatusRunning, StateKind: records.StateKindWork}},
	}}}
	rows := state.rowsOf()
	want := []string{"proj-00000002", "proj-00000005", "proj-00000001", "proj-00000003", "proj-00000004", "proj-00000006"}
	if len(rows) != len(want) {
		t.Fatalf("rows = %+v, want %d", rows, len(want))
	}
	for index, key := range want {
		if rows[index].Key != key {
			t.Fatalf("row %d = %q, want %q (rows = %+v)", index, rows[index].Key, key, rows)
		}
	}
}
