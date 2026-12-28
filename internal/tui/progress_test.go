// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/textwidth"
)

func progressTestModel() *Model {
	model := testModel()
	model.Rows = []Row{
		{Key: "repo-00000001", Verdict: "working", Idle: "5s", Step: "implementing-1",
			RouteProgress: []string{"visited", "visited", "current-running", "visited", "future"}},
		{Key: "repo-00000002", Verdict: "working", Idle: "5s", Step: "building-1",
			RouteProgress: []string{"visited", "current-not-running", "future", "future", "future"}},
	}
	return model
}

func TestWorkflowProgressColumnAfterKey(t *testing.T) {
	model := progressTestModel()
	left, _, _ := model.columnWidths(160)
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if len(rows) != 30 {
		t.Fatalf("rendered %d rows, want 30", len(rows))
	}
	if got := textwidth.DisplayWidth(rows[HeaderBandRows-1]); got != 160 {
		t.Fatalf("title bar width = %d, want 160", got)
	}
	heading := rows[HeaderBandRows-1]
	keyAt, progressAt := strings.Index(heading, "KEY"), strings.Index(heading, "PROGRESS")
	if keyAt < 0 || progressAt < 0 || progressAt <= keyAt {
		t.Fatalf("heading = %q, want PROGRESS after KEY", heading)
	}
	first := rows[HeaderBandRows]
	leftPart := strings.SplitN(first, " | ", 2)[0]
	if got := textwidth.DisplayWidth(leftPart); got != left {
		t.Fatalf("left pane width = %d, want %d", got, left)
	}
	if !strings.Contains(strings.TrimRight(leftPart, " "), "█████") {
		t.Fatalf("left row = %q, want five-block progress bar", leftPart)
	}
	if got := strings.Count(leftPart, "█"); got != 5 {
		t.Fatalf("progress block count = %d, want 5", got)
	}
}

func TestWorkflowProgressColumnUsesGraphColours(t *testing.T) {
	model := progressTestModel()
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	firstLeft := strings.SplitN(rows[HeaderBandRows], " | ", 2)[0]
	// Row 0 is selected (cursor background preserved) and has visited, visited,
	// current-running, visited, future.
	for _, want := range []string{"\x1b[94;47m█", "\x1b[32;47m█", "\x1b[37;47m█"} {
		if !strings.Contains(firstLeft, want) {
			t.Fatalf("selected row = %q, missing %q", firstLeft, want)
		}
	}
	secondLeft := strings.SplitN(rows[HeaderBandRows+1], " | ", 2)[0]
	for _, want := range []string{"\x1b[94m█", "\x1b[33m█", "\x1b[37m█"} {
		if !strings.Contains(secondLeft, want) {
			t.Fatalf("unselected row = %q, missing %q", secondLeft, want)
		}
	}
}
