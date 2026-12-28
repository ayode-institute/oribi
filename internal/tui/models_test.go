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

func TestModelsViewCtrlMShowsAlphabeticalModelsAndFields(t *testing.T) {
	model := modelUsageModel()
	model.key("ctrl-m")
	if !model.ModelsOpen || model.Focus != FocusModels {
		t.Fatalf("ctrl-m: ModelsOpen=%t focus=%d", model.ModelsOpen, model.Focus)
	}
	if model.activeTabIndex() != 3 {
		t.Fatalf("active tab = %d, want Models", model.activeTabIndex())
	}
	coloured := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(coloured[HeaderBandRows-2], "\x1b[4mM\x1b[24models") {
		t.Fatalf("tab row = %q, want underlined Models accelerator", coloured[HeaderBandRows-2])
	}
	if !strings.Contains(textwidth.StripANSI(coloured[HeaderBandRows-1]), "MODELS") {
		t.Fatalf("title bar = %q, want MODELS", coloured[HeaderBandRows-1])
	}

	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	for _, row := range plain {
		if strings.Contains(row, "\x1b[") {
			t.Fatalf("plain Models frame carries an escape: %q", row)
		}
	}
	if !strings.Contains(plain[HeaderBandRows], "MODELS · 2 in use") {
		t.Fatalf("models title = %q", plain[HeaderBandRows])
	}
	headings := plain[HeaderBandRows+1]
	for _, want := range []string{"PROVIDER", "CREATOR", "MODEL", "EFFORT", "IN $/TOK", "OUT $/TOK", "CACHED $/TOK"} {
		if !strings.Contains(headings, want) {
			t.Fatalf("models headings = %q, missing %q", headings, want)
		}
	}

	luna := plain[HeaderBandRows+2]
	if !strings.Contains(luna, "GPT-6 Luna") || !strings.Contains(luna, "Vercel") || !strings.Contains(luna, "OpenAI") ||
		!strings.Contains(luna, "Medium") || !strings.Contains(luna, "$0.0000002") ||
		!strings.Contains(luna, "$0.0000008") || !strings.Contains(luna, "$0.00000002") {
		t.Fatalf("Luna identity row = %q", luna)
	}
	if !strings.HasPrefix(luna, "[Vercel") {
		t.Fatalf("first model is not selected: %q", luna)
	}
	lunaUsage := plain[HeaderBandRows+3]
	for _, want := range []string{
		"tokens in 100", "tokens out 20", "tokens cached 10",
		"reasoning 5", "calls 2", "total $1.5000*", "instances 2",
	} {
		if !strings.Contains(lunaUsage, want) {
			t.Fatalf("Luna usage row = %q, missing %q", lunaUsage, want)
		}
	}

	sol := plain[HeaderBandRows+4]
	if !strings.Contains(sol, "Sol 5.1") || !strings.Contains(sol, "OpenRouter") || !strings.Contains(sol, "Anthropic") ||
		!strings.Contains(sol, "High") || !strings.Contains(sol, "$0.0000001") ||
		!strings.Contains(sol, "$0.0000005") || !strings.Contains(sol, "$0.00000001") {
		t.Fatalf("Sol identity row = %q", sol)
	}
	solUsage := plain[HeaderBandRows+5]
	for _, want := range []string{
		"tokens in 892,104", "tokens out 18,649", "tokens cached 795,047",
		"reasoning 13,648", "calls 46", "total $0.0294", "instances 1",
	} {
		if !strings.Contains(solUsage, want) {
			t.Fatalf("Sol usage row = %q, missing %q", solUsage, want)
		}
	}
	if strings.Index(strings.Join(plain, "\n"), "GPT-6 Luna") > strings.Index(strings.Join(plain, "\n"), "Sol 5.1") {
		t.Fatal("models are not displayed in alphabetical order")
	}
}

func TestModelsViewFocusNavigationAndSwitch(t *testing.T) {
	model := modelUsageModel()
	model.key("ctrl-m")
	if !model.ModelsOpen || model.Focus != FocusModels {
		t.Fatalf("ctrl-m: ModelsOpen=%t focus=%d", model.ModelsOpen, model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusTabs {
		t.Fatalf("Tab from Models moved to focus %d, want tabs", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→models") {
		t.Fatalf("tab-layer hint = %q", model.hintBar())
	}
	model.key("back-tab")
	if model.Focus != FocusModels {
		t.Fatalf("Shift-Tab from tabs moved to focus %d, want Models", model.Focus)
	}
	model.key("down")
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.HasPrefix(plain[HeaderBandRows+4], "[OpenRouter") {
		t.Fatalf("Down did not select the second model: %q", plain[HeaderBandRows+4])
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
	model.key("ctrl-m")
	if !model.ModelsOpen || model.LeasesOpen {
		t.Fatalf("ctrl-m from Leases: ModelsOpen=%t LeasesOpen=%t", model.ModelsOpen, model.LeasesOpen)
	}
	model.key("escape")
	if model.ModelsOpen || model.Focus != FocusJobs {
		t.Fatalf("esc: ModelsOpen=%t focus=%d", model.ModelsOpen, model.Focus)
	}
	model.key("ctrl-m")
	model.key("ctrl-w")
	if model.ModelsOpen || model.Focus != FocusJobs {
		t.Fatalf("ctrl-w: ModelsOpen=%t focus=%d", model.ModelsOpen, model.Focus)
	}
}

func TestModelsViewKeepsRowsOnRefreshFailureAndShowsUnknownUsage(t *testing.T) {
	model := modelUsageModel()
	model.key("ctrl-m")
	model.applyModels(nil, "eland unavailable")
	if !strings.Contains(model.hintBar(), "eland unavailable") || len(model.Models) != 2 {
		t.Fatalf("failed refresh lost rows or error: rows=%d hint=%q", len(model.Models), model.hintBar())
	}
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.Contains(plain[HeaderBandRows], "refresh failed: eland unavailable") || !strings.Contains(plain[HeaderBandRows+2], "GPT-6 Luna") {
		t.Fatalf("stale Models frame = %q / %q", plain[HeaderBandRows], plain[HeaderBandRows+2])
	}

	unknown := ModelUsage{Provider: "Vercel", Creator: "OpenAI", Model: "Unknown Model", Effort: "High", Instances: 1, UsageKnown: false}
	model.applyModels([]ModelUsage{unknown}, "")
	if model.ModelsErr != "" {
		t.Fatalf("successful refresh kept error %q", model.ModelsErr)
	}
	plain = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	usage := plain[HeaderBandRows+3]
	for _, want := range []string{"tokens in -", "tokens out -", "tokens cached -", "total -", "instances 1"} {
		if !strings.Contains(usage, want) {
			t.Fatalf("unknown usage row = %q, missing %q", usage, want)
		}
	}
}
