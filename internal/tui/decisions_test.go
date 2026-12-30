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

	"github.com/ayode-institute/oribi/internal/textwidth"
)

func decisionModel() (*Model, *[]DecisionRequest, Question) {
	model := questionModel()
	model.Answer = func(AnswerRequest) (string, error) { return "answered", nil }
	model.Actor = "human:operator"
	requests := []DecisionRequest{}
	model.Decide = func(request DecisionRequest) (string, error) {
		requests = append(requests, request)
		return "decided", nil
	}
	decision := Question{
		Key: "job-1", Issue: "o/p#1", Ticket: 38, Step: "disposition", State: "disposition",
		Kind: "decision", Status: "decision", Open: true, Actionable: true, At: "2026-12-22T01:22:22Z",
		Finding: "routing refused: route-cycle-budget is unmet",
	}
	model.Questions = append(model.Questions, decision)
	model.QuestionSelected = len(model.Questions) - 1
	return model, &requests, decision
}

func TestDecisionRowIsCountedAndOpensActions(t *testing.T) {
	model, _, _ := decisionModel()
	model.key("escalations")
	if !strings.Contains(model.hintBar(), "o)actions") || !strings.Contains(model.hintBar(), "Enter actions") {
		t.Fatalf("hint = %q, want decision actions", model.hintBar())
	}
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(rows, "\n")
	for _, want := range []string{"decision", "route-cycle-budget is unmet", "1 decision", "DECISION DETAIL"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("questions view lacks %q:\n%s", want, joined)
		}
	}
	model.key("enter")
	if model.DecisionActions == nil {
		t.Fatal("Enter on a decision did not open actions")
	}
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined = strings.Join(rows, "\n")
	for _, want := range []string{"ACTIONS", "Accept the work", "Cut a new route", "Abandon"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("actions view lacks %q:\n%s", want, joined)
		}
	}
}

func TestDecisionAcceptPromptsForReasonAndSubmits(t *testing.T) {
	model, requests, _ := decisionModel()
	model.key("escalations")
	model.key("actions")
	model.key("enter") // Accept
	if model.DecisionPrompt == nil || model.DecisionPrompt.Action != "accept" {
		t.Fatalf("prompt = %+v", model.DecisionPrompt)
	}
	if !model.decisionWantsText() {
		t.Fatal("the decision prompt did not request text mode")
	}
	for _, character := range "approved" {
		model.key("text:" + string(character))
	}
	model.key("enter")
	request := model.takePendingDecision()
	if request == nil || request.Action != "accept" || request.Reason != "approved" ||
		request.Ticket != 38 || request.AuthorizedBy != "human:operator" {
		t.Fatalf("request = %+v", request)
	}
	if len(*requests) != 0 {
		t.Fatalf("the TUI called Eland inline: %+v", *requests)
	}
}

func TestDecisionCutAsksForReasonThenInstructions(t *testing.T) {
	model, _, _ := decisionModel()
	model.key("escalations")
	model.key("actions")
	model.key("down")
	model.key("enter") // Cut
	if model.DecisionPrompt == nil || model.DecisionPrompt.Action != "cut" || model.DecisionPrompt.Stage != "reason" {
		t.Fatalf("prompt = %+v", model.DecisionPrompt)
	}
	for _, character := range "fix" {
		model.key("text:" + string(character))
	}
	model.key("enter")
	if model.DecisionPrompt == nil || model.DecisionPrompt.Stage != "instructions" || model.DecisionPrompt.Reason != "fix" {
		t.Fatalf("prompt after reason = %+v", model.DecisionPrompt)
	}
	for _, character := range "new route" {
		if character == ' ' {
			model.key("text: ")
		} else {
			model.key("text:" + string(character))
		}
	}
	model.key("enter")
	request := model.takePendingDecision()
	if request == nil || request.Action != "cut" || request.Reason != "fix" || request.Instructions != "new route" {
		t.Fatalf("request = %+v", request)
	}
}

func TestDecisionAbandonChoosesOutcomeThenReason(t *testing.T) {
	model, _, _ := decisionModel()
	model.key("escalations")
	model.key("actions")
	model.key("down")
	model.key("down")
	model.key("enter") // Abandon -> outcomes
	if model.DecisionActions == nil || model.DecisionActions.Mode != "outcomes" {
		t.Fatalf("actions = %+v", model.DecisionActions)
	}
	model.key("enter") // first outcome: withdrawn
	if model.DecisionPrompt == nil || model.DecisionPrompt.Action != "abandon" || model.DecisionPrompt.Outcome != "withdrawn" {
		t.Fatalf("prompt = %+v", model.DecisionPrompt)
	}
	for _, character := range "done" {
		model.key("text:" + string(character))
	}
	model.key("enter")
	request := model.takePendingDecision()
	if request == nil || request.Action != "abandon" || request.Outcome != "withdrawn" || request.Reason != "done" {
		t.Fatalf("request = %+v", request)
	}
}

func TestDecisionFailureReopensThePrompt(t *testing.T) {
	model, _, _ := decisionModel()
	request := DecisionRequest{Question: model.Questions[2], Ticket: 38, Issue: "o/p#1", Action: "accept", AuthorizedBy: "human:operator", Reason: "approved"}
	model.applyDecision(decisionMsg{request: request, err: errString("refused")})
	if model.DecisionPrompt == nil || model.DecisionPrompt.Text != "approved" || !strings.Contains(model.DecisionNotice, "refused") {
		t.Fatalf("prompt = %+v notice = %q", model.DecisionPrompt, model.DecisionNotice)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// An open decision selected in the middle history pane shows its action options
// in the bottom detail pane.
func TestDecisionOptionsShowInBottomPaneFromHistory(t *testing.T) {
	model, _, _ := decisionModel()
	model.key("escalations")
	model.key("tab")
	if model.Focus != FocusQuestionHistory {
		t.Fatalf("focus = %d, want history", model.Focus)
	}
	joined := strings.Join(split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)), "\n")
	for _, want := range []string{"DECISION HISTORY DETAIL", "options   Accept the work · Cut a new route · Abandon"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("bottom detail lacks %q:\n%s", want, joined)
		}
	}
}

// A coloured decision detail pane must not leak unstyled ANSI fragments such as
// "[36m" into the rendered text.
func TestDecisionHistoryDetailColourLeavesNoRawEscapes(t *testing.T) {
	model, _, _ := decisionModel()
	model.key("escalations")
	model.key("tab")
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	joined := textwidth.StripANSI(strings.Join(rows, "\n"))
	if strings.Contains(joined, "[36m") || strings.Contains(joined, "[0m") {
		t.Fatalf("rendered detail contains raw ANSI remnants:\n%s", joined)
	}
	if !strings.Contains(joined, "response  not recorded") {
		t.Fatalf("rendered detail lost the response line:\n%s", joined)
	}
}

func TestStaleDecisionWithoutActionableFlagOpensNoActions(t *testing.T) {
	model, _, decision := decisionModel()
	model.Questions[len(model.Questions)-1] = Question{
		Key: decision.Key, Issue: decision.Issue, Ticket: decision.Ticket,
		Kind: "decision", Status: "OPEN", Open: true, Actionable: false,
		At: decision.At, Finding: decision.Finding,
	}
	model.key("escalations")
	model.key("enter")
	if model.DecisionActions != nil {
		t.Fatalf("stale non-actionable decision opened actions: %+v", model.DecisionActions)
	}
}
