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

// leaseEntry is one held lease and the issue holding it.
type leaseEntry struct {
	Lease string
	Issue string
}

// leaseIssueEntry is one Workflows issue and the leases it holds.
type leaseIssueEntry struct {
	Issue   string
	Leases  []string
	Waiting []string
}

// leaseDisplayLine is one rendered line in a Leases pane. A top line names the
// selectable entry; nested lines (the indented issue or lease) belong to it and
// are not selectable.
type leaseDisplayLine struct {
	text  string
	entry int
	top   bool
	// holdsLease marks a top-level issue line whose issue holds at least one
	// lease. The Leases view renders it in green unless it also waits for a lease.
	holdsLease bool
	// waitsLease marks a top-level issue line whose issue is waiting for at
	// least one lease. The Leases view renders it in cyan.
	waitsLease bool
}

// leaseIssueLabel names the issue a row belongs to, falling back to the live
// key only when no issue reference was recorded.
func leaseIssueLabel(row Row) string {
	if issue := strings.TrimSpace(row.Issue); issue != "" {
		return issue
	}
	if key := strings.TrimSpace(row.Key); key != "" {
		return key
	}
	return "(unknown issue)"
}

// leaseEntries returns the held leases sorted alphabetically, each with the
// issue holding it. A lease reported twice is shown once.
func (m *Model) leaseEntries() []leaseEntry {
	byLease := make(map[string]leaseEntry)
	for _, row := range m.Rows {
		holder := leaseIssueLabel(row)
		for _, raw := range row.HeldLeases {
			lease := strings.TrimSpace(raw)
			if lease == "" {
				continue
			}
			existing, seen := byLease[lease]
			if !seen || holder < existing.Issue {
				byLease[lease] = leaseEntry{Lease: lease, Issue: holder}
			}
		}
	}
	entries := make([]leaseEntry, 0, len(byLease))
	for _, entry := range byLease {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(left, right int) bool {
		return entries[left].Lease < entries[right].Lease
	})
	return entries
}

// leaseIssueEntries returns the issues in the same displayed order as the
// Workflows left-most pane: open rows in their displayed order, then completed
// rows. Each issue's held leases are sorted alphabetically.
func (m *Model) leaseIssueEntries() []leaseIssueEntry {
	openRows, closedRows := splitWorkflowRows(m.Rows)
	ordered := make([]Row, 0, len(openRows)+len(closedRows))
	ordered = append(ordered, openRows...)
	ordered = append(ordered, closedRows...)
	entries := make([]leaseIssueEntry, 0, len(ordered))
	for _, row := range ordered {
		entries = append(entries, leaseIssueEntry{
			Issue:   leaseIssueLabel(row),
			Leases:  sortedUniqueText(row.HeldLeases),
			Waiting: sortedUniqueText(row.WaitingLeases),
		})
	}
	return entries
}

func sortedUniqueText(values []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// leaseListDisplayLines renders each lease with its holder indented four
// characters below it.
func leaseListDisplayLines(entries []leaseEntry) []leaseDisplayLine {
	if len(entries) == 0 {
		return []leaseDisplayLine{{text: "no leases held", entry: -1}}
	}
	lines := make([]leaseDisplayLine, 0, len(entries)*2)
	for index, entry := range entries {
		lines = append(lines,
			leaseDisplayLine{text: entry.Lease, entry: index, top: true},
			leaseDisplayLine{text: "    " + entry.Issue, entry: index},
		)
	}
	return lines
}

// leaseIssueDisplayLines renders each issue with its held leases prefixed HELD
// and its waiting leases prefixed WAIT, indented four characters below the
// issue.
func leaseIssueDisplayLines(entries []leaseIssueEntry) []leaseDisplayLine {
	if len(entries) == 0 {
		return []leaseDisplayLine{{text: "no issues recorded", entry: -1}}
	}
	lines := make([]leaseDisplayLine, 0, len(entries)*2)
	for index, entry := range entries {
		lines = append(lines, leaseDisplayLine{
			text: entry.Issue, entry: index, top: true,
			holdsLease: len(entry.Leases) > 0,
			waitsLease: len(entry.Waiting) > 0,
		})
		for _, lease := range entry.Leases {
			lines = append(lines, leaseDisplayLine{text: "    HELD " + lease, entry: index})
		}
		for _, lease := range entry.Waiting {
			lines = append(lines, leaseDisplayLine{text: "    WAIT " + lease, entry: index})
		}
	}
	return lines
}

// openLeases switches the body to the Leases view. It leaves the board's rows
// and records untouched so returning to Workflows loses nothing.
func (m *Model) openLeases() {
	m.LeasesOpen = true
	m.clampLeaseSelections(len(m.leaseEntries()), len(m.leaseIssueEntries()))
	if m.Focus != FocusTabs {
		m.Focus = FocusLeaseList
	}
	m.ensureLeaseVisibility()
}

// closeLeases leaves the Leases view and returns the cursor to the board when
// it was inside one of the Leases panes.
func (m *Model) closeLeases() {
	m.LeasesOpen = false
	if m.isLeasePaneFocus() {
		m.Focus = FocusJobs
	}
}

func (m *Model) isLeasePaneFocus() bool {
	return m.Focus == FocusLeaseList || m.Focus == FocusLeaseIssues
}

// leaseFocusOrder is the Tab cycle in the Leases view: tab layer, lease list,
// then issue list.
func (m *Model) leaseFocusOrder() []int {
	return []int{FocusTabs, FocusLeaseList, FocusLeaseIssues}
}

func (m *Model) cycleLeaseFocus(delta int) {
	order := m.leaseFocusOrder()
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
	m.setLeaseFocus(order[next])
}

func (m *Model) setLeaseFocus(focus int) {
	m.Focus = focus
	m.clampLeaseSelections(len(m.leaseEntries()), len(m.leaseIssueEntries()))
	m.ensureLeaseVisibility()
}

// leasesKey handles keys while the Leases view owns the body.
func (m *Model) leasesKey(pressed string) bool {
	switch pressed {
	case "quit":
		return false
	case "escape":
		m.closeLeases()
	case "tab":
		m.cycleLeaseFocus(1)
	case "back-tab":
		m.cycleLeaseFocus(-1)
	case "left":
		m.setLeaseFocus(FocusLeaseList)
	case "right":
		m.setLeaseFocus(FocusLeaseIssues)
	case "up":
		m.moveLeaseSelection(-1)
	case "down":
		m.moveLeaseSelection(1)
	case "page-up":
		m.moveLeasePage(-1)
	case "page-down":
		m.moveLeasePage(1)
	case "home":
		m.setLeaseEdge(false)
	case "end":
		m.setLeaseEdge(true)
	case "escalations":
		m.setActiveTab(1)
	}
	return true
}

func (m *Model) clampLeaseSelections(leaseCount, issueCount int) {
	if leaseCount <= 0 {
		m.LeaseSelected = 0
	} else {
		if m.LeaseSelected < 0 {
			m.LeaseSelected = 0
		}
		if m.LeaseSelected >= leaseCount {
			m.LeaseSelected = leaseCount - 1
		}
	}
	if issueCount <= 0 {
		m.LeaseIssueSelected = 0
	} else {
		if m.LeaseIssueSelected < 0 {
			m.LeaseIssueSelected = 0
		}
		if m.LeaseIssueSelected >= issueCount {
			m.LeaseIssueSelected = issueCount - 1
		}
	}
}

func clampLeaseOffset(offset *int, total, rows int) {
	if rows < 1 {
		rows = 1
	}
	maxOffset := total - rows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if *offset > maxOffset {
		*offset = maxOffset
	}
	if *offset < 0 {
		*offset = 0
	}
}

// ensureLeaseDisplayVisible scrolls a pane so the selected entry's top line and
// as much of its block as fits are in the window.
func ensureLeaseDisplayVisible(lines []leaseDisplayLine, selected int, offset *int, rows int) {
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

func (m *Model) ensureLeaseVisibility() {
	leaseRows := m.leaseListRows
	if leaseRows < 1 {
		leaseRows = 1
	}
	ensureLeaseDisplayVisible(leaseListDisplayLines(m.leaseEntries()), m.LeaseSelected, &m.LeaseOffset, leaseRows)
	issueRows := m.leaseIssueListRows
	if issueRows < 1 {
		issueRows = 1
	}
	ensureLeaseDisplayVisible(leaseIssueDisplayLines(m.leaseIssueEntries()), m.LeaseIssueSelected, &m.LeaseIssueOffset, issueRows)
}

func (m *Model) moveLeaseSelection(delta int) {
	switch m.Focus {
	case FocusLeaseIssues:
		entries := m.leaseIssueEntries()
		if len(entries) == 0 {
			return
		}
		m.LeaseIssueSelected += delta
		if m.LeaseIssueSelected < 0 {
			m.LeaseIssueSelected = 0
		}
		if m.LeaseIssueSelected >= len(entries) {
			m.LeaseIssueSelected = len(entries) - 1
		}
	case FocusLeaseList:
		entries := m.leaseEntries()
		if len(entries) == 0 {
			return
		}
		m.LeaseSelected += delta
		if m.LeaseSelected < 0 {
			m.LeaseSelected = 0
		}
		if m.LeaseSelected >= len(entries) {
			m.LeaseSelected = len(entries) - 1
		}
	default:
		return
	}
	m.ensureLeaseVisibility()
}

func (m *Model) moveLeasePage(delta int) {
	rows := m.leaseListRows
	if m.Focus == FocusLeaseIssues {
		rows = m.leaseIssueListRows
	}
	if rows < 1 {
		rows = 1
	}
	m.moveLeaseSelection(delta * rows)
}

func (m *Model) setLeaseEdge(last bool) {
	switch m.Focus {
	case FocusLeaseIssues:
		entries := m.leaseIssueEntries()
		if len(entries) == 0 {
			return
		}
		if last {
			m.LeaseIssueSelected = len(entries) - 1
		} else {
			m.LeaseIssueSelected = 0
		}
	case FocusLeaseList:
		entries := m.leaseEntries()
		if len(entries) == 0 {
			return
		}
		if last {
			m.LeaseSelected = len(entries) - 1
		} else {
			m.LeaseSelected = 0
		}
	default:
		return
	}
	m.ensureLeaseVisibility()
}

// leasePaneWidths splits the body between the two Leases panes around the
// three-column pane divider.
func leasePaneWidths(width int) (int, int) {
	usable := width - 3
	if usable < 2 {
		return width, 0
	}
	left := usable / 2
	return left, usable - left
}

func leasePaneCell(lines []leaseDisplayLine, at, slot, selected int, focused bool, width int, colour bool, scrollbar bool, barStart, barSize int) string {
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
		} else if item.top && item.waitsLease {
			cell = style(line(item.text, width), cyanStyle, colour)
		} else if item.top && item.holdsLease {
			cell = style(line(item.text, width), greenStyle, colour)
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

// leasesBody renders the full-body Leases view: held leases on the left and
// the Workflows issues on the right, each pane scrollable on its own.
func (m *Model) leasesBody(width, rows int, colour bool) []string {
	if rows < 1 {
		return nil
	}
	entries := m.leaseEntries()
	issues := m.leaseIssueEntries()
	m.clampLeaseSelections(len(entries), len(issues))
	title := fmt.Sprintf("LEASES · %d held %s · %d %s",
		len(entries), plural(len(entries), "lease"),
		len(issues), plural(len(issues), "issue"))
	lines := []string{bar(title, width, colour)}
	if rows < 2 {
		return lines
	}
	left, right := leasePaneWidths(width)
	lines = append(lines,
		style(line("LEASE", left), boldStyle, colour)+
			paneDivider(" | ", colour)+
			style(line("ISSUE", right), boldStyle, colour))
	bodyRows := rows - 2
	if bodyRows < 1 {
		return lines
	}
	m.leaseListRows = bodyRows
	m.leaseIssueListRows = bodyRows
	leaseLines := leaseListDisplayLines(entries)
	issueLines := leaseIssueDisplayLines(issues)
	ensureLeaseDisplayVisible(leaseLines, m.LeaseSelected, &m.LeaseOffset, bodyRows)
	ensureLeaseDisplayVisible(issueLines, m.LeaseIssueSelected, &m.LeaseIssueOffset, bodyRows)
	clampLeaseOffset(&m.LeaseOffset, len(leaseLines), bodyRows)
	clampLeaseOffset(&m.LeaseIssueOffset, len(issueLines), bodyRows)

	leftScrollbar := len(leaseLines) > bodyRows
	leftWidth := left
	leftBarStart, leftBarSize := 0, 0
	if leftScrollbar {
		leftWidth = left - 1
		leftBarStart, leftBarSize = scrollThumb(bodyRows, len(leaseLines), m.LeaseOffset)
	}
	rightScrollbar := len(issueLines) > bodyRows
	rightWidth := right
	rightBarStart, rightBarSize := 0, 0
	if rightScrollbar {
		rightWidth = right - 1
		rightBarStart, rightBarSize = scrollThumb(bodyRows, len(issueLines), m.LeaseIssueOffset)
	}
	for slot := 0; slot < bodyRows; slot++ {
		leftCell := leasePaneCell(leaseLines, m.LeaseOffset+slot, slot, m.LeaseSelected,
			m.Focus == FocusLeaseList, leftWidth, colour, leftScrollbar, leftBarStart, leftBarSize)
		rightCell := leasePaneCell(issueLines, m.LeaseIssueOffset+slot, slot, m.LeaseIssueSelected,
			m.Focus == FocusLeaseIssues, rightWidth, colour, rightScrollbar, rightBarStart, rightBarSize)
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

// leaseHintBar says what the Leases view accepts.
func (m *Model) leaseHintBar() string {
	pane, next := "leases", "issues"
	switch m.Focus {
	case FocusLeaseIssues:
		pane, next = "issues", "tabs"
	case FocusTabs:
		pane = "tabs"
	}
	return "leases · " + pane + " | ↑/↓ · PgUp/Dn · Home/End · ←/→ pane · Tab→" + next + " · Esc close · R refresh · q quit"
}
