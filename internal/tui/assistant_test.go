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

	"github.com/ayode-institute/oribi/internal/assistant"
)

type fakeAssistant struct {
	started  int
	sent     []string
	stopped  int
	selected []assistant.Option
	events   chan assistant.Event
}

func (f *fakeAssistant) Start(Question) error { f.started++; return nil }
func (f *fakeAssistant) Send(_ Question, text string) error {
	f.sent = append(f.sent, text)
	return nil
}
func (f *fakeAssistant) Stop(Question) { f.stopped++ }
func (f *fakeAssistant) RecordSelection(_ Question, option assistant.Option) {
	f.selected = append(f.selected, option)
}
func (f *fakeAssistant) Events() <-chan assistant.Event { return f.events }

func assistantModel() (*Model, *fakeAssistant, Question) {
	model := questionModel()
	model.Answer = func(AnswerRequest) (string, error) { return "answered", nil }
	model.QuestionSelected = 0
	port := &fakeAssistant{events: make(chan assistant.Event, 4)}
	model.AssistantPort = port
	model.Questions[0].LaunchFile = "/run/steps/implemented-1/launch.json"
	return model, port, model.Questions[0]
}

// A opens the assistant for an answerable escalation; the assistant's own turn
// supplies the conversation and options.
func TestAssistantOpensAndRendersOptions(t *testing.T) {
	model, port, question := assistantModel()
	model.key("escalations")
	model.key("assistant")
	if model.Assistant == nil || port.started != 1 {
		t.Fatalf("assistant = %+v started = %d", model.Assistant, port.started)
	}
	model.applyAssistant(assistant.Event{Key: assistantKey(question), Message: assistant.Message{
		Role: "assistant", Text: "Two choices.", Options: []assistant.Option{
			{Label: "Renew the lease", Answer: "Renew and retry.", Rationale: "Restores BUILD-2."},
			{Label: "Stop", Answer: "Return the work."},
		},
	}})
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(rows, "\n")
	for _, want := range []string{"AI ASSISTANT", "Two choices.", "OPTIONS", "Renew the lease", "Restores BUILD-2."} {
		if !strings.Contains(joined, want) {
			t.Fatalf("assistant view lacks %q:\n%s", want, joined)
		}
	}
	model.key("v")
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.Contains(strings.Join(rows, "\n"), "Renew and retry.") {
		t.Fatal("v did not show the exact option answer")
	}
}

// The input sends a message; the selected option is recorded and submitted as
// the answer to the requesting ticket.
func TestAssistantConversesAndSelectsAnAnswer(t *testing.T) {
	model, port, question := assistantModel()
	model.key("escalations")
	model.key("assistant")
	model.applyAssistant(assistant.Event{Key: assistantKey(question), Message: assistant.Message{
		Role: "assistant", Text: "Choose.", Options: []assistant.Option{
			{Label: "One", Answer: "Answer one"}, {Label: "Two", Answer: "Answer two"},
		},
	}})
	// The options take focus when they arrive; Tab returns to the input.
	model.key("tab")
	for _, character := range "why?" {
		model.key("text:" + string(character))
	}
	model.key("enter")
	if len(port.sent) != 1 || port.sent[0] != "why?" {
		t.Fatalf("sent = %v", port.sent)
	}
	model.key("tab")
	model.key("down")
	model.key("enter")
	if !model.Assistant.Confirm {
		t.Fatal("Enter on an option did not ask for confirmation")
	}
	model.key("y")
	if len(port.selected) != 1 || port.selected[0].Answer != "Answer two" {
		t.Fatalf("selected = %+v", port.selected)
	}
	if model.pendingAnswer == nil || model.pendingAnswer.Answer != "Answer two" ||
		model.pendingAnswer.Ticket != question.Ticket {
		t.Fatalf("pending answer = %+v", model.pendingAnswer)
	}
	if model.Assistant != nil {
		t.Fatal("the assistant view stayed open after an answer was captured")
	}
}

func TestAssistantFitsTheMinimumHeight(t *testing.T) {
	model, _, question := assistantModel()
	model.key("escalations")
	model.key("assistant")
	model.applyAssistant(assistant.Event{Key: assistantKey(question), Message: assistant.Message{
		Role: "assistant", Text: strings.Repeat("long ", 200), Options: []assistant.Option{
			{Label: "One", Answer: "A"}, {Label: "Two", Answer: "B"}, {Label: "Three", Answer: "C"},
			{Label: "Four", Answer: "D"}, {Label: "Five", Answer: "E"}, {Label: "Six", Answer: "F"},
		},
	}})
	rows := split(model.Render(MinimumWidth, MinimumHeight, sampleStats(), &hostSampler{}, time.Now(), false))
	if len(rows) != MinimumHeight {
		t.Fatalf("rows = %d, want %d", len(rows), MinimumHeight)
	}
}

func TestAssistantKeyIsAdvertisedForAnAnswerableQuestion(t *testing.T) {
	model, _, _ := assistantModel()
	model.key("escalations")
	if hint := model.hintBar(); !strings.Contains(hint, "A)ssistant") {
		t.Fatalf("hint = %q, want A)ssistant", hint)
	}
}

func TestAssistantIsOfferedOnlyForAnAnswerableQuestion(t *testing.T) {
	model := questionModel()
	port := &fakeAssistant{events: make(chan assistant.Event, 1)}
	model.AssistantPort = port
	model.key("escalations")
	model.QuestionSelected = 1
	model.key("assistant")
	if model.Assistant != nil || port.started != 0 || model.QuestionNotice == "" {
		t.Fatalf("assistant = %+v started = %d notice = %q", model.Assistant, port.started, model.QuestionNotice)
	}
}
