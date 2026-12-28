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

func leaseViewModel() *Model {
	model := testModel()
	model.Rows = []Row{
		{Key: "repo-00000003", Issue: "org/repo#3", Verdict: "working", HeldLeases: []string{"z:lease"}},
		{Key: "repo-00000002", Issue: "org/repo#2", Verdict: "succeeded", WorkflowStatus: "terminal", Outcome: "delivered"},
		{Key: "repo-00000001", Issue: "org/repo#1", Verdict: "working", HeldLeases: []string{"a:lease"}},
	}
	return model
}

func leaseBodyCells(t *testing.T, model *Model) (left, right []string) {
	t.Helper()
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	for _, row := range rows[HeaderBandRows+2 : len(rows)-1] {
		cells := strings.SplitN(row, " | ", 2)
		if len(cells) != 2 {
			t.Fatalf("leases body row lacks divider: %q", row)
		}
		left = append(left, strings.TrimRight(cells[0], " "))
		right = append(right, strings.TrimRight(cells[1], " "))
	}
	return left, right
}

func TestLeasesViewCtrlLOpensAndShowsBothPanes(t *testing.T) {
	model := leaseViewModel()
	model.key("ctrl-l")
	if !model.LeasesOpen || model.QuestionsOpen {
		t.Fatalf("ctrl-l: LeasesOpen=%t QuestionsOpen=%t", model.LeasesOpen, model.QuestionsOpen)
	}
	if model.Focus != FocusLeaseList {
		t.Fatalf("focus = %d, want the lease list", model.Focus)
	}
	coloured := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(coloured[HeaderBandRows-2], "\x1b[4mL\x1b[24meases") {
		t.Fatalf("tab row = %q, want underlined Leases accelerator", coloured[HeaderBandRows-2])
	}
	if !strings.Contains(textwidth.StripANSI(coloured[HeaderBandRows-1]), "LEASES") {
		t.Fatalf("title bar = %q, want LEASES", coloured[HeaderBandRows-1])
	}
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.Contains(plain[HeaderBandRows], "LEASES · 2 held leases · 3 issues") {
		t.Fatalf("leases title = %q", plain[HeaderBandRows])
	}

	left, right := leaseBodyCells(t, model)
	// The left pane sorts leases alphabetically and indents the holding issue by
	// four characters below each.
	wantLeft := []string{
		"a:lease", "    org/repo#1",
		"z:lease", "    org/repo#3",
	}
	for index, want := range wantLeft {
		if index >= len(left) {
			t.Fatalf("left pane has %d rows, need %d", len(left), len(wantLeft))
		}
		if !strings.Contains(left[index], want) {
			t.Fatalf("left pane row %d = %q, want %q", index, left[index], want)
		}
	}
	if !strings.HasPrefix(left[1], "    org/repo#1") || !strings.HasPrefix(left[3], "    org/repo#3") {
		t.Fatalf("left pane issue indentation = %q, %q", left[1], left[3])
	}

	// The right pane orders issues like the Workflows pane (open rows in their
	// displayed order, then completed rows) and indents each issue's leases.
	wantRight := []string{
		"org/repo#3", "    HELD z:lease",
		"org/repo#1", "    HELD a:lease",
		"org/repo#2",
	}
	for index, want := range wantRight {
		if index >= len(right) {
			t.Fatalf("right pane has %d rows, need %d", len(right), len(wantRight))
		}
		if !strings.Contains(right[index], want) {
			t.Fatalf("right pane row %d = %q, want %q", index, right[index], want)
		}
	}
	if !strings.HasPrefix(right[1], "    HELD z:lease") || !strings.HasPrefix(right[3], "    HELD a:lease") {
		t.Fatalf("right pane lease indentation = %q, %q", right[1], right[3])
	}
	if strings.Contains(strings.Join(right[4:], " "), "lease") {
		t.Fatalf("issue without a lease shows one: %q", right[4:])
	}
}

func TestLeasesViewTabsFocusAndSwitch(t *testing.T) {
	model := leaseViewModel()
	model.key("ctrl-l")
	if model.activeTabIndex() != 2 {
		t.Fatalf("active tab = %d, want Leases", model.activeTabIndex())
	}
	model.key("tab")
	if model.Focus != FocusLeaseIssues {
		t.Fatalf("Tab from lease list moved to focus %d, want issues", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→tabs") {
		t.Fatalf("issues hint = %q", model.hintBar())
	}
	model.key("left")
	if model.Focus != FocusLeaseList {
		t.Fatalf("left arrow moved to focus %d, want lease list", model.Focus)
	}
	model.key("right")
	if model.Focus != FocusLeaseIssues {
		t.Fatalf("right arrow moved to focus %d, want issues", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusTabs {
		t.Fatalf("Tab from issues moved to focus %d, want tabs", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→leases") {
		t.Fatalf("tab-layer hint = %q", model.hintBar())
	}
	model.key("back-tab")
	if model.Focus != FocusLeaseIssues {
		t.Fatalf("Shift-Tab from tabs moved to focus %d, want issues", model.Focus)
	}

	model.key("ctrl-e")
	if !model.QuestionsOpen || model.LeasesOpen {
		t.Fatalf("ctrl-e: QuestionsOpen=%t LeasesOpen=%t", model.QuestionsOpen, model.LeasesOpen)
	}
	model.key("ctrl-l")
	if !model.LeasesOpen || model.QuestionsOpen {
		t.Fatalf("ctrl-l from Escalations: LeasesOpen=%t QuestionsOpen=%t", model.LeasesOpen, model.QuestionsOpen)
	}
	model.key("escape")
	if model.LeasesOpen || model.Focus != FocusJobs {
		t.Fatalf("esc: LeasesOpen=%t focus=%d", model.LeasesOpen, model.Focus)
	}
	model.key("ctrl-l")
	model.key("ctrl-w")
	if model.LeasesOpen || model.Focus != FocusJobs {
		t.Fatalf("ctrl-w: LeasesOpen=%t focus=%d", model.LeasesOpen, model.Focus)
	}
}

func TestLeasesViewCursorMovesWithinFocusedPane(t *testing.T) {
	model := leaseViewModel()
	model.key("ctrl-l")
	model.key("end")
	left, _ := leaseBodyCells(t, model)
	if !strings.Contains(left[2], "[z:lease") {
		t.Fatalf("left pane selection did not move to last lease: %q", left)
	}
	model.key("right")
	model.key("down")
	_, right := leaseBodyCells(t, model)
	if !strings.Contains(right[2], "[org/repo#1") {
		t.Fatalf("right pane selection did not move to second issue: %q", right)
	}
	model.key("home")
	_, right = leaseBodyCells(t, model)
	if !strings.Contains(right[0], "[org/repo#3") {
		t.Fatalf("Home did not select first issue: %q", right)
	}
}

func TestLeasesViewHighlightsLeaseHoldingIssuesInGreen(t *testing.T) {
	model := leaseViewModel()
	model.Rows = append(model.Rows, Row{Key: "repo-00000004", Issue: "org/repo#4", Verdict: "working"})
	model.key("ctrl-l")
	model.key("right")
	model.key("end")
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	var right []string
	for _, row := range rows[HeaderBandRows+2 : len(rows)-1] {
		cells := splitPaneCells(row, 2)
		if len(cells) != 2 {
			t.Fatalf("leases body row lacks divider: %q", row)
		}
		right = append(right, cells[1])
	}
	// Open issue rows holding leases are green; the nested lease line and an
	// issue holding no lease stay default; the selected closed issue keeps the
	// cursor style rather than green.
	if !strings.Contains(right[0], greenStyle) || !strings.Contains(right[0], "org/repo#3") {
		t.Fatalf("lease-holding issue #3 = %q, want green", right[0])
	}
	if strings.Contains(right[1], greenStyle) {
		t.Fatalf("nested lease line = %q, want default colour", right[1])
	}
	if !strings.Contains(right[2], greenStyle) || !strings.Contains(right[2], "org/repo#1") {
		t.Fatalf("lease-holding issue #1 = %q, want green", right[2])
	}
	if strings.Contains(right[4], greenStyle) || !strings.Contains(right[4], "org/repo#4") {
		t.Fatalf("issue without lease = %q, want default colour", right[4])
	}
	if strings.Contains(right[5], greenStyle) || !strings.Contains(right[5], selectStyle) {
		t.Fatalf("selected issue without lease = %q, want cursor style, not green", right[5])
	}
}

func TestLeasesViewShowsHeldAndWaitingLeasesWithCyanWaitingIssues(t *testing.T) {
	model := leaseViewModel()
	model.Rows = []Row{
		{Key: "repo-00000005", Issue: "org/repo#5", Verdict: "lease-pending",
			HeldLeases: []string{"h:lease"}, WaitingLeases: []string{"w:z", "w:a"}},
		{Key: "repo-00000006", Issue: "org/repo#6", Verdict: "lease-pending",
			WaitingLeases: []string{"w:c"}},
		{Key: "repo-00000007", Issue: "org/repo#7", Verdict: "working"},
	}
	model.key("ctrl-l")
	model.key("right")
	model.key("end")
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	var right []string
	for _, row := range rows[HeaderBandRows+2 : len(rows)-1] {
		cells := splitPaneCells(row, 2)
		if len(cells) != 2 {
			t.Fatalf("leases body row lacks divider: %q", row)
		}
		right = append(right, cells[1])
	}
	wantText := []string{
		"org/repo#5",
		"    HELD h:lease",
		"    WAIT w:a",
		"    WAIT w:z",
		"org/repo#6",
		"    WAIT w:c",
		"org/repo#7",
	}
	for index, want := range wantText {
		if index >= len(right) || !strings.Contains(right[index], want) {
			t.Fatalf("right pane row %d = %q, want %q", index, right[index], want)
		}
	}
	// Waiting takes precedence over holding, so issue #5 is cyan rather than
	// green. Nestled lease lines stay default, and the selected non-waiting
	// issue keeps the cursor style.
	if !strings.Contains(right[0], cyanStyle) || strings.Contains(right[0], greenStyle) {
		t.Fatalf("waiting issue #5 = %q, want cyan", right[0])
	}
	for _, index := range []int{1, 2, 3} {
		if strings.Contains(right[index], cyanStyle) || strings.Contains(right[index], greenStyle) {
			t.Fatalf("nested lease row %d = %q, want default colour", index, right[index])
		}
	}
	if !strings.Contains(right[4], cyanStyle) {
		t.Fatalf("waiting-only issue #6 = %q, want cyan", right[4])
	}
	if strings.Contains(right[6], cyanStyle) || !strings.Contains(right[6], selectStyle) {
		t.Fatalf("selected issue #7 = %q, want cursor style, not cyan", right[6])
	}

	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	for _, row := range plain[HeaderBandRows+2 : len(rows)-1] {
		if strings.Contains(row, "\x1b[") {
			t.Fatalf("plain Leases row carries an escape: %q", row)
		}
	}
}
