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
			RouteProgress:       []string{"visited", "visited", "current-running", "visited", "future"},
			RouteProgressCounts: []int{1, 1, 3, 1, 0}},
		{Key: "repo-00000002", Verdict: "working", Idle: "5s", Step: "building-1",
			RouteProgress:       []string{"visited", "current-not-running", "future", "future", "future"},
			RouteProgressCounts: []int{1, 2, 0, 0, 0}},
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
	if !strings.Contains(leftPart, "11310") {
		t.Fatalf("left row = %q, want execution-count progress cells 11310", leftPart)
	}
	if strings.Contains(leftPart, "█") {
		t.Fatalf("left row = %q, block characters must be replaced by execution counts", leftPart)
	}
}

func TestWorkflowProgressColumnUsesGraphColours(t *testing.T) {
	model := progressTestModel()
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	firstLeft := strings.SplitN(rows[HeaderBandRows], " | ", 2)[0]
	// Row 0 has visited, visited, current-running, visited, future with counts
	// 1, 1, 3, 1, 0; each count cell carries its status colour as background.
	for _, want := range []string{"\x1b[97;44m1", "\x1b[30;42m3", "\x1b[30;47m0"} {
		if !strings.Contains(firstLeft, want) {
			t.Fatalf("selected row = %q, missing %q", firstLeft, want)
		}
	}
	secondLeft := strings.SplitN(rows[HeaderBandRows+1], " | ", 2)[0]
	for _, want := range []string{"\x1b[97;44m1", "\x1b[30;43m2", "\x1b[30;47m0"} {
		if !strings.Contains(secondLeft, want) {
			t.Fatalf("unselected row = %q, missing %q", secondLeft, want)
		}
	}
}

func TestWorkflowProgressCountsUseFixedCellWidth(t *testing.T) {
	model := testModel()
	model.Rows = []Row{
		{Key: "repo-00000001", Verdict: "working", Idle: "5s", Step: "implementing-1",
			RouteProgress:       []string{"visited", "visited"},
			RouteProgressCounts: []int{12, 3}},
		{Key: "repo-00000002", Verdict: "working", Idle: "5s", Step: "building-1",
			RouteProgress:       []string{"current-running", "future"},
			RouteProgressCounts: []int{1, 0}},
	}
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	first := strings.SplitN(rows[HeaderBandRows], " | ", 2)[0]
	second := strings.SplitN(rows[HeaderBandRows+1], " | ", 2)[0]
	firstPlain := strings.TrimSuffix(strings.TrimRight(first, " "), "]")
	if !strings.HasSuffix(firstPlain, "12 3") {
		t.Fatalf("first row = %q, want fixed-width counts 12 3", first)
	}
	if !strings.HasSuffix(strings.TrimRight(second, " "), " 1 0") {
		t.Fatalf("second row = %q, want fixed-width counts aligned with 12 3", second)
	}
}
