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
	"time"

	"github.com/ayode-institute/oribi/internal/textwidth"
)

// leaseEntry is one held lease and the issue holding it.
type leaseEntry struct {
	Lease string
	Issue string
}

// leaseIssueEntry is one Workflows issue with the leases it holds and waits for.
type leaseIssueEntry struct {
	Issue   string
	Leases  []string
	Waiting []string
	// HeldAcquiredAt is the writer-recorded acquisition instant of the issue's
	// held lease snapshot.
	HeldAcquiredAt string
	// WaitSince is the writer-recorded instant the pending waiting request
	// began waiting.
	WaitSince string
	// Ahead is the recorded FIFO waiters-ahead count for the pending request.
	Ahead *int
}

// leaseDisplayLine is one rendered line in a Leases pane. A top line names the
// selectable entry; nested lines (the indented issue or lease) belong to it and
// are not selectable.
type leaseDisplayLine struct {
	text  string
	entry int
	top   bool
	// bracketOffset is the column where the selection brackets begin on a top
	// line. Non-zero keeps a leading fixed column (such as DURATION) from shifting
	// when the row is selected; zero brackets the whole line.
	bracketOffset int
	// holdsLease marks a top-level issue line whose issue holds at least one
	// lease. The Leases view renders it in green unless it also waits for a lease.
	holdsLease bool
	// waitsLease marks a top-level issue line whose issue is waiting for at
	// least one lease. The Leases view renders it in cyan.
	waitsLease bool
	// heading marks a table column-heading line inside a Leases pane.
	heading bool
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
// rows. Each issue's held and waiting leases are sorted alphabetically.
func (m *Model) leaseIssueEntries() []leaseIssueEntry {
	openRows, closedRows := splitWorkflowRows(m.Rows)
	ordered := make([]Row, 0, len(openRows)+len(closedRows))
	ordered = append(ordered, openRows...)
	ordered = append(ordered, closedRows...)
	entries := make([]leaseIssueEntry, 0, len(ordered))
	for _, row := range ordered {
		entries = append(entries, leaseIssueEntry{
			Issue:          leaseIssueLabel(row),
			Leases:         sortedUniqueText(row.HeldLeases),
			Waiting:        sortedUniqueText(row.WaitingLeases),
			HeldAcquiredAt: strings.TrimSpace(row.HeldLeaseAcquiredAt),
			WaitSince:      strings.TrimSpace(row.WaitingLeaseSince),
			Ahead:          row.WaitersAhead,
		})
	}
	return entries
}

// leaseTitle is the summary shown on the left of the Leases title bar.
func (m *Model) leaseTitle() string {
	leases := len(m.leaseEntries())
	issues := len(m.leaseIssueEntries())
	return fmt.Sprintf("LEASES · %d held %s · %d %s",
		leases, plural(leases, "lease"),
		issues, plural(issues, "issue"))
}

// leaseHeldIssueEntries keeps the issues that hold at least one lease,
// preserving the Workflows order.
func leaseHeldIssueEntries(entries []leaseIssueEntry) []leaseIssueEntry {
	held := make([]leaseIssueEntry, 0, len(entries))
	for _, entry := range entries {
		if len(entry.Leases) > 0 {
			held = append(held, entry)
		}
	}
	return held
}

// leaseWaitIssueEntries keeps the issues waiting for at least one lease, sorted
// by waiting duration with the longest wait first. Issues whose wait instant is
// absent, unreadable or in the future follow the measured waits; ties preserve
// the Workflows order.
func leaseWaitIssueEntries(entries []leaseIssueEntry, now time.Time) []leaseIssueEntry {
	waiting := make([]leaseIssueEntry, 0, len(entries))
	for _, entry := range entries {
		if len(entry.Waiting) > 0 {
			waiting = append(waiting, entry)
		}
	}
	sort.SliceStable(waiting, func(left, right int) bool {
		leftDuration, leftKnown := leaseSinceDuration(waiting[left].WaitSince, now)
		rightDuration, rightKnown := leaseSinceDuration(waiting[right].WaitSince, now)
		if leftKnown != rightKnown {
			return leftKnown
		}
		if !leftKnown {
			return false
		}
		return leftDuration > rightDuration
	})
	return waiting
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

// leaseListDisplayLines renders each held lease with its holder indented four
// characters below it, prefixed HELD BY.
func leaseListDisplayLines(entries []leaseEntry) []leaseDisplayLine {
	if len(entries) == 0 {
		return []leaseDisplayLine{{text: "no leases held", entry: -1}}
	}
	lines := make([]leaseDisplayLine, 0, len(entries)*2)
	for index, entry := range entries {
		lines = append(lines,
			leaseDisplayLine{text: entry.Lease, entry: index, top: true},
			leaseDisplayLine{text: "    HELD BY " + entry.Issue, entry: index},
		)
	}
	return lines
}

// leaseDurationWidth is the fixed width of the DURATION column. The duration
// format uses a three-character hours field and two-character minutes and
// seconds fields, so every duration occupies the same width and the h, m and s
// markers align down the column.
const leaseDurationWidth = 12

// leaseHeldColumnGap separates the DURATION and LOCATOR columns.
const leaseHeldColumnGap = "  "

// leaseSinceDuration reports how long an entry has been waiting or held from a
// writer-recorded start instant. Absent, unreadable or future instants have no
// measurable duration.
func leaseSinceDuration(since string, now time.Time) (time.Duration, bool) {
	stamp := strings.TrimSpace(since)
	if stamp == "" {
		return 0, false
	}
	start, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || now.Before(start) {
		return 0, false
	}
	return now.Sub(start), true
}

// leaseDuration renders a fixed-width duration in a DURATION column: a
// right-aligned hours field followed by zero-padded minutes and seconds, e.g.
// "123h 02m 03s". An absent or unreadable starting instant has no duration to
// show, and a stamp after the frame instant is omitted rather than displayed
// as a negative age.
func leaseDuration(since string, now time.Time) string {
	duration, ok := leaseSinceDuration(since, now)
	if !ok {
		return ""
	}
	total := int64(duration / time.Second)
	hours := total / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60
	return fmt.Sprintf("%3dh %02dm %02ds", hours, minutes, seconds)
}

func leaseDurationCell(since string, now time.Time) string {
	duration := leaseDuration(since, now)
	if duration == "" {
		return strings.Repeat(" ", leaseDurationWidth)
	}
	return duration
}

// leaseHeldColumnHeading is the fixed column-header line for the HELD pane.
func leaseHeldColumnHeading() string {
	return line("DURATION", leaseDurationWidth) + leaseHeldColumnGap + "LOCATOR"
}

// leaseHeldLocatorCell places a locator in the LOCATOR column after the fixed
// DURATION column.
func leaseHeldLocatorCell(duration, locator string) string {
	return duration + leaseHeldColumnGap + locator
}

// leaseHeldDisplayLines renders each holding issue with its held duration once
// in the DURATION column and its issue locator in the LOCATOR column, with each
// held lease prefixed HOLDS below it at the start of the LOCATOR column. The
// duration is shown only when the writer recorded the issue's lease acquisition
// instant.
func leaseHeldDisplayLines(entries []leaseIssueEntry, now time.Time) []leaseDisplayLine {
	if len(entries) == 0 {
		return []leaseDisplayLine{{text: "no held leases", entry: -1}}
	}
	blankDuration := strings.Repeat(" ", leaseDurationWidth)
	lines := make([]leaseDisplayLine, 0, len(entries)*2)
	for index, entry := range entries {
		lines = append(lines, leaseDisplayLine{
			text:          leaseHeldLocatorCell(leaseDurationCell(entry.HeldAcquiredAt, now), entry.Issue),
			entry:         index,
			top:           true,
			bracketOffset: leaseDurationWidth + len(leaseHeldColumnGap),
			holdsLease:    len(entry.Leases) > 0,
			waitsLease:    len(entry.Waiting) > 0,
		})
		for _, lease := range entry.Leases {
			locator := "HOLDS " + lease
			lines = append(lines, leaseDisplayLine{
				text:  leaseHeldLocatorCell(blankDuration, locator),
				entry: index,
			})
		}
	}
	return lines
}

// leaseAheadWidth is the width of the AHEAD column in the WAIT LEASES table.
const leaseAheadWidth = 5

// leaseWaitDurationColumn is the column where DURATION begins after AHEAD.
const leaseWaitDurationColumn = leaseAheadWidth + len(leaseHeldColumnGap)

// leaseWaitLocatorColumn is the column where LOCATOR begins after AHEAD and
// DURATION.
const leaseWaitLocatorColumn = leaseWaitDurationColumn + leaseDurationWidth + len(leaseHeldColumnGap)

// leaseWaitColumnHeading is the fixed column-header line for the WAIT pane.
func leaseWaitColumnHeading() string {
	return leaseWaitRow("AHEAD", line("DURATION", leaseDurationWidth), "LOCATOR")
}

// leaseWaitRow lays a WAIT row out with AHEAD, DURATION and LOCATOR columns.
func leaseWaitRow(ahead, duration, locator string) string {
	return textwidth.PadLeft(ahead, leaseAheadWidth) +
		leaseHeldColumnGap + duration + leaseHeldColumnGap + locator
}

// leaseWaitDisplayLines renders each waiting request with its recorded FIFO
// waiters-ahead count, its waiting duration once, and its waiting leases nested
// below the issue with AWAITS aligned at the LOCATOR column. Entries arrive in
// longest-wait-first order from leaseWaitIssueEntries.
func leaseWaitDisplayLines(entries []leaseIssueEntry, now time.Time) []leaseDisplayLine {
	if len(entries) == 0 {
		return []leaseDisplayLine{{text: "no waiting leases", entry: -1}}
	}
	lines := make([]leaseDisplayLine, 0, len(entries)*3)
	blankDuration := strings.Repeat(" ", leaseDurationWidth)
	for index, entry := range entries {
		ahead := "-"
		if entry.Ahead != nil {
			ahead = strconv.Itoa(*entry.Ahead)
		}
		lines = append(lines, leaseDisplayLine{
			text:          leaseWaitRow(ahead, leaseDurationCell(entry.WaitSince, now), entry.Issue),
			entry:         index,
			top:           true,
			bracketOffset: leaseWaitLocatorColumn,
			holdsLease:    len(entry.Leases) > 0,
			waitsLease:    len(entry.Waiting) > 0,
		})
		for _, lease := range entry.Waiting {
			lines = append(lines, leaseDisplayLine{
				text:  leaseWaitRow("", blankDuration, "AWAITS "+lease),
				entry: index,
			})
		}
	}
	return lines
}

// openLeases switches the body to the Leases view. It leaves the board's rows
// and records untouched so returning to Workflows loses nothing.
// leaseOrderNow is the frame instant used to order waiting entries during key
// handling. Before the first Leases frame it falls back to the last read
// instant; with neither, every duration is unmeasured and Workflows order stands.
func (m *Model) leaseOrderNow() time.Time {
	if !m.leaseNow.IsZero() {
		return m.leaseNow
	}
	return m.ReadAt
}

func (m *Model) openLeases() {
	m.LeasesOpen = true
	all := m.leaseIssueEntries()
	m.clampLeaseSelections(len(m.leaseEntries()), len(leaseHeldIssueEntries(all)), len(leaseWaitIssueEntries(all, m.leaseOrderNow())))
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
	return m.Focus == FocusLeaseList || m.Focus == FocusLeaseHeld || m.Focus == FocusLeaseWait
}

// leaseFocusOrder is the Tab cycle in the Leases view: tab layer, left lease
// list, right top HELD pane, right bottom WAIT pane.
func (m *Model) leaseFocusOrder() []int {
	return []int{FocusTabs, FocusLeaseList, FocusLeaseHeld, FocusLeaseWait}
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
	all := m.leaseIssueEntries()
	m.clampLeaseSelections(len(m.leaseEntries()), len(leaseHeldIssueEntries(all)), len(leaseWaitIssueEntries(all, m.leaseOrderNow())))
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
		m.setLeaseFocus(FocusLeaseHeld)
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

func (m *Model) clampLeaseSelections(leaseCount, heldCount, waitCount int) {
	m.LeaseSelected = clampLeaseSelectionIndex(m.LeaseSelected, leaseCount)
	m.LeaseHeldSelected = clampLeaseSelectionIndex(m.LeaseHeldSelected, heldCount)
	m.LeaseWaitSelected = clampLeaseSelectionIndex(m.LeaseWaitSelected, waitCount)
}

func clampLeaseSelectionIndex(selected, count int) int {
	if count <= 0 {
		return 0
	}
	if selected < 0 {
		return 0
	}
	if selected >= count {
		return count - 1
	}
	return selected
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
	all := m.leaseIssueEntries()
	held := leaseHeldIssueEntries(all)
	waiting := leaseWaitIssueEntries(all, m.leaseOrderNow())
	m.LeaseSelected = clampLeaseSelectionIndex(m.LeaseSelected, len(m.leaseEntries()))
	m.LeaseHeldSelected = clampLeaseSelectionIndex(m.LeaseHeldSelected, len(held))
	m.LeaseWaitSelected = clampLeaseSelectionIndex(m.LeaseWaitSelected, len(waiting))

	leaseRows := m.leaseListRows
	if leaseRows < 1 {
		leaseRows = 1
	}
	ensureLeaseDisplayVisible(leaseListDisplayLines(m.leaseEntries()), m.LeaseSelected, &m.LeaseOffset, leaseRows)
	heldRows := m.leaseHeldRows
	if heldRows < 1 {
		heldRows = 1
	}
	ensureLeaseDisplayVisible(leaseHeldDisplayLines(held, m.ReadAt), m.LeaseHeldSelected, &m.LeaseHeldOffset, heldRows)
	waitRows := m.leaseWaitRows
	if waitRows < 1 {
		waitRows = 1
	}
	ensureLeaseDisplayVisible(leaseWaitDisplayLines(waiting, m.leaseOrderNow()), m.LeaseWaitSelected, &m.LeaseWaitOffset, waitRows)
}

func (m *Model) moveLeaseSelection(delta int) {
	switch m.Focus {
	case FocusLeaseHeld:
		entries := leaseHeldIssueEntries(m.leaseIssueEntries())
		if len(entries) == 0 {
			return
		}
		m.LeaseHeldSelected = clampLeaseSelectionIndex(m.LeaseHeldSelected+delta, len(entries))
	case FocusLeaseWait:
		entries := leaseWaitIssueEntries(m.leaseIssueEntries(), m.leaseOrderNow())
		if len(entries) == 0 {
			return
		}
		m.LeaseWaitSelected = clampLeaseSelectionIndex(m.LeaseWaitSelected+delta, len(entries))
	case FocusLeaseList:
		entries := m.leaseEntries()
		if len(entries) == 0 {
			return
		}
		m.LeaseSelected = clampLeaseSelectionIndex(m.LeaseSelected+delta, len(entries))
	default:
		return
	}
	m.ensureLeaseVisibility()
}

func (m *Model) moveLeasePage(delta int) {
	rows := m.leaseListRows
	switch m.Focus {
	case FocusLeaseHeld:
		rows = m.leaseHeldRows
	case FocusLeaseWait:
		rows = m.leaseWaitRows
	}
	if rows < 1 {
		rows = 1
	}
	m.moveLeaseSelection(delta * rows)
}

func (m *Model) setLeaseEdge(last bool) {
	all := m.leaseIssueEntries()
	switch m.Focus {
	case FocusLeaseHeld:
		entries := leaseHeldIssueEntries(all)
		if len(entries) == 0 {
			return
		}
		if last {
			m.LeaseHeldSelected = len(entries) - 1
		} else {
			m.LeaseHeldSelected = 0
		}
	case FocusLeaseWait:
		entries := leaseWaitIssueEntries(all, m.leaseOrderNow())
		if len(entries) == 0 {
			return
		}
		if last {
			m.LeaseWaitSelected = len(entries) - 1
		} else {
			m.LeaseWaitSelected = 0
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
			var text string
			if item.bracketOffset > 0 && item.bracketOffset < width {
				prefixText := item.text
				if len(prefixText) > item.bracketOffset {
					prefixText = prefixText[:item.bracketOffset]
				}
				prefix := line(prefixText, item.bracketOffset)
				text = prefix + bracketLine(item.text[len(prefixText):], width-item.bracketOffset)
			} else {
				text = bracketLine(item.text, width)
			}
			if focused {
				cell = style(text, selectStyle, colour)
			} else {
				cell = style(text, selectionStyle, colour)
			}
		} else if item.heading {
			cell = style(line(item.text, width), boldStyle, colour)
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

// leasePaneDividerHeading renders a horizontal pane divider line matching the
// Workflows middle pane's log divider: a rule interrupted by the section label.
func leasePaneDividerHeading(label string, width int) string {
	label = " " + label + " "
	fill := width - displayWidth(label) - 2
	if fill < 0 {
		fill = 0
	}
	return "──" + label + strings.Repeat("─", fill)
}

// leasesBody renders the full-body Leases view: held leases on the left, and
// the right side split into a top pane of issues holding leases (HELD) and a
// bottom pane of issues waiting for leases (WAIT). Each pane scrolls on its own.
func (m *Model) leasesBody(width, rows int, now time.Time, colour bool) []string {
	if rows < 1 {
		return nil
	}
	m.leaseNow = now
	leaseRows := m.leaseEntries()
	allIssues := m.leaseIssueEntries()
	heldIssues := leaseHeldIssueEntries(allIssues)
	waitIssues := leaseWaitIssueEntries(allIssues, now)
	m.clampLeaseSelections(len(leaseRows), len(heldIssues), len(waitIssues))
	left, right := leasePaneWidths(width)
	// The Leases title bar and HELD LEASES divider heading are rendered in the
	// header band; this is the column-header line directly below them.
	lines := []string{
		line("", left) +
			paneDivider(" | ", colour) +
			bar(leaseHeldColumnHeading(), right, colour),
	}
	if rows < 2 {
		return lines
	}

	// Below the column-header line, the right side is split into equal top and
	// bottom sections. The bottom WAIT heading sits at the midpoint of the body.
	contentRows := rows - 1
	areaRows := rows
	topSection := areaRows / 2
	if topSection < 1 {
		topSection = 1
	}
	bottomSection := areaRows - topSection
	if bottomSection < 1 {
		bottomSection = 1
	}
	topDataRows := topSection - 1
	if topDataRows < 0 {
		topDataRows = 0
	}
	bottomDataRows := bottomSection - 2 // WAIT divider heading plus column-header row
	if bottomDataRows < 0 {
		bottomDataRows = 0
	}
	waitDataRows := bottomDataRows
	m.leaseListRows = contentRows
	m.leaseHeldRows = topDataRows
	m.leaseWaitRows = waitDataRows

	leftLines := leaseListDisplayLines(leaseRows)
	heldLines := leaseHeldDisplayLines(heldIssues, now)
	waitLines := leaseWaitDisplayLines(waitIssues, now)
	leftVisible := contentRows
	heldVisible := topDataRows
	if heldVisible < 1 {
		heldVisible = 1
	}
	waitVisible := waitDataRows
	if waitVisible < 1 {
		waitVisible = 1
	}
	ensureLeaseDisplayVisible(leftLines, m.LeaseSelected, &m.LeaseOffset, leftVisible)
	ensureLeaseDisplayVisible(heldLines, m.LeaseHeldSelected, &m.LeaseHeldOffset, heldVisible)
	ensureLeaseDisplayVisible(waitLines, m.LeaseWaitSelected, &m.LeaseWaitOffset, waitVisible)
	clampLeaseOffset(&m.LeaseOffset, len(leftLines), leftVisible)
	clampLeaseOffset(&m.LeaseHeldOffset, len(heldLines), heldVisible)
	clampLeaseOffset(&m.LeaseWaitOffset, len(waitLines), waitVisible)

	leftScrollbar := contentRows > 0 && len(leftLines) > contentRows
	leftWidth := left
	leftBarStart, leftBarSize := 0, 0
	if leftScrollbar {
		leftWidth = left - 1
		leftBarStart, leftBarSize = scrollThumb(contentRows, len(leftLines), m.LeaseOffset)
	}
	heldScrollbar := topDataRows > 0 && len(heldLines) > topDataRows
	heldWidth := right
	heldBarStart, heldBarSize := 0, 0
	if heldScrollbar {
		heldWidth = right - 1
		heldBarStart, heldBarSize = scrollThumb(topDataRows, len(heldLines), m.LeaseHeldOffset)
	}
	waitScrollbar := waitDataRows > 0 && len(waitLines) > waitDataRows
	waitWidth := right
	waitBarStart, waitBarSize := 0, 0
	if waitScrollbar {
		waitWidth = right - 1
		waitBarStart, waitBarSize = scrollThumb(waitDataRows, len(waitLines), m.LeaseWaitOffset)
	}

	for slot := 0; slot < contentRows; slot++ {
		leftCell := leasePaneCell(leftLines, m.LeaseOffset+slot, slot, m.LeaseSelected,
			m.Focus == FocusLeaseList, leftWidth, colour, leftScrollbar, leftBarStart, leftBarSize)
		var rightCell string
		switch {
		case slot < topDataRows:
			rightCell = leasePaneCell(heldLines, m.LeaseHeldOffset+slot, slot, m.LeaseHeldSelected,
				m.Focus == FocusLeaseHeld, heldWidth, colour, heldScrollbar, heldBarStart, heldBarSize)
		case slot == topDataRows:
			rightCell = bar(leasePaneDividerHeading("WAIT LEASES", right), right, colour)
		case slot == topDataRows+1:
			rightCell = bar(leaseWaitColumnHeading(), right, colour)
		default:
			waitSlot := slot - topDataRows - 2
			rightCell = leasePaneCell(waitLines, m.LeaseWaitOffset+waitSlot, waitSlot, m.LeaseWaitSelected,
				m.Focus == FocusLeaseWait, waitWidth, colour, waitScrollbar, waitBarStart, waitBarSize)
		}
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
	pane, next := "leases", "held"
	switch m.Focus {
	case FocusLeaseHeld:
		pane, next = "held", "wait"
	case FocusLeaseWait:
		pane, next = "wait", "tabs"
	case FocusTabs:
		pane = "tabs"
	}
	return "leases · " + pane + " | ↑/↓ · PgUp/Dn · Home/End · ←/→ pane · Tab→" + next + " · Esc close · R refresh · q quit"
}
