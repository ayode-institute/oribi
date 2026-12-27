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
)

func questionModel() *Model {
	model := jobModel()
	model.Questions = []Question{
		{
			Key: "job-1", Issue: "o/p#1", Ticket: 7, Step: "implemented-1",
			Status: "OPEN", Actor: "human", At: "2026-12-21T10:00:00Z", Owner: "human:operator",
			Question: "Which path should the route take?", Finding: "no arbiter is configured",
			Decision: "escalate", Reason: "no arbiter is configured", Open: true, Answerable: true,
			QuestionRecord: "/run/steps/implemented-1/question.json",
			DecisionRef:    "/run/steps/implemented-1/escalation.json",
			CorrelationID:  "q-1",
		},
		{
			Key: "job-1", Issue: "o/p#1", Ticket: 8, Step: "planned-1",
			Status: "resolved", Actor: "arbiter", At: "2026-12-21T09:00:00Z", Owner: "human:operator",
			Question: "Which scope?", Decision: "answer", Answer: "The narrow one.",
			CorrelationID: "q-2", ResponseRecord: "/run/steps/planned-1/query.response.json",
		},
	}
	return model
}

// e opens the full-body questions list; the selected question and its response
// are stated below the list.
func TestQuestionsViewListsQuestionsAndResponses(t *testing.T) {
	model := questionModel()
	model.key("escalations")
	if !model.QuestionsOpen {
		t.Fatal("e did not open the questions view")
	}
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(rows, "\n")
	for _, want := range []string{
		"QUESTIONS", "1 question pending · 1 escalation pending · 0 decisions pending · 1 resolved · 2 recorded",
		"[ OPEN", "o/p#1", "implemented-1", "Which path should the route take?]", "ACTOR", "human",
		"QUESTION DETAIL", "response  not recorded", "escalation",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("questions view lacks %q:\n%s", want, joined)
		}
	}

	// The second row's response is shown when it is selected.
	model.key("down")
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined = strings.Join(rows, "\n")
	if !strings.Contains(joined, "response  answer: The narrow one.") {
		t.Fatalf("answered question's response is missing:\n%s", joined)
	}
}

// Enter returns to the board on the question's issue and closes the view.
func TestQuestionsViewEnterSelectsTheIssue(t *testing.T) {
	model := questionModel()
	model.key("escalations")
	model.key("enter")
	if model.QuestionsOpen {
		t.Fatal("Enter did not close the questions view")
	}
	if model.Selected != 0 {
		t.Fatalf("selected row = %d, want the question's issue", model.Selected)
	}
	if model.Focus != FocusJobs {
		t.Fatalf("focus = %d, want the job list", model.Focus)
	}
}

// The answer key is offered only for an open, answerable escalation and opens
// the same prompt the board uses.
func TestQuestionsViewAnswerOpensThePrompt(t *testing.T) {
	model := questionModel()
	model.Answer = func(AnswerRequest) (string, error) { return "answered", nil }
	model.key("escalations")
	if !strings.Contains(model.hintBar(), "a)nswer") {
		t.Fatalf("hint = %q, want the answer key", model.hintBar())
	}
	model.key("answer")
	if model.AnswerPrompt == nil {
		t.Fatal("a did not open the answer prompt")
	}
	if model.AnswerPrompt.Ticket != 7 || model.AnswerPrompt.CorrelationID != "q-1" {
		t.Fatalf("prompt = %+v", model.AnswerPrompt)
	}
	if model.QuestionsOpen {
		t.Fatal("the answer prompt must leave the questions view")
	}
}

// The questions view fits the minimum screen and still states that no rows were
// recorded rather than drawing an empty table.
func TestQuestionsViewFitsTheMinimumHeight(t *testing.T) {
	model := questionModel()
	model.Questions = nil
	model.key("escalations")
	rows := split(model.Render(MinimumWidth, MinimumHeight, sampleStats(), &hostSampler{}, time.Now(), false))
	if len(rows) != MinimumHeight {
		t.Fatalf("rows = %d, want %d", len(rows), MinimumHeight)
	}
	if !strings.Contains(strings.Join(rows, "\n"), "no questions recorded for the live rows") {
		t.Fatalf("empty view did not state the absence:\n%s", strings.Join(rows, "\n"))
	}
}

// Escape closes the view and returns the board unchanged.
func TestQuestionsViewEscapeCloses(t *testing.T) {
	model := questionModel()
	model.key("escalations")
	model.key("escape")
	if model.QuestionsOpen {
		t.Fatal("Escape did not close the questions view")
	}
	if strings.Contains(model.Frame(160, 30, false), "QUESTIONS") {
		t.Fatal("the questions view is still drawn")
	}
}

// historyQuestionModel carries a history pane whose rows are deliberately out
// of order, plus one row for another issue that the top-pane filter must hide
// until that issue is selected there.
func historyQuestionModel() *Model {
	model := questionModel()
	model.QuestionHistory = []Question{
		{
			Issue: "o/p#1", CorrelationID: "q-old", Step: "planned-1",
			Status: "resolved", Actor: "arbiter", At: "2026-12-21T08:00:00Z",
			Question: "Old history question?", Answer: "Old answer.",
		},
		{
			Issue: "o/p#1", CorrelationID: "q-new", Step: "implemented-2",
			Status: "resolved", Actor: "arbiter", At: "2026-12-21T12:00:00Z",
			Question: "New history question?", Answer: "New answer.",
		},
		{
			Issue: "o/p#2", CorrelationID: "q-hist", Step: "triaged-1",
			Status: "resolved", Actor: "arbiter", At: "2026-12-21T13:00:00Z",
			Question: "History-only question?", Answer: "History-only answer.",
		},
	}
	return model
}

// The history pane is filtered to the issue selected in the current list, is
// newest first, and its detail follows the history cursor when focused.
func TestQuestionsHistoryOrdersNewestFirstAndDetailsTheSelection(t *testing.T) {
	model := historyQuestionModel()
	model.key("escalations")
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(rows, "\n")
	for _, want := range []string{
		"QUESTION HISTORY", "o/p#1", "newest first",
		"New history question?", "Old history question?",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("history pane lacks %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "History-only question?") {
		t.Fatalf("history showed another issue's row:\n%s", joined)
	}
	if strings.Contains(joined, "New history answer.") {
		t.Fatalf("the detail is following the current list before the pane is focused:\n%s", joined)
	}

	model.key("right")
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined = strings.Join(rows, "\n")
	for _, want := range []string{
		"QUESTION HISTORY DETAIL", "New history question?",
		"response  answer: New answer.",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("history detail lacks %q:\n%s", want, joined)
		}
	}

	model.key("down")
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined = strings.Join(rows, "\n")
	if !strings.Contains(joined, "Old history question?") ||
		!strings.Contains(joined, "response  answer: Old answer.") {
		t.Fatalf("the second history row is not detailed:\n%s", joined)
	}
}

// Moving the current-list selection to another issue switches the history
// filter to that issue's records.
func TestQuestionsHistoryFollowsTheCurrentIssueFilter(t *testing.T) {
	model := historyQuestionModel()
	model.Questions = append(model.Questions, Question{
		Issue: "o/p#2", Status: "resolved", Actor: "arbiter", Step: "triaged-1",
		At: "2026-12-21T13:00:00Z", Question: "Current o/p#2 question?",
		Answer: "Current o/p#2 answer.", CorrelationID: "q-current-2",
	})
	model.key("escalations")
	joined := strings.Join(split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)), "\n")
	if !strings.Contains(joined, "New history question?") || strings.Contains(joined, "History-only question?") {
		t.Fatalf("initial filter did not restrict history to o/p#1:\n%s", joined)
	}
	model.key("down")
	model.key("down")
	joined = strings.Join(split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)), "\n")
	for _, want := range []string{"Current o/p#2 question?", "History-only question?", "QUESTION HISTORY · o/p#2"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("history did not follow o/p#2 selection (missing %q):\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "New history question?") {
		t.Fatalf("history still showed o/p#1 after selecting o/p#2:\n%s", joined)
	}
}

// The detail block names the issue as well as the question and response.
func TestQuestionDetailNamesTheIssueAndResponse(t *testing.T) {
	model := historyQuestionModel()
	model.Questions = append(model.Questions, Question{
		Issue: "o/p#2", Status: "resolved", Actor: "arbiter", Step: "triaged-1",
		At: "2026-12-21T13:00:00Z", Question: "Current o/p#2 question?",
		Answer: "Current o/p#2 answer.", CorrelationID: "q-current-2",
	})
	model.QuestionSelected = len(model.Questions) - 1
	model.key("escalations")
	model.key("right")
	joined := strings.Join(split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)), "\n")
	for _, want := range []string{
		"issue     o/p#2",
		"question  History-only question?",
		"response  answer: History-only answer.",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("detail lacks %q:\n%s", want, joined)
		}
	}
}

// Switching back to the current list gives the detail back to the current
// selection.
func TestQuestionsHistoryFocusReturnsToTheCurrentList(t *testing.T) {
	model := historyQuestionModel()
	model.key("escalations")
	model.key("right")
	model.key("left")
	joined := strings.Join(split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)), "\n")
	if !strings.Contains(joined, "QUESTION DETAIL") || strings.Contains(joined, "QUESTION HISTORY DETAIL") {
		t.Fatalf("the detail did not return to the current list:\n%s", joined)
	}
	if !strings.Contains(joined, "Which path should the route take?") {
		t.Fatalf("the current question is not detailed:\n%s", joined)
	}
}

// The history pane fits the minimum screen; the frame's height is a contract.
func TestQuestionsHistoryFitsTheMinimumHeight(t *testing.T) {
	model := historyQuestionModel()
	model.key("escalations")
	rows := split(model.Render(MinimumWidth, MinimumHeight, sampleStats(), &hostSampler{}, time.Now(), false))
	if len(rows) != MinimumHeight {
		t.Fatalf("rows = %d, want %d", len(rows), MinimumHeight)
	}
}

// An answered decision ticket is history, not an open decision: its status says
// answered and its detail states the decision, reason and authority.
func TestQuestionHistoryDetailsAnAnsweredDecision(t *testing.T) {
	model := questionModel()
	model.QuestionHistory = []Question{{
		Kind: "decision", Status: "resolved", Actor: "human", Issue: "o/p#1", Ticket: 38,
		At: "2026-12-22T13:10:22Z", Decision: "authorize",
		Reason: "Plan is approved", AuthorizedBy: "human:operator",
		DecidedAt: "2026-12-22T13:10:22Z",
	}}
	model.key("escalations")
	model.key("right")
	joined := strings.Join(split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)), "\n")
	for _, want := range []string{
		"resolved", "authorize · Plan is approved", "human",
		"DECISION HISTORY DETAIL", "decision  authorize",
		"reason    Plan is approved", "authorized human:operator",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("decision history lacks %q:\n%s", want, joined)
		}
	}
}

// Pending questions, escalations and decisions are counted separately, and
// resolved includes answered questions and answered decisions.
func TestQuestionCountsSeparatesPendingCountersAndResolved(t *testing.T) {
	counts := questionCounts([]Question{
		{Issue: "o/p#1", Status: "OPEN", Open: true, Answerable: true},
		{Issue: "o/p#1", Kind: "decision", Status: "OPEN", Open: true},
		{Issue: "o/p#1", Status: "resolved", Answer: "done"},
		{Issue: "o/p#1", Kind: "decision", Status: "resolved", Decision: "authorize"},
	})
	if counts.PendingQuestions != 1 || counts.PendingEscalations != 1 ||
		counts.PendingDecisions != 1 || counts.Resolved != 2 {
		t.Fatalf("counts = %+v, want 1/1/1 pending and 2 resolved", counts)
	}
}

// Tab moves the cursor through the current list, the history list and the detail
// pane; the detail follows the focused history row, including an open question.
func TestQuestionsTabMovesAcrossPanesAndHistoryOpenIssueDetails(t *testing.T) {
	model := questionModel()
	model.key("escalations")
	if model.Focus != FocusQuestionList {
		t.Fatalf("focus = %d, want current list", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusQuestionHistory || !model.QuestionHistoryFocus {
		t.Fatalf("focus = %d history=%t, want history pane", model.Focus, model.QuestionHistoryFocus)
	}
	joined := strings.Join(split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)), "\n")
	for _, want := range []string{"QUESTION HISTORY DETAIL", "Which path should the route take?", "response  not recorded", "options   answer"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("history open selection detail lacks %q:\n%s", want, joined)
		}
	}
	model.key("down")
	joined = strings.Join(split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)), "\n")
	if !strings.Contains(joined, "response  answer: The narrow one.") {
		t.Fatalf("history selection did not update the bottom pane:\n%s", joined)
	}
	model.key("tab")
	if model.Focus != FocusQuestionDetail {
		t.Fatalf("focus = %d, want detail pane", model.Focus)
	}
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	before := model.QuestionDetailCursor
	model.key("down")
	if model.QuestionDetailCursor <= before {
		t.Fatalf("detail cursor = %d, want it to move down from %d", model.QuestionDetailCursor, before)
	}
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	bodyCursor := 0
	for _, row := range rows[HeaderBandRows:] {
		if strings.Contains(row, selectStyle) {
			bodyCursor++
		}
	}
	if bodyCursor != 1 {
		t.Fatalf("detail focus drew %d inverse cursors in the body, want exactly 1", bodyCursor)
	}
}

// The selected current and history rows keep their bracket indication when the
// cursor moves to another Escalations pane; inverse-white stays only on the
// focused row.
func TestEscalationsSelectionsStayBracketedAcrossPanes(t *testing.T) {
	model := questionModel()
	model.key("escalations")
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	bracketed := func(rows []string) []string {
		selected := []string{}
		for _, row := range rows[HeaderBandRows:] {
			if strings.Contains(row, "[ OPEN") && strings.Contains(row, "o/p#1") {
				selected = append(selected, row)
			}
		}
		return selected
	}
	initial := bracketed(rows)
	if len(initial) != 2 {
		t.Fatalf("initial bracketed rows = %d, want current and history rows:\n%s", len(initial), strings.Join(rows, "\n"))
	}
	model.key("tab")
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	mid := bracketed(rows)
	if len(mid) != 2 {
		t.Fatalf("history-focus bracketed rows = %d, want current and history rows", len(mid))
	}
	selects, selections := 0, 0
	for _, row := range mid {
		if strings.Contains(row, selectStyle) {
			selects++
		}
		if strings.Contains(row, selectionStyle) {
			selections++
		}
	}
	if selects != 1 || selections != 1 {
		t.Fatalf("history focus drew %d inverse and %d bracketed-only rows, want 1 each", selects, selections)
	}
	model.key("tab")
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	for _, row := range bracketed(rows) {
		if strings.Contains(row, selectStyle) || !strings.Contains(row, selectionStyle) {
			t.Fatalf("detail focus list row = %q, want bracketed-only selection", row)
		}
	}
	detailFocus := 0
	for _, row := range rows[HeaderBandRows:] {
		if strings.Contains(row, "[issue") && strings.Contains(row, selectStyle) {
			detailFocus++
		}
	}
	if detailFocus != 1 {
		t.Fatalf("detail focus drew %d inverse bracketed detail lines, want 1", detailFocus)
	}
}

// The status and actor columns use one uppercase OPEN for live human action
// and lowercase recorded outcomes with a responsible actor.
func TestQuestionStatusAndActorVocabulary(t *testing.T) {
	cases := []struct {
		question Question
		status   string
		actor    string
	}{
		{Question{Status: "OPEN"}, "OPEN", "human"},
		{Question{Status: "waiting"}, "waiting", "arbiter"},
		{Question{Status: "resolved", Actor: "policy"}, "resolved", "policy"},
		{Question{Status: "unresolved"}, "unresolved", ""},
		{Question{Status: "unknown"}, "unknown", ""},
		{Question{Status: "unreadable"}, "unreadable", ""},
	}
	for _, test := range cases {
		if got := questionStatus(test.question); got != test.status {
			t.Errorf("questionStatus(%+v) = %q, want %q", test.question, got, test.status)
		}
		if got := questionActor(test.question); got != test.actor {
			t.Errorf("questionActor(%+v) = %q, want %q", test.question, got, test.actor)
		}
	}
}

// The list header and row data share the same column order: STATUS, ACTOR,
// ISSUE, TICKET, STEP, AGE, QUESTION.
func TestQuestionsHeaderMatchesActorColumnOrder(t *testing.T) {
	model := questionModel()
	model.key("escalations")
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	header, row := "", ""
	for _, line := range rows {
		if strings.Contains(line, "STATUS") && strings.Contains(line, "ACTOR") {
			header = line
			continue
		}
		if strings.Contains(line, "[ OPEN") {
			row = line
			break
		}
	}
	if header == "" || row == "" {
		t.Fatalf("missing header or row:\n%s", strings.Join(rows, "\n"))
	}
	statusAt := strings.Index(header, "STATUS")
	actorAt := strings.Index(header, "ACTOR")
	issueAt := strings.Index(header, "ISSUE")
	if !(statusAt < actorAt && actorAt < issueAt) {
		t.Fatalf("header columns out of order: %q", header)
	}
	if got := strings.Index(row, "OPEN"); got < statusAt || got > actorAt {
		t.Fatalf("status cell at %d, want between STATUS(%d) and ACTOR(%d): %q", got, statusAt, actorAt, row)
	}
	if got := strings.Index(row, "human"); got < actorAt || got > issueAt {
		t.Fatalf("actor cell at %d, want between ACTOR(%d) and ISSUE(%d): %q", got, actorAt, issueAt, row)
	}
	if got := strings.Index(row, "o/p#1"); got < issueAt {
		t.Fatalf("issue cell at %d, want after ISSUE(%d): %q", got, issueAt, row)
	}
}

// The current list scrolls to its last row and states its overflow with a
// scrollbar, so rows below the fold are reachable rather than hidden.
func TestQuestionsCurrentPaneScrollsToTheLastRow(t *testing.T) {
	model := questionModel()
	model.Questions = nil
	for index := 1; index <= 8; index++ {
		model.Questions = append(model.Questions, Question{
			Issue: "o/p#1", Status: "resolved", Actor: "arbiter", Step: "planned-1",
			Ticket: uint64(index), At: "2026-12-21T09:00:00Z",
			Question: "Question number " + fmt.Sprint(index) + "?",
			Answer:   "answer", CorrelationID: "q-" + fmt.Sprint(index),
		})
	}
	model.key("escalations")
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	// The first list pane's rows carry the scrollbar track while overflowing.
	tracked := false
	for _, row := range rows[HeaderBandRows+2 : HeaderBandRows+2+model.questionListRows] {
		if strings.HasSuffix(row, "│") || strings.HasSuffix(row, "█") {
			tracked = true
		}
	}
	if !tracked {
		t.Fatalf("overflowing current list has no scrollbar:\n%s", strings.Join(rows, "\n"))
	}
	for index := 0; index < 7; index++ {
		model.key("down")
		rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	}
	if !strings.Contains(strings.Join(rows, "\n"), "Question number 8?") {
		t.Fatalf("last current row is hidden below the bottom-most line:\n%s", strings.Join(rows, "\n"))
	}
}

// The current list renders in the Workflows pane's row order even when the
// supplied questions arrive in another order.
func TestQuestionsCurrentPaneOrdersLikeWorkflows(t *testing.T) {
	model := questionModel()
	model.Rows = []Row{
		{Key: "job-a", Verdict: "working", Idle: "1s", Step: "api-checked-2"},
		{Key: "job-b", Verdict: "stalled", Idle: "2m0s", Step: "api-checked-2"},
	}
	model.Questions = []Question{
		{Key: "job-b", Issue: "o/b#2", Ticket: 2, Step: "planned-1", Status: "resolved", Actor: "arbiter", At: "2026-12-21T10:00:00Z", Question: "Second issue?", Answer: "yes", CorrelationID: "q-b"},
		{Key: "job-a", Issue: "o/a#1", Ticket: 1, Step: "planned-1", Status: "resolved", Actor: "arbiter", At: "2026-12-21T09:00:00Z", Question: "First issue?", Answer: "yes", CorrelationID: "q-a"},
	}
	model.key("escalations")
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	first := rows[HeaderBandRows+2]
	second := rows[HeaderBandRows+3]
	if !strings.Contains(first, "o/a#1") || !strings.Contains(second, "o/b#2") {
		t.Fatalf("current pane order is not the Workflows order:\nfirst = %q\nsecond = %q", first, second)
	}
}

// Enter on a Workflows job line jumps to that issue's Escalations line, picks
// its first open history row, and lands the cursor on the detail options line.
func TestEnterOnWorkflowJobOpensEscalationOptions(t *testing.T) {
	model := questionModel()
	model.Rows = []Row{
		{Key: "job-a", Issue: "o/a#1", Verdict: "working", Idle: "1s", Step: "api-checked-2"},
		{Key: "job-b", Issue: "o/b#2", Verdict: "suspended", WorkflowStatus: "suspended", SuspensionReason: "question", Idle: "5m", Step: "implemented-1"},
	}
	model.Questions = []Question{
		{Key: "job-b", Issue: "o/b#2", Ticket: 9, Step: "implemented-1", Status: "OPEN", Actor: "human",
			At: "2026-12-21T12:00:00Z", Question: "Current issue B?", Open: true, Answerable: true, CorrelationID: "q-b"},
		{Key: "job-a", Issue: "o/a#1", Ticket: 3, Step: "planned-1", Status: "resolved", Actor: "arbiter",
			At: "2026-12-21T09:00:00Z", Question: "Issue A?", Answer: "yes", CorrelationID: "q-a"},
	}
	model.QuestionHistory = []Question{
		{Issue: "o/b#2", Ticket: 9, Step: "implemented-1", Status: "resolved", Actor: "arbiter",
			At: "2026-12-21T13:00:00Z", Question: "Newer resolved B?", Answer: "yes", CorrelationID: "q-b-new"},
		{Issue: "o/b#2", Ticket: 8, Step: "planned-1", Status: "OPEN", Actor: "human",
			At: "2026-12-21T11:00:00Z", Question: "First open B?", Open: true, Answerable: true, CorrelationID: "q-b-open"},
	}
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	model.Selected = 1 // job-b
	if !model.key("enter") {
		t.Fatal("enter quit the view")
	}
	if !model.QuestionsOpen {
		t.Fatal("enter on a job line did not open the Escalations view")
	}
	if model.Focus != FocusQuestionDetail {
		t.Fatalf("focus = %d, want the detail pane", model.Focus)
	}
	if model.QuestionSelected != 1 || strings.TrimSpace(model.selectedCurrentIssue()) != "o/b#2" {
		t.Fatalf("selected question = %d issue=%q, want issue o/b#2 in the current list", model.QuestionSelected, model.selectedCurrentIssue())
	}
	if !model.QuestionHistoryFocus || model.QuestionHistorySelected != 1 {
		t.Fatalf("history focus=%t selected=%d, want first open history row at index 1", model.QuestionHistoryFocus, model.QuestionHistorySelected)
	}
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	detail := model.questionDetailLines(159)
	wantCursor := questionOptionsLine(detail)
	if wantCursor < 0 {
		t.Fatalf("selected open question has no options line:\n%s", strings.Join(detail, "\n"))
	}
	if model.QuestionDetailCursor != wantCursor {
		t.Fatalf("detail cursor = %d, want options line %d:\n%s", model.QuestionDetailCursor, wantCursor, strings.Join(detail, "\n"))
	}
}
