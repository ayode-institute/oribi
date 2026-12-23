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
)

// Closed-delivered rows sit at the bottom, below a horizontal divider, with
// each group in key order. The divider is not selectable: the cursor skips it
// in both directions.
func TestWorkflowPaneGroupsClosedDeliveredBelowDivider(t *testing.T) {
	model := testModel()
	model.Rows = []Row{
		{Key: "job-1", Verdict: "working", Idle: "1s", Step: "planned-1"},
		{Key: "job-3", Verdict: "suspended", Idle: "-", Step: "planned-2", WorkflowStatus: "suspended", SuspensionReason: "decision"},
		{Key: "job-2", Verdict: "succeeded", Idle: "-", Step: "closed", Workflow: "closed delivered", WorkflowStatus: "terminal", Outcome: "delivered"},
		{Key: "job-4", Verdict: "succeeded", Idle: "-", Step: "closed", Workflow: "closed delivered", WorkflowStatus: "terminal", Outcome: "delivered"},
	}
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	left, _, _ := columnWidths(160)
	leftCell := func(row string) string {
		if at := strings.Index(row, " | "); at >= 0 {
			return row[:at]
		}
		return row
	}
	if !strings.Contains(leftCell(rows[HeaderBandRows]), "job-1") ||
		!strings.Contains(leftCell(rows[HeaderBandRows+1]), "job-3") {
		t.Fatalf("top group rows = %q, %q", rows[HeaderBandRows], rows[HeaderBandRows+1])
	}
	if got := leftCell(rows[HeaderBandRows+2]); got != strings.Repeat("─", left) {
		t.Fatalf("divider row = %q, want %d horizontal rule characters", got, left)
	}
	if !strings.Contains(leftCell(rows[HeaderBandRows+3]), "job-2") ||
		!strings.Contains(leftCell(rows[HeaderBandRows+4]), "job-4") {
		t.Fatalf("closed-delivered rows = %q, %q", rows[HeaderBandRows+3], rows[HeaderBandRows+4])
	}

	if model.entries[model.Selected].key != "job-1" {
		t.Fatalf("initial selection = %q", model.entries[model.Selected].key)
	}
	model.key("down")
	if got := model.entries[model.Selected].key; got != "job-3" {
		t.Fatalf("first Down selected %q, want job-3", got)
	}
	model.key("down")
	if got := model.entries[model.Selected].key; got != "job-2" {
		t.Fatalf("Down did not skip the divider: selected %q", got)
	}
	if model.entries[model.Selected].divider {
		t.Fatalf("the selected row is the divider")
	}
	model.key("up")
	if got := model.entries[model.Selected].key; got != "job-3" {
		t.Fatalf("Up did not skip the divider: selected %q", got)
	}
	model.key("end")
	if got := model.entries[model.Selected].key; got != "job-4" {
		t.Fatalf("End selected %q, want the last closed-delivered row", got)
	}
	model.key("home")
	if got := model.entries[model.Selected].key; got != "job-1" {
		t.Fatalf("Home selected %q, want the first row", got)
	}

	// Selecting a question's issue uses the selectable entry index, which
	// accounts for the divider inserted before the lower group.
	if got := model.rowIndexForQuestion(Question{Key: "job-2", Issue: "o/p#2"}); got != 3 {
		t.Fatalf("rowIndexForQuestion = %d, want entry index 3 across the divider", got)
	}
}
