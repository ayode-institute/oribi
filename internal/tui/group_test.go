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
	if !strings.Contains(leftCell(rows[HeaderBandRows+2]), "TOTAL open") {
		t.Fatalf("open subtotal row = %q", rows[HeaderBandRows+2])
	}
	if got := leftCell(rows[HeaderBandRows+3]); got != strings.Repeat("─", left) {
		t.Fatalf("divider row = %q, want %d horizontal rule characters", got, left)
	}
	if !strings.Contains(leftCell(rows[HeaderBandRows+4]), "job-2") ||
		!strings.Contains(leftCell(rows[HeaderBandRows+5]), "job-4") {
		t.Fatalf("closed-delivered rows = %q, %q", rows[HeaderBandRows+4], rows[HeaderBandRows+5])
	}
	if !strings.Contains(leftCell(rows[HeaderBandRows+6]), "TOTAL closed") {
		t.Fatalf("closed subtotal row = %q", rows[HeaderBandRows+6])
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
	if !model.entries[model.Selected].selectable() {
		t.Fatalf("the selected row is not a job")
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
	if got := model.rowIndexForQuestion(Question{Key: "job-2", Issue: "o/p#2"}); got != 4 {
		t.Fatalf("rowIndexForQuestion = %d, want entry index 4 across the divider and summary", got)
	}
}

// The two subtotal lines sum TTOK, TOOL, COST, AGENTS and WALL for their own
// groups; a running row's wall advances with the frame clock.
func TestWorkflowPaneSummaryLinesSumUsage(t *testing.T) {
	base := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	costA, costB, costC := 0.26, 0.10, 0.05
	open := []Row{
		{Key: "job-1", Usage: &JobUsage{TotalTokens: 1_100_000, ToolCalls: 20, Agents: 34, Wall: 9*time.Hour + 12*time.Minute, CostUSD: &costA}},
		{Key: "job-3", Usage: &JobUsage{TotalTokens: 200_000, ToolCalls: 3, Agents: 2, Wall: time.Hour, WallAt: base, Running: true, CostUSD: &costB, CostEstimated: true}},
	}
	closed := []Row{
		{Key: "job-2", Usage: &JobUsage{TotalTokens: 500, ToolCalls: 2, Agents: 1, Wall: 45 * time.Minute, CostUSD: &costC}},
	}
	openLine := summaryColumns(94, "TOTAL open", open, base.Add(5*time.Second))
	findCell := func(line, want string, width int) string {
		at := strings.Index(line, want)
		if at < 0 {
			return ""
		}
		return line[at : at+width]
	}
	for label, want := range map[string]string{
		"TTOK": "  1.3M", "TOOL": "   23", "COST": "  $0.36*", "AGENTS": "    36", "WALL": "10h12m05s",
	} {
		width := map[string]int{"TTOK": ttokWidth, "TOOL": toolWidth, "COST": costWidth, "AGENTS": agentsWidth, "WALL": wallWidth}[label]
		heading := columnHeading(94)
		at := strings.Index(heading, label)
		if at < 0 {
			t.Fatalf("heading %q lacks %s", heading, label)
		}
		valueColumn := at + len(label) - width
		got := openLine[valueColumn : valueColumn+width]
		if got != want {
			t.Fatalf("[%s] summary cell = %q, want %q in %q", label, got, want, openLine)
		}
	}
	_ = findCell
	closedLine := summaryColumns(94, "TOTAL closed", closed, base)
	for label, want := range map[string]string{"COST": "   $0.05", "WALL": "   45m00s"} {
		width := map[string]int{"COST": costWidth, "WALL": wallWidth}[label]
		heading := columnHeading(94)
		at := strings.Index(heading, label)
		valueColumn := at + len(label) - width
		if got := closedLine[valueColumn : valueColumn+width]; got != want {
			t.Fatalf("[%s] closed summary cell = %q, want %q in %q", label, got, want, closedLine)
		}
	}
	// An absent row usage makes the whole subtotal unknown, not a partial sum.
	missing := summaryUsage([]Row{{Usage: open[0].Usage}, {Key: "job-4"}}, base)
	if missing != nil {
		t.Fatalf("summaryUsage with an unreadable row = %+v, want nil", missing)
	}
	if line := summaryColumns(94, "TOTAL open", []Row{{Usage: open[0].Usage}, {Key: "job-4"}}, base); !strings.Contains(line, "-     -        -") {
		t.Fatalf("summary with unreadable usage = %q, want dashes", line)
	}
}
