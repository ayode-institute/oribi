// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/render"
)

func queueTestQueues() []render.QueueInfo {
	return []render.QueueInfo{
		{ID: "launch", Kind: "launch", Name: "launch", Depth: 2, Inflight: 1,
			OldestEnqueuedAt: "2026-12-29T12:00:00Z"},
		{ID: "queue:board", Kind: "work", Name: "board", Partition: "board", Depth: 3,
			Inflight: 1, LeasesExpiring: 1, DeadLetter: 2,
			AvailableAt: "2026-12-30T12:00:00Z", OldestEnqueuedAt: "2026-12-30T10:00:00Z"},
		{ID: "deadletter:board", Kind: "deadletter", Name: "board (dead-letter)", Partition: "board",
			Depth: 2, DeadLetter: 2},
	}
}

func queueTestModel() *Model {
	model := testModel()
	model.Queues = queueTestQueues()
	return model
}

func queueTestMessages() render.QueueMessagesView {
	return render.QueueMessagesView{
		Queue: render.QueueInfo{ID: "queue:board", Kind: "work", Name: "board", Partition: "board",
			Depth: 2, Inflight: 1, LeasesExpiring: 1, DeadLetter: 2},
		ReadAt: "2026-12-30T12:00:00Z",
		Messages: []render.QueueMessage{
			{
				Index: 0, Seq: 1, ID: "board#1", Kind: "board-transition", State: "inflight",
				Attempts: 1, MaxAttempts: 3, EnqueuedAt: "2026-12-30T11:59:00Z",
				Lease:   &render.QueueLease{ID: "board#1", Seq: 1, Owner: "worker:1", LeaseUntil: "2026-12-30T12:01:00Z"},
				Message: json.RawMessage(`{"z":1,"a":{"y":"hello","b":[1,2]},"attempts":1,"nullable":null}`),
			},
			{
				Index: 1, Seq: 2, ID: "board#2", Kind: "board-transition", State: "queued",
				MaxAttempts: 3, EnqueuedAt: "2026-12-30T11:58:00Z",
				Message: json.RawMessage(`{"second":true}`),
			},
		},
	}
}

func queueTestDeadLetters() render.QueueMessagesView {
	return render.QueueMessagesView{
		Queue: render.QueueInfo{ID: "deadletter:board", Kind: "deadletter", Name: "board (dead-letter)",
			Partition: "board", Depth: 1, DeadLetter: 1},
		ReadAt: "2026-12-30T12:00:00Z",
		Messages: []render.QueueMessage{
			{
				Index: 0, Seq: 9, ID: "board#9", Kind: "board-transition", State: "dead-letter",
				Attempts: 5, Reason: "exit 1", At: "2026-12-30T09:00:00Z", Error: "boom",
				Message: json.RawMessage(`{"id":"board#9","seq":9,"kind":"board-transition","attempts":5,"reason":"exit 1","lastError":"boom","at":"2026-12-30T09:00:00Z"}`),
			},
		},
	}
}

func queueBodyPanes(t *testing.T, model *Model, width, height int, colour bool) (left, middle, right []string) {
	t.Helper()
	rows := split(model.Render(width, height, sampleStats(), &hostSampler{}, time.Now(), colour))
	for _, row := range rows[HeaderBandRows : len(rows)-1] {
		var cells []string
		if colour {
			cells = splitPaneCells(row, 3)
		} else {
			cells = splitPaneCells(row, 3)
		}
		if len(cells) != 3 {
			t.Fatalf("queue body row lacks three panes: %q", row)
		}
		left = append(left, strings.TrimRight(cells[0], " "))
		middle = append(middle, strings.TrimRight(cells[1], " "))
		right = append(right, strings.TrimRight(cells[2], " "))
	}
	return left, middle, right
}

func TestQueueViewCtrlQOpensThreeEqualPanes(t *testing.T) {
	model := queueTestModel()
	model.key("ctrl-q")
	if !model.QueuesOpen || model.Focus != FocusQueueList {
		t.Fatalf("ctrl-q: QueuesOpen=%t focus=%d", model.QueuesOpen, model.Focus)
	}
	if model.activeTabIndex() != 5 {
		t.Fatalf("active tab = %d, want Queue", model.activeTabIndex())
	}
	coloured := split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(coloured[HeaderBandRows-2], "\x1b[4mQ\x1b[24mueue") {
		t.Fatalf("tab row = %q, want underlined Queue accelerator", coloured[HeaderBandRows-2])
	}
	plain := split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	heading := plain[HeaderBandRows-1]
	for _, want := range []string{"QUEUE", "MESSAGES", "MESSAGE"} {
		if !strings.Contains(heading, want) {
			t.Fatalf("pane row headings = %q, missing %q", heading, want)
		}
	}
	if got := displayWidth(heading); got != 240 {
		t.Fatalf("heading width = %d, want 240", got)
	}
	if strings.Contains(plain[HeaderBandRows], "MESSAGES") {
		t.Fatalf("column headings leaked below the pane row: %q", plain[HeaderBandRows])
	}

	for _, width := range []int{143, 160, 240} {
		widths := equalPaneWidths(width, 3)
		maximum, minimum := maxInt(widths[0], maxInt(widths[1], widths[2])), minInt(widths[0], minInt(widths[1], widths[2]))
		if maximum-minimum > 1 {
			t.Fatalf("width %d: panes = %v, want even thirds", width, widths)
		}
		left, middle, right := queueBodyPanes(t, model, width, 30, false)
		if len(left) != 30-HeaderBandRows-1 {
			t.Fatalf("width %d: body row count = %d", width, len(left))
		}
		if strings.TrimSpace(left[0]) == "" || strings.TrimSpace(middle[0]) == "" && !strings.Contains(left[0], "board") {
			t.Fatalf("width %d: left pane missing queue: %q", width, left[0])
		}
		for index := range left {
			if strings.Contains(left[index], "board (dead-letter)") && !strings.Contains(strings.Join(left, "\n"), "count=2") {
				t.Fatalf("width %d: dead-letter count missing: %q", width, left)
			}
		}
		_ = right
	}

	left, _, _ := queueBodyPanes(t, model, 240, 30, false)
	joined := strings.Join(left, "\n")
	for _, want := range []string{"launch", "depth=2 inflight=1", "board  depth=3 inflight=1 dlq=2 expiring=1", "board (dead-letter)  count=2"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("left pane missing %q:\n%s", want, joined)
		}
	}
}

func TestQueueViewSelectionAndJQPreservesMessage(t *testing.T) {
	model := queueTestModel()
	model.key("ctrl-q")
	model.QueueSelected = 1
	model.applyQueueMessages(queueTestMessages(), "queue:board", "")
	plain := split(model.Render(240, 40, sampleStats(), &hostSampler{}, time.Now(), false))
	left, middle, right := queueBodyPanes(t, model, 240, 40, false)
	if strings.Contains(plain[HeaderBandRows], "reading") {
		t.Fatalf("still reading after apply: %q", plain[HeaderBandRows])
	}
	if !strings.Contains(strings.Join(middle, "\n"), "#1 board-transition inflight 1/3") ||
		!strings.Contains(strings.Join(middle, "\n"), "#2 board-transition queued") {
		t.Fatalf("middle pane messages = %q", middle)
	}
	if strings.Index(strings.Join(middle, "\n"), "#1") > strings.Index(strings.Join(middle, "\n"), "#2") {
		t.Fatalf("middle pane order not head first: %q", middle)
	}
	rightText := strings.Join(right, "\n")
	for _, want := range []string{
		"queue      queue:board",
		"summary    kind=work depth=2 inflight=1 leases-expiring=1 dead-letter=2",
		"state      inflight",
		"seq        1",
		"id         board#1",
		"kind       board-transition",
		"attempts   1/3",
		"lease      worker:1 until 2026-12-30T12:01:00Z id=board#1 seq=1",
		`"z": 1`,
		`"a": {`,
		`"y": "hello"`,
		`"b": [`,
		`"nullable": null`,
	} {
		if !strings.Contains(rightText, want) {
			t.Fatalf("right pane missing %q:\n%s", want, rightText)
		}
	}
	if !(strings.Index(rightText, `"z": 1`) < strings.Index(rightText, `"a": {`) &&
		strings.Index(rightText, `"a": {`) < strings.Index(rightText, `"y": "hello"`) &&
		strings.Index(rightText, `"y": "hello"`) < strings.Index(rightText, `"b": [`)) {
		t.Fatalf("JSON key order not preserved:\n%s", rightText)
	}

	// Colour output carries jq's palette; plain output carries no escapes.
	_, _, colouredRight := queueBodyPanes(t, model, 240, 40, true)
	colouredText := strings.Join(colouredRight, "\n")
	if !strings.Contains(colouredText, jqKey+`"z"`+resetStyle) || !strings.Contains(colouredText, jqString+`"hello"`+resetStyle) {
		t.Fatalf("jq colours missing:\n%s", colouredText)
	}
	for _, row := range plain {
		if strings.Contains(row, "\x1b[") {
			t.Fatalf("plain Queue frame carries an escape: %q", row)
		}
	}

	// Moving to the second message clears the first message's metadata and JSON.
	model.key("tab")
	if model.Focus != FocusQueueMessages {
		t.Fatalf("tab focus = %d, want messages", model.Focus)
	}
	model.key("down")
	_, middle, right = queueBodyPanes(t, model, 240, 40, false)
	middleText := strings.Join(middle, "\n")
	if !strings.Contains(middleText, "[#2 board-transition queued") || strings.Contains(middleText, "[#1 ") {
		t.Fatalf("selected message rows = %q", middle)
	}
	rightText = strings.Join(right, "\n")
	if !strings.Contains(rightText, `"second": true`) || strings.Contains(rightText, `"z": 1`) {
		t.Fatalf("right pane did not follow selection:\n%s", rightText)
	}
	if strings.Contains(rightText, "lease      ") {
		t.Fatalf("queued message kept previous lease metadata:\n%s", rightText)
	}

	// Moving back to the queue list and down to the dead-letter queue installs
	// dead-letter metadata and ignores a stale response for the old queue.
	model.key("left")
	model.key("down")
	if model.QueueSelected != 2 {
		t.Fatalf("queue selection = %d, want dead-letter", model.QueueSelected)
	}
	model.applyQueueMessages(queueTestMessages(), "queue:board", "")
	if len(model.QueueMessages) != 0 {
		t.Fatalf("stale response for old queue was accepted: %+v", model.QueueMessages)
	}
	model.applyQueueMessages(queueTestDeadLetters(), "deadletter:board", "")
	_, _, right = queueBodyPanes(t, model, 240, 40, false)
	rightText = strings.Join(right, "\n")
	for _, want := range []string{
		"queue      deadletter:board",
		"state      dead-letter",
		"attempts   5",
		"reason     exit 1",
		"at         2026-12-30T09:00:00Z",
		"error      boom",
		`"lastError": "boom"`,
	} {
		if !strings.Contains(rightText, want) {
			t.Fatalf("dead-letter right pane missing %q:\n%s", want, rightText)
		}
	}
	_ = left
}

func TestQueueViewRefreshPreservesSelectedQueue(t *testing.T) {
	model := queueTestModel()
	model.key("ctrl-q")
	model.QueueSelected = 1
	model.applyQueueMessages(queueTestMessages(), "queue:board", "")
	view := render.QueueListView{ReadAt: "2026-12-30T12:01:00Z", Queues: []render.QueueInfo{
		{ID: "launch", Kind: "launch", Name: "launch", Depth: 1},
		{ID: "queue:board", Kind: "work", Name: "board", Partition: "board", Depth: 4},
		{ID: "deadletter:board", Kind: "deadletter", Name: "board (dead-letter)", Partition: "board", Depth: 2},
	}}
	model.applyQueues(view, "")
	if model.QueueSelected != 1 || model.selectedQueueID() != "queue:board" {
		t.Fatalf("selected queue = %d %q, want board", model.QueueSelected, model.selectedQueueID())
	}
	if len(model.QueueMessages) != 2 {
		t.Fatalf("messages were dropped by an unrelated queue refresh: %d", len(model.QueueMessages))
	}
}

func TestQueueViewEmptyPendingErrorAndScroll(t *testing.T) {
	model := testModel()
	model.key("ctrl-q")
	model.QueuesPending = true
	plain := split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(plain[HeaderBandRows:], "\n")
	if !strings.Contains(joined, "reading queues…") {
		t.Fatalf("pending queue view missing reading state:\n%s", joined)
	}
	model.applyQueues(render.QueueListView{}, "eland unavailable")
	if model.QueuesErr != "eland unavailable" || !strings.Contains(model.hintBar(), "refresh failed: eland unavailable") {
		t.Fatalf("queue error = %q hint=%q", model.QueuesErr, model.hintBar())
	}

	model = queueTestModel()
	model.QueueSelected = 1
	model.key("ctrl-q")
	model.applyQueues(render.QueueListView{Queues: queueTestQueues()}, "")
	model.applyQueueMessages(render.QueueMessagesView{Queue: render.QueueInfo{ID: "queue:board"},
		Messages: []render.QueueMessage{}}, "queue:board", "")
	model.applyQueueMessages(render.QueueMessagesView{}, "queue:board", "store offline")
	_, _, right := queueBodyPanes(t, model, 240, 30, false)
	if !strings.Contains(strings.Join(right, "\n"), "messages unavailable: store offline") {
		t.Fatalf("message error missing: %q", right)
	}

	// A long message scrolls with End/Home and PageUp/PageDown while the right
	// pane holds focus.
	big := queueTestModel()
	big.key("ctrl-q")
	big.QueueSelected = 1
	var fields []string
	for index := 0; index < 60; index++ {
		fields = append(fields, fmt.Sprintf(`"field%02d": %d`, index, index))
	}
	raw := "{" + strings.Join(fields, ",") + "}"
	big.applyQueueMessages(render.QueueMessagesView{
		Queue:    render.QueueInfo{ID: "queue:board", Kind: "work", Name: "board"},
		Messages: []render.QueueMessage{{Index: 0, Seq: 1, ID: "big", Kind: "big", State: "queued", Message: json.RawMessage(raw)}},
	}, "queue:board", "")
	big.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	big.key("tab")
	big.key("tab")
	if big.Focus != FocusQueueMessage {
		t.Fatalf("focus = %d, want message", big.Focus)
	}
	big.key("end")
	if big.QueueJSONOffset == 0 {
		t.Fatal("End did not scroll the message pane")
	}
	_, _, right = queueBodyPanes(t, big, 240, 30, false)
	if !strings.Contains(strings.Join(right, "\n"), `"field59": 59`) {
		t.Fatalf("scrolled message pane missing last field:\n%s", strings.Join(right, "\n"))
	}
	big.key("home")
	if big.QueueJSONOffset != 0 {
		t.Fatalf("Home offset = %d, want 0", big.QueueJSONOffset)
	}
	big.key("page-down")
	if big.QueueJSONOffset == 0 {
		t.Fatal("PageDown did not scroll the message pane")
	}
	big.key("escape")
	if big.QueuesOpen || big.Focus != FocusJobs {
		t.Fatalf("escape: QueuesOpen=%t focus=%d", big.QueuesOpen, big.Focus)
	}
}
