// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/textwidth"
)

func leaseAhead(value int) *int { return &value }

func leaseViewModel() *Model {
	model := testModel()
	model.Rows = []Row{
		{Key: "repo-00000003", Issue: "org/repo#3", Verdict: "working", HeldLeases: []string{"z:lease"}},
		{Key: "repo-00000002", Issue: "org/repo#2", Verdict: "succeeded", WorkflowStatus: "terminal", Outcome: "delivered"},
		{Key: "repo-00000001", Issue: "org/repo#1", Verdict: "working", HeldLeases: []string{"a:lease"}},
	}
	return model
}

// leaseBodyPanes renders the Leases body and returns the left column, the
// right top HELD pane rows, and the right bottom WAIT pane rows. The bottom
// pane's divider heading and column-header rows are used to locate the split
// and are omitted.
func leaseBodyPanes(t *testing.T, model *Model, colour bool) (left, held, wait []string) {
	t.Helper()
	return leaseBodyPanesAt(t, model, time.Now(), colour)
}

func leaseBodyPanesAt(t *testing.T, model *Model, now time.Time, colour bool) (left, held, wait []string) {
	t.Helper()
	return leaseBodyPanesAtHeight(t, model, now, colour, 30)
}

func leaseBodyPanesAtHeight(t *testing.T, model *Model, now time.Time, colour bool, height int) (left, held, wait []string) {
	t.Helper()
	rows := split(model.Render(160, height, sampleStats(), &hostSampler{}, now, colour))
	var right []string
	for _, row := range rows[HeaderBandRows+1 : len(rows)-1] {
		var cells []string
		if colour {
			cells = splitPaneCells(row, 2)
		} else {
			cells = strings.SplitN(row, " | ", 2)
		}
		if len(cells) != 2 {
			t.Fatalf("leases body row lacks divider: %q", row)
		}
		left = append(left, strings.TrimRight(cells[0], " "))
		right = append(right, strings.TrimRight(cells[1], " "))
	}
	heading := -1
	for index, cell := range right {
		stripped := strings.TrimSpace(textwidth.StripANSI(cell))
		if strings.Contains(stripped, "WAIT LEASES") && strings.Contains(stripped, "──") {
			heading = index
			break
		}
	}
	if heading < 0 {
		t.Fatalf("leases right pane lacks WAIT LEASES heading: %q", right)
	}
	wait = right[heading+1:]
	if len(wait) > 0 && strings.Contains(textwidth.StripANSI(wait[0]), "LOCATOR") {
		wait = wait[1:]
	}
	return left, right[:heading], wait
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
	if !strings.Contains(textwidth.StripANSI(coloured[HeaderBandRows-1]), "HELD LEASES") {
		t.Fatalf("title bar = %q, want HELD LEASES in the pane divider", coloured[HeaderBandRows-1])
	}
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	titleCells := strings.SplitN(plain[HeaderBandRows-1], " | ", 2)
	if len(titleCells) != 2 || !strings.Contains(titleCells[0], "LEASES · 2 held leases · 3 issues") ||
		!strings.HasPrefix(strings.TrimRight(titleCells[1], " "), "── HELD LEASES") ||
		!strings.Contains(titleCells[1], "──") {
		t.Fatalf("leases title bar = %q, want summary and HELD LEASES divider heading on the first line", plain[HeaderBandRows-1])
	}
	columnCells := strings.SplitN(plain[HeaderBandRows], " | ", 2)
	if len(columnCells) != 2 || strings.TrimSpace(columnCells[0]) != "" ||
		!strings.HasPrefix(strings.TrimRight(columnCells[1], " "), "DURATION      LOCATOR") {
		t.Fatalf("leases column headings = %q, want DURATION and LOCATOR columns on the second line", plain[HeaderBandRows])
	}
	const locatorColumn = leaseDurationWidth + len(leaseHeldColumnGap)
	if strings.Index(columnCells[1], "LOCATOR") != locatorColumn {
		t.Fatalf("LOCATOR header = %q, want it at column %d", columnCells[1], locatorColumn)
	}
	columnHeaderCells := splitPaneCells(coloured[HeaderBandRows], 2)
	if len(columnHeaderCells) != 2 || !strings.HasPrefix(columnHeaderCells[1], titleBarStyle) ||
		strings.Contains(columnHeaderCells[1], boldStyle) {
		t.Fatalf("coloured column headings = %q, want pane-divider style, not bold", columnHeaderCells)
	}

	left, held, wait := leaseBodyPanes(t, model, false)
	// The left pane sorts held leases alphabetically and indents the holding
	// issue by four characters below each.
	wantLeft := []string{
		"a:lease", "    HELD BY org/repo#1",
		"z:lease", "    HELD BY org/repo#3",
	}
	for index, want := range wantLeft {
		if index >= len(left) {
			t.Fatalf("left pane has %d rows, need %d", len(left), len(wantLeft))
		}
		if !strings.Contains(left[index], want) {
			t.Fatalf("left pane row %d = %q, want %q", index, left[index], want)
		}
	}
	if !strings.HasPrefix(left[1], "    HELD BY org/repo#1") || !strings.HasPrefix(left[3], "    HELD BY org/repo#3") {
		t.Fatalf("left pane issue indentation = %q, %q", left[1], left[3])
	}

	// The right top pane orders holding issues like Workflows and lists only
	// HELD leases under each; the completed issue with no held lease is absent.
	wantHeld := []string{
		"org/repo#3", "HOLDS z:lease",
		"org/repo#1", "HOLDS a:lease",
	}
	for index, want := range wantHeld {
		if index >= len(held) {
			t.Fatalf("HELD pane has %d rows, need %d", len(held), len(wantHeld))
		}
		if !strings.Contains(held[index], want) {
			t.Fatalf("HELD row %d = %q, want %q", index, held[index], want)
		}
	}
	if !strings.HasPrefix(held[1], strings.Repeat(" ", locatorColumn)+"HOLDS z:lease") ||
		!strings.HasPrefix(held[3], strings.Repeat(" ", locatorColumn)+"HOLDS a:lease") {
		t.Fatalf("HELD leases = %q, %q, want HELD aligned beneath LOCATOR", held[1], held[3])
	}
	if strings.Contains(strings.Join(held[4:], " "), "org/repo#2") {
		t.Fatalf("HELD pane includes an issue with no held lease: %q", held[4:])
	}
	if len(wait) == 0 || !strings.Contains(wait[0], "no waiting leases") {
		t.Fatalf("WAIT pane = %q, want empty notice", wait)
	}
}

func TestLeasesViewHeldPaneShowsLeaseHoldDuration(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	longAgo := now.Add(-(23*time.Hour + 12*time.Minute + 12*time.Second)).Format(time.RFC3339)
	older := now.Add(-(123*time.Hour + 2*time.Minute + 3*time.Second)).Format(time.RFC3339)
	model := testModel()
	model.Rows = []Row{
		{Key: "repo-00000001", Issue: "org/repo#1", Verdict: "working",
			HeldLeases: []string{"a:lease"}, HeldLeaseAcquiredAt: longAgo},
		{Key: "repo-00000002", Issue: "org/repo#2", Verdict: "working",
			HeldLeases: []string{"b:lease"}},
		{Key: "repo-00000003", Issue: "org/repo#3", Verdict: "working",
			HeldLeases: []string{"c:lease"}, HeldLeaseAcquiredAt: "not-a-time"},
		{Key: "repo-00000004", Issue: "org/repo#4", Verdict: "working",
			HeldLeases: []string{"d:lease", "e:lease"}, HeldLeaseAcquiredAt: older},
	}
	model.key("ctrl-l")
	left, held, _ := leaseBodyPanesAtHeight(t, model, now, false, 34)
	if len(held) < 9 {
		t.Fatalf("HELD pane = %q, want four issue blocks and both held leases", held)
	}
	// The issue names and lease locators begin in the LOCATOR column after the
	// fixed-width DURATION column and its two-column gap.
	const locatorColumn = leaseDurationWidth + len(leaseHeldColumnGap)
	if !strings.HasPrefix(held[2], strings.Repeat(" ", locatorColumn)+"org/repo#2") {
		t.Fatalf("HELD issue line = %q, want LOCATOR column aligned", held[2])
	}
	durationOne, durationTwo := held[0][:leaseDurationWidth], held[6][:leaseDurationWidth]
	if durationOne != " 23h 12m 12s" || durationTwo != "123h 02m 03s" {
		t.Fatalf("DURATION cells = %q, %q, want fixed-width aligned durations", durationOne, durationTwo)
	}
	for _, marker := range []string{"h", "m", "s"} {
		if strings.Index(durationOne, marker) != strings.Index(durationTwo, marker) {
			t.Fatalf("%s alignment: %q vs %q", marker, durationOne, durationTwo)
		}
	}
	allHeld := strings.Join(held, "\n")
	if strings.Count(allHeld, "23h 12m 12s") != 1 || strings.Count(allHeld, "123h 02m 03s") != 1 {
		t.Fatalf("HELD pane = %q, want each issue duration displayed once", held)
	}
	// Every nested HELD lease line leaves the duration cell empty; the duration
	// belongs once on the issue's locator line.
	for _, index := range []int{1, 7, 8} {
		if strings.TrimSpace(held[index][:leaseDurationWidth]) != "" {
			t.Fatalf("HELD lease line = %q, want blank duration cell", held[index])
		}
	}
	if !strings.Contains(held[1], "a:lease") || !strings.Contains(held[7], "d:lease") || !strings.Contains(held[8], "e:lease") {
		t.Fatalf("HELD lease lines = %q, %q, %q, want locators", held[1], held[7], held[8])
	}
	// Missing and unreadable acquisition instants leave the fixed duration cell
	// blank rather than inventing a duration.
	for _, row := range []string{held[2], held[3], held[4], held[5]} {
		if strings.TrimSpace(row[:leaseDurationWidth]) != "" {
			t.Fatalf("HELD line = %q, want blank duration cell", row)
		}
	}
	if !strings.Contains(left[1], "    HELD BY org/repo#1") || strings.Contains(strings.Join(left, "\n"), "23h") {
		t.Fatalf("left pane = %q, duration belongs in the top-right HELD pane only", left)
	}
}

func TestLeasesViewTabsFocusAndSwitch(t *testing.T) {
	model := leaseViewModel()
	model.key("ctrl-l")
	if model.activeTabIndex() != 2 {
		t.Fatalf("active tab = %d, want Leases", model.activeTabIndex())
	}
	model.key("tab")
	if model.Focus != FocusLeaseHeld {
		t.Fatalf("Tab from lease list moved to focus %d, want HELD pane", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→wait") {
		t.Fatalf("HELD hint = %q", model.hintBar())
	}
	model.key("tab")
	if model.Focus != FocusLeaseWait {
		t.Fatalf("Tab from HELD moved to focus %d, want WAIT pane", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→tabs") {
		t.Fatalf("WAIT hint = %q", model.hintBar())
	}
	model.key("left")
	if model.Focus != FocusLeaseList {
		t.Fatalf("left arrow moved to focus %d, want lease list", model.Focus)
	}
	model.key("right")
	if model.Focus != FocusLeaseHeld {
		t.Fatalf("right arrow moved to focus %d, want HELD pane", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusLeaseWait {
		t.Fatalf("Tab from HELD moved to focus %d, want WAIT pane", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusTabs {
		t.Fatalf("Tab from WAIT moved to focus %d, want tabs", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→leases") {
		t.Fatalf("tab-layer hint = %q", model.hintBar())
	}
	model.key("back-tab")
	if model.Focus != FocusLeaseWait {
		t.Fatalf("Shift-Tab from tabs moved to focus %d, want WAIT pane", model.Focus)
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
	left, _, _ := leaseBodyPanes(t, model, false)
	if !strings.Contains(left[2], "[z:lease") {
		t.Fatalf("left pane selection did not move to last lease: %q", left)
	}
	model.key("right")
	model.key("down")
	_, held, _ := leaseBodyPanes(t, model, false)
	if !strings.Contains(held[2], "[org/repo#1]") {
		t.Fatalf("HELD pane selection did not move to second issue: %q", held)
	}
	model.key("home")
	_, held, _ = leaseBodyPanes(t, model, false)
	if !strings.Contains(held[0], "[org/repo#3]") {
		t.Fatalf("Home did not select first HELD issue: %q", held)
	}
}

func TestLeasesViewHighlightsLeaseHoldingIssuesInGreen(t *testing.T) {
	model := leaseViewModel()
	model.Rows = append(model.Rows, Row{Key: "repo-00000004", Issue: "org/repo#4", Verdict: "working", HeldLeases: []string{"b:lease"}})
	model.key("ctrl-l")
	model.key("right")
	model.key("end")
	_, held, _ := leaseBodyPanes(t, model, true)
	// #4 is selected with the cursor; #3 and #1 are unselected and green. The
	// nested HELD lease lines stay default.
	if !strings.Contains(held[0], greenStyle) || !strings.Contains(held[0], "org/repo#3") {
		t.Fatalf("lease-holding issue #3 = %q, want green", held[0])
	}
	for _, index := range []int{1, 3} {
		if strings.Contains(held[index], greenStyle) {
			t.Fatalf("nested lease line %d = %q, want default colour", index, held[index])
		}
	}
	if !strings.Contains(held[2], greenStyle) || !strings.Contains(held[2], "org/repo#1") {
		t.Fatalf("lease-holding issue #1 = %q, want green", held[2])
	}
	if strings.Contains(held[4], greenStyle) || !strings.Contains(held[4], selectStyle) {
		t.Fatalf("selected issue #4 = %q, want cursor style, not green", held[4])
	}
}

func TestLeasesViewSplitsHeldAndWaitPanesWithCyanWaitingIssues(t *testing.T) {
	model := leaseViewModel()
	model.Rows = []Row{
		{Key: "repo-00000005", Issue: "org/repo#5", Verdict: "lease-pending",
			HeldLeases: []string{"h:lease"}, WaitingLeases: []string{"w:z", "w:a"}, WaitersAhead: leaseAhead(0)},
		{Key: "repo-00000006", Issue: "org/repo#6", Verdict: "lease-pending",
			WaitingLeases: []string{"w:c"}, WaitersAhead: leaseAhead(1)},
		{Key: "repo-00000007", Issue: "org/repo#7", Verdict: "working"},
		{Key: "repo-00000008", Issue: "org/repo#8", Verdict: "working",
			HeldLeases: []string{"k:lease"}},
		{Key: "repo-00000009", Issue: "org/repo#9", Verdict: "lease-pending",
			WaitingLeases: []string{"w:d"}, WaitersAhead: leaseAhead(2)},
	}
	model.key("ctrl-l")
	model.key("right")
	model.key("end")
	model.key("tab")
	model.key("end")
	_, held, wait := leaseBodyPanes(t, model, true)
	wantHeld := []string{
		"org/repo#5",
		"HOLDS h:lease",
		"org/repo#8",
		"HOLDS k:lease",
	}
	for index, want := range wantHeld {
		if index >= len(held) || !strings.Contains(held[index], want) {
			t.Fatalf("HELD row %d = %q, want %q", index, held[index], want)
		}
	}
	wantWait := []string{
		leaseWaitRow("0", strings.Repeat(" ", leaseDurationWidth), "org/repo#5"),
		leaseWaitRow("", strings.Repeat(" ", leaseDurationWidth), "AWAITS w:a"),
		leaseWaitRow("", strings.Repeat(" ", leaseDurationWidth), "AWAITS w:z"),
		leaseWaitRow("1", strings.Repeat(" ", leaseDurationWidth), "org/repo#6"),
		leaseWaitRow("", strings.Repeat(" ", leaseDurationWidth), "AWAITS w:c"),
		leaseWaitRow("2", strings.Repeat(" ", leaseDurationWidth), "[org/repo#9]"),
		leaseWaitRow("", strings.Repeat(" ", leaseDurationWidth), "AWAITS w:d"),
	}
	for index, want := range wantWait {
		if index >= len(wait) || !strings.Contains(wait[index], want) {
			t.Fatalf("WAIT row %d = %q, want %q", index, wait[index], want)
		}
	}
	// Issue #5 both holds and waits, so it is cyan in both panes; the selected
	// issue in each pane keeps its cursor style. Nested lease lines stay default.
	if !strings.Contains(held[0], cyanStyle) || strings.Contains(held[0], greenStyle) {
		t.Fatalf("dual HELD/WAIT issue #5 = %q, want cyan", held[0])
	}
	if !strings.Contains(held[1], "HOLDS h:lease") || strings.Contains(held[1], cyanStyle) || strings.Contains(held[1], greenStyle) {
		t.Fatalf("nested HELD line = %q, want default colour", held[1])
	}
	if !strings.Contains(held[2], selectionStyle) {
		t.Fatalf("selected HELD issue #8 = %q, want selection style", held[2])
	}
	if !strings.Contains(wait[0], cyanStyle) {
		t.Fatalf("waiting issue #5 = %q, want cyan", wait[0])
	}
	for _, index := range []int{1, 2, 4} {
		if strings.Contains(wait[index], cyanStyle) {
			t.Fatalf("nested WAIT line %d = %q, want default colour", index, wait[index])
		}
	}
	if !strings.Contains(wait[3], cyanStyle) {
		t.Fatalf("waiting-only issue #6 = %q, want cyan", wait[3])
	}
	if strings.Contains(wait[5], cyanStyle) || !strings.Contains(wait[5], selectStyle) {
		t.Fatalf("selected WAIT issue #9 = %q, want cursor style, not cyan", wait[5])
	}

	// Colour never leaks into plain output.
	plainLeft, plainHeld, plainWait := leaseBodyPanes(t, model, false)
	if strings.Contains(strings.Join(append(append(plainLeft, plainHeld...), plainWait...), " "), "\x1b[") {
		t.Fatal("plain Leases panes carry an escape sequence")
	}
	if !strings.Contains(strings.Join(plainHeld, " "), "HOLDS h:lease") || strings.Contains(strings.Join(plainHeld, " "), "AWAITS w:") {
		t.Fatalf("plain HELD pane mixed lease kinds: %q", plainHeld)
	}
	if !strings.Contains(strings.Join(plainWait, " "), "AWAITS w:a") || strings.Contains(strings.Join(plainWait, " "), "HOLDS h:lease") {
		t.Fatalf("plain WAIT pane mixed lease kinds: %q", plainWait)
	}
}

func TestLeasesViewRightPaneHasHorizontalPaneDivider(t *testing.T) {
	model := leaseViewModel()
	model.key("ctrl-l")
	width := 160
	left, right := leasePaneWidths(width)

	plain := split(model.Render(width, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	found := false
	for index := HeaderBandRows + 1; index < len(plain)-1; index++ {
		row := plain[index]
		cells := strings.SplitN(row, " | ", 2)
		if len(cells) != 2 {
			t.Fatalf("leases body row lacks divider: %q", row)
		}
		if !strings.Contains(cells[1], "WAIT LEASES") {
			continue
		}
		found = true
		if !strings.HasPrefix(cells[1], "── WAIT LEASES ") || strings.Contains(cells[1], "AHEAD") {
			t.Fatalf("divider row = %q, want WAIT LEASES heading in the pane divider", cells[1])
		}
		if got := displayWidth(strings.TrimRight(cells[1], " ")); got != right {
			t.Fatalf("divider width = %d, want right pane width %d: %q", got, right, cells[1])
		}
		if strings.TrimSpace(cells[1]) == "WAIT LEASES" {
			t.Fatal("divider row lacks horizontal rule characters")
		}
		if index+1 >= len(plain)-1 {
			t.Fatal("WAIT divider lacks a following column-header row")
		}
		nextCells := strings.SplitN(plain[index+1], " | ", 2)
		if len(nextCells) != 2 ||
			!strings.HasPrefix(strings.TrimRight(nextCells[1], " "), "AHEAD  DURATION      LOCATOR") {
			t.Fatalf("WAIT column headings = %q, want AHEAD DURATION LOCATOR", nextCells)
		}
	}
	if !found {
		t.Fatal("leases right pane lacks the WAIT LEASES horizontal divider")
	}

	coloured := split(model.Render(width, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	found = false
	for index := HeaderBandRows + 1; index < len(coloured)-1; index++ {
		row := coloured[index]
		cells := splitPaneCells(row, 2)
		if len(cells) != 2 {
			t.Fatalf("coloured leases body row lacks divider: %q", row)
		}
		if !strings.Contains(textwidth.StripANSI(cells[1]), "WAIT LEASES") {
			continue
		}
		found = true
		if !strings.HasPrefix(cells[1], titleBarStyle) {
			t.Fatalf("divider row = %q, want title-bar style like the Workflows middle pane", cells[1])
		}
		if got := displayWidth(textwidth.StripANSI(cells[1])); got != right {
			t.Fatalf("coloured divider width = %d, want right pane width %d", got, right)
		}
		nextCells := splitPaneCells(coloured[index+1], 2)
		if len(nextCells) != 2 || !strings.HasPrefix(nextCells[1], titleBarStyle) ||
			strings.Contains(nextCells[1], boldStyle) ||
			!strings.HasPrefix(strings.TrimRight(textwidth.StripANSI(nextCells[1]), " "), "AHEAD  DURATION      LOCATOR") {
			t.Fatalf("coloured WAIT column headings = %q, want pane-divider style, not bold", nextCells)
		}
	}
	if !found {
		t.Fatal("coloured leases right pane lacks the WAIT LEASES horizontal divider")
	}
	if left <= 0 {
		t.Fatalf("left pane width = %d", left)
	}
}

func TestLeasesViewWaitTableShowsDashWithoutRecordedQueueTicket(t *testing.T) {
	model := leaseViewModel()
	model.Rows = []Row{
		{Key: "repo-00000010", Issue: "org/repo#10", Verdict: "lease-pending",
			WaitingLeases: []string{"w:e"}},
	}
	model.key("ctrl-l")
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(rows, "\n")
	if !strings.Contains(joined, "── WAIT LEASES ") || strings.Contains(joined, "── WAIT LEASES  AHEAD") ||
		!strings.Contains(joined, "AHEAD  DURATION      LOCATOR") {
		t.Fatalf("WAIT pane lacks divider heading and column title row: %q", rows)
	}
	_, _, wait := leaseBodyPanes(t, model, false)
	if len(wait) < 2 {
		t.Fatalf("WAIT pane = %q, want request and lease", wait)
	}
	wantDashPrefix := "    -" + strings.Repeat(" ", leaseWaitLocatorColumn-leaseAheadWidth) + "[org/repo#10]"
	if !strings.HasPrefix(wait[0], wantDashPrefix) {
		t.Fatalf("WAIT request row = %q, want dash ahead count and aligned locator %q", wait[0], wantDashPrefix)
	}
	if !strings.HasPrefix(wait[1], strings.Repeat(" ", leaseWaitLocatorColumn)+"AWAITS w:e") {
		t.Fatalf("WAIT lease row = %q, want w:e aligned beneath LOCATOR", wait[1])
	}
}

func TestLeasesViewWaitPaneShowsDurationAndAlignsWait(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	sinceOne := now.Add(-(23*time.Hour + 12*time.Minute + 12*time.Second)).Format(time.RFC3339)
	sinceTwo := now.Add(-(123*time.Hour + 2*time.Minute + 3*time.Second)).Format(time.RFC3339)
	model := testModel()
	model.Rows = []Row{
		{Key: "repo-00000001", Issue: "org/repo#1", Verdict: "lease-pending",
			WaitingLeases: []string{"w:a", "w:b"}, WaitersAhead: leaseAhead(1), WaitingLeaseSince: sinceOne},
		{Key: "repo-00000002", Issue: "org/repo#2", Verdict: "lease-pending",
			WaitingLeases: []string{"w:c"}, WaitingLeaseSince: sinceTwo},
		{Key: "repo-00000003", Issue: "org/repo#3", Verdict: "lease-pending",
			WaitingLeases: []string{"w:d"}, WaitersAhead: leaseAhead(0), WaitingLeaseSince: "not-a-time"},
	}
	model.key("ctrl-l")
	model.key("right")
	model.key("tab")
	model.key("down")
	_, _, wait := leaseBodyPanesAtHeight(t, model, now, false, 34)
	if len(wait) < 7 {
		t.Fatalf("WAIT pane = %q, want three issue blocks and four waiting leases", wait)
	}
	if !strings.HasPrefix(wait[0][leaseWaitLocatorColumn:], "org/repo#2") {
		t.Fatalf("WAIT issue line = %q, want longest wait first and LOCATOR column aligned", wait[0])
	}
	durationLongest := wait[0][leaseWaitDurationColumn : leaseWaitDurationColumn+leaseDurationWidth]
	durationSecond := wait[2][leaseWaitDurationColumn : leaseWaitDurationColumn+leaseDurationWidth]
	if durationLongest != "123h 02m 03s" || durationSecond != " 23h 12m 12s" {
		t.Fatalf("WAIT DURATION cells = %q, %q, want fixed-width aligned durations", durationLongest, durationSecond)
	}
	for _, marker := range []string{"h", "m", "s"} {
		if strings.Index(durationLongest, marker) != strings.Index(durationSecond, marker) {
			t.Fatalf("WAIT %s alignment: %q vs %q", marker, durationLongest, durationSecond)
		}
	}
	allWait := strings.Join(wait, "\n")
	if strings.Count(allWait, "23h 12m 12s") != 1 || strings.Count(allWait, "123h 02m 03s") != 1 {
		t.Fatalf("WAIT pane = %q, want each issue duration displayed once", wait)
	}
	for _, index := range []int{1, 3, 4, 6} {
		line := wait[index]
		if strings.TrimSpace(line[leaseWaitDurationColumn:leaseWaitDurationColumn+leaseDurationWidth]) != "" {
			t.Fatalf("WAIT lease line = %q, want blank duration cell", line)
		}
		if !strings.HasPrefix(line, strings.Repeat(" ", leaseWaitLocatorColumn)+"AWAITS ") {
			t.Fatalf("WAIT lease line = %q, want AWAITS aligned beneath LOCATOR", line)
		}
	}
	if strings.TrimSpace(wait[5][leaseWaitDurationColumn:leaseWaitDurationColumn+leaseDurationWidth]) != "" {
		t.Fatalf("WAIT issue line with invalid since = %q, want blank duration cell", wait[5])
	}
}

func TestLeasesViewWaitPaneOrdersLongestWaitFirst(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	since := func(hours int) string {
		return now.Add(-time.Duration(hours) * time.Hour).Format(time.RFC3339)
	}
	model := testModel()
	model.Rows = []Row{
		{Key: "repo-00000001", Issue: "org/repo#1", Verdict: "lease-pending",
			WaitingLeases: []string{"w:1"}, WaitersAhead: leaseAhead(0), WaitingLeaseSince: since(5)},
		{Key: "repo-00000002", Issue: "org/repo#2", Verdict: "lease-pending",
			WaitingLeases: []string{"w:2"}, WaitersAhead: leaseAhead(1), WaitingLeaseSince: since(1)},
		{Key: "repo-00000003", Issue: "org/repo#3", Verdict: "lease-pending",
			WaitingLeases: []string{"w:3"}, WaitersAhead: leaseAhead(2)},
		{Key: "repo-00000004", Issue: "org/repo#4", Verdict: "lease-pending",
			WaitingLeases: []string{"w:4"}, WaitersAhead: leaseAhead(3), WaitingLeaseSince: since(23)},
		{Key: "repo-00000005", Issue: "org/repo#5", Verdict: "lease-pending",
			WaitingLeases: []string{"w:5"}, WaitersAhead: leaseAhead(4), WaitingLeaseSince: since(123)},
		{Key: "repo-00000006", Issue: "org/repo#6", Verdict: "lease-pending",
			WaitingLeases: []string{"w:6"}, WaitersAhead: leaseAhead(5), WaitingLeaseSince: "not-a-time"},
	}
	model.key("ctrl-l")
	_, _, wait := leaseBodyPanesAtHeight(t, model, now, false, 40)
	wantIssues := []string{"org/repo#5", "org/repo#4", "org/repo#1", "org/repo#2", "org/repo#3", "org/repo#6"}
	for index, want := range wantIssues {
		line := wait[index*2]
		if !strings.Contains(line, want) {
			t.Fatalf("WAIT panes row %d = %q, want issue %q in longest-wait-first order: %q", index, line, want, wait)
		}
	}
	// Selection navigation follows the displayed longest-wait-first order.
	model.key("right")
	model.key("tab")
	model.key("down")
	_, _, wait = leaseBodyPanesAtHeight(t, model, now, false, 40)
	if !strings.Contains(wait[2], "[org/repo#4]") {
		t.Fatalf("down from longest wait = %q, want second-longest issue selected", wait[2])
	}
}

func TestLeasesViewWaitTableHeadingStaysVisibleWhileScrolling(t *testing.T) {
	model := testModel()
	for index := 1; index <= 20; index++ {
		model.Rows = append(model.Rows, Row{
			Key:           fmt.Sprintf("repo-%08d", index),
			Issue:         fmt.Sprintf("org/repo#%d", index),
			Verdict:       "lease-pending",
			WaitingLeases: []string{"w:a", "w:b"},
			WaitersAhead:  leaseAhead(index - 1),
		})
	}
	model.key("ctrl-l")
	model.key("right")
	model.key("tab")
	model.key("end")
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(rows, "\n")
	if !strings.Contains(joined, "── WAIT LEASES ") ||
		!strings.Contains(joined, "AHEAD  DURATION      LOCATOR") {
		t.Fatalf("scrolled WAIT pane lost divider heading or column titles: %q", rows)
	}
	_, _, wait := leaseBodyPanes(t, model, false)
	if !strings.Contains(strings.Join(wait, "\n"), "org/repo#20") {
		t.Fatalf("scrolled WAIT pane = %q, selected last request absent", wait)
	}
}
