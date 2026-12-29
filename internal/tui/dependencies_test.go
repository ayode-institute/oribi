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

func dependencyViewModel() *Model {
	model := testModel()
	model.Rows = []Row{
		{Key: "repo-00000003", Issue: "org/repo#3", Verdict: "suspended", SuspensionReason: "dependency",
			WorkflowStatus: "suspended", Dependency: &DependencyWait{DependsOn: "org/repo#10", WakeWhen: "delivered"}},
		{Key: "repo-00000001", Issue: "org/repo#1", Verdict: "suspended", SuspensionReason: "dependency",
			WorkflowStatus: "suspended", Dependency: &DependencyWait{DependsOn: "org/repo#9", WakeWhen: "terminal"}},
		{Key: "repo-00000002", Issue: "org/repo#2", Verdict: "working"},
		{Key: "repo-00000004", Issue: "org/repo#4", Verdict: "suspended", SuspensionReason: "dependency",
			WorkflowStatus: "suspended", Dependency: &DependencyWait{DependsOn: "org/repo#9", WakeWhen: "terminal"}},
	}
	return model
}

func dependencyBodyPanes(t *testing.T, model *Model, colour bool) (left, right []string) {
	t.Helper()
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), colour))
	for _, row := range rows[HeaderBandRows+2 : len(rows)-1] {
		var cells []string
		if colour {
			cells = splitPaneCells(row, 2)
		} else {
			cells = strings.SplitN(row, " | ", 2)
		}
		if len(cells) != 2 {
			t.Fatalf("dependencies body row lacks divider: %q", row)
		}
		left = append(left, strings.TrimRight(cells[0], " "))
		right = append(right, strings.TrimRight(cells[1], " "))
	}
	return left, right
}

func TestDependenciesViewCtrlDOpensAndShowsBothPanes(t *testing.T) {
	model := dependencyViewModel()
	model.key("ctrl-d")
	if !model.DependenciesOpen || model.QuestionsOpen || model.LeasesOpen || model.ModelsOpen {
		t.Fatalf("ctrl-d: DependenciesOpen=%t QuestionsOpen=%t LeasesOpen=%t ModelsOpen=%t",
			model.DependenciesOpen, model.QuestionsOpen, model.LeasesOpen, model.ModelsOpen)
	}
	if model.Focus != FocusDependencyList {
		t.Fatalf("focus = %d, want dependency list", model.Focus)
	}
	if model.activeTabIndex() != 3 {
		t.Fatalf("active tab = %d, want Dependencies", model.activeTabIndex())
	}
	coloured := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(coloured[HeaderBandRows-2], "\x1b[4mD\x1b[24mependencies") {
		t.Fatalf("tab row = %q, want underlined Dependencies accelerator", coloured[HeaderBandRows-2])
	}
	if !strings.Contains(textwidth.StripANSI(coloured[HeaderBandRows-1]), "DEPENDENCIES") {
		t.Fatalf("title bar = %q, want DEPENDENCIES", coloured[HeaderBandRows-1])
	}
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.Contains(plain[HeaderBandRows], "DEPENDENCIES · 2 targets · 3 issues") {
		t.Fatalf("dependencies title = %q", plain[HeaderBandRows])
	}
	headingCells := strings.SplitN(plain[HeaderBandRows+1], " | ", 2)
	if len(headingCells) != 2 || strings.TrimSpace(headingCells[0]) != "" || !strings.Contains(headingCells[1], "PARKED ISSUES") {
		t.Fatalf("dependencies heading = %q, want blank left pane and PARKED ISSUES", plain[HeaderBandRows+1])
	}

	left, right := dependencyBodyPanes(t, model, false)
	wantLeft := []string{
		"org/repo#10",
		"    org/repo#3",
		"org/repo#9",
		"    org/repo#1",
		"    org/repo#4",
	}
	for index, want := range wantLeft {
		if index >= len(left) || !strings.Contains(left[index], want) {
			t.Fatalf("left row %d = %q, want %q", index, left[index], want)
		}
	}
	wantRight := []string{
		"org/repo#3",
		"    DEPENDS ON org/repo#10",
		"    WAKE WHEN delivered",
		"org/repo#1",
		"    DEPENDS ON org/repo#9",
		"    WAKE WHEN terminal",
		"org/repo#4",
		"    DEPENDS ON org/repo#9",
		"    WAKE WHEN terminal",
	}
	for index, want := range wantRight {
		if index >= len(right) || !strings.Contains(right[index], want) {
			t.Fatalf("right row %d = %q, want %q", index, right[index], want)
		}
	}
	if strings.Contains(strings.Join(right, " "), "org/repo#2") {
		t.Fatalf("PARKED ISSUES includes a row with no dependency: %q", right)
	}
}

func TestDependenciesViewTabsFocusAndSwitch(t *testing.T) {
	model := dependencyViewModel()
	model.key("ctrl-d")
	model.key("tab")
	if model.Focus != FocusDependencyIssues {
		t.Fatalf("Tab from dependency list moved to focus %d, want parked issues", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→tabs") {
		t.Fatalf("issues hint = %q", model.hintBar())
	}
	model.key("tab")
	if model.Focus != FocusTabs {
		t.Fatalf("Tab from parked issues moved to focus %d, want tabs", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→dependencies") {
		t.Fatalf("tab-layer hint = %q", model.hintBar())
	}
	model.key("back-tab")
	if model.Focus != FocusDependencyIssues {
		t.Fatalf("Shift-Tab from tabs moved to focus %d, want parked issues", model.Focus)
	}
	model.key("left")
	if model.Focus != FocusDependencyList {
		t.Fatalf("left arrow moved to focus %d, want dependency list", model.Focus)
	}
	model.key("right")
	if model.Focus != FocusDependencyIssues {
		t.Fatalf("right arrow moved to focus %d, want parked issues", model.Focus)
	}
	model.key("ctrl-w")
	if model.DependenciesOpen || model.Focus != FocusJobs {
		t.Fatalf("ctrl-w: DependenciesOpen=%t focus=%d", model.DependenciesOpen, model.Focus)
	}
	model.key("ctrl-d")
	model.key("escape")
	if model.DependenciesOpen || model.Focus != FocusJobs {
		t.Fatalf("esc: DependenciesOpen=%t focus=%d", model.DependenciesOpen, model.Focus)
	}
}

func TestDependenciesViewCursorMovesWithinFocusedPane(t *testing.T) {
	model := dependencyViewModel()
	model.key("ctrl-d")
	model.key("end")
	left, _ := dependencyBodyPanes(t, model, false)
	if !strings.Contains(left[2], "[org/repo#9") {
		t.Fatalf("left pane selection did not move to last target: %q", left)
	}
	model.key("right")
	model.key("down")
	_, right := dependencyBodyPanes(t, model, false)
	if !strings.Contains(right[3], "[org/repo#1") {
		t.Fatalf("parked issues selection did not move to second issue: %q", right)
	}
	model.key("home")
	_, right = dependencyBodyPanes(t, model, false)
	if !strings.Contains(right[0], "[org/repo#3") {
		t.Fatalf("Home did not select first parked issue: %q", right)
	}
}

func TestDependenciesViewColoursParkedIssuesAndUnknownAttributes(t *testing.T) {
	model := dependencyViewModel()
	model.Rows = append(model.Rows, Row{
		Key: "repo-00000005", Issue: "org/repo#5", Verdict: "suspended",
		WorkflowStatus: "suspended", SuspensionReason: "dependency",
	})
	model.key("ctrl-d")
	model.key("right")
	model.key("down")
	_, right := dependencyBodyPanes(t, model, true)
	// The selected issue has cursor style; other parked issue lines are cyan.
	if !strings.Contains(right[3], selectStyle) {
		t.Fatalf("selected parked issue = %q, want cursor style", right[3])
	}
	if !strings.Contains(right[6], cyanStyle) {
		t.Fatalf("unselected parked issue = %q, want cyan", right[6])
	}
	if strings.Contains(right[4], cyanStyle) || strings.Contains(right[5], cyanStyle) {
		t.Fatalf("nested dependency lines = %q, want default colour", right[4:6])
	}
	plainLeft, plainRight := dependencyBodyPanes(t, model, false)
	if strings.Contains(strings.Join(append(plainLeft, plainRight...), " "), "\x1b[") {
		t.Fatal("plain Dependencies panes carry an escape sequence")
	}
	joined := strings.Join(plainRight, "\n")
	if !strings.Contains(joined, "org/repo#5") ||
		!strings.Contains(joined, "DEPENDS ON not recorded") ||
		!strings.Contains(joined, "WAKE WHEN not recorded") {
		t.Fatalf("missing dependency attributes were not reported honestly:\n%s", joined)
	}
}

func TestDependenciesViewEmptyPanes(t *testing.T) {
	model := testModel()
	model.key("ctrl-d")
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.Contains(plain[HeaderBandRows], "DEPENDENCIES · 0 targets · 0 issues") {
		t.Fatalf("empty dependencies title = %q", plain[HeaderBandRows])
	}
	left, right := dependencyBodyPanes(t, model, false)
	if len(left) == 0 || !strings.Contains(left[0], "no dependencies") {
		t.Fatalf("empty left pane = %q", left)
	}
	if len(right) == 0 || !strings.Contains(right[0], "no parked issues") {
		t.Fatalf("empty right pane = %q", right)
	}
}
