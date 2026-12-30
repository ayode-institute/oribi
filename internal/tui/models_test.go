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

func floatPointer(value float64) *float64 { return &value }

func modelUsageModel() *Model {
	model := testModel()
	// Deliberately out of order: the view sorts alphabetically by model name.
	model.Models = []ModelUsage{
		{
			Provider: "OpenRouter", Creator: "Anthropic", Model: "Sol 5.1", ModelID: "anthropic/sol-5.1",
			Effort:                "High",
			InputCostPerToken:     floatPointer(0.0000001),
			CachedCostPerToken:    floatPointer(0.00000001),
			OutputCostPerToken:    floatPointer(0.0000005),
			ReasoningCostPerToken: floatPointer(0.0000004),
			InputTokens:           892104, OutputTokens: 18649, CachedTokens: 795047,
			ReasoningTokens: 13648, ToolCalls: 46,
			CostUSD: floatPointer(0.029406), Instances: 1, UsageKnown: true,
			SelectionReason: "random",
			Issues: []ModelIssue{
				{Issue: "org/repo#9", Agent: "agent-qa", Step: "qa-1", Verdict: "working"},
			},
			Alternatives: []ModelAlternative{
				{Provider: "OpenRouter", Creator: "Anthropic", Model: "Sol 5.1", Effort: "High",
					InputCostPerToken: floatPointer(0.0000001), CachedCostPerToken: floatPointer(0.00000001),
					OutputCostPerToken: floatPointer(0.0000005), ReasoningCostPerToken: floatPointer(0.0000004),
					Selected: true, Reason: "random"},
			},
		},
		{
			Provider: "Vercel", Creator: "OpenAI", Model: "GPT-6 Luna", ModelID: "openai/gpt-6-luna",
			Effort:                "Medium",
			InputCostPerToken:     floatPointer(0.0000002),
			CachedCostPerToken:    floatPointer(0.00000002),
			OutputCostPerToken:    floatPointer(0.0000008),
			ReasoningCostPerToken: floatPointer(0.0000008),
			InputTokens:           100, OutputTokens: 20, CachedTokens: 10,
			ReasoningTokens: 5, ToolCalls: 2,
			CostUSD: floatPointer(1.5), CostEstimated: true, Instances: 2, UsageKnown: true,
			SelectionReason: "cost",
			Issues: []ModelIssue{
				{Issue: "org/repo#1", Agent: "agent-reviewer", Step: "reviewing-1", Verdict: "working"},
				{Issue: "org/repo#4", Agent: "agent-reviewer", Step: "reviewing-2", Verdict: "working"},
			},
			Alternatives: []ModelAlternative{
				{Provider: "Vercel", Creator: "OpenAI", Model: "GPT-6 Luna", Effort: "Medium",
					InputCostPerToken: floatPointer(0.0000002), CachedCostPerToken: floatPointer(0.00000002),
					OutputCostPerToken: floatPointer(0.0000008), ReasoningCostPerToken: floatPointer(0.0000008),
					Selected: true, Reason: "cost"},
				{Provider: "OpenRouter", Creator: "OpenAI", Model: "GPT-6 Luna", Effort: "Medium",
					InputCostPerToken: floatPointer(0.0000003), CachedCostPerToken: floatPointer(0.00000003),
					OutputCostPerToken: floatPointer(0.0000009), ReasoningCostPerToken: floatPointer(0.0000009),
					Selected: false, Reason: "not selected"},
			},
		},
	}
	return model
}

func modelBodyPanes(t *testing.T, model *Model, colour bool) (top, issues, alternatives []string) {
	t.Helper()
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), colour))
	body := rows[HeaderBandRows : len(rows)-1]
	issueIndex, alternativeIndex := -1, -1
	for index, row := range body {
		plain := textwidth.StripANSI(row)
		if strings.Contains(plain, "ISSUES ·") && issueIndex < 0 {
			issueIndex = index
		}
		if strings.Contains(plain, "ALTERNATIVES ·") && alternativeIndex < 0 {
			alternativeIndex = index
		}
	}
	if issueIndex < 0 || alternativeIndex < 0 || alternativeIndex <= issueIndex {
		t.Fatalf("Agents panes not found in body: %q", body)
	}
	return body[:issueIndex], body[issueIndex+1 : alternativeIndex], body[alternativeIndex+1:]
}

func TestModelMicroCentsFormatting(t *testing.T) {
	for _, tc := range []struct {
		value *float64
		want  string
	}{
		{nil, "-"},
		{floatPointer(0.0000001), "10.00"},
		{floatPointer(0.0000005), "50.00"},
		{floatPointer(0.00000001), "1.00"},
		{floatPointer(0.000000018), "1.80"},
		{floatPointer(0.00000375), "375.00"},
	} {
		if got := modelMicroCents(tc.value); got != tc.want {
			t.Errorf("modelMicroCents(%v) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestModelsViewCtrlAShowsAlphabeticalModelsAndFields(t *testing.T) {
	model := modelUsageModel()
	model.key("ctrl-a")
	if !model.ModelsOpen || model.Focus != FocusModels {
		t.Fatalf("ctrl-a: ModelsOpen=%t focus=%d", model.ModelsOpen, model.Focus)
	}
	if model.activeTabIndex() != 5 {
		t.Fatalf("active tab = %d, want Agents", model.activeTabIndex())
	}
	coloured := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(coloured[HeaderBandRows-2], "\x1b[4mA\x1b[24mgents") {
		t.Fatalf("tab row = %q, want underlined Agents accelerator", coloured[HeaderBandRows-2])
	}
	if !strings.Contains(textwidth.StripANSI(coloured[HeaderBandRows-1]), "PROVIDER") || !strings.Contains(coloured[HeaderBandRows-1], titleBarStyle) {
		t.Fatalf("title bar = %q, want styled column headings", coloured[HeaderBandRows-1])
	}
	if !strings.Contains(model.hintBar(), "agents · models · 2 in use") {
		t.Fatalf("agents hint = %q, want count", model.hintBar())
	}

	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	for _, row := range plain {
		if strings.Contains(row, "\x1b[") {
			t.Fatalf("plain Agents frame carries an escape: %q", row)
		}
	}
	headings := plain[HeaderBandRows-1]
	for _, want := range []string{
		"PROVIDER", "CREATOR", "MODEL", "EFFORT",
		"IN µ¢", "OUT µ¢", "CACHED µ¢", "REASON µ¢",
		"TOK IN", "TOK OUT", "TOK CACHED", "TOK REASON", "CALLS", "COST",
	} {
		if !strings.Contains(headings, want) {
			t.Fatalf("title bar headings = %q, missing %q", headings, want)
		}
	}

	top, issues, alternatives := modelBodyPanes(t, model, false)
	luna := top[0]
	for _, want := range []string{
		"GPT-6 Luna", "Vercel", "OpenAI", "Medium",
		"100", "10", "5", "2", "$1.50*",
	} {
		if !strings.Contains(luna, want) {
			t.Fatalf("Luna row = %q, missing %q", luna, want)
		}
	}
	if !strings.HasPrefix(luna, "[Vercel") {
		t.Fatalf("first model is not selected: %q", luna)
	}
	if !strings.HasPrefix(top[1], " OpenRouter") || !strings.Contains(top[1], "Sol 5.1") {
		t.Fatalf("second model row = %q", top[1])
	}
	if strings.Index(strings.Join(plain, "\n"), "GPT-6 Luna") > strings.Index(strings.Join(plain, "\n"), "Sol 5.1") {
		t.Fatal("models are not displayed in alphabetical order")
	}

	// Middle pane lists the selected agent's issues.
	joinedIssues := strings.Join(issues, "\n")
	for _, want := range []string{"org/repo#1", "org/repo#4"} {
		if !strings.Contains(joinedIssues, want) {
			t.Fatalf("issues pane = %q, missing %q", joinedIssues, want)
		}
	}

	// Bottom pane shows all alternatives with µ¢ pricing and selection reason.
	joinedAlternatives := strings.Join(alternatives, "\n")
	for _, want := range []string{
		"SELECTED", "WHY", "IN µ¢", "OUT µ¢", "CACHED µ¢", "REASON µ¢", "Vercel", "OpenRouter",
		"GPT-6 Luna", "Medium", "yes", "cost", "no", "not selected",
	} {
		if !strings.Contains(joinedAlternatives, want) {
			t.Fatalf("alternatives pane = %q, missing %q", joinedAlternatives, want)
		}
	}
	bodyJoined := strings.Join(plain, "\n")
	if !strings.Contains(bodyJoined, "ISSUES · Vercel · GPT-6 Luna · Medium · 2") ||
		!strings.Contains(bodyJoined, "ALTERNATIVES · Vercel · GPT-6 Luna · Medium · selected by cost") {
		t.Fatalf("pane headings missing:\n%s", bodyJoined)
	}
}

func TestModelsViewFocusNavigationAndSwitch(t *testing.T) {
	model := modelUsageModel()
	model.key("ctrl-a")
	if !model.ModelsOpen || model.Focus != FocusModels {
		t.Fatalf("ctrl-a: ModelsOpen=%t focus=%d", model.ModelsOpen, model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusModelIssues {
		t.Fatalf("Tab from models moved to focus %d, want issues", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→alternatives") {
		t.Fatalf("issues hint = %q", model.hintBar())
	}
	model.key("tab")
	if model.Focus != FocusModelAlternatives {
		t.Fatalf("Tab from issues moved to focus %d, want alternatives", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→tabs") {
		t.Fatalf("alternatives hint = %q", model.hintBar())
	}
	model.key("tab")
	if model.Focus != FocusTabs {
		t.Fatalf("Tab from alternatives moved to focus %d, want tabs", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→agents") {
		t.Fatalf("tab-layer hint = %q", model.hintBar())
	}
	model.key("back-tab")
	if model.Focus != FocusModelAlternatives {
		t.Fatalf("Shift-Tab from tabs moved to focus %d, want alternatives", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusModelIssues {
		t.Fatalf("Shift-Tab from alternatives moved to focus %d, want issues", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusModels {
		t.Fatalf("Shift-Tab from issues moved to focus %d, want models", model.Focus)
	}

	// Top selection drives the middle and bottom panes.
	model.key("down")
	if model.ModelSelected != 1 {
		t.Fatalf("Down selected %d, want second model", model.ModelSelected)
	}
	top, issues, alternatives := modelBodyPanes(t, model, false)
	if !strings.HasPrefix(top[0], " Vercel") || !strings.HasPrefix(top[1], "[OpenRouter") {
		t.Fatalf("top selection rows = %q / %q", top[0], top[1])
	}
	if !strings.Contains(strings.Join(issues, "\n"), "org/repo#9") || strings.Contains(strings.Join(issues, "\n"), "org/repo#1") {
		t.Fatalf("issues pane did not follow selection: %q", issues)
	}
	if !strings.Contains(strings.Join(alternatives, "\n"), "selected by random") &&
		!strings.Contains(strings.Join(top, "\n"), "Sol 5.1") {
		t.Fatalf("bottom pane did not follow selection: %q", alternatives)
	}
	if !strings.Contains(strings.Join(alternatives, "\n"), "random") {
		t.Fatalf("random reason missing: %q", alternatives)
	}

	model.key("home")
	if model.ModelSelected != 0 {
		t.Fatalf("Home selected %d, want first model", model.ModelSelected)
	}

	// Middle-pane selection moves independently.
	model.key("tab")
	if model.Focus != FocusModelIssues {
		t.Fatalf("focus = %d, want issues", model.Focus)
	}
	_, issues, _ = modelBodyPanes(t, model, false)
	if !strings.HasPrefix(issues[0], "[org/repo#1") {
		t.Fatalf("initial issue selection = %q", issues[0])
	}
	model.key("down")
	_, issues, _ = modelBodyPanes(t, model, false)
	if !strings.HasPrefix(issues[1], "[org/repo#4") {
		t.Fatalf("issue selection did not move: %q", issues)
	}

	// Bottom-pane selection moves independently.
	model.key("tab")
	if model.Focus != FocusModelAlternatives {
		t.Fatalf("focus = %d, want alternatives", model.Focus)
	}
	_, _, alternatives = modelBodyPanes(t, model, false)
	// The first bottom line is the column heading row; the first alternative is next.
	if !strings.HasPrefix(alternatives[1], "[Vercel") {
		t.Fatalf("initial alternative selection = %q", alternatives[1])
	}
	model.key("down")
	_, _, alternatives = modelBodyPanes(t, model, false)
	if !strings.HasPrefix(alternatives[2], "[OpenRouter") {
		t.Fatalf("alternative selection did not move: %q", alternatives)
	}

	model.key("ctrl-l")
	if !model.LeasesOpen || model.ModelsOpen {
		t.Fatalf("ctrl-l: LeasesOpen=%t ModelsOpen=%t", model.LeasesOpen, model.ModelsOpen)
	}
	model.key("ctrl-a")
	if !model.ModelsOpen || model.LeasesOpen {
		t.Fatalf("ctrl-a from Leases: ModelsOpen=%t LeasesOpen=%t", model.ModelsOpen, model.LeasesOpen)
	}
	model.key("escape")
	if model.ModelsOpen || model.Focus != FocusJobs {
		t.Fatalf("esc: ModelsOpen=%t focus=%d", model.ModelsOpen, model.Focus)
	}
	model.key("ctrl-a")
	model.key("ctrl-w")
	if model.ModelsOpen || model.Focus != FocusJobs {
		t.Fatalf("ctrl-w: ModelsOpen=%t focus=%d", model.ModelsOpen, model.Focus)
	}
}

func TestModelsViewKeepsRowsOnRefreshFailureAndShowsUnknownUsage(t *testing.T) {
	model := modelUsageModel()
	model.key("ctrl-a")
	model.applyModels(nil, "eland unavailable")
	if !strings.Contains(model.hintBar(), "eland unavailable") || len(model.Models) != 2 {
		t.Fatalf("failed refresh lost rows or error: rows=%d hint=%q", len(model.Models), model.hintBar())
	}
	if !strings.Contains(model.hintBar(), "agents · models · 2 in use · refresh failed: eland unavailable") {
		t.Fatalf("stale hint = %q", model.hintBar())
	}
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.Contains(plain[HeaderBandRows], "GPT-6 Luna") {
		t.Fatalf("stale Agents frame = %q, want previous rows", plain[HeaderBandRows])
	}

	unknown := ModelUsage{Provider: "Vercel", Creator: "OpenAI", Model: "Unknown Model", Effort: "High", Instances: 1, UsageKnown: false}
	model.applyModels([]ModelUsage{unknown}, "")
	if model.ModelsErr != "" {
		t.Fatalf("successful refresh kept error %q", model.ModelsErr)
	}
	plain = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	row := plain[HeaderBandRows]
	if !strings.Contains(row, "Unknown Model") {
		t.Fatalf("unknown usage row = %q", row)
	}
	dashes := 0
	for _, field := range strings.Fields(row) {
		if field == "-" {
			dashes++
		}
	}
	if dashes < 7 {
		t.Fatalf("unknown usage row = %q, want dashes for unavailable usage and prices", row)
	}
}

func TestModelsViewNumericColumnsRightAlignedAndSelectionDoesNotShift(t *testing.T) {
	model := modelUsageModel()
	model.key("ctrl-a")
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	header := plain[HeaderBandRows-1]
	selected := plain[HeaderBandRows]
	other := plain[HeaderBandRows+1]
	const width = 160
	for _, row := range []string{header, selected, other} {
		if got := displayWidth(row); got != width {
			t.Fatalf("row width = %d, want %d: %q", got, width, row)
		}
	}
	if selected[0] != '[' || selected[width-2] != ']' {
		t.Fatalf("selected row brackets = %q / %q, want reserved cells", selected[0], selected[width-2])
	}
	if other[0] != ' ' || other[width-2] != ' ' {
		t.Fatalf("unselected row reserved cells = %q / %q, want blanks", other[0], other[width-2])
	}
	provider, creator, modelWidth, effort, inCost, outCost, cachedCost, reasoningCost,
		tokenIn, tokenOut, tokenCached, reasoning, calls, cost := modelColumnWidths(width - 1)
	widths := []int{provider, creator, modelWidth, effort, inCost, outCost, cachedCost, reasoningCost,
		tokenIn, tokenOut, tokenCached, reasoning, calls, cost}
	// Content begins at index 1 in both the title bar and every row, so the
	// selection bracket cannot shift any column. Every numeric cell (columns
	// from IN µ¢ onward) is right justified.
	start := 1
	cells := map[int]string{}
	for column, columnWidth := range widths {
		end := start + columnWidth
		if end > width-2 {
			t.Fatalf("column %d end = %d exceeds content width", column, end)
		}
		if column >= 4 {
			for rowName, row := range map[string]string{"header": header, "selected": selected, "other": other} {
				runes := []rune(row)
				if end > len(runes) {
					t.Fatalf("%s row has %d columns, need %d", rowName, len(runes), end)
				}
				cell := string(runes[start:end])
				trimmed := strings.TrimSpace(cell)
				if trimmed == "" {
					t.Fatalf("%s column %d is blank: %q", rowName, column, cell)
				}
				if cell != textwidth.PadLeft(trimmed, columnWidth) {
					t.Fatalf("%s column %d = %q, want right justified in %d columns", rowName, column, cell, columnWidth)
				}
				if rowName == "selected" && column >= 4 && column <= 7 {
					cells[column] = trimmed
				}
			}
		}
		start = end + 1
	}
	if cells[4] != "20.00" || cells[5] != "80.00" || cells[6] != "2.00" || cells[7] != "80.00" {
		t.Fatalf("selected µ¢ prices = %v, want 20.00/80.00/2.00/80.00", cells)
	}
}
