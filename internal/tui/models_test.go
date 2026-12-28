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
			Effort:             "High",
			InputCostPerToken:  floatPointer(0.0000001),
			CachedCostPerToken: floatPointer(0.00000001),
			OutputCostPerToken: floatPointer(0.0000005),
			InputTokens:        892104, OutputTokens: 18649, CachedTokens: 795047,
			ReasoningTokens: 13648, ToolCalls: 46,
			CostUSD: floatPointer(0.029406), Instances: 1, UsageKnown: true,
		},
		{
			Provider: "Vercel", Creator: "OpenAI", Model: "GPT-6 Luna", ModelID: "openai/gpt-6-luna",
			Effort:             "Medium",
			InputCostPerToken:  floatPointer(0.0000002),
			CachedCostPerToken: floatPointer(0.00000002),
			OutputCostPerToken: floatPointer(0.0000008),
			InputTokens:        100, OutputTokens: 20, CachedTokens: 10,
			ReasoningTokens: 5, ToolCalls: 2,
			CostUSD: floatPointer(1.5), CostEstimated: true, Instances: 2, UsageKnown: true,
		},
	}
	return model
}

func TestModelsViewCtrlAShowsAlphabeticalModelsAndFields(t *testing.T) {
	model := modelUsageModel()
	model.key("ctrl-a")
	if !model.ModelsOpen || model.Focus != FocusModels {
		t.Fatalf("ctrl-a: ModelsOpen=%t focus=%d", model.ModelsOpen, model.Focus)
	}
	if model.activeTabIndex() != 3 {
		t.Fatalf("active tab = %d, want Agents", model.activeTabIndex())
	}
	coloured := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(coloured[HeaderBandRows-2], "\x1b[4mA\x1b[24mgents") {
		t.Fatalf("tab row = %q, want underlined Agents accelerator", coloured[HeaderBandRows-2])
	}
	if !strings.Contains(textwidth.StripANSI(coloured[HeaderBandRows-1]), "PROVIDER") || !strings.Contains(coloured[HeaderBandRows-1], titleBarStyle) {
		t.Fatalf("title bar = %q, want styled column headings", coloured[HeaderBandRows-1])
	}
	if !strings.Contains(model.hintBar(), "agents · 2 in use") {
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
		"IN $/TOK", "OUT $/TOK", "CACHED $/TOK",
		"TOK IN", "TOK OUT", "TOK CACHED", "REASON", "CALLS", "COST",
	} {
		if !strings.Contains(headings, want) {
			t.Fatalf("title bar headings = %q, missing %q", headings, want)
		}
	}

	luna := plain[HeaderBandRows]
	for _, want := range []string{
		"GPT-6 Luna", "Vercel", "OpenAI", "Medium",
		"$0.0000002", "$0.0000008", "$0.00000002",
		"100", "20", "10", "5", "2", "$1.50*",
	} {
		if !strings.Contains(luna, want) {
			t.Fatalf("Luna row = %q, missing %q", luna, want)
		}
	}
	if !strings.HasPrefix(luna, "[Vercel") {
		t.Fatalf("first model is not selected: %q", luna)
	}

	sol := plain[HeaderBandRows+1]
	for _, want := range []string{
		"Sol 5.1", "OpenRouter", "Anthropic", "High",
		"$0.0000001", "$0.0000005", "$0.00000001",
		"892.1K", "18.6K", "795K", "13.6K", "46", "$0.03",
	} {
		if !strings.Contains(sol, want) {
			t.Fatalf("Sol row = %q, missing %q", sol, want)
		}
	}
	if strings.Index(strings.Join(plain, "\n"), "GPT-6 Luna") > strings.Index(strings.Join(plain, "\n"), "Sol 5.1") {
		t.Fatal("models are not displayed in alphabetical order")
	}
}

func TestModelsViewFocusNavigationAndSwitch(t *testing.T) {
	model := modelUsageModel()
	model.key("ctrl-a")
	if !model.ModelsOpen || model.Focus != FocusModels {
		t.Fatalf("ctrl-a: ModelsOpen=%t focus=%d", model.ModelsOpen, model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusTabs {
		t.Fatalf("Tab from Agents moved to focus %d, want tabs", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→agents") {
		t.Fatalf("tab-layer hint = %q", model.hintBar())
	}
	model.key("back-tab")
	if model.Focus != FocusModels {
		t.Fatalf("Shift-Tab from tabs moved to focus %d, want Agents", model.Focus)
	}
	model.key("down")
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.HasPrefix(plain[HeaderBandRows+1], "[OpenRouter") {
		t.Fatalf("Down did not select the second model: %q", plain[HeaderBandRows+1])
	}
	model.key("end")
	if model.ModelSelected != 1 {
		t.Fatalf("End selected %d, want last model", model.ModelSelected)
	}
	model.key("home")
	if model.ModelSelected != 0 {
		t.Fatalf("Home selected %d, want first model", model.ModelSelected)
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
	if !strings.Contains(model.hintBar(), "agents · 2 in use · refresh failed: eland unavailable") {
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
	provider, creator, modelWidth, effort, inCost, outCost, cachedCost,
		tokenIn, tokenOut, tokenCached, reasoning, calls, cost := modelColumnWidths(width - 1)
	widths := []int{provider, creator, modelWidth, effort, inCost, outCost, cachedCost,
		tokenIn, tokenOut, tokenCached, reasoning, calls, cost}
	// Content begins at index 1 in both the title bar and every row, so the
	// selection bracket cannot shift any column. Every numeric cell (columns
	// from IN $/TOK onward) is right justified.
	start := 1
	for column, columnWidth := range widths {
		end := start + columnWidth
		if end > width-2 {
			t.Fatalf("column %d end = %d exceeds content width", column, end)
		}
		if column >= 4 {
			for rowName, row := range map[string]string{"header": header, "selected": selected, "other": other} {
				cell := row[start:end]
				trimmed := strings.TrimSpace(cell)
				if trimmed == "" {
					t.Fatalf("%s column %d is blank: %q", rowName, column, cell)
				}
				if cell != textwidth.PadLeft(trimmed, columnWidth) {
					t.Fatalf("%s column %d = %q, want right justified in %d columns", rowName, column, cell, columnWidth)
				}
			}
		}
		start = end + 1
	}
}
