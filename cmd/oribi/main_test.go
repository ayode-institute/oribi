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

// A suspended entry is a parked route: the newest @state row is a stop, the
// route is not terminal, and the row carries the state, agent and reason the
// board shows. A completed or terminal row means the index entry is stale.
func TestSuspendedInstanceReadsTheStoppedRow(t *testing.T) {
	row := &records.RouteState{
		Common: records.Common{Issue: "proj#1", Step: "plan-reviewed-2",
			Agent: "plan-reviewer", Instance: "inst-2"},
		From: "plan-reviewed", To: "plan-reviewed",
		Outcome: records.RouteStopped, Reason: "route execution refused", Terminal: false,
	}
	instance, parked := suspendedInstance("proj-00000001", row, nil)
	if !parked {
		t.Fatal("a stopped, non-terminal row was not parked")
	}
	if instance.Verdict != render.SuspendedVerdict || instance.State != "plan-reviewed" ||
		instance.Agent != "plan-reviewer" || instance.Step != "plan-reviewed-2" ||
		instance.Issue != "proj#1" || instance.Reason != "route execution refused" {
		t.Fatalf("instance = %+v", instance)
	}
	// The writer parks the machine's negative terminal there too; a non-terminal
	// completion means the run resumed, so the index entry is stale.
	terminal, parked := suspendedInstance("proj-00000001", &records.RouteState{
		Common: records.Common{Issue: "proj#1"}, To: "abandoned",
		Outcome: records.RouteCompleted, Terminal: true,
	}, nil)
	if !parked || terminal.Verdict != render.SuspendedVerdict || terminal.State != "abandoned" {
		t.Fatalf("an abandoned terminal was not parked: %+v %t", terminal, parked)
	}
	for name, stale := range map[string]*records.RouteState{
		"no row":  nil,
		"resumed": {Outcome: records.RouteCompleted},
	} {
		if _, parked := suspendedInstance("proj-00000001", stale, nil); parked {
			t.Fatalf("%s: a stale index entry was parked", name)
		}
	}
	done, ok := succeededInstance("proj-00000001", &records.RouteState{
		Common: records.Common{Issue: "proj#1"}, To: "delivered",
		Outcome: records.RouteCompleted, Terminal: true,
	}, nil)
	if !ok || done.Verdict != render.SucceededVerdict || done.State != "delivered" {
		t.Fatalf("a completed terminal was not succeeded: %+v %t", done, ok)
	}
	if _, ok := succeededInstance("proj-00000001", &records.RouteState{Outcome: records.RouteCompleted}, nil); ok {
		t.Fatal("a non-terminal completion was reported as succeeded")
	}
}

// TestScanLiveKeepsParkedRoutesOnTheBoard pins the reader side of the suspension
// index: a stop with no live claim is listed as suspended, and an index entry
// whose newest route row is not a stop is ignored.
func TestScanLiveKeepsParkedRoutesOnTheBoard(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "_suspended"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "_succeeded"), 0o755); err != nil {
		t.Fatal(err)
	}
	stopped := filepath.Join(root, "proj", "00", "00", "00", "01", "proj-00000001")
	writeState(t, stopped, `{"v":1,"seq":7,"ts":"2026-12-08T15:59:11Z","issue":"proj#1","run":"r","host":"h","step":"plan-reviewed-2","agent":"plan-reviewer","instance":"inst-2","from":"plan-reviewed","to":"plan-reviewed","outcome":"stopped","reason":"budget exhausted","terminal":false}`)
	if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(root, "_suspended", "proj-00000001")); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(root, "proj", "00", "00", "00", "02", "proj-00000002")
	writeState(t, stale, `{"v":1,"seq":4,"ts":"2026-12-08T15:00:00Z","issue":"proj#2","run":"r","host":"h","step":"implemented-1","agent":"implementer","from":"implemented","to":"delivered","outcome":"completed","decision":"a/b","reason":"delivered","terminal":false}`)
	if err := os.Symlink("../proj/00/00/00/02/proj-00000002", filepath.Join(root, "_suspended", "proj-00000002")); err != nil {
		t.Fatal(err)
	}
	finished := filepath.Join(root, "proj", "00", "00", "00", "03", "proj-00000003")
	writeState(t, finished, `{"v":1,"seq":9,"ts":"2026-12-08T16:45:30Z","issue":"proj#3","run":"r","host":"h","step":"delivered-1","agent":"deliverer","instance":"inst-3","from":"delivered","to":"delivered","outcome":"completed","reason":"state is terminal","terminal":true}`)
	if err := os.Symlink("../proj/00/00/00/03/proj-00000003", filepath.Join(root, "_succeeded", "proj-00000003")); err != nil {
		t.Fatal(err)
	}
	opened, err := registry.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	document, leaves, err := scanLive(opened)
	if err != nil {
		t.Fatal(err)
	}
	if document.Suspended != 1 || document.Succeeded != 1 || len(document.Instances) != 2 {
		t.Fatalf("document = %+v", document)
	}
	instance := document.Instances[0]
	if instance.Key != "proj-00000001" || instance.Verdict != render.SuspendedVerdict ||
		instance.State != "plan-reviewed" || instance.Agent != "plan-reviewer" ||
		instance.Reason != "budget exhausted" {
		t.Fatalf("instance = %+v", instance)
	}
	if leaves["proj-00000001"] == nil {
		t.Fatal("the parked leaf was not retained for the details pane")
	}
	var succeeded *render.Instance
	for index := range document.Instances {
		if document.Instances[index].Key == "proj-00000003" {
			succeeded = &document.Instances[index]
		}
	}
	if succeeded == nil || succeeded.Verdict != render.SucceededVerdict || succeeded.State != "delivered" {
		t.Fatalf("succeeded instance = %+v", succeeded)
	}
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
}

// A finished route keeps the last supervision the leaf recorded: the process
// table is part of the record, not a live-only measurement.
func TestFinishedInstanceCarriesTheLastSupervision(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir()}
	writeCollection(t, leaf.Path, "@supervision",
		`{"v":1,"ts":"2026-12-08T15:00:00Z","alive":false,"pid":4242,"agent":"fixer",`+
			`"step":"fixing-2","instance":"inst-2","rssBytes":1048576,"cpuTicks":100,`+
			`"openFiles":7,"lastJournalSeq":11,"lastJournalAgeMs":3000}`)
	row := &records.RouteState{Common: records.Common{Issue: "proj#1"}, To: "fixing",
		Outcome: records.RouteStopped, Terminal: false}
	instance, parked := suspendedInstance("proj-00000001", row, leaf)
	if !parked || instance.Process == nil || instance.Process.PID != 4242 || instance.Process.Alive {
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
	if len(record.Whole) == 0 || !strings.HasPrefix(record.Whole[0], "verdict   suspended") {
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
	}
}

// A synthetic queue row has no leaf at all. Its record still names the issue
// the row serves and the ticket it waits on, so the one-line board keeps what
// the old Hartebeest line said.
func TestLeafLessQueueRowKeepsItsIssueAndTicket(t *testing.T) {
	key := "queue-7"
	state := liveState{instances: map[string]render.Instance{key: {
		Key: key, Issue: "o/p#9", Verdict: "unmeasured", State: "waiting-for-lease", Idle: "-",
		Queue: &records.PendingLease{Ticket: 7, State: records.PendingLeaseWaitingForLease},
	}}}
	joined := strings.Join(state.recordsOf(key).Whole, "\n")
	for _, want := range []string{"issue     o/p#9", "queue     ticket 7 waiting-for-lease"} {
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
		"verdict   working (verdict-working)",
		"state     tool_input · idle 5s",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("whole record lost %q:\n%s", want, joined)
		}
	}
}

// A suspended route states the run, step, agent, duration and reason that parked
// it, not only the short verdict reason.
func TestSuspensionExplanationNamesTheStoppedVisit(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir()}
	writeCollection(t, leaf.Path, "@state",
		`{"v":1,"ts":"2026-12-08T17:28:12Z","run":"20261208T140634Z-1fe0b951f41a031e","from":"fixing","to":"fixing","outcome":"stopped","reason":"reply refused: the reply contains no JSON object","step":"fixing-4","agent":"fixer","durationMs":228790,"seq":18,"terminal":false}`)
	got := suspensionExplanation(leaf, render.Instance{})
	for _, want := range []string{"Run 20261208T140634Z-1fe0b951f41a031e", "fixing-4", "fixer", "3m48s", "reply refused"} {
		if !strings.Contains(got, want) {
			t.Fatalf("explanation = %q, want %q", got, want)
		}
	}
}

// An abandoned terminal's own reason is "state is terminal". The stop that led
// into it carries the cause, and the archivist's record is cited.
func TestSuspensionExplanationUsesTheStopBeforeAnAbandonedTerminal(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir()}
	writeCollection(t, leaf.Path, "@state",
		`{"v":1,"ts":"2026-12-08T17:28:00Z","run":"run-1","from":"abandoned","to":"abandoned","outcome":"stopped","reason":"reply refused: the reply contains no JSON object","step":"abandoned-1","agent":"archivist","durationMs":27713,"seq":18,"terminal":false}`,
		`{"v":1,"ts":"2026-12-08T17:29:00Z","run":"run-1","from":"abandoned","to":"abandoned","outcome":"completed","reason":"state is terminal","step":"abandoned-2","agent":"archivist","durationMs":88498,"seq":19,"terminal":true,"evidence":["/runs/run-1/steps/abandoned-2/work.abandoned.md"]}`)
	got := suspensionExplanation(leaf, render.Instance{})
	for _, want := range []string{"negative terminal abandoned", "abandoned-1", "reply refused", "work.abandoned.md", "28s"} {
		if !strings.Contains(got, want) {
			t.Fatalf("explanation = %q, want %q", got, want)
		}
	}
}

// A legacy leaf has no @state, but the instance still carries the reason the
// verdict recorded. The pane states it rather than showing no explanation.
func TestSuspensionExplanationFallsBackToTheInstance(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir()}
	got := suspensionExplanation(leaf, render.Instance{
		Step: "fixing-4", Agent: "fixer", Reason: "reply refused: the reply contains no JSON object"})
	for _, want := range []string{"fixing-4", "fixer", "reply refused"} {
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
	row := `{"version":1,"ticket":9,"issue":"o/p#1","state":"pending","requiredResources":["build:global"],"blockers":["build:global"],"action":"enqueue"}`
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
		instance.Workflow.State != records.WorkflowQueued || instance.Workflow.LegacyState != "pending" {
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
		`{"version":1,"ticket":4,"issue":"o/p#1","state":"completed","action":"done"}`,
		`{"version":1,"ticket":5,"issue":"o/p#2","state":"failed","action":"failed","lastError":"context canceled"}`,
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
		t.Fatalf("instances = %+v, want the active failure only", document.Instances)
	}
	instance := document.Instances[0]
	if instance.Issue != "o/p#2" || instance.Queue == nil || instance.Queue.Ticket != 5 || instance.State != "failed" {
		t.Fatalf("instance = %+v, want the active failed ticket", instance)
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
	queue := `{"version":1,"ticket":4,"issue":"o/p#1","state":"lease-pending","requiredResources":["build:global"],"blockers":["build:global"],"action":"lease-pending"}` + "\n" + meta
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

// A parked route whose writer recorded a lease wait carries the canonical
// waiting-for-lease workflow state, while its liveness verdict remains separate.
func TestSuspendedInstanceRecordsLeaseWorkflow(t *testing.T) {
	row := &records.RouteState{
		Common: records.Common{Issue: "proj#1", Step: "pull-request-1", Agent: "agent-delivery"},
		From:   "pull-request", To: "pull-request", Outcome: records.RouteStopped,
		Reason: "lease: acquire [build:global merge:development]: kudu: resources are held: build:global held by hartebeest (lease lse_398, expires 2026-12-18T18:00:20Z)",
	}
	instance, parked := suspendedInstance("proj-00000001", row, nil)
	if !parked || instance.Verdict != render.SuspendedVerdict ||
		instance.Workflow == nil || instance.Workflow.State != records.WorkflowWaitingForLease {
		t.Fatalf("instance = %+v parked=%t, want suspended + waiting-for-lease", instance, parked)
	}
	if instance.Reason != row.Reason {
		t.Fatalf("reason = %q, want the writer's reason", instance.Reason)
	}

	expired := *row
	expired.Reason = "lease pending deadline expired after 30m0s: build:global held by hartebeest (lease lse_427)"
	if instance, _ := suspendedInstance("proj-00000001", &expired, nil); instance.Workflow == nil || instance.Workflow.State != records.WorkflowFailed {
		t.Fatalf("expired pending = %+v, want failed workflow", instance)
	}

	terminal := *row
	terminal.Terminal = true
	if instance, _ := suspendedInstance("proj-00000001", &terminal, nil); instance.Workflow == nil || instance.Workflow.State != records.WorkflowCompleted {
		t.Fatalf("terminal route = %+v, want completed workflow", instance)
	}

	for _, reason := range []string{
		"routing refused: no edge out of feature-reviewed is satisfied",
		"kudu: connection refused",
		"lease: acquire [build:global]: kudu: invalid request",
	} {
		if leaseBlockReason(reason) {
			t.Errorf("reason %q was treated as a lease wait", reason)
		}
	}
}

// The blocked note says what the writer recorded and does not call the route
// suspended.
func TestBlockedExplanationStatesTheLeaseWait(t *testing.T) {
	got := blockedExplanation(render.Instance{
		Step: "pull-request-1", Agent: "agent-delivery",
		Reason: "lease: acquire [build:global]: kudu: resources are held: build:global held by hartebeest",
	})
	for _, want := range []string{"pull-request-1", "agent-delivery", "waiting for a lease", "held by hartebeest", "acknowledges it"} {
		if !strings.Contains(got, want) {
			t.Fatalf("explanation = %q, want %q", got, want)
		}
	}
	if strings.Contains(got, "job is suspended") {
		t.Fatalf("blocked explanation calls the route suspended: %q", got)
	}
}

// A parked lease wait is counted in the blocked bucket and keeps its writer row
// on the board.
func TestScanLiveCountsLeaseWaitsAsBlocked(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"_live", "_suspended", "_succeeded"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	leafDir := filepath.Join(root, "proj", "00", "00", "00", "01", "proj-00000001")
	writeState(t, leafDir,
		`{"v":1,"seq":7,"ts":"2026-12-18T17:49:44Z","issue":"proj#1","run":"r","host":"h","step":"pull-request-1","agent":"agent-delivery","instance":"inst-1","from":"pull-request","to":"pull-request","outcome":"stopped","reason":"lease: acquire [build:global]: kudu: resources are held: build:global held by hartebeest","terminal":false}`)
	if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(root, "_suspended", "proj-00000001")); err != nil {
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
	if document.Suspended != 1 || document.Blocked != 0 || len(document.Instances) != 1 {
		t.Fatalf("document = %+v", document)
	}
	if document.Instances[0].Workflow == nil || document.Instances[0].Workflow.State != records.WorkflowWaitingForLease {
		t.Fatalf("instance = %+v, want waiting-for-lease workflow", document.Instances[0])
	}
}

// A pending lease snapshot is evidence only for the step it was written for.
func TestLeaseMatchesRowRejectsAnEarlierStepsSnapshot(t *testing.T) {
	row := &records.RouteState{
		Common: records.Common{Run: "run-1", Instance: "inst-2"},
		From:   "feature-reviewed",
	}
	if !leaseMatchesRow(row, &records.Lease{Run: "run-1", Step: "feature-reviewed", Instance: "inst-2"}) {
		t.Fatal("the same step's pending snapshot was rejected")
	}
	for name, lease := range map[string]*records.Lease{
		"another run":  {Run: "run-2", Step: "feature-reviewed", Instance: "inst-2"},
		"another step": {Run: "run-1", Step: "implemented", Instance: "inst-2"},
		"another inst": {Run: "run-1", Step: "feature-reviewed", Instance: "inst-1"},
	} {
		if leaseMatchesRow(row, lease) {
			t.Errorf("%s: a stale pending snapshot was accepted", name)
		}
	}
}

// A suspended route keeps its liveness row, while Eland's queue row supplies the
// canonical workflow state when the leaf has no writer workflow snapshot.
func TestScanLiveAttachesTheQueueWorkflowToASuspendedIssue(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"_live", "_suspended", "_succeeded", "_index"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	leafDir := filepath.Join(root, "proj", "00", "00", "00", "01", "proj-00000001")
	writeState(t, leafDir,
		`{"v":1,"seq":7,"ts":"2026-12-18T17:49:44Z","issue":"proj#1","run":"r","host":"h","step":"feature-reviewed-1","agent":"reviewer","instance":"inst-1","from":"feature-reviewed","to":"feature-reviewed","outcome":"stopped","reason":"routing refused: no edge out of feature-reviewed is satisfied","terminal":false}`)
	if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(root, "_suspended", "proj-00000001")); err != nil {
		t.Fatal(err)
	}
	meta := `{"_metadata":{"fileVersion":"` + strings.Repeat("0", 64) + `"}}` + "\n"
	queue := `{"version":1,"ticket":9,"issue":"proj#1","state":"lease-pending","requiredResources":["build:global"],"blockers":["build:global"],"action":"lease-pending"}` + "\n" + meta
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
	if document.Suspended != 1 || document.Blocked != 0 {
		t.Fatalf("document = %+v", document)
	}
	if document.Instances[0].Workflow == nil || document.Instances[0].Workflow.State != records.WorkflowWaitingForLease {
		t.Fatalf("instance = %+v, want waiting-for-lease workflow", document.Instances[0])
	}
}

// Multiple active tickets for one issue produce only the first queued row.
func TestScanLiveAddsOneQueuedRowPerIssue(t *testing.T) {
	rootDir := t.TempDir()
	for _, name := range []string{"_live", "_index"} {
		if err := os.MkdirAll(filepath.Join(rootDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	rows := []string{
		`{"version":1,"ticket":7,"issue":"o/p#1","state":"pending","requiredResources":["build:global"],"blockers":["build:global"],"action":"enqueue"}`,
		`{"version":1,"ticket":8,"issue":"o/p#1","state":"lease-pending","requiredResources":["build:global"],"blockers":["build:global"],"action":"lease-pending"}`,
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
		instance.Queue.Ticket != 7 || instance.Workflow == nil || instance.Workflow.State != records.WorkflowQueued {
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
		`{"version":1,"ticket":7,"issue":"o/p#1","state":"pending","requiredResources":["build:global"],"blockers":["build:global"],"action":"enqueue"}`,
		`{"version":1,"ticket":8,"issue":"o/p#2","state":"lease-pending","requiredResources":["build:global"],"blockers":["build:global"],"action":"lease-pending"}`,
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
