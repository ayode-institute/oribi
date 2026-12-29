// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"fmt"
	"sort"
	"strings"
)

// dependencyTargetEntry is one external dependency target and the issues parked
// on it.
type dependencyTargetEntry struct {
	DependsOn string
	Issues    []string
}

// dependencyIssueEntry is one issue parked on an external dependency.
type dependencyIssueEntry struct {
	Issue     string
	DependsOn string
	WakeWhen  string
}

// dependencyDisplayLine is one rendered line in a Dependencies pane. A top line
// names the selectable entry; nested lines belong to it and are not selectable.
type dependencyDisplayLine struct {
	text  string
	entry int
	top   bool
	// waitsDependency marks an issue line waiting on a dependency. The
	// Dependencies view renders it in cyan.
	waitsDependency bool
}

// rowDependency returns the recorded dependency wait for one row. A dependency
// suspension without recorded attributes is still a wait, with blank fields the
// view reports as not recorded rather than guessing.
func rowDependency(row Row) (dependsOn, wakeWhen string, ok bool) {
	if row.Dependency != nil {
		return strings.TrimSpace(row.Dependency.DependsOn), strings.TrimSpace(row.Dependency.WakeWhen), true
	}
	if strings.TrimSpace(row.SuspensionReason) == "dependency" {
		return "", "", true
	}
	return "", "", false
}

func dependencyValue(text string) string {
	if strings.TrimSpace(text) == "" {
		return "not recorded"
	}
	return text
}

// dependencyIssueEntries returns parked issues in the same displayed order as
// the Workflows left-most pane: open rows in their displayed order, then
// completed rows.
func (m *Model) dependencyIssueEntries() []dependencyIssueEntry {
	openRows, closedRows := splitWorkflowRows(m.Rows)
	ordered := make([]Row, 0, len(openRows)+len(closedRows))
	ordered = append(ordered, openRows...)
	ordered = append(ordered, closedRows...)
	entries := make([]dependencyIssueEntry, 0, len(ordered))
	for _, row := range ordered {
		dependsOn, wakeWhen, ok := rowDependency(row)
		if !ok {
			continue
		}
		entries = append(entries, dependencyIssueEntry{
			Issue:     leaseIssueLabel(row),
			DependsOn: dependsOn,
			WakeWhen:  wakeWhen,
		})
	}
	return entries
}

// dependencyTargets groups parked issues by the dependency they wait on, sorted
// by dependency target and then by issue.
func dependencyTargets(issues []dependencyIssueEntry) []dependencyTargetEntry {
	grouped := map[string][]string{}
	seen := map[string]map[string]bool{}
	for _, issue := range issues {
		target := issue.DependsOn
		if target == "" {
			target = "(not recorded)"
		}
		if seen[target] == nil {
			seen[target] = map[string]bool{}
		}
		if seen[target][issue.Issue] {
			continue
		}
		seen[target][issue.Issue] = true
		grouped[target] = append(grouped[target], issue.Issue)
	}
	targets := make([]dependencyTargetEntry, 0, len(grouped))
	for target, issues := range grouped {
		sort.Strings(issues)
		targets = append(targets, dependencyTargetEntry{DependsOn: target, Issues: issues})
	}
	sort.Slice(targets, func(left, right int) bool {
		return targets[left].DependsOn < targets[right].DependsOn
	})
	return targets
}

// dependencyListDisplayLines renders each dependency target with the issues
// parked on it indented four characters below.
func dependencyListDisplayLines(entries []dependencyTargetEntry) []dependencyDisplayLine {
	if len(entries) == 0 {
		return []dependencyDisplayLine{{text: "no dependencies", entry: -1}}
	}
	lines := make([]dependencyDisplayLine, 0, len(entries)*2)
	for index, entry := range entries {
		lines = append(lines, dependencyDisplayLine{text: entry.DependsOn, entry: index, top: true})
		for _, issue := range entry.Issues {
			lines = append(lines, dependencyDisplayLine{text: "    " + issue, entry: index})
		}
	}
	return lines
}

// dependencyIssueDisplayLines renders each parked issue with its dependency
// target and wake condition indented four characters below it.
func dependencyIssueDisplayLines(entries []dependencyIssueEntry) []dependencyDisplayLine {
	if len(entries) == 0 {
		return []dependencyDisplayLine{{text: "no parked issues", entry: -1}}
	}
	lines := make([]dependencyDisplayLine, 0, len(entries)*3)
	for index, entry := range entries {
		lines = append(lines,
			dependencyDisplayLine{text: entry.Issue, entry: index, top: true, waitsDependency: true},
			dependencyDisplayLine{text: "    DEPENDS ON " + dependencyValue(entry.DependsOn), entry: index},
			dependencyDisplayLine{text: "    WAKE WHEN " + dependencyValue(entry.WakeWhen), entry: index},
		)
	}
	return lines
}

// openDependencies switches the body to the Dependencies view. It leaves the
// board's rows and records untouched so returning to Workflows loses nothing.
func (m *Model) openDependencies() {
	m.DependenciesOpen = true
	issues := m.dependencyIssueEntries()
	targets := dependencyTargets(issues)
	m.clampDependencySelections(len(targets), len(issues))
	if m.Focus != FocusTabs {
		m.Focus = FocusDependencyList
	}
	m.ensureDependencyVisibility()
}

// closeDependencies leaves the Dependencies view and returns the cursor to the
// board when it was inside one of the Dependencies panes.
func (m *Model) closeDependencies() {
	m.DependenciesOpen = false
	if m.isDependencyPaneFocus() {
		m.Focus = FocusJobs
	}
}

func (m *Model) isDependencyPaneFocus() bool {
	return m.Focus == FocusDependencyList || m.Focus == FocusDependencyIssues
}

// dependencyFocusOrder is the Tab cycle in the Dependencies view: tab layer,
// dependency target list and parked issue list.
func (m *Model) dependencyFocusOrder() []int {
	return []int{FocusTabs, FocusDependencyList, FocusDependencyIssues}
}

func (m *Model) cycleDependencyFocus(delta int) {
	order := m.dependencyFocusOrder()
	at := -1
	for index, focus := range order {
		if focus == m.Focus {
			at = index
			break
		}
	}
	if at < 0 {
		at = 1
		if delta < 0 {
			at = 0
		}
	}
	next := (at + delta) % len(order)
	if next < 0 {
		next += len(order)
	}
	m.setDependencyFocus(order[next])
}

func (m *Model) setDependencyFocus(focus int) {
	m.Focus = focus
	issues := m.dependencyIssueEntries()
	m.clampDependencySelections(len(dependencyTargets(issues)), len(issues))
	m.ensureDependencyVisibility()
}

// dependenciesKey handles keys while the Dependencies view owns the body.
func (m *Model) dependenciesKey(pressed string) bool {
	switch pressed {
	case "quit":
		return false
	case "escape":
		m.closeDependencies()
	case "tab":
		m.cycleDependencyFocus(1)
	case "back-tab":
		m.cycleDependencyFocus(-1)
	case "left":
		m.setDependencyFocus(FocusDependencyList)
	case "right":
		m.setDependencyFocus(FocusDependencyIssues)
	case "up":
		m.moveDependencySelection(-1)
	case "down":
		m.moveDependencySelection(1)
	case "page-up":
		m.moveDependencyPage(-1)
	case "page-down":
		m.moveDependencyPage(1)
	case "home":
		m.setDependencyEdge(false)
	case "end":
		m.setDependencyEdge(true)
	case "escalations":
		m.setActiveTab(1)
	}
	return true
}

func (m *Model) clampDependencySelections(targetCount, issueCount int) {
	m.DependencySelected = clampLeaseSelectionIndex(m.DependencySelected, targetCount)
	m.DependencyIssueSelected = clampLeaseSelectionIndex(m.DependencyIssueSelected, issueCount)
}

func (m *Model) ensureDependencyVisibility() {
	issues := m.dependencyIssueEntries()
	targets := dependencyTargets(issues)
	m.clampDependencySelections(len(targets), len(issues))

	targetRows := m.dependencyListRows
	if targetRows < 1 {
		targetRows = 1
	}
	ensureDependencyDisplayVisible(dependencyListDisplayLines(targets),
		m.DependencySelected, &m.DependencyOffset, targetRows)
	issueRows := m.dependencyIssueRows
	if issueRows < 1 {
		issueRows = 1
	}
	ensureDependencyDisplayVisible(dependencyIssueDisplayLines(issues),
		m.DependencyIssueSelected, &m.DependencyIssueOffset, issueRows)
}

// ensureDependencyDisplayVisible scrolls a pane so the selected entry's top line
// and as much of its block as fits are in the window.
func ensureDependencyDisplayVisible(lines []dependencyDisplayLine, selected int, offset *int, rows int) {
	if rows < 1 {
		rows = 1
	}
	start, end := -1, -1
	for index, line := range lines {
		if line.entry != selected {
			continue
		}
		if start < 0 {
			start = index
		}
		end = index
	}
	if start < 0 {
		clampLeaseOffset(offset, len(lines), rows)
		return
	}
	if end-start+1 >= rows {
		*offset = start
	} else {
		if start < *offset {
			*offset = start
		}
		if end >= *offset+rows {
			*offset = end - rows + 1
		}
	}
	clampLeaseOffset(offset, len(lines), rows)
}

func (m *Model) moveDependencySelection(delta int) {
	switch m.Focus {
	case FocusDependencyIssues:
		issues := m.dependencyIssueEntries()
		if len(issues) == 0 {
			return
		}
		m.DependencyIssueSelected = clampLeaseSelectionIndex(m.DependencyIssueSelected+delta, len(issues))
	case FocusDependencyList:
		targets := dependencyTargets(m.dependencyIssueEntries())
		if len(targets) == 0 {
			return
		}
		m.DependencySelected = clampLeaseSelectionIndex(m.DependencySelected+delta, len(targets))
	default:
		return
	}
	m.ensureDependencyVisibility()
}

func (m *Model) moveDependencyPage(delta int) {
	rows := m.dependencyListRows
	if m.Focus == FocusDependencyIssues {
		rows = m.dependencyIssueRows
	}
	if rows < 1 {
		rows = 1
	}
	m.moveDependencySelection(delta * rows)
}

func (m *Model) setDependencyEdge(last bool) {
	switch m.Focus {
	case FocusDependencyIssues:
		issues := m.dependencyIssueEntries()
		if len(issues) == 0 {
			return
		}
		if last {
			m.DependencyIssueSelected = len(issues) - 1
		} else {
			m.DependencyIssueSelected = 0
		}
	case FocusDependencyList:
		targets := dependencyTargets(m.dependencyIssueEntries())
		if len(targets) == 0 {
			return
		}
		if last {
			m.DependencySelected = len(targets) - 1
		} else {
			m.DependencySelected = 0
		}
	default:
		return
	}
	m.ensureDependencyVisibility()
}

func dependencyPaneCell(lines []dependencyDisplayLine, at, slot, selected int, focused bool, width int, colour bool, scrollbar bool, barStart, barSize int) string {
	var cell string
	if at >= 0 && at < len(lines) {
		item := lines[at]
		if item.entry >= 0 && item.entry == selected && item.top {
			text := bracketLine(item.text, width)
			if focused {
				cell = style(text, selectStyle, colour)
			} else {
				cell = style(text, selectionStyle, colour)
			}
		} else if item.top && item.waitsDependency {
			cell = style(line(item.text, width), cyanStyle, colour)
		} else {
			cell = line(item.text, width)
		}
	} else {
		cell = line("", width)
	}
	if scrollbar {
		cell += scrollbarCell(slot, barStart, barSize)
	}
	return cell
}

// dependenciesBody renders the full-body Dependencies view: dependency targets
// on the left and parked issues on the right. Each pane scrolls on its own.
func (m *Model) dependenciesBody(width, rows int, colour bool) []string {
	if rows < 1 {
		return nil
	}
	issues := m.dependencyIssueEntries()
	targets := dependencyTargets(issues)
	m.clampDependencySelections(len(targets), len(issues))
	title := fmt.Sprintf("DEPENDENCIES · %d %s · %d %s",
		len(targets), plural(len(targets), "target"),
		len(issues), plural(len(issues), "issue"))
	lines := []string{bar(title, width, colour)}
	if rows < 2 {
		return lines
	}
	left, right := leasePaneWidths(width)
	lines = append(lines,
		line("", left)+
			paneDivider(" | ", colour)+
			style(line("PARKED ISSUES", right), boldStyle, colour))
	if rows < 3 {
		return lines
	}
	contentRows := rows - 2
	m.dependencyListRows = contentRows
	m.dependencyIssueRows = contentRows

	leftLines := dependencyListDisplayLines(targets)
	rightLines := dependencyIssueDisplayLines(issues)
	ensureDependencyDisplayVisible(leftLines, m.DependencySelected, &m.DependencyOffset, contentRows)
	ensureDependencyDisplayVisible(rightLines, m.DependencyIssueSelected, &m.DependencyIssueOffset, contentRows)
	clampLeaseOffset(&m.DependencyOffset, len(leftLines), contentRows)
	clampLeaseOffset(&m.DependencyIssueOffset, len(rightLines), contentRows)

	leftScrollbar := contentRows > 0 && len(leftLines) > contentRows
	leftWidth := left
	leftBarStart, leftBarSize := 0, 0
	if leftScrollbar {
		leftWidth = left - 1
		leftBarStart, leftBarSize = scrollThumb(contentRows, len(leftLines), m.DependencyOffset)
	}
	rightScrollbar := contentRows > 0 && len(rightLines) > contentRows
	rightWidth := right
	rightBarStart, rightBarSize := 0, 0
	if rightScrollbar {
		rightWidth = right - 1
		rightBarStart, rightBarSize = scrollThumb(contentRows, len(rightLines), m.DependencyIssueOffset)
	}

	for slot := 0; slot < contentRows; slot++ {
		leftCell := dependencyPaneCell(leftLines, m.DependencyOffset+slot, slot, m.DependencySelected,
			m.Focus == FocusDependencyList, leftWidth, colour, leftScrollbar, leftBarStart, leftBarSize)
		rightCell := dependencyPaneCell(rightLines, m.DependencyIssueOffset+slot, slot, m.DependencyIssueSelected,
			m.Focus == FocusDependencyIssues, rightWidth, colour, rightScrollbar, rightBarStart, rightBarSize)
		lines = append(lines, leftCell+paneDivider(" | ", colour)+rightCell)
	}
	for len(lines) < rows {
		lines = append(lines, line("", width))
	}
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return lines
}

// dependencyHintBar says what the Dependencies view accepts.
func (m *Model) dependencyHintBar() string {
	pane, next := "dependencies", "issues"
	switch m.Focus {
	case FocusDependencyIssues:
		pane, next = "issues", "tabs"
	case FocusTabs:
		pane = "tabs"
	}
	return "dependencies · " + pane + " | ↑/↓ · PgUp/Dn · Home/End · ←/→ pane · Tab→" + next + " · Esc close · R refresh · q quit"
}
