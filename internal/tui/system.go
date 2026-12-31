// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ayode-institute/oribi/internal/render"
)

// openSystem switches the body to the System view.
func (m *Model) openSystem() {
	m.SystemOpen = true
	if m.Focus != FocusTabs {
		m.Focus = FocusSystem
	}
	m.clampSystemScroll()
}

// closeSystem leaves the System view and returns the cursor to the board when
// it was inside the System pane.
func (m *Model) closeSystem() {
	m.SystemOpen = false
	if m.Focus == FocusSystem {
		m.Focus = FocusJobs
	}
}

// applySystem replaces the server-limits view with one read's result. A failed
// read keeps the previous limits and records the error.
func (m *Model) applySystem(view render.ServerLimitsView, failure string) {
	m.SystemPending = false
	if failure != "" {
		m.SystemErr = failure
		return
	}
	m.SystemLimits = view
	m.SystemLoaded = true
	m.SystemErr = ""
	m.clampSystemScroll()
}

func (m *Model) maxSystemOffset() int {
	max := m.systemLineCount - m.systemBodyRows
	if max < 0 {
		max = 0
	}
	return max
}

func (m *Model) clampSystemScroll() {
	if m.SystemOffset < 0 {
		m.SystemOffset = 0
	}
	if max := m.maxSystemOffset(); m.SystemOffset > max {
		m.SystemOffset = max
	}
}

func (m *Model) moveSystemScroll(delta int) {
	m.SystemOffset += delta
	m.clampSystemScroll()
}

// systemKey handles keys while the System view owns the body.
func (m *Model) systemKey(pressed string) bool {
	switch pressed {
	case "quit":
		return false
	case "escape":
		m.closeSystem()
	case "tab", "back-tab":
		if m.Focus == FocusTabs {
			m.Focus = FocusSystem
		} else {
			m.Focus = FocusTabs
		}
	case "up":
		if m.Focus == FocusSystem {
			m.moveSystemScroll(-1)
		}
	case "down":
		if m.Focus == FocusSystem {
			m.moveSystemScroll(1)
		}
	case "page-up":
		if m.Focus == FocusSystem {
			rows := m.systemBodyRows
			if rows < 1 {
				rows = 1
			}
			m.moveSystemScroll(-rows)
		}
	case "page-down":
		if m.Focus == FocusSystem {
			rows := m.systemBodyRows
			if rows < 1 {
				rows = 1
			}
			m.moveSystemScroll(rows)
		}
	case "home":
		if m.Focus == FocusSystem {
			m.SystemOffset = 0
		}
	case "end":
		if m.Focus == FocusSystem {
			m.SystemOffset = m.maxSystemOffset()
		}
	case "escalations":
		m.setActiveTab(1)
	}
	return true
}

func systemOrDash(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "-"
	}
	return value
}

func systemCPU(value int) string {
	if value <= 0 {
		return "-"
	}
	if value%100 == 0 {
		return fmt.Sprintf("%d%% (%d cores)", value, value/100)
	}
	return fmt.Sprintf("%d%%", value)
}

func systemTasks(value int) string {
	if value <= 0 {
		return "-"
	}
	return strconv.Itoa(value)
}

// The cgroup table keeps fixed compact columns. Stretching the first column to
// consume the spare width pushed every value column out of view.
const (
	systemTableProfileWidth = 16
	systemTableHighWidth    = 12
	systemTableMaxWidth     = 12
	systemTableSwapWidth    = 12
	systemTableCPUWidth     = 16
	systemTableTasksWidth   = 8
	systemTableMinWidth     = systemTableProfileWidth + systemTableHighWidth +
		systemTableMaxWidth + systemTableSwapWidth + systemTableCPUWidth +
		systemTableTasksWidth + 5
)

func systemTableColumns(profile, high, max, swapMax, cpu, tasks string) string {
	return line(profile, systemTableProfileWidth) + " " +
		line(high, systemTableHighWidth) + " " +
		line(max, systemTableMaxWidth) + " " +
		line(swapMax, systemTableSwapWidth) + " " +
		line(cpu, systemTableCPUWidth) + " " +
		line(tasks, systemTableTasksWidth)
}

func systemCgroupCells(cgroup render.ServerLimitsCgroup) (high, max, swapMax, cpu, tasks string) {
	return systemOrDash(cgroup.MemoryHigh),
		systemOrDash(cgroup.MemoryMax),
		systemOrDash(cgroup.MemorySwapMax),
		systemCPU(cgroup.CPUQuotaPercent),
		systemTasks(cgroup.TasksMax)
}

func systemCapLine(label string, value int, noun string) string {
	if value <= 0 {
		return label + "not set"
	}
	return fmt.Sprintf("%s%d %s", label, value, noun)
}

func sortedWorkloadCGroups(groups []render.ServerLimitsWorkloadCGroup) []render.ServerLimitsWorkloadCGroup {
	ordered := append([]render.ServerLimitsWorkloadCGroup(nil), groups...)
	sort.SliceStable(ordered, func(left, right int) bool { return ordered[left].Name < ordered[right].Name })
	return ordered
}

func sortedLimitGroups(groups []render.ServerLimitsConcurrencyLimitGroup) []render.ServerLimitsConcurrencyLimitGroup {
	ordered := append([]render.ServerLimitsConcurrencyLimitGroup(nil), groups...)
	sort.SliceStable(ordered, func(left, right int) bool { return ordered[left].Name < ordered[right].Name })
	return ordered
}

func systemLimitGroupColumns(group, maxActive string) string {
	return line(group, 16) + " " + line(maxActive, 10)
}

func systemLimitGroupRow(group string, maxActive int) string {
	value := "-"
	if maxActive > 0 {
		value = strconv.Itoa(maxActive)
	}
	return systemLimitGroupColumns(group, value)
}

// systemTitleBar renders the System pane title.
func systemTitleBar(width int) string {
	return line(" SYSTEM · SERVER LIMITS", width)
}

// systemLines builds the scrollable System view content at the requested width.
func (m *Model) systemLines(width int, colour bool) []string {
	if width < 1 {
		return nil
	}
	add := func(lines *[]string, text string) {
		*lines = append(*lines, line(text, width))
	}
	heading := func(lines *[]string, text string) {
		add(lines, text)
		(*lines)[len(*lines)-1] = style((*lines)[len(*lines)-1], boldStyle, colour)
	}
	lines := make([]string, 0, 32)
	if !m.SystemLoaded {
		message := "server limits not read"
		if m.SystemPending {
			message = "reading server limits…"
		} else if m.SystemErr != "" {
			message = "server limits unavailable: " + m.SystemErr
		}
		return []string{style(line(message, width), adverseStyle, colour)}
	}
	limits := m.SystemLimits
	status := "not configured (limits file not found)"
	statusStyle := ""
	switch {
	case limits.Enabled:
		status = "enabled"
		statusStyle = greenStyle
	case limits.Present:
		status = "disabled (file present but no limits configured)"
		statusStyle = yellowStyle
	}
	add(&lines, "Server limits   "+status)
	lines[len(lines)-1] = style(lines[len(lines)-1], statusStyle, colour)
	source := strings.TrimSpace(limits.ConfigPath)
	if source == "" {
		source = "(no path configured)"
	} else if !limits.Present {
		source += " (not found)"
	}
	add(&lines, "Config file     "+source)
	version := "-"
	if limits.Version > 0 {
		version = strconv.Itoa(limits.Version)
	}
	add(&lines, "Version         "+version)
	hostSlice := "none"
	if limits.HostSlice != "" {
		hostSlice = limits.HostSlice + " · inactive"
		if limits.HostScopeActive {
			hostSlice = limits.HostSlice + " · active"
		}
	}
	add(&lines, "Host slice      "+hostSlice)
	reserve := systemOrDash(limits.Host.MinAvailableMemory)
	if reserve != "-" {
		reserve += " free memory required before new launches"
	} else {
		reserve = "not configured"
	}
	add(&lines, "Memory reserve  "+reserve)
	if m.SystemErr != "" {
		add(&lines, "Refresh failed  "+m.SystemErr)
		lines[len(lines)-1] = style(lines[len(lines)-1], adverseStyle, colour)
	}

	if !limits.Enabled {
		add(&lines, "")
		add(&lines, "No server limits are enabled; Eland is running without these caps.")
		return lines
	}

	workloads := sortedWorkloadCGroups(limits.WorkloadCGroups)
	add(&lines, "")
	heading(&lines, "CGROUP LIMITS")
	if width < systemTableMinWidth {
		// Too narrow for one-line rows: show each profile's limits stacked so no
		// value is pushed out of view.
		appendStacked := func(profile string, cgroup render.ServerLimitsCgroup) {
			add(&lines, profile)
			h, mx, sw, c, t := systemCgroupCells(cgroup)
			add(&lines, "  Memory high  "+h)
			add(&lines, "  Memory max   "+mx)
			add(&lines, "  Swap max      "+sw)
			add(&lines, "  CPU quota     "+c)
			add(&lines, "  Tasks         "+t)
		}
		appendStacked("host slice", limits.Host.Cgroup)
		for _, profile := range workloads {
			appendStacked(profile.Name, profile.ServerLimitsCgroup)
		}
	} else {
		add(&lines, systemTableColumns("PROFILE", "MEMORY HIGH", "MEMORY MAX", "SWAP MAX", "CPU QUOTA", "TASKS"))
		lines[len(lines)-1] = style(lines[len(lines)-1], boldStyle, colour)
		appendRow := func(profile string, cgroup render.ServerLimitsCgroup) {
			h, mx, sw, c, t := systemCgroupCells(cgroup)
			add(&lines, systemTableColumns(profile, h, mx, sw, c, t))
		}
		appendRow("host slice", limits.Host.Cgroup)
		for _, profile := range workloads {
			appendRow(profile.Name, profile.ServerLimitsCgroup)
		}
	}
	if len(workloads) == 0 {
		add(&lines, "No workload cgroup profiles configured.")
	}
	add(&lines, "")
	add(&lines, "Memory high is the reclaim threshold; memory max is the hard cap; swap max is the swap allowance.")
	add(&lines, "CPU quota is percent of one core (100% = 1 core); tasks is the task ceiling.")

	add(&lines, "")
	heading(&lines, "CONCURRENCY")
	add(&lines, systemCapLine("Active route cap    ", limits.Concurrency.MaxActiveRoutes, "active routes"))
	add(&lines, "")
	limitGroups := sortedLimitGroups(limits.Concurrency.LimitGroups)
	if len(limitGroups) == 0 {
		add(&lines, "No concurrency limit groups configured.")
	} else {
		heading(&lines, "CONCURRENCY LIMIT GROUPS")
		add(&lines, systemLimitGroupColumns("GROUP", "MAX ACTIVE"))
		lines[len(lines)-1] = style(lines[len(lines)-1], boldStyle, colour)
		for _, group := range limitGroups {
			add(&lines, systemLimitGroupRow(group.Name, group.MaxActive))
		}
	}
	add(&lines, "")
	add(&lines, "Cgroup profiles are selected by each machine state's workloadCGroup declaration.")
	add(&lines, "Concurrency limit groups count active launches by each state's concurrencyLimitGroup declaration.")
	return lines
}

// systemBody renders the full-body System view in a single scrollable pane.
func (m *Model) systemBody(width, rows int, colour bool) []string {
	if rows < 1 {
		return nil
	}
	contentWidth := width - 1
	if contentWidth < 1 {
		contentWidth = 1
	}
	content := m.systemLines(contentWidth, colour)
	m.systemBodyRows = rows
	m.systemLineCount = len(content)
	m.clampSystemScroll()
	scrollbar := len(content) > rows
	barStart, barSize := 0, 0
	if scrollbar {
		barStart, barSize = scrollThumb(rows, len(content), m.SystemOffset)
	}
	lines := make([]string, 0, rows)
	for slot := 0; slot < rows; slot++ {
		at := m.SystemOffset + slot
		text := ""
		if at < len(content) {
			text = content[at]
		}
		row := padVisible(text, contentWidth)
		if scrollbar {
			row += scrollbarCell(slot, barStart, barSize)
		} else {
			row += " "
		}
		lines = append(lines, row)
	}
	return lines
}

func (m *Model) systemHintBar() string {
	state := "limits"
	switch {
	case m.SystemPending:
		state += " · reading…"
	case !m.SystemLoaded:
		if m.SystemErr != "" {
			state += " · unavailable: " + m.SystemErr
		}
	case m.SystemLimits.Enabled:
		state += " · enabled"
	default:
		state += " · disabled"
	}
	if m.SystemLoaded && m.SystemErr != "" {
		state += " · refresh failed: " + m.SystemErr
	}
	if m.Focus == FocusTabs {
		return "tabs | ←/→ switch · ^W workflows · ^E escalations · ^L leases · ^D dependencies · ^J jobs · ^Q queue · ^A agents · ^S system · Tab→system · ⇧Tab→system · q quit"
	}
	return "system · " + state + " | ↑/↓ · PgUp/Dn · Home/End · Tab→tabs · Esc close · R refresh · q quit"
}
