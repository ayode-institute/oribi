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
)

func questionModel() *Model {
	model := jobModel()
	model.Questions = []Question{
		{
			Key: "job-1", Issue: "o/p#1", Ticket: 7, Step: "implemented-1",
			Status: "open", At: "2026-12-21T10:00:00Z", Owner: "human:operator",
			Question: "Which path should the route take?", Finding: "no arbiter is configured",
			Decision: "escalate", Reason: "no arbiter is configured", Open: true, Answerable: true,
			QuestionRecord: "/run/steps/implemented-1/question.json",
			DecisionRef:    "/run/steps/implemented-1/escalation.json",
			CorrelationID:  "q-1",
		},
		{
			Key: "job-1", Issue: "o/p#1", Ticket: 8, Step: "planned-1",
			Status: "answered", At: "2026-12-21T09:00:00Z", Owner: "human:operator",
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
		"QUESTIONS", "1 open · 1 answered · 2 recorded",
		"> open", "o/p#1", "implemented-1", "Which path should the route take?",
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
