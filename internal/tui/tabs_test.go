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

// The first character of each top-level tab is underlined as its Ctrl-W / Ctrl-E
// accelerator, and the no-colour frame keeps the label plain.
func TestTabsUnderlineTheAccelerator(t *testing.T) {
	model := testModel()
	coloured := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	row := coloured[HeaderBandRows-2]
	for _, want := range []string{"\x1b[4mW\x1b[24morkflows", "\x1b[4mE\x1b[24mscalations"} {
		if !strings.Contains(row, want) {
			t.Fatalf("tab row = %q, want underlined accelerator %q", row, want)
		}
	}
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if strings.Contains(plain[HeaderBandRows-2], "\x1b[") {
		t.Fatalf("plain tab row carries an escape: %q", plain[HeaderBandRows-2])
	}
	if !strings.Contains(plain[HeaderBandRows-2], "Workflows") || !strings.Contains(plain[HeaderBandRows-2], "Escalations") {
		t.Fatalf("plain tab row = %q, want both labels", plain[HeaderBandRows-2])
	}
}

// Ctrl-W and Ctrl-E switch the top-level tabs from any non-modal pane, and the
// cursor stays on the tab layer when it was there.
func TestCtrlTabsSwitchFromTheBoardAndEscalations(t *testing.T) {
	model := testModel()
	model.key("ctrl-e")
	if !model.QuestionsOpen || model.Focus != FocusQuestionList {
		t.Fatalf("ctrl-e from the board: QuestionsOpen=%t focus=%d", model.QuestionsOpen, model.Focus)
	}
	model.key("ctrl-w")
	if model.QuestionsOpen || model.Focus != FocusJobs {
		t.Fatalf("ctrl-w from Escalations: QuestionsOpen=%t focus=%d", model.QuestionsOpen, model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusTabs {
		t.Fatalf("focus = %d, want the tab layer", model.Focus)
	}
	model.key("ctrl-e")
	if !model.QuestionsOpen || model.Focus != FocusTabs {
		t.Fatalf("ctrl-e on the tab layer: QuestionsOpen=%t focus=%d", model.QuestionsOpen, model.Focus)
	}
	model.key("ctrl-w")
	if model.QuestionsOpen || model.Focus != FocusTabs {
		t.Fatalf("ctrl-w on the tab layer: QuestionsOpen=%t focus=%d", model.QuestionsOpen, model.Focus)
	}
}

func TestTabsRowSitsBelowStatsAndShowsBothScreens(t *testing.T) {
	model := testModel()
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	tabRow := rows[HeaderBandRows-2]
	if !strings.Contains(tabRow, "Workflows") || !strings.Contains(tabRow, "Escalations") {
		t.Fatalf("tab row = %q, want Workflows and Escalations", tabRow)
	}
	if got := displayWidth(tabRow); got != 160 {
		t.Fatalf("tab row width = %d, want 160", got)
	}
	if !strings.Contains(rows[HeaderBandRows-3], "Net") {
		t.Fatalf("row above tabs = %q, want the stats view", rows[HeaderBandRows-3])
	}
}

func TestTabsAreReachableByTabAndShiftTabAndSwitchByLeftRight(t *testing.T) {
	model := testModel()
	model.key("back-tab")
	if model.Focus != FocusTabs {
		t.Fatalf("focus = %d, want the tab layer", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "←/→ switch") {
		t.Fatalf("hint = %q, want tab navigation", model.hintBar())
	}
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[HeaderBandRows-2], selectStyle) || !strings.Contains(textwidth.StripANSI(rows[HeaderBandRows-2]), "Workflows") {
		t.Fatalf("focused tab row = %q, want the Workflows cursor", rows[HeaderBandRows-2])
	}
	model.key("right")
	if !model.QuestionsOpen || model.Focus != FocusTabs {
		t.Fatalf("right did not switch to Escalations: QuestionsOpen=%t focus=%d", model.QuestionsOpen, model.Focus)
	}
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[HeaderBandRows-2], selectStyle) || !strings.Contains(textwidth.StripANSI(rows[HeaderBandRows-2]), "Escalations") {
		t.Fatalf("focused tab row = %q, want the Escalations cursor", rows[HeaderBandRows-2])
	}
	model.key("left")
	if model.QuestionsOpen || model.Focus != FocusTabs {
		t.Fatalf("left did not switch to Workflows: QuestionsOpen=%t focus=%d", model.QuestionsOpen, model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusJobs {
		t.Fatalf("Tab from the tab layer moved to focus %d, want jobs", model.Focus)
	}
}

func TestEscalationsPanesCycleWithTabAndReturnToTheTabLayer(t *testing.T) {
	model := testModel()
	model.key("escalations")
	if !model.QuestionsOpen || model.Focus != FocusQuestionList {
		t.Fatalf("e opened QuestionsOpen=%t focus=%d, want the current list", model.QuestionsOpen, model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusQuestionHistory {
		t.Fatalf("Tab from the current list moved to focus %d, want history", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusQuestionDetail {
		t.Fatalf("Tab from history moved to focus %d, want detail", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusTabs {
		t.Fatalf("Tab from detail moved to focus %d, want tabs", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→current") {
		t.Fatalf("tab-layer hint = %q, want the Escalations legend", model.hintBar())
	}
	model.key("back-tab")
	if model.Focus != FocusQuestionDetail {
		t.Fatalf("Shift-Tab from the tab layer moved to focus %d, want detail", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusQuestionHistory {
		t.Fatalf("Shift-Tab from detail moved to focus %d, want history", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusQuestionList {
		t.Fatalf("Shift-Tab from history moved to focus %d, want current", model.Focus)
	}
	model.key("tab")
	model.key("tab")
	model.key("tab")
	model.key("left")
	if model.QuestionsOpen {
		t.Fatal("left on the tab layer did not switch to Workflows")
	}
	model.key("tab")
	if model.Focus != FocusJobs {
		t.Fatalf("Tab after switching to Workflows moved to focus %d, want jobs", model.Focus)
	}
}

// While the cursor is on the Escalations tab itself no body pane may draw an
// inverse-white cursor; only the active tab carries it.
func TestEscalationsTabFocusDrawsNoPaneCursor(t *testing.T) {
	model := testModel()
	model.Questions = questionModel().Questions
	model.key("escalations")
	model.key("tab")
	model.key("tab")
	model.key("tab")
	if model.Focus != FocusTabs || !model.QuestionsOpen {
		t.Fatalf("focus = %d QuestionsOpen=%t, want the Escalations tab", model.Focus, model.QuestionsOpen)
	}
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[HeaderBandRows-2], selectStyle) || !strings.Contains(textwidth.StripANSI(rows[HeaderBandRows-2]), "Escalations") {
		t.Fatalf("tab row = %q, want the Escalations cursor", rows[HeaderBandRows-2])
	}
	for index, row := range rows[HeaderBandRows:] {
		if strings.Contains(row, selectStyle) {
			t.Fatalf("body row %d drew an inverse cursor while the tab layer holds it: %q", index+HeaderBandRows+1, row)
		}
	}
}
