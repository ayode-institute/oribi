// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ayode-institute/oribi/internal/render"
)

// openQueues switches the body to the Queue view.
func (m *Model) openQueues() {
	m.QueuesOpen = true
	m.clampQueueSelections()
	if m.Focus != FocusTabs {
		m.Focus = FocusQueueList
	}
	m.ensureQueueVisibility()
}

// closeQueues leaves the Queue view and returns the cursor to the board when it
// was inside one of the Queue panes.
func (m *Model) closeQueues() {
	m.QueuesOpen = false
	if m.isQueuePaneFocus() {
		m.Focus = FocusJobs
	}
}

func (m *Model) isQueuePaneFocus() bool {
	return m.Focus == FocusQueueList || m.Focus == FocusQueueMessages || m.Focus == FocusQueueMessage
}

// queueFocusOrder is the Tab cycle in the Queue view: tab layer, queue list,
// message list and the metadata/JSON pane.
func (m *Model) queueFocusOrder() []int {
	return []int{FocusTabs, FocusQueueList, FocusQueueMessages, FocusQueueMessage}
}

func (m *Model) cycleQueueFocus(delta int) {
	order := m.queueFocusOrder()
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
	m.setQueueFocus(order[next])
}

func (m *Model) setQueueFocus(focus int) {
	m.Focus = focus
	m.ensureQueueVisibility()
}

// queuesKey handles keys while the Queue view owns the body.
func (m *Model) queuesKey(pressed string) bool {
	switch pressed {
	case "quit":
		return false
	case "escape":
		m.closeQueues()
	case "tab":
		m.cycleQueueFocus(1)
	case "back-tab":
		m.cycleQueueFocus(-1)
	case "left":
		switch m.Focus {
		case FocusQueueMessages:
			m.setQueueFocus(FocusQueueList)
		case FocusQueueMessage:
			m.setQueueFocus(FocusQueueMessages)
		}
	case "right":
		switch m.Focus {
		case FocusQueueList:
			m.setQueueFocus(FocusQueueMessages)
		case FocusQueueMessages:
			m.setQueueFocus(FocusQueueMessage)
		}
	case "up":
		m.moveQueueFocused(-1)
	case "down":
		m.moveQueueFocused(1)
	case "page-up":
		m.moveQueueFocusedPage(-1)
	case "page-down":
		m.moveQueueFocusedPage(1)
	case "home":
		m.setQueueFocusedEdge(false)
	case "end":
		m.setQueueFocusedEdge(true)
	case "escalations":
		m.setActiveTab(1)
	}
	return true
}

func (m *Model) selectedQueue() (render.QueueInfo, bool) {
	if len(m.Queues) == 0 {
		return render.QueueInfo{}, false
	}
	index := m.QueueSelected
	if index < 0 {
		index = 0
	}
	if index >= len(m.Queues) {
		index = len(m.Queues) - 1
	}
	return m.Queues[index], true
}

func (m *Model) selectedQueueMessage() (render.QueueMessage, bool) {
	if len(m.QueueMessages) == 0 {
		return render.QueueMessage{}, false
	}
	index := m.QueueMessageSelected
	if index < 0 {
		index = 0
	}
	if index >= len(m.QueueMessages) {
		index = len(m.QueueMessages) - 1
	}
	return m.QueueMessages[index], true
}

func (m *Model) selectedQueueID() string {
	if queue, ok := m.selectedQueue(); ok {
		return queue.ID
	}
	return ""
}

func (m *Model) clampQueueSelections() {
	if len(m.Queues) == 0 {
		m.QueueSelected = 0
	} else {
		if m.QueueSelected < 0 {
			m.QueueSelected = 0
		}
		if m.QueueSelected >= len(m.Queues) {
			m.QueueSelected = len(m.Queues) - 1
		}
	}
	if len(m.QueueMessages) == 0 {
		m.QueueMessageSelected = 0
	} else {
		if m.QueueMessageSelected < 0 {
			m.QueueMessageSelected = 0
		}
		if m.QueueMessageSelected >= len(m.QueueMessages) {
			m.QueueMessageSelected = len(m.QueueMessages) - 1
		}
	}
}

// applyQueues replaces the queue list with one read's result, preserving the
// selected queue when it still exists. A failed read keeps the previous list.
func (m *Model) applyQueues(view render.QueueListView, failure string) {
	m.QueuesPending = false
	if failure != "" {
		m.QueuesErr = failure
		return
	}
	oldID := m.selectedQueueID()
	m.Queues = append([]render.QueueInfo(nil), view.Queues...)
	m.QueuesErr = view.Error
	if oldID != "" {
		found := false
		for index, queue := range m.Queues {
			if queue.ID == oldID {
				m.QueueSelected = index
				found = true
				break
			}
		}
		if !found {
			m.QueueSelected = 0
		}
	}
	m.clampQueueSelections()
	if m.selectedQueueID() != oldID {
		m.resetQueueMessages()
	}
	m.ensureQueueVisibility()
}

// applyQueueMessages installs one queue's messages when they still match the
// selected queue.
func (m *Model) applyQueueMessages(view render.QueueMessagesView, queueID, failure string) {
	if m.selectedQueueID() != queueID {
		return
	}
	m.QueueMessagesPending = false
	changedQueue := m.QueueMessagesKey != queueID
	m.QueueMessagesKey = queueID
	if failure != "" {
		m.QueueMessagesErr = failure
		return
	}
	m.QueueMessagesErr = ""
	oldID := ""
	if msg, ok := m.selectedQueueMessage(); ok {
		oldID = msg.ID
	}
	m.QueueMessages = append([]render.QueueMessage(nil), view.Messages...)
	m.QueueMessagesView = view.Queue
	if changedQueue {
		m.QueueMessageSelected, m.QueueMessageOffset = 0, 0
		m.QueueJSONOffset = 0
	} else if oldID != "" {
		found := false
		for index, message := range m.QueueMessages {
			if message.ID == oldID {
				m.QueueMessageSelected = index
				found = true
				break
			}
		}
		if !found {
			m.QueueMessageSelected = 0
		}
	}
	m.clampQueueSelections()
	m.ensureQueueVisibility()
}

func (m *Model) resetQueueMessages() {
	m.QueueMessages = nil
	m.QueueMessagesView = render.QueueInfo{}
	m.QueueMessagesKey = ""
	m.QueueMessagesPending = false
	m.QueueMessagesErr = ""
	m.QueueMessageSelected, m.QueueMessageOffset = 0, 0
	m.QueueJSONOffset = 0
	m.queueJSONCount = 0
}

func (m *Model) ensureQueueVisibility() {
	m.clampQueueSelections()
	ensureSelectionVisible(m.QueueSelected, &m.QueueOffset, len(m.Queues), m.queueListRows)
	ensureSelectionVisible(m.QueueMessageSelected, &m.QueueMessageOffset, len(m.QueueMessages), m.queueMessageRows)
	clampLeaseOffset(&m.QueueJSONOffset, m.queueJSONCount, m.queueJSONRows)
}

func (m *Model) moveQueueFocused(delta int) {
	switch m.Focus {
	case FocusQueueList:
		if len(m.Queues) == 0 {
			return
		}
		previous := m.QueueSelected
		m.QueueSelected += delta
		m.clampQueueSelections()
		if m.QueueSelected != previous {
			m.resetQueueMessages()
		}
	case FocusQueueMessages:
		if len(m.QueueMessages) == 0 {
			return
		}
		previous := m.QueueMessageSelected
		m.QueueMessageSelected += delta
		m.clampQueueSelections()
		if m.QueueMessageSelected != previous {
			m.QueueJSONOffset = 0
		}
	case FocusQueueMessage:
		m.QueueJSONOffset += delta
	default:
		return
	}
	m.ensureQueueVisibility()
}

func (m *Model) moveQueueFocusedPage(delta int) {
	rows := m.queueListRows
	switch m.Focus {
	case FocusQueueMessages:
		rows = m.queueMessageRows
	case FocusQueueMessage:
		rows = m.queueJSONRows
	}
	if rows < 1 {
		rows = 1
	}
	m.moveQueueFocused(delta * rows)
}

func (m *Model) setQueueFocusedEdge(last bool) {
	switch m.Focus {
	case FocusQueueList:
		if len(m.Queues) == 0 {
			return
		}
		if last {
			m.QueueSelected = len(m.Queues) - 1
		} else {
			m.QueueSelected = 0
		}
		m.resetQueueMessages()
	case FocusQueueMessages:
		if len(m.QueueMessages) == 0 {
			return
		}
		if last {
			m.QueueMessageSelected = len(m.QueueMessages) - 1
		} else {
			m.QueueMessageSelected = 0
		}
		m.QueueJSONOffset = 0
	case FocusQueueMessage:
		if last {
			m.QueueJSONOffset = m.queueJSONCount
		} else {
			m.QueueJSONOffset = 0
		}
	}
	m.ensureQueueVisibility()
}

func queueRowText(queue render.QueueInfo) string {
	name := strings.TrimSpace(queue.Name)
	if name == "" {
		name = queue.ID
	}
	switch queue.Kind {
	case "deadletter":
		return fmt.Sprintf("%s  count=%d", name, queue.Depth)
	case "launch":
		return fmt.Sprintf("%s  depth=%d inflight=%d", name, queue.Depth, queue.Inflight)
	default:
		text := fmt.Sprintf("%s  depth=%d inflight=%d", name, queue.Depth, queue.Inflight)
		if queue.DeadLetter > 0 {
			text += fmt.Sprintf(" dlq=%d", queue.DeadLetter)
		}
		if queue.LeasesExpiring > 0 {
			text += fmt.Sprintf(" expiring=%d", queue.LeasesExpiring)
		}
		return text
	}
}

func queueMessageRowText(message render.QueueMessage) string {
	key := fmt.Sprintf("#%d", message.Seq)
	if message.Seq == 0 && strings.TrimSpace(message.ID) != "" {
		key = message.ID
	}
	parts := []string{key}
	if strings.TrimSpace(message.Kind) != "" {
		parts = append(parts, message.Kind)
	}
	if strings.TrimSpace(message.State) != "" {
		parts = append(parts, message.State)
	}
	if message.MaxAttempts > 0 {
		parts = append(parts, fmt.Sprintf("%d/%d", message.Attempts, message.MaxAttempts))
	} else if message.Attempts > 0 {
		parts = append(parts, strconv.Itoa(message.Attempts))
	}
	return strings.Join(parts, " ")
}

func queueMetadataLines(queue render.QueueInfo, message render.QueueMessage) []string {
	lines := []string{}
	add := func(label, value string) {
		if strings.TrimSpace(value) != "" {
			lines = append(lines, fmt.Sprintf("%-10s %s", label, value))
		}
	}
	add("queue", queue.ID)
	summary := []string{}
	if strings.TrimSpace(queue.Kind) != "" {
		summary = append(summary, "kind="+queue.Kind)
	}
	summary = append(summary, fmt.Sprintf("depth=%d", queue.Depth))
	if queue.Kind != "deadletter" {
		summary = append(summary, fmt.Sprintf("inflight=%d", queue.Inflight))
	}
	if queue.LeasesExpiring > 0 {
		summary = append(summary, fmt.Sprintf("leases-expiring=%d", queue.LeasesExpiring))
	}
	if queue.DeadLetter > 0 {
		summary = append(summary, fmt.Sprintf("dead-letter=%d", queue.DeadLetter))
	}
	if queue.AvailableAt != "" {
		summary = append(summary, "available="+queue.AvailableAt)
	}
	if queue.OldestEnqueuedAt != "" {
		summary = append(summary, "oldest="+queue.OldestEnqueuedAt)
	}
	if queue.Error != "" {
		summary = append(summary, "error="+queue.Error)
	}
	add("summary", strings.Join(summary, " "))
	add("state", message.State)
	if message.Seq != 0 {
		add("seq", strconv.FormatUint(message.Seq, 10))
	}
	add("id", message.ID)
	add("kind", message.Kind)
	if message.Attempts > 0 || message.MaxAttempts > 0 {
		text := strconv.Itoa(message.Attempts)
		if message.MaxAttempts > 0 {
			text += "/" + strconv.Itoa(message.MaxAttempts)
		}
		add("attempts", text)
	}
	add("enqueued", message.EnqueuedAt)
	if message.Lease != nil {
		leaseParts := []string{}
		if message.Lease.Owner != "" {
			leaseParts = append(leaseParts, message.Lease.Owner)
		}
		if message.Lease.LeaseUntil != "" {
			leaseParts = append(leaseParts, "until "+message.Lease.LeaseUntil)
		}
		if message.Lease.ID != "" {
			leaseParts = append(leaseParts, "id="+message.Lease.ID)
		}
		if message.Lease.Seq != 0 {
			leaseParts = append(leaseParts, fmt.Sprintf("seq=%d", message.Lease.Seq))
		}
		add("lease", strings.Join(leaseParts, " "))
	}
	add("reason", message.Reason)
	add("at", message.At)
	add("error", message.Error)
	return lines
}

func (m *Model) queueJSONLines(queue render.QueueInfo, message render.QueueMessage, width int, colour bool) []string {
	if width < 1 {
		width = 1
	}
	meta := queueMetadataLines(queue, message)
	lines := []string{}
	for _, lineText := range meta {
		lines = append(lines, jobLogDisplayLines(lineText, width)...)
	}
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	raw := strings.TrimSpace(string(message.Message))
	if raw == "" {
		lines = append(lines, "(no message JSON recorded)")
		return lines
	}
	pretty := prettyJSONSegment(raw)
	if pretty == "" {
		pretty = raw
	}
	jsonLines := jobLogDisplayLines(pretty, width)
	if colour {
		jsonLines = colourJSONDetails(jsonLines)
	}
	lines = append(lines, jsonLines...)
	return lines
}

func (m *Model) selectedQueueDetailLines(width int, colour bool) []string {
	queue, queueOK := m.selectedQueue()
	if !queueOK {
		return []string{"no queue selected"}
	}
	if m.QueueMessagesPending {
		return []string{"reading messages…"}
	}
	if m.QueueMessagesErr != "" && m.QueueMessagesKey == queue.ID {
		return []string{"messages unavailable: " + m.QueueMessagesErr}
	}
	if m.QueueMessagesKey != queue.ID && len(m.QueueMessages) == 0 {
		return []string{"reading messages…"}
	}
	message, ok := m.selectedQueueMessage()
	if !ok {
		return []string{"no message selected"}
	}
	if m.QueueMessagesKey == queue.ID && m.QueueMessagesView.ID != "" {
		queue = m.QueueMessagesView
	}
	return m.queueJSONLines(queue, message, width, colour)
}

// queueTitleBar renders the Queue pane-row headings aligned with the body.
func queueTitleBar(width int) []string {
	widths := equalPaneWidths(width, 3)
	left, middle, right := widths[0], widths[1], widths[2]
	return []string{
		line("QUEUES", left),
		line("MESSAGES", middle),
		line("MESSAGE", right),
	}
}

// queueBody renders the full-body Queue view with three equal-width panes.
func (m *Model) queueBody(width, rows int, colour bool) []string {
	if rows < 1 {
		return nil
	}
	m.clampQueueSelections()
	widths := equalPaneWidths(width, 3)
	left, middle, right := widths[0], widths[1], widths[2]
	leftPaneWidth := maxInt(left-1, 1)
	middlePaneWidth := maxInt(middle-1, 1)
	m.queueListRows = rows
	m.queueMessageRows = rows
	m.queueJSONRows = rows

	lines := make([]string, 0, rows)
	// Left scrollbar and visible rows.
	queueScrollbar := len(m.Queues) > rows
	queueBarStart, queueBarSize := 0, 0
	if queueScrollbar {
		queueBarStart, queueBarSize = scrollThumb(rows, len(m.Queues), m.QueueOffset)
	}
	messageScrollbar := len(m.QueueMessages) > rows
	messageBarStart, messageBarSize := 0, 0
	if messageScrollbar {
		messageBarStart, messageBarSize = scrollThumb(rows, len(m.QueueMessages), m.QueueMessageOffset)
	}
	detailLines := m.selectedQueueDetailLines(maxInt(right-1, 1), colour)
	m.queueJSONCount = len(detailLines)
	detailScrollbar := len(detailLines) > rows
	detailBarStart, detailBarSize := 0, 0
	if detailScrollbar {
		detailBarStart, detailBarSize = scrollThumb(rows, len(detailLines), m.QueueJSONOffset)
	}
	clampLeaseOffset(&m.QueueJSONOffset, len(detailLines), rows)
	ensureSelectionVisible(m.QueueSelected, &m.QueueOffset, len(m.Queues), rows)
	ensureSelectionVisible(m.QueueMessageSelected, &m.QueueMessageOffset, len(m.QueueMessages), rows)

	for slot := 0; slot < rows; slot++ {
		var leftCell string
		if len(m.Queues) == 0 {
			message := "no queues"
			if m.QueuesPending {
				message = "reading queues…"
			} else if m.QueuesErr != "" {
				message = "queues unavailable: " + m.QueuesErr
			}
			if slot == 0 {
				leftCell = line(message, leftPaneWidth)
			} else {
				leftCell = line("", leftPaneWidth)
			}
		} else {
			index := m.QueueOffset + slot
			if index < len(m.Queues) {
				text := queueRowText(m.Queues[index])
				selected := index == m.QueueSelected
				leftCell = jobPaneCell(text, leftPaneWidth, selected, m.Focus == FocusQueueList, colour)
			} else {
				leftCell = line("", leftPaneWidth)
			}
		}
		if queueScrollbar {
			leftCell += scrollbarCell(slot, queueBarStart, queueBarSize)
		} else {
			leftCell += " "
		}

		var middleCell string
		if len(m.Queues) == 0 {
			middleCell = line("", middlePaneWidth)
		} else if len(m.QueueMessages) == 0 {
			if m.QueueMessagesErr != "" && slot == 0 {
				middleCell = line("messages unavailable: "+m.QueueMessagesErr, middlePaneWidth)
			} else if m.QueueMessagesPending && slot == 0 {
				middleCell = line("reading messages…", middlePaneWidth)
			} else if slot == 0 {
				middleCell = line("no messages", middlePaneWidth)
			} else {
				middleCell = line("", middlePaneWidth)
			}
		} else {
			index := m.QueueMessageOffset + slot
			if index < len(m.QueueMessages) {
				text := queueMessageRowText(m.QueueMessages[index])
				selected := index == m.QueueMessageSelected
				middleCell = jobPaneCell(text, middlePaneWidth, selected, m.Focus == FocusQueueMessages, colour)
			} else {
				middleCell = line("", middlePaneWidth)
			}
		}
		if messageScrollbar {
			middleCell += scrollbarCell(slot, messageBarStart, messageBarSize)
		} else {
			middleCell += " "
		}

		var rightCell string
		lineText := ""
		if m.QueueJSONOffset+slot < len(detailLines) {
			lineText = detailLines[m.QueueJSONOffset+slot]
		}
		if detailScrollbar {
			rightCell = padVisible(lineText, maxInt(right-1, 1)) + scrollbarCell(slot, detailBarStart, detailBarSize)
		} else {
			rightCell = padVisible(lineText, maxInt(right-1, 1)) + " "
		}
		lines = append(lines, leftCell+paneDivider(" | ", colour)+middleCell+paneDivider(" | ", colour)+rightCell)
	}
	for len(lines) < rows {
		lines = append(lines, line("", width))
	}
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return lines
}

// queueHintBar says what the Queue view accepts.
func (m *Model) queueHintBar() string {
	pane, next := "queues", "messages"
	switch m.Focus {
	case FocusQueueMessages:
		pane, next = "messages", "message"
	case FocusQueueMessage:
		pane, next = "message", "tabs"
	case FocusTabs:
		pane, next = "tabs", "queues"
	}
	status := fmt.Sprintf("queue · %s · %d queues", pane, len(m.Queues))
	if m.QueuesPending {
		status += " · reading…"
	}
	if m.QueuesErr != "" {
		status += " · refresh failed: " + m.QueuesErr
	}
	return status + " | ↑/↓ · PgUp/Dn · Home/End · ←/→ pane · Tab→" + next + " · Esc close · R refresh · q quit"
}
