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

	"github.com/ayode-institute/oribi/internal/render"
	"github.com/ayode-institute/oribi/internal/textwidth"
)

func serverLimitsTestView() render.ServerLimitsView {
	return render.ServerLimitsView{
		Present:    true,
		Enabled:    true,
		ConfigPath: "/home/operator/.config/server-limits.json",
		Version:    1,
		Host: render.ServerLimitsHost{
			Cgroup: render.ServerLimitsCgroup{
				MemoryHigh: "40G", MemoryMax: "48G", MemorySwapMax: "8G",
			},
			MinAvailableMemory: "12G",
		},
		WorkloadCGroups: []render.ServerLimitsWorkloadCGroup{
			{Name: "builder", ServerLimitsCgroup: render.ServerLimitsCgroup{
				MemoryHigh: "8G", MemoryMax: "12G", MemorySwapMax: "2G",
				CPUQuotaPercent: 400, TasksMax: 512,
			}},
			{Name: "default", ServerLimitsCgroup: render.ServerLimitsCgroup{
				MemoryHigh: "5G", MemoryMax: "7G", MemorySwapMax: "1G",
				CPUQuotaPercent: 400, TasksMax: 512,
			}},
		},
		Concurrency: render.ServerLimitsConcurrency{
			MaxActiveRoutes: 8,
			LimitGroups: []render.ServerLimitsConcurrencyLimitGroup{
				{Name: "compute", MaxActive: 4},
				{Name: "standard", MaxActive: 8},
			},
		},
		HostSlice:       "eland.slice",
		HostScopeActive: true,
	}
}

func systemFrame(model *Model, width, height int, colour bool) []string {
	return split(model.Render(width, height, sampleStats(), &hostSampler{}, time.Now(), colour))
}

func TestSystemViewCtrlSOpensAndShowsConfiguredLimits(t *testing.T) {
	model := testModel()
	model.key("ctrl-s")
	if !model.SystemOpen || model.Focus != FocusSystem {
		t.Fatalf("ctrl-s: SystemOpen=%t focus=%d", model.SystemOpen, model.Focus)
	}
	if model.activeTabIndex() != 7 {
		t.Fatalf("active tab = %d, want System", model.activeTabIndex())
	}
	if !strings.Contains(model.hintBar(), "system · limits |") {
		t.Fatalf("hint while on system = %q, want system legend", model.hintBar())
	}

	coloured := systemFrame(model, 160, 30, true)
	if !strings.Contains(coloured[HeaderBandRows-2], "\x1b[4mS\x1b[24mystem") {
		t.Fatalf("tab row = %q, want underlined System accelerator", coloured[HeaderBandRows-2])
	}
	if !strings.Contains(textwidth.StripANSI(coloured[HeaderBandRows-1]), "SYSTEM · SERVER LIMITS") ||
		!strings.Contains(coloured[HeaderBandRows-1], titleBarStyle) {
		t.Fatalf("title bar = %q, want styled SYSTEM heading", coloured[HeaderBandRows-1])
	}
	plain := systemFrame(model, 160, 30, false)
	if !strings.Contains(strings.Join(plain, "\n"), "server limits not read") {
		t.Fatalf("unloaded frame missing notice:\n%s", strings.Join(plain, "\n"))
	}
	model.SystemPending = true
	plain = systemFrame(model, 160, 30, false)
	if !strings.Contains(strings.Join(plain, "\n"), "reading server limits…") {
		t.Fatalf("pending frame missing notice:\n%s", strings.Join(plain, "\n"))
	}

	model.applySystem(serverLimitsTestView(), "")
	if model.SystemPending || model.SystemErr != "" || !model.SystemLoaded {
		t.Fatalf("apply: pending=%t err=%q loaded=%t", model.SystemPending, model.SystemErr, model.SystemLoaded)
	}
	if !strings.Contains(model.hintBar(), "system · limits · enabled") {
		t.Fatalf("loaded hint = %q", model.hintBar())
	}
	for _, row := range systemFrame(model, 160, 40, false) {
		if strings.Contains(row, "\x1b[") {
			t.Fatalf("plain System frame carries an escape: %q", row)
		}
	}
	plain = systemFrame(model, 160, 40, false)
	body := strings.Join(plain[HeaderBandRows:len(plain)-1], "\n")
	for _, want := range []string{
		"Server limits   enabled",
		"Config file     /home/operator/.config/server-limits.json",
		"Version         1",
		"Host slice      eland.slice · active",
		"Memory reserve  12G free memory required before new launches",
		"CGROUP LIMITS",
		"CONCURRENCY",
		"Active route cap    8 active routes",
		"CONCURRENCY LIMIT GROUPS",
		"GROUP            MAX ACTIVE",
		"compute          4",
		"standard         8",
		"Memory high is the reclaim threshold; memory max is the hard cap; swap max is the swap allowance.",
		fmt.Sprintf("CPU percentages use all %d server CPUs as 100%%; CPU quota shows its server share and configured cores.", cpuCount()),
		"Tasks is the task ceiling.",
		"Cgroup profiles are selected by each machine state's workloadCGroup declaration.",
		"Concurrency limit groups count active launches by each state's concurrencyLimitGroup declaration.",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("System body missing %q:\n%s", want, body)
		}
	}

	var headerRow, hostRow, builderRow, defaultRow string
	for _, row := range strings.Split(body, "\n") {
		trimmed := strings.TrimRight(row, " ")
		switch {
		case strings.HasPrefix(trimmed, "PROFILE"):
			headerRow = trimmed
		case strings.HasPrefix(trimmed, "host slice"):
			hostRow = trimmed
		case strings.HasPrefix(trimmed, "builder"):
			builderRow = trimmed
		case strings.HasPrefix(trimmed, "default"):
			defaultRow = trimmed
		}
	}
	for _, want := range []string{"PROFILE", "MEMORY HIGH", "MEMORY MAX", "SWAP MAX", "CPU QUOTA", "TASKS"} {
		if !strings.Contains(headerRow, want) {
			t.Fatalf("cgroup header row = %q, missing %q", headerRow, want)
		}
	}
	if displayWidth(headerRow) > 81 {
		t.Fatalf("cgroup header row is %d wide, want compact <= 81: %q", displayWidth(headerRow), headerRow)
	}
	for _, tc := range []struct {
		name string
		row  string
		want []string
	}{
		{"host", hostRow, []string{"host slice", "40G", "48G", "8G"}},
		{"builder", builderRow, []string{"builder", "8G", "12G", "2G", systemCPU(400), "512"}},
		{"default", defaultRow, []string{"default", "5G", "7G", "1G", systemCPU(400), "512"}},
	} {
		for _, want := range tc.want {
			if !strings.Contains(tc.row, want) {
				t.Fatalf("%s row = %q, missing %q", tc.name, tc.row, want)
			}
		}
		if index := strings.Index(tc.row, tc.want[1]); index > 20 {
			t.Fatalf("%s value column pushed off to index %d: %q", tc.name, index, tc.row)
		}
	}

	// The compact table still fits and shows every column at the minimum TUI
	// width, where the previous stretched scope column hid the values.
	narrow := systemFrame(model, 143, 30, false)
	narrowBody := strings.Join(narrow[HeaderBandRows:len(narrow)-1], "\n")
	narrowHost := ""
	for _, row := range strings.Split(narrowBody, "\n") {
		if strings.HasPrefix(row, "host slice") {
			narrowHost = row
			break
		}
	}
	for _, want := range []string{"40G", "48G", "8G"} {
		if !strings.Contains(narrowHost, want) {
			t.Fatalf("minimum-width host row = %q, missing %q", narrowHost, want)
		}
	}
}

func TestSystemCgroupTableStacksWhenNarrow(t *testing.T) {
	model := testModel()
	model.key("ctrl-s")
	model.applySystem(serverLimitsTestView(), "")
	if systemTableMinWidth != 81 {
		t.Fatalf("table minimum width = %d, want 81", systemTableMinWidth)
	}
	lines := model.systemLines(systemTableMinWidth-1, false)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{
		"host slice",
		"  Memory high  40G",
		"  Memory max   48G",
		"  Swap max      8G",
		"  CPU quota     -",
		"  Tasks         -",
		"builder",
		"  Memory high  8G",
		"  Memory max   12G",
		"  Swap max      2G",
		"default",
		"  Memory high  5G",
		"  Memory max   7G",
		"  Swap max      1G",
		"  CPU quota     " + systemCPU(400),
		"  Tasks         512",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("stacked narrow body missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "PROFILE") || strings.Contains(joined, "MEMORY HIGH") {
		t.Fatalf("stacked narrow body rendered table headers:\n%s", joined)
	}
}

func TestSystemCgroupUsageShowsConstrainedCountersAndBars(t *testing.T) {
	hostCPU := 25.0
	defaultCPU := 200.0
	defaultCPUPeak := 300.0
	builderCPU := 0.0
	const gib = uint64(1024 * 1024 * 1024)
	view := serverLimitsTestView()
	view.CgroupUsage = render.ServerLimitsUsage{
		Available: true,
		ReadAt:    "2026-12-31T20:22:45Z",
		Host: render.ServerLimitsCgroupUsage{
			MemoryCurrentBytes:     24 * gib,
			MemoryPeakBytes:        30 * gib,
			MemorySwapCurrentBytes: 7 * gib,
			MemorySwapPeakBytes:    7*gib + gib/2,
			CPUUsagePercent:        &hostCPU,
			TasksCurrent:           800,
			CgroupCount:            1,
		},
		WorkloadCGroups: []render.ServerLimitsWorkloadCGroupUsage{
			{Name: "default", ServerLimitsCgroupUsage: render.ServerLimitsCgroupUsage{
				MemoryCurrentBytes:     7 * gib,
				MemoryPeakBytes:        10*gib + gib/2,
				MemorySwapCurrentBytes: 1 * gib,
				MemorySwapPeakBytes:    3 * gib / 2,
				CPUUsagePercent:        &defaultCPU,
				CPUUsagePercentPeak:    &defaultCPUPeak,
				TasksCurrent:           256,
				TasksPeak:              512,
				CgroupCount:            2,
			}},
			{Name: "builder", ServerLimitsCgroupUsage: render.ServerLimitsCgroupUsage{
				CPUUsagePercent: &builderCPU,
			}},
		},
	}
	model := testModel()
	model.key("ctrl-s")
	model.applySystem(view, "")
	plain := strings.Join(systemFrame(model, 160, 60, false)[HeaderBandRows:], "\n")
	for _, want := range []string{
		"CGROUP USAGE",
		"  host slice",
		"  default · 2 cgroups",
		"  builder · 0 cgroups",
		"Counters show current usage / effective limit for the profile (limit multiplied by active cgroup count).",
		"Usage read 2026-12-31T20:22:45Z",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("System body missing %q:\n%s", want, plain)
		}
	}
	for _, want := range []struct {
		label   string
		counter string
		percent string
	}{
		{"  Memory", "24G / 48G", "50.0%"},
		{"  Swap", "7G / 8G", "87.5%"},
		{"  CPU", systemServerCPUPercentText(25) + " / -", "no CPU quota configured"},
		{"  Tasks", "800 / -", "no tasks max configured"},
		{"  Memory", "7G / 14G", "50.0%"},
		{"  Swap", "1G / 2G", "50.0%"},
		{"  CPU", systemServerCPUPercentText(200) + " / " + systemServerCPUPercentText(800), "25.0%"},
		{"  Tasks", "256 / 1024", "25.0%"},
		{"  Memory", "0B / 12G", "0.0%"},
		{"  Swap", "0B / 2G", "0.0%"},
		{"  CPU", "0% / " + systemServerCPUPercentText(400), "0.0%"},
		{"  Tasks", "0 / 512", "0.0%"},
	} {
		found := false
		for _, row := range strings.Split(plain, "\n") {
			if strings.Contains(row, want.label+" ") && strings.Contains(row, want.counter) && strings.Contains(row, want.percent) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("System body missing usage row %+v:\n%s", want, plain)
		}
	}

	// Bars with a positive observed highpoint carry the H marker at that point.
	for _, want := range []struct {
		label   string
		counter string
	}{
		{"  Memory", "24G / 48G"},
		{"  Swap", "7G / 8G"},
		{"  Memory", "7G / 14G"},
		{"  Swap", "1G / 2G"},
		{"  CPU", systemServerCPUPercentText(200) + " / " + systemServerCPUPercentText(800)},
		{"  Tasks", "256 / 1024"},
	} {
		found := false
		for _, row := range strings.Split(plain, "\n") {
			if strings.Contains(row, want.label+" ") && strings.Contains(row, want.counter) &&
				strings.Contains(row, "H") {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("bar %+v lacks observed highpoint H:\n%s", want, plain)
		}
	}
	for _, row := range strings.Split(plain, "\n") {
		if strings.Contains(row, "0B / 12G") && strings.Contains(row, "H") {
			t.Fatalf("zero bar should not mark a highpoint: %q", row)
		}
	}

	coloured := strings.Join(systemFrame(model, 160, 60, true)[HeaderBandRows:], "\n")
	var hostMemoryRow, hostSwapRow string
	for _, row := range strings.Split(coloured, "\n") {
		stripped := textwidth.StripANSI(row)
		switch {
		case strings.Contains(stripped, "  Memory") && strings.Contains(stripped, "24G / 48G"):
			hostMemoryRow = row
		case strings.Contains(stripped, "  Swap") && strings.Contains(stripped, "7G / 8G"):
			hostSwapRow = row
		}
	}
	if !strings.Contains(hostMemoryRow, greenStyle) || !strings.Contains(hostMemoryRow, "H") {
		t.Fatalf("50%% memory usage = %q, want green gauge with H", hostMemoryRow)
	}
	if !strings.Contains(hostSwapRow, yellowStyle) || !strings.Contains(hostSwapRow, "H") {
		t.Fatalf("87.5%% swap usage = %q, want yellow gauge with H", hostSwapRow)
	}

	unavailable := serverLimitsTestView()
	unavailable.CgroupUsage = render.ServerLimitsUsage{Reason: "eland is not running inside eland.slice"}
	model.applySystem(unavailable, "")
	body := strings.Join(systemFrame(model, 160, 50, false)[HeaderBandRows:], "\n")
	if !strings.Contains(body, "Cgroup usage unavailable: eland is not running inside eland.slice") {
		t.Fatalf("unavailable usage missing reason:\n%s", body)
	}
}

func TestSystemUsageGaugeMarksHighpointWithH(t *testing.T) {
	percentage := 50.0
	highpoint := 75.0
	lineText := systemUsageGauge("  Memory", "1G / 2G", &percentage, &highpoint, "", 60)
	open := strings.Index(lineText, "[")
	if open < 0 || !strings.HasSuffix(lineText, "]") {
		t.Fatalf("gauge = %q, want bracketed bar", lineText)
	}
	inner := []rune(lineText[open+1 : len(lineText)-1])
	bar := inner[gaugeValueWidth:]
	want := tickPosition(highpoint, len(bar))
	if bar[want] != 'H' {
		t.Fatalf("bar = %q, want H at cell %d: %q", string(bar), want, lineText)
	}
	if strings.Count(string(bar), "H") != 1 {
		t.Fatalf("bar = %q, want exactly one H: %q", string(bar), lineText)
	}
}

func TestSystemViewDisabledAndAbsentConfigs(t *testing.T) {
	t.Run("disabled present file", func(t *testing.T) {
		model := testModel()
		model.key("ctrl-s")
		model.applySystem(render.ServerLimitsView{
			Present: true, Enabled: false,
			ConfigPath: "/home/operator/.config/server-limits.json", Version: 1,
		}, "")
		if !strings.Contains(model.hintBar(), "system · limits · disabled") {
			t.Fatalf("hint = %q, want disabled status", model.hintBar())
		}
		plain := systemFrame(model, 160, 30, false)
		body := strings.Join(plain[HeaderBandRows:len(plain)-1], "\n")
		for _, want := range []string{
			"Server limits   disabled (file present but no limits configured)",
			"Config file     /home/operator/.config/server-limits.json",
			"Host slice      none",
			"Memory reserve  not configured",
			"No server limits are enabled; Eland is running without these caps.",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("disabled body missing %q:\n%s", want, body)
			}
		}
		if strings.Contains(body, "CGROUP LIMITS") || strings.Contains(body, "CONCURRENCY") {
			t.Fatalf("disabled body rendered limit tables:\n%s", body)
		}
	})

	t.Run("absent config file", func(t *testing.T) {
		model := testModel()
		model.key("ctrl-s")
		model.applySystem(render.ServerLimitsView{
			Present: false, Enabled: false,
			ConfigPath: "/home/operator/.config/server-limits.json",
		}, "")
		plain := systemFrame(model, 160, 30, false)
		body := strings.Join(plain[HeaderBandRows:len(plain)-1], "\n")
		for _, want := range []string{
			"Server limits   not configured (limits file not found)",
			"Config file     /home/operator/.config/server-limits.json (not found)",
			"Version         -",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("absent body missing %q:\n%s", want, body)
			}
		}
	})

	t.Run("unset values are dashes not zeros", func(t *testing.T) {
		model := testModel()
		model.key("ctrl-s")
		view := serverLimitsTestView()
		view.Concurrency = render.ServerLimitsConcurrency{}
		view.WorkloadCGroups = []render.ServerLimitsWorkloadCGroup{{Name: "builder"}}
		model.applySystem(view, "")
		plain := systemFrame(model, 160, 60, false)
		body := strings.Join(plain[HeaderBandRows:len(plain)-1], "\n")
		for _, want := range []string{
			"Active route cap    not set",
			"No concurrency limit groups configured.",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("unset concurrency missing %q:\n%s", want, body)
			}
		}
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "builder") {
				if !strings.Contains(line, "-") || strings.Contains(line, "0%") || strings.Contains(line, " 0 ") {
					t.Fatalf("builder row renders unset values as numbers: %q", line)
				}
				break
			}
		}
	})
}

func TestSystemViewRefreshErrorsKeepPreviousLimits(t *testing.T) {
	model := testModel()
	model.key("ctrl-s")
	model.applySystem(render.ServerLimitsView{}, "connection refused")
	if model.SystemLoaded {
		t.Fatal("failed initial read marked loaded")
	}
	if !strings.Contains(model.hintBar(), "unavailable: connection refused") {
		t.Fatalf("initial error hint = %q", model.hintBar())
	}
	plain := systemFrame(model, 160, 30, false)
	if !strings.Contains(strings.Join(plain, "\n"), "server limits unavailable: connection refused") {
		t.Fatalf("initial error frame missing message:\n%s", strings.Join(plain, "\n"))
	}

	model.applySystem(serverLimitsTestView(), "")
	model.applySystem(render.ServerLimitsView{}, "eland unavailable")
	if !model.SystemLoaded || model.SystemErr != "eland unavailable" {
		t.Fatalf("failed refresh: loaded=%t err=%q", model.SystemLoaded, model.SystemErr)
	}
	if !strings.Contains(model.hintBar(), "refresh failed: eland unavailable") {
		t.Fatalf("stale hint = %q", model.hintBar())
	}
	plain = systemFrame(model, 160, 30, false)
	body := strings.Join(plain[HeaderBandRows:len(plain)-1], "\n")
	for _, want := range []string{
		"Host slice      eland.slice · active",
		"Refresh failed  eland unavailable",
		"40G", "48G",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("stale body missing %q:\n%s", want, body)
		}
	}

	updated := serverLimitsTestView()
	updated.Host.Cgroup.MemoryMax = "64G"
	model.applySystem(updated, "")
	if model.SystemErr != "" || model.SystemLimits.Host.Cgroup.MemoryMax != "64G" {
		t.Fatalf("recovery: err=%q max=%q", model.SystemErr, model.SystemLimits.Host.Cgroup.MemoryMax)
	}
	body = strings.Join(systemFrame(model, 160, 30, false)[HeaderBandRows:], "\n")
	if !strings.Contains(body, "64G") || strings.Contains(body, "Refresh failed") {
		t.Fatalf("recovered frame = %q", body)
	}
}

func TestSystemViewFocusCycleScrollAndClose(t *testing.T) {
	model := testModel()
	model.key("ctrl-s")
	model.applySystem(serverLimitsTestView(), "")

	if model.Focus != FocusSystem {
		t.Fatalf("open focus = %d, want System", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusTabs {
		t.Fatalf("Tab from System moved to focus %d, want tabs", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→system") {
		t.Fatalf("tab-layer hint = %q", model.hintBar())
	}
	model.key("tab")
	if model.Focus != FocusSystem {
		t.Fatalf("Tab from tabs moved to focus %d, want System", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusTabs {
		t.Fatalf("Shift-Tab from System moved to focus %d, want tabs", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusSystem {
		t.Fatalf("Shift-Tab from tabs moved to focus %d, want System", model.Focus)
	}

	// At a short height the single pane overflows and scrolls.
	model.Render(160, 14, sampleStats(), &hostSampler{}, time.Now(), false)
	if model.SystemOffset != 0 {
		t.Fatalf("initial offset = %d", model.SystemOffset)
	}
	model.key("down")
	if model.SystemOffset != 1 {
		t.Fatalf("down offset = %d, want 1", model.SystemOffset)
	}
	model.key("page-down")
	if model.SystemOffset != 1+model.systemBodyRows {
		t.Fatalf("page-down offset = %d, want %d", model.SystemOffset, 1+model.systemBodyRows)
	}
	model.key("end")
	if model.SystemOffset != model.maxSystemOffset() || model.SystemOffset == 0 {
		t.Fatalf("end offset = %d, want max %d", model.SystemOffset, model.maxSystemOffset())
	}
	model.key("up")
	if model.SystemOffset != model.maxSystemOffset()-1 {
		t.Fatalf("up offset = %d, want %d", model.SystemOffset, model.maxSystemOffset()-1)
	}
	model.key("home")
	if model.SystemOffset != 0 {
		t.Fatalf("home offset = %d, want 0", model.SystemOffset)
	}
	rows := systemFrame(model, 160, 14, false)
	if strings.Contains(rows[HeaderBandRows], "Host slice") || !strings.HasPrefix(strings.TrimSpace(rows[len(rows)-1]), "system ·") {
		t.Fatalf("short frame rows not clipped: %q", rows)
	}

	// Switching tabs closes System and opens the target view.
	model.key("ctrl-a")
	if model.SystemOpen || !model.ModelsOpen {
		t.Fatalf("ctrl-a from System: SystemOpen=%t ModelsOpen=%t", model.SystemOpen, model.ModelsOpen)
	}
	model.key("ctrl-s")
	if !model.SystemOpen || model.ModelsOpen || model.Focus != FocusSystem {
		t.Fatalf("ctrl-s from Agents: SystemOpen=%t ModelsOpen=%t focus=%d",
			model.SystemOpen, model.ModelsOpen, model.Focus)
	}
	model.key("escape")
	if model.SystemOpen || model.Focus != FocusJobs {
		t.Fatalf("esc: SystemOpen=%t focus=%d", model.SystemOpen, model.Focus)
	}
}

func TestSystemTabIsReachableByLeftRightAndCtrlSFromAnyView(t *testing.T) {
	model := testModel()
	model.key("back-tab")
	if model.Focus != FocusTabs {
		t.Fatalf("focus = %d, want tabs", model.Focus)
	}
	model.key("left")
	if !model.SystemOpen || model.activeTabIndex() != 7 {
		t.Fatalf("left from Workflows on tab layer: SystemOpen=%t active=%d", model.SystemOpen, model.activeTabIndex())
	}
	if model.Focus != FocusTabs {
		t.Fatalf("left on tab layer moved focus to %d", model.Focus)
	}
	if !strings.Contains(model.hintBar(), "Tab→system") {
		t.Fatalf("tab-layer hint on System = %q", model.hintBar())
	}
	model.key("right")
	if model.SystemOpen || model.activeTabIndex() != 0 {
		t.Fatalf("right from System did not wrap to Workflows: SystemOpen=%t active=%d", model.SystemOpen, model.activeTabIndex())
	}

	fromQuestion := testModel()
	fromQuestion.key("ctrl-e")
	fromQuestion.key("ctrl-s")
	if !fromQuestion.SystemOpen || fromQuestion.QuestionsOpen || fromQuestion.Focus != FocusSystem {
		t.Fatalf("ctrl-s from Escalations: SystemOpen=%t QuestionsOpen=%t focus=%d",
			fromQuestion.SystemOpen, fromQuestion.QuestionsOpen, fromQuestion.Focus)
	}
	fromQuestion.key("ctrl-w")
	if fromQuestion.SystemOpen || fromQuestion.Focus != FocusJobs {
		t.Fatalf("ctrl-w from System: SystemOpen=%t focus=%d", fromQuestion.SystemOpen, fromQuestion.Focus)
	}
}
