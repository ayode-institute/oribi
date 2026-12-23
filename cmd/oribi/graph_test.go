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
	"time"

	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/render"
)

func graphRouteFixture() acceptedRoute {
	return acceptedRoute{
		Version: 2,
		Entry:   "triaged",
		Steps: map[string]acceptedRouteStep{
			"triaged":     {Agent: "agent-triage"},
			"planned":     {Agent: "agent-planning"},
			"implemented": {Agent: "agent-implementation"},
			"fixing":      {Agent: "agent-fixer"},
			"closed":      {Agent: "agent-archivist"},
		},
		Edges: []string{
			"triaged->planned",
			"triaged->closed",
			"planned->implemented",
			"implemented->fixing",
			"fixing->implemented",
			"implemented->closed",
		},
		Terminal: []string{"closed"},
	}
}

// The graphic's nodes are owning agents, not route states: the current agent is
// green, agents the current run visited are blue, and the others are unvisited.
// A state from another run does not mark its agent visited or contribute visits
// or wall time.
func TestRouteGraphShowsOwningAgentsWithCurrentAndVisitedMarkers(t *testing.T) {
	width := 80
	base := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	history := []records.RouteState{
		{Run: "run-1", From: "triaged", To: "planned", DurationMs: 1_000},
		{Run: "run-1", From: "planned", To: "implemented", DurationMs: 7_392_000},
		{Run: "run-0", From: "implemented", To: "fixing", DurationMs: 9_000_000},
	}
	lines := routeGraph(routeGraphInput{
		route: graphRouteFixture(), history: history,
		currentRun: "run-1", currentState: "implemented", running: true,
		activeStart: base.Add(-5 * time.Second), width: width, now: base,
	})
	joined := textsOf(lines)
	for _, want := range []string{
		"ROUTE GRAPH",
		"🟩 current running · 🟨 current not running · 🟦 visited · ⬜ future",
		"current   implemented · agent-implementation",
		"[*]",
		"🟦 agent-triage x 1. 1s / 1s",
		"🟦 agent-planning x 1. 2h 3m 12s / 2h 3m 12s",
		"🟩 agent-implementation x 1. 5s / 5s",
		"⬜ agent-fixer x 0",
		"⬜ agent-archivist x 0",
		"[*] closed",
		"┌", "┐", "└", "┘", "▼", "│", "─",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("route graph lacks %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "🟦 agent-fixer") || strings.Contains(joined, "🟦 agent-archivist") {
		t.Fatalf("a state from another run marked its agent visited:\n%s", joined)
	}
	if strings.Contains(joined, "agent-fixer x 0 0s") || strings.Contains(joined, "agent-archivist x 0 0s") {
		t.Fatalf("an unvisited node displayed a duration:\n%s", joined)
	}
}

// A current owning agent is yellow unless the task is actively running.
func TestRouteGraphMarksANonRunningCurrentAgentYellow(t *testing.T) {
	history := []records.RouteState{
		{Run: "run-1", From: "triaged", To: "planned", DurationMs: 1_000},
		{Run: "run-1", From: "planned", To: "implemented", DurationMs: 2_000},
	}
	lines := routeGraph(routeGraphInput{
		route: graphRouteFixture(), history: history,
		currentRun: "run-1", currentState: "implemented", running: false, width: 80,
		now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
	})
	joined := textsOf(lines)
	if !strings.Contains(joined, "🟨 agent-implementation x 0") {
		t.Fatalf("a non-running current agent is not yellow with no active visit:\n%s", joined)
	}
	if strings.Contains(joined, "🟩 agent-implementation") {
		t.Fatalf("a non-running current agent is green:\n%s", joined)
	}
}

// When the current state is terminal, the current marker belongs to the
// terminal node; the agent that owns the terminal state is visited, not current.
// The terminal sink keeps its [*] notation without an agent visit count.
func TestRouteGraphMarksTerminalCurrentInsteadOfItsOwner(t *testing.T) {
	history := []records.RouteState{
		{Run: "run-1", From: "triaged", To: "planned", DurationMs: 1_000},
		{Run: "run-1", From: "planned", To: "implemented", DurationMs: 1_000},
		{Run: "run-1", From: "implemented", To: "closed", DurationMs: 1_000},
		{Run: "run-1", From: "closed", To: "closed", DurationMs: 1_000},
	}
	lines := routeGraph(routeGraphInput{
		route: graphRouteFixture(), history: history,
		currentRun: "run-1", currentState: "closed", running: false, width: 80,
		now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
	})
	joined := textsOf(lines)
	for _, want := range []string{
		"current   closed · agent-archivist · terminal",
		"🟨 [*] closed",
		"🟦 agent-archivist x 1. 1s / 1s",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("terminal route graph lacks %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "[*] closed x") {
		t.Fatalf("terminal node carries an agent visit count:\n%s", joined)
	}
	if strings.Contains(joined, "🟩 agent-archivist") {
		t.Fatalf("the owner of the terminal state is marked current:\n%s", joined)
	}
}

// Multiple states owned by the same agent contribute their visits and wall
// time to that one owning-agent node.
func TestRouteGraphSumsVisitsAcrossStatesOwnedBySameAgent(t *testing.T) {
	route := graphRouteFixture()
	route.Steps["reopened"] = acceptedRouteStep{Agent: "agent-triage"}
	route.Edges = append(route.Edges, "triaged->reopened", "reopened->planned")
	history := []records.RouteState{
		{Run: "run-1", From: "triaged", To: "reopened", DurationMs: 65_000},
		{Run: "run-1", From: "reopened", To: "planned", DurationMs: 3_000},
		{Run: "run-2", From: "reopened", To: "planned", DurationMs: 999_000},
	}
	joined := textsOf(routeGraph(routeGraphInput{
		route: route, history: history,
		currentRun: "run-1", currentState: "planned", running: false, width: 80,
		now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
	}))
	if !strings.Contains(joined, "🟦 agent-triage x 2. 3s / 1m 8s") {
		t.Fatalf("agent-triage did not sum its two visits across states:\n%s", joined)
	}
}

// A running visit shows its current elapsed time over the cumulative wall time
// and ticks on each redraw without double-counting the visit count or losing
// completed visits.
func TestRouteGraphLiveTicksActiveNodeWallTime(t *testing.T) {
	base := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	route := graphRouteFixture()
	history := []records.RouteState{
		{Run: "run-1", From: "triaged", To: "planned", DurationMs: 2_000},
		{Run: "run-1", From: "planned", To: "implemented", DurationMs: 10_000},
		{Run: "run-1", From: "implemented", To: "fixing", DurationMs: 4_000},
		{Run: "run-1", From: "fixing", To: "implemented", DurationMs: 1_000},
	}
	first := textsOf(routeGraph(routeGraphInput{
		route: route, history: history, currentRun: "run-1", currentState: "implemented",
		running: true, activeStart: base, width: 80, now: base.Add(3 * time.Second),
	}))
	second := textsOf(routeGraph(routeGraphInput{
		route: route, history: history, currentRun: "run-1", currentState: "implemented",
		running: true, activeStart: base, width: 80, now: base.Add(8 * time.Second),
	}))
	if !strings.Contains(first, "🟩 agent-implementation x 2. 3s / 7s") {
		t.Fatalf("first active redraw lacks 3s current over 7s total:\n%s", first)
	}
	if !strings.Contains(second, "🟩 agent-implementation x 2. 8s / 12s") {
		t.Fatalf("second active redraw did not tick to 8s over 12s:\n%s", second)
	}
	if !strings.Contains(second, "🟦 agent-planning x 1. 10s / 10s") {
		t.Fatalf("completed visit was lost on the active redraw:\n%s", second)
	}
}

// An unreadable @state history is reported as a reason on the graphic, and the
// route itself still renders; visit counts are unknown rather than invented as
// zero.
func TestRouteGraphReportsUnreadableHistory(t *testing.T) {
	lines := routeGraph(routeGraphInput{
		route: graphRouteFixture(), history: nil,
		currentRun: "run-1", currentState: "planned", running: false,
		historyErr: "decode @state: bad row", width: 80,
		now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
	})
	joined := textsOf(lines)
	if !strings.Contains(joined, "history   unreadable: decode @state: bad row") {
		t.Fatalf("graph does not report the unreadable history:\n%s", joined)
	}
	if !strings.Contains(joined, "x ?") {
		t.Fatalf("unreadable history did not report unknown counts:\n%s", joined)
	}
	found := false
	for _, line := range lines {
		if strings.Contains(line.Text, "history   unreadable") {
			found = true
			if !line.Adverse {
				t.Fatalf("the unreadable-history line is not marked adverse: %+v", line)
			}
		}
	}
	if !found {
		t.Fatal("no unreadable-history line found")
	}
}

// A recorded visit with no durationMs reports its wall time as unavailable with
// the reason, rather than inventing zero seconds.
func TestRouteGraphReportsMissingDurationData(t *testing.T) {
	lines := routeGraph(routeGraphInput{
		route: graphRouteFixture(), history: []records.RouteState{
			{Run: "run-1", From: "triaged", To: "planned"},
		},
		currentRun: "run-1", currentState: "planned", running: false, width: 80,
		now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
	})
	joined := textsOf(lines)
	if !strings.Contains(joined, "🟦 agent-triage x 1. wall time unavailable") {
		t.Fatalf("missing durationMs did not make wall time unavailable:\n%s", joined)
	}
	if strings.Contains(joined, "agent-triage x 1. 0s") {
		t.Fatalf("missing durationMs was invented as zero seconds:\n%s", joined)
	}
	reason := "duration  unavailable: agent-triage: 1 of 1 recorded visit(s) record no durationMs"
	if !strings.Contains(joined, reason) {
		t.Fatalf("missing durationMs reason %q absent:\n%s", reason, joined)
	}
	found := false
	for _, line := range lines {
		if strings.Contains(line.Text, "duration  unavailable") {
			found = true
			if !line.Adverse {
				t.Fatalf("the unavailable-duration line is not marked adverse: %+v", line)
			}
		}
	}
	if !found {
		t.Fatal("no unavailable-duration line found")
	}
}

// An active visit whose workflow start time is absent or unparseable cannot
// report a live duration; the reason is stated and the count is still honest.
func TestRouteGraphReportsActiveVisitWithoutStart(t *testing.T) {
	lines := routeGraph(routeGraphInput{
		route: graphRouteFixture(), history: nil,
		currentRun: "run-1", currentState: "planned", running: true,
		activeStartErr: "workflow timestamp is absent", width: 80,
		now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
	})
	joined := textsOf(lines)
	if !strings.Contains(joined, "🟩 agent-planning x 1. wall time unavailable") {
		t.Fatalf("active visit without start did not report unavailable wall time:\n%s", joined)
	}
	if !strings.Contains(joined, "duration  unavailable: agent-planning: active visit start: workflow timestamp is absent") {
		t.Fatalf("active visit missing-start reason absent:\n%s", joined)
	}
}

func TestFormatWallDuration(t *testing.T) {
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{0, "0s"},
		{42 * time.Second, "42s"},
		{65 * time.Second, "1m 5s"},
		{2*time.Hour + 3*time.Minute + 12*time.Second, "2h 3m 12s"},
		{25*time.Hour + time.Minute + time.Second, "25h 1m 1s"},
	} {
		if got := formatWallDuration(tc.d); got != tc.want {
			t.Fatalf("formatWallDuration(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

// A malformed accepted route is refused with its reason instead of being drawn
// as a partial graph.
func TestReadAcceptedRouteRefusesMalformedRoutes(t *testing.T) {
	runDir := t.TempDir()
	writeRoute := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(runDir, "route.accepted.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	valid := `{"version":2,"entry":"triaged","steps":{"triaged":{"agent":"agent-triage"},"closed":{"agent":"agent-archivist"}},"edges":["triaged->closed"],"terminal":["closed"]}`
	writeRoute(valid)
	if _, err := readAcceptedRoute(runDir); err != nil {
		t.Fatalf("valid route refused: %v", err)
	}
	for name, body := range map[string]string{
		"bad json":       `{"version":`,
		"wrong version":  strings.Replace(valid, `"version":2`, `"version":1`, 1),
		"missing agent":  strings.Replace(valid, `"agent":"agent-triage"`, `"agent":""`, 1),
		"unknown target": strings.Replace(valid, `"triaged->closed"`, `"triaged->missing"`, 1),
		"bad edge":       strings.Replace(valid, `"triaged->closed"`, `"triaged"`, 1),
		"bad terminal":   strings.Replace(valid, `"terminal":["closed"]`, `"terminal":["missing"]`, 1),
	} {
		writeRoute(body)
		if _, err := readAcceptedRoute(runDir); err == nil {
			t.Fatalf("%s: malformed route was accepted", name)
		}
	}
	if err := os.Remove(filepath.Join(runDir, "route.accepted.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := readAcceptedRoute(runDir); err == nil || !strings.Contains(err.Error(), "cannot read") {
		t.Fatalf("absent route error = %v, want a stated read failure", err)
	}
}

// A missing leaf or route is reported rather than rendered as an empty diagram.
func TestGraphIssueStatesWhyAGraphIsUnavailable(t *testing.T) {
	lines := graphIssue(nil, render.Instance{}, 80, time.Time{})
	joined := textsOf(lines)
	if !strings.Contains(joined, "ROUTE GRAPH") || !strings.Contains(joined, "route graph unavailable:") {
		t.Fatalf("nil leaf graph = %q", joined)
	}
}
