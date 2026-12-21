// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
)

// In text mode every printable rune is text, so an answer can use the keys that
// are otherwise bindings. Enter, Backspace and Ctrl+C keep their meaning.
func TestReadKeysInTextModeDeliversText(t *testing.T) {
	var mode atomic.Bool
	mode.Store(true)
	keys := make(chan string, 16)
	go readKeysWithText(strings.NewReader("q rf\x7f\r\x03"), keys, &mode)
	got := []string{}
	for key := range keys {
		got = append(got, key)
	}
	want := []string{"text:q", "text: ", "text:r", "text:f", "backspace", "enter", "quit"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

func TestReadKeysOutsideTextModeKeepsTheBindings(t *testing.T) {
	keys := make(chan string, 4)
	go readKeys(strings.NewReader("aR"), keys)
	got := []string{}
	for key := range keys {
		got = append(got, key)
	}
	if strings.Join(got, "|") != "answer|refresh" {
		t.Fatalf("keys = %v", got)
	}
}

func answerModel(t *testing.T, submit func(AnswerRequest) (string, error)) *Model {
	t.Helper()
	model := &Model{
		Focus: FocusJobs, Selected: 0, Answer: submit,
		Rows: []Row{{
			Key: "proj-00000001", Verdict: "suspended",
			Escalation: &Escalation{
				Ticket: 7, CorrelationID: "esc-1", Owner: "human:operator",
				Question: "Which approach?", Reason: "needs a human",
				Reference: "/run/state/escalation.json",
			},
		}},
	}
	model.entries = model.flatten(80, model.ReadAt)
	return model
}

func TestAnswerPromptSubmitsTheCapturedEscalation(t *testing.T) {
	var submitted AnswerRequest
	model := answerModel(t, func(request AnswerRequest) (string, error) {
		submitted = request
		return "ticket 7 queued", nil
	})
	if !model.CanAnswer() {
		t.Fatal("an escalation row was not answerable")
	}
	if !model.key("answer") {
		t.Fatal("answer quit the view")
	}
	if model.AnswerPrompt == nil {
		t.Fatal("answer did not open the prompt")
	}
	for _, key := range []string{"text:U", "text:s", "text:e"} {
		model.key(key)
	}
	if model.AnswerPrompt.Text != "Use" {
		t.Fatalf("text = %q", model.AnswerPrompt.Text)
	}
	model.key("enter")
	if model.AnswerPrompt != nil || model.AnswerNotice != "answering…" {
		t.Fatalf("prompt=%+v notice=%q", model.AnswerPrompt, model.AnswerNotice)
	}
	request := model.takePendingAnswer()
	if request == nil || request.Ticket != 7 || request.CorrelationID != "esc-1" ||
		request.Question != "Which approach?" || request.Answer != "Use" {
		t.Fatalf("request = %+v", request)
	}
	summary, err := model.Answer(*request)
	model.applyAnswer(answerMsg{request: *request, summary: summary, err: err})
	if submitted.Ticket != 7 || submitted.Answer != "Use" {
		t.Fatalf("submitted = %+v", submitted)
	}
	if model.AnswerNotice != "ticket 7 queued" || !model.AnswerRequested {
		t.Fatalf("notice=%q requested=%t", model.AnswerNotice, model.AnswerRequested)
	}
}

func TestAnswerPromptKeepsTheTextWhenElandRefuses(t *testing.T) {
	model := answerModel(t, func(AnswerRequest) (string, error) {
		return "", errors.New("correlationId does not match")
	})
	model.key("answer")
	model.key("text:U")
	model.key("enter")
	request := model.takePendingAnswer()
	if request == nil {
		t.Fatal("Enter did not capture a request")
	}
	summary, err := model.Answer(*request)
	model.applyAnswer(answerMsg{request: *request, summary: summary, err: err})
	if model.AnswerPrompt == nil || model.AnswerPrompt.Text != "U" {
		t.Fatalf("prompt = %+v, want the text kept for correction", model.AnswerPrompt)
	}
	if !strings.Contains(model.AnswerNotice, "does not match") {
		t.Fatalf("notice = %q", model.AnswerNotice)
	}
	if model.AnswerRequested {
		t.Fatal("a failed answer requested a refresh")
	}
}

func TestAnswerPromptCancelsWithoutSubmitting(t *testing.T) {
	called := false
	model := answerModel(t, func(AnswerRequest) (string, error) {
		called = true
		return "", nil
	})
	model.key("answer")
	model.key("text:U")
	model.key("escape")
	if called {
		t.Fatal("Escape submitted the answer")
	}
	if model.AnswerPrompt != nil || model.AnswerNotice != "answer cancelled" {
		t.Fatalf("prompt=%+v notice=%q", model.AnswerPrompt, model.AnswerNotice)
	}
}

func TestAnswerIsOfferedOnlyForAnAnswerableEscalation(t *testing.T) {
	model := answerModel(t, func(AnswerRequest) (string, error) { return "", nil })
	if hint := model.hintBar(); !strings.Contains(hint, "a)nswer") {
		t.Fatalf("hint = %q, want the answer binding", hint)
	}
	model.Rows[0].Escalation = nil
	if model.CanAnswer() {
		t.Fatal("a row without an escalation was answerable")
	}
	if hint := model.hintBar(); strings.Contains(hint, "a)nswer") {
		t.Fatalf("hint = %q, want no answer binding", hint)
	}
}
