// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/registry"
	"github.com/ayode-institute/oribi/internal/render"
)

func writeQuestionFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func questionFixture(t *testing.T, runDir string) (string, string) {
	t.Helper()
	stepDir := filepath.Join(runDir, "steps", "implemented-1")
	questionPath := filepath.Join(stepDir, "question.json")
	escalationPath := filepath.Join(stepDir, "escalation.json")
	writeQuestionFile(t, questionPath,
		`{"version":1,"correlationId":"q-1","at":"2026-12-21T10:00:00Z","step":"implemented-1","question":{"questions":[{"header":"Path","question":"Which path should the route take?"}]}}`)
	writeQuestionFile(t, escalationPath,
		`{"version":1,"correlationId":"q-1","step":"implemented-1","at":"2026-12-21T10:01:00Z","question":"Which path should the route take?","decision":"escalate","reason":"no arbiter is configured","owner":"human:operator"}`)
	return questionPath, escalationPath
}

func questionState(t *testing.T, runDir, decisionRef, decisionFile string) liveState {
	t.Helper()
	queue := &records.PendingLease{
		Version: 2, Ticket: 7, Issue: "o/p#1", Status: records.StatusSuspended,
		State: "implemented", StateKind: records.StateKindWork,
		RunDir: runDir, DecisionFile: decisionFile,
		Suspension: &records.Suspension{
			Reason: records.ReasonQuestion, Since: "2026-12-21T10:01:00Z",
			Question: "Which path should the route take?", Finding: "no arbiter is configured",
			DecisionRef: decisionRef,
		},
		RequestedAt: "2026-12-21T10:00:00Z", Blockers: []string{},
	}
	return liveState{document: render.Live{Instances: []render.Instance{{
		Key: "proj-00000001", Issue: "o/p#1", Step: "implemented-1", Queue: queue,
	}}}}
}

// A queue escalation and the run's question/escalation records are one question:
// the correlation is the key, and the queue's ticket/open state is kept.
func TestQuestionsOfMergesOneCorrelation(t *testing.T) {
	runDir := t.TempDir()
	questionPath, escalationPath := questionFixture(t, runDir)
	rows := questionState(t, runDir, escalationPath, "").questionsOf()
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want one merged question: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.Ticket != 7 || !row.Open || !row.Answerable ||
		row.Status != "OPEN" || row.Actor != "human" || row.CorrelationID != "q-1" || row.Step != "implemented-1" ||
		row.Question != "Which path should the route take?" ||
		row.QuestionRecord != questionPath || row.DecisionRef != escalationPath ||
		row.StepDir != filepath.Dir(questionPath) ||
		row.LaunchFile != filepath.Join(filepath.Dir(questionPath), "launch.json") ||
		row.Owner != "human:operator" {
		t.Fatalf("row = %+v", row)
	}
}

// A human decision is the response: the queue's decisionFile is read and the
// question is no longer answerable.
func TestQuestionsOfReadsAHumanDecision(t *testing.T) {
	runDir := t.TempDir()
	_, escalationPath := questionFixture(t, runDir)
	decisionPath := filepath.Join(runDir, "decisions", "ticket-7-abc.json")
	writeQuestionFile(t, decisionPath,
		`{"v":1,"correlationId":"q-1","route":"/r","issue":"o/p#1","decision":"answer","question":"Which path should the route take?","answer":"The narrow one.","decidedAt":"2026-12-21T10:02:00Z"}`)
	state := questionState(t, runDir, escalationPath, decisionPath)
	// An answered ticket is no longer suspended; the decision file is the record
	// that resumes it.
	queue := state.document.Instances[0].Queue
	queue.Suspension = nil
	queue.Status = records.StatusQueued
	rows := state.questionsOf()
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want one answered question: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.Status != "resolved" || row.Actor != "human" || row.Open || row.Answerable || row.Answer != "The narrow one." ||
		row.DecisionFile != decisionPath || row.CorrelationID != "q-1" {
		t.Fatalf("row = %+v", row)
	}
}

// An arbiter answer in the current run's step directory is a response even when
// the queue never suspended for it.
func TestQuestionsOfReadsAnArbiterAnswer(t *testing.T) {
	runDir := t.TempDir()
	stepDir := filepath.Join(runDir, "steps", "planned-1")
	writeQuestionFile(t, filepath.Join(stepDir, "question.json"),
		`{"version":1,"correlationId":"q-2","at":"2026-12-21T09:00:00Z","step":"planned-1","question":{"questions":[{"question":"Which scope?"}]}}`)
	responsePath := filepath.Join(stepDir, "query.response.json")
	writeQuestionFile(t, responsePath,
		`{"version":1,"at":"2026-12-21T09:01:00Z","step":"planned-1","correlationId":"q-2","request":{"questions":[{"question":"Which scope?"}]},"response":{"decision":"answer","answer":"The narrow one.","artifacts":["docs/readme.md"]}}`)
	state := questionState(t, runDir, "", "")
	queue := state.document.Instances[0].Queue
	queue.Suspension = nil
	queue.Status = records.StatusRunning
	rows := state.questionsOf()
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want one arbiter answer: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.Status != "resolved" || row.Actor != "arbiter" || row.Answer != "The narrow one." ||
		row.CorrelationID != "q-2" || row.ResponseRecord != responsePath ||
		len(row.Artifacts) != 1 || row.Question != "Which scope?" {
		t.Fatalf("row = %+v", row)
	}
}

// A malformed step record is a visible unreadable row, not silence.
func TestQuestionsOfReportsAnUnreadableRecord(t *testing.T) {
	runDir := t.TempDir()
	stepDir := filepath.Join(runDir, "steps", "planned-1")
	writeQuestionFile(t, filepath.Join(stepDir, "question.json"), `{"version":2}`)
	state := questionState(t, runDir, "", "")
	queue := state.document.Instances[0].Queue
	queue.Suspension = nil
	queue.Status = records.StatusRunning
	rows := state.questionsOf()
	if len(rows) != 1 || rows[0].Status != "unreadable" || rows[0].Error == "" ||
		!strings.Contains(rows[0].Record, "question.json") {
		t.Fatalf("rows = %+v, want the malformed question reported", rows)
	}
}

// A writer-supplied relative path is refused before the reader opens anything
// relative to its own working directory.
func TestQuestionsOfRefusesARelativeDecisionFile(t *testing.T) {
	state := questionState(t, t.TempDir(), "", "")
	queue := state.document.Instances[0].Queue
	queue.Suspension = nil
	queue.Status = records.StatusQueued
	queue.DecisionFile = "decisions/ticket-7.json"
	rows := state.questionsOf()
	if len(rows) != 1 || rows[0].Status != "unreadable" ||
		!strings.Contains(rows[0].Error, "clean absolute path") {
		t.Fatalf("rows = %+v, want the relative decision path refused", rows)
	}
}

// A queue read failure is a visible unreadable row, not silence. The list is a
// conclusion source, and a check that could not run must say so.
func TestQuestionsOfReportsAQueueFailure(t *testing.T) {
	state := liveState{document: render.Live{QueueError: "decode @pendingLeases: bad row"}}
	rows := state.questionsOf()
	if len(rows) != 1 || rows[0].Status != "unreadable" ||
		!strings.Contains(rows[0].Error, "bad row") ||
		rows[0].Record != "_index/@pendingLeases" {
		t.Fatalf("rows = %+v, want the queue failure reported", rows)
	}
}

// The command's text form states the question, the response and the record.
func TestWriteQuestionsShowsTheResponse(t *testing.T) {
	var out strings.Builder
	render.WriteQuestions(&out, render.Questions{
		Root: "/r", ReadAt: "2026-12-21T10:00:00Z", Count: 1, Answered: 1, Resolved: 1,
		Rows: []render.Question{{
			Issue: "o/p#1", Ticket: 7, Step: "implemented-1", Status: "resolved", Actor: "arbiter",
			Question: "Which path?", Answer: "The narrow one.", Decision: "answer",
			QuestionRecord: "/r/question.json", ResponseRecord: "/r/query.response.json",
		}},
	})
	text := out.String()
	for _, want := range []string{"0 question(s) pending", "0 escalation(s) pending", "0 decision(s) pending", "1 resolved", "resolved", "actor arbiter", "o/p#1", "Which path?", "response  answer: The narrow one.", "responseRecord", "/r/query.response.json"} {
		if !strings.Contains(text, want) {
			t.Fatalf("output lacks %q:\n%s", want, text)
		}
	}
}

// The queue's decision file is an answer, not a missing field, so it must not
// make the whole queue unreadable.
func TestQueueDecisionFileIsDecoded(t *testing.T) {
	row, err := records.DecodePendingLease([]byte(`{"version":2,"ticket":7,"kind":"route","path":"/r","issue":"o/p#1","requiredResources":[],"status":"queued","decisionFile":"/r/decisions/ticket-7-abc.json","requestedAt":"2026-12-21T10:00:00Z","blockers":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if row.DecisionFile != "/r/decisions/ticket-7-abc.json" {
		t.Fatalf("decisionFile = %q", row.DecisionFile)
	}
}

// A bare decision suspension is a decision row, not a question: it has no
// question text, no correlation and no escalation record to answer.
func TestQuestionsOfClassifiesABareDecision(t *testing.T) {
	state := questionState(t, t.TempDir(), "", "")
	queue := state.document.Instances[0].Queue
	queue.Suspension = &records.Suspension{
		Reason: records.ReasonDecision, Since: "2026-12-22T01:22:22Z",
		Finding: "routing refused: route-cycle-budget is unmet",
	}
	rows := state.questionsOf()
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want one decision row: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.Kind != "decision" || row.Status != "OPEN" || row.Actor != "human" || row.Answerable || row.Open != true ||
		row.Question != "" || !strings.Contains(row.Finding, "route-cycle-budget") {
		t.Fatalf("row = %+v, want a bare decision row", row)
	}
}

// A decision suspension whose decisionRef names a readable versioned escalation
// is still an answerable question through the queue.
func TestQuestionsOfKeepsAReadableDecisionEscalationAnswerable(t *testing.T) {
	runDir := t.TempDir()
	_, escalationPath := questionFixture(t, runDir)
	state := questionState(t, runDir, escalationPath, "")
	state.document.Instances[0].Queue.Suspension.Reason = records.ReasonDecision
	rows := state.questionsOf()
	if len(rows) != 1 || rows[0].Kind != "question" || !rows[0].Answerable || rows[0].CorrelationID != "q-1" {
		t.Fatalf("rows = %+v, want an answerable escalation", rows)
	}
}

// The history walk reads a legacy step's question and response as one row. The
// legacy files have no correlationId and the response carries a model the
// current decoder does not know; the history reader still states what they say.
func TestQuestionHistoryReadsALegacyQuestionAndResponse(t *testing.T) {
	storage := t.TempDir()
	issueDir := filepath.Join(storage, "proj", "1")
	runDir := filepath.Join(issueDir, "logs", "20261221T100000Z-aaaa")
	stepDir := filepath.Join(runDir, "steps", "implemented-1")
	writeQuestionFile(t, filepath.Join(issueDir, "state", "workflow.json"), `{"issue":"o/p#1"}`)
	writeQuestionFile(t, filepath.Join(stepDir, "question.json"),
		`{"version":1,"at":"2026-12-21T10:00:00Z","step":"implemented-1","question":{"questions":[{"header":"Path","question":"Legacy question?"}]}}`)
	writeQuestionFile(t, filepath.Join(stepDir, "query.response.json"),
		`{"at":"2026-12-21T10:01:00Z","model":"agent/legacy","request":{"questions":[{"question":"Legacy question?"}]},"response":{"decision":"answer","answer":"Legacy answer."},"step":"implemented-1","version":1}`)

	rows := (liveState{}).questionHistory(storage)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want one merged legacy question: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.Status != "resolved" || row.Actor != "arbiter" || row.Question != "Legacy question?" || row.Answer != "Legacy answer." ||
		row.Issue != "o/p#1" || row.Step != "implemented-1" ||
		!strings.HasSuffix(row.QuestionRecord, "question.json") ||
		!strings.HasSuffix(row.ResponseRecord, "query.response.json") {
		t.Fatalf("row = %+v", row)
	}
}

// An arbiter decision names its answer but not the question; the question is
// in the prompt beside it. Eland's decision file is the human answer. Both are
// part of the history.
func TestQuestionHistoryReadsArbiterPromptAndElandDecision(t *testing.T) {
	storage := t.TempDir()
	issueDir := filepath.Join(storage, "proj", "1")
	runDir := filepath.Join(issueDir, "logs", "20261221T110000Z-bbbb")
	writeQuestionFile(t, filepath.Join(issueDir, "state", "workflow.json"), `{"issue":"o/p#1"}`)
	arbiterDir := filepath.Join(runDir, "steps", "implemented-2", "arbiter", "arb-1")
	writeQuestionFile(t, filepath.Join(arbiterDir, "decision.json"),
		`{"questionId":"arb-1","at":"2026-12-21T12:00:00Z","decision":"answer","answer":"Arbiter answer.","reason":"checked"}`)
	writeQuestionFile(t, filepath.Join(arbiterDir, "prompt.txt"),
		"## The question\n\nquestionId: arb-1\n\n```json\n{\"questions\":[{\"question\":\"Arbiter question?\"}]}\n```\n\n## The record you may read\n")
	decisionPath := filepath.Join(issueDir, "decisions", "ticket-9-abc.json")
	writeQuestionFile(t, decisionPath,
		`{"v":1,"correlationId":"q-9","issue":"o/p#1","decision":"answer","question":"Decision question?","answer":"Decision answer.","decidedAt":"2026-12-21T13:00:00Z"}`)
	authorizePath := filepath.Join(issueDir, "decisions", "ticket-8-def.json")
	writeQuestionFile(t, authorizePath,
		`{"v":1,"issue":"o/p#1","decision":"authorize","authorizedBy":"human:operator","reason":"Plan is approved","decidedAt":"2026-12-21T14:00:00Z"}`)

	rows := (liveState{}).questionHistory(storage)
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want the arbiter and both decision rows: %+v", len(rows), rows)
	}
	byQuestion := map[string]render.Question{}
	for _, row := range rows {
		byQuestion[row.Question] = row
	}
	arbiter, ok := byQuestion["Arbiter question?"]
	if !ok || arbiter.Status != "resolved" || arbiter.Actor != "arbiter" || arbiter.Answer != "Arbiter answer." {
		t.Fatalf("arbiter row = %+v, rows = %+v", arbiter, rows)
	}
	human, ok := byQuestion["Decision question?"]
	if !ok || human.Status != "resolved" || human.Actor != "human" || human.Answer != "Decision answer." ||
		human.Ticket != 9 || human.DecisionFile != decisionPath {
		t.Fatalf("decision row = %+v, rows = %+v", human, rows)
	}
	var authorization render.Question
	for _, row := range rows {
		if row.DecisionFile == authorizePath {
			authorization = row
		}
	}
	if authorization.Kind != "decision" || authorization.Status != "resolved" || authorization.Actor != "human" ||
		authorization.Ticket != 8 || authorization.Decision != "authorize" ||
		authorization.AuthorizedBy != "human:operator" || authorization.Reason != "Plan is approved" {
		t.Fatalf("authorize row = %+v, rows = %+v", authorization, rows)
	}
}

// The live queue's current question is the newest entry and sits at the top of
// the history, even when the older runs are also read.
func TestQuestionHistoryKeepsTheCurrentQuestionFirst(t *testing.T) {
	storage := t.TempDir()
	issueDir := filepath.Join(storage, "proj", "1")
	writeQuestionFile(t, filepath.Join(issueDir, "state", "workflow.json"), `{"issue":"o/p#1"}`)
	olderRun := filepath.Join(issueDir, "logs", "20261221T080000Z-older")
	writeQuestionFile(t, filepath.Join(olderRun, "steps", "planned-1", "question.json"),
		`{"version":1,"at":"2026-12-21T08:00:00Z","step":"planned-1","question":{"questions":[{"question":"Older question?"}]}}`)

	currentRun := filepath.Join(issueDir, "logs", "20261221T100000Z-current")
	_, escalationPath := questionFixture(t, currentRun)
	state := questionState(t, currentRun, escalationPath, "")

	rows := state.questionHistory(storage)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want the current and older rows: %+v", len(rows), rows)
	}
	if rows[0].CorrelationID != "q-1" || !rows[0].Open ||
		rows[0].Question != "Which path should the route take?" {
		t.Fatalf("top row = %+v, want the current question", rows[0])
	}
	if rows[1].Question != "Older question?" {
		t.Fatalf("second row = %+v, want the older question", rows[1])
	}
}

// A malformed record in an old run is still reported, not silently dropped.
func TestQuestionHistoryReportsAnUnreadableRecord(t *testing.T) {
	storage := t.TempDir()
	issueDir := filepath.Join(storage, "proj", "1")
	writeQuestionFile(t, filepath.Join(issueDir, "state", "workflow.json"), `{"issue":"o/p#1"}`)
	writeQuestionFile(t, filepath.Join(issueDir, "logs", "run-a", "steps", "planned-1", "question.json"), `{"version":2}`)
	rows := (liveState{}).questionHistory(storage)
	if len(rows) != 1 || rows[0].Status != "unreadable" || rows[0].Error == "" {
		t.Fatalf("rows = %+v, want the malformed record reported", rows)
	}
}

// An accepted (or cut/abandoned) decision ticket has no correlation. It is the
// answer to a route disposition, not a question, and must be read rather than
// reported as an unreadable question record.
func TestQuestionsOfReadsAnAcceptedDecisionTicket(t *testing.T) {
	decisionPath := filepath.Join(t.TempDir(), "decisions", "ticket-38-abc.json")
	writeQuestionFile(t, decisionPath,
		`{"v":1,"issue":"o/p#1","decision":"authorize","authorizedBy":"human:operator","reason":"Plan is approved","decidedAt":"2026-12-22T13:10:22Z"}`)
	state := questionState(t, t.TempDir(), "", decisionPath)
	queue := state.document.Instances[0].Queue
	queue.Suspension = nil
	queue.Status = records.StatusQueued
	queue.Ticket = 38
	rows := state.questionsOf()
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want one decision row: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.Kind != "decision" || row.Status != "resolved" || row.Actor != "human" || row.Decision != "authorize" ||
		row.AuthorizedBy != "human:operator" || row.Reason != "Plan is approved" ||
		row.Ticket != 38 || row.Error != "" {
		t.Fatalf("row = %+v, want the accepted decision", row)
	}
}

// Pending questions, escalations and decisions are counted separately, and
// resolved includes answered questions and answered decisions.
func TestQuestionsDocumentCountsPendingAndResolved(t *testing.T) {
	rows := []render.Question{
		{Issue: "o/p#1", Status: "OPEN", Actor: "human", Open: true, Answerable: true},
		{Issue: "o/p#1", Kind: "decision", Status: "OPEN", Actor: "human", Open: true},
		{Issue: "o/p#1", Status: "resolved", Actor: "arbiter", Answer: "done"},
		{Issue: "o/p#1", Kind: "decision", Status: "resolved", Actor: "human", Decision: "authorize"},
	}
	document := questionsDocument("/r", "now", rows)
	if document.Count != 4 || document.Open != 1 || document.Escalations != 1 ||
		document.Decisions != 1 || document.Resolved != 2 {
		t.Fatalf("document = %+v, want 1 pending question, 1 escalation, 1 decision, 2 resolved", document)
	}
}

// An unreadable decisions directory and an issue directory with no readable
// identity are reported as unreadable rows rather than omitted.
func TestQuestionHistoryReportsUnreadableAndUnidentifiedStorage(t *testing.T) {
	storage := t.TempDir()
	issueDir := filepath.Join(storage, "proj", "1")
	writeQuestionFile(t, filepath.Join(issueDir, "state", "workflow.json"), `{"issue":"o/p#1"}`)
	if err := os.MkdirAll(filepath.Join(issueDir, "decisions"), 0o700); err != nil {
		t.Fatal(err)
	}
	decisions := filepath.Join(issueDir, "decisions")
	if err := os.Chmod(decisions, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(decisions, 0o700) })
	unidentifiedDir := filepath.Join(storage, "proj", "2")
	if err := os.MkdirAll(filepath.Join(unidentifiedDir, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	rows := (liveState{}).questionHistory(storage)
	foundDecisions, foundIdentity := false, false
	for _, row := range rows {
		if row.Status == "unreadable" && row.Record == decisions && row.Error != "" {
			foundDecisions = true
		}
		if row.Status == "unknown" && row.Record == unidentifiedDir && row.Error != "" {
			foundIdentity = true
		}
	}
	if !foundDecisions || !foundIdentity {
		t.Fatalf("rows = %+v, want unreadable decisions and issue-identity rows", rows)
	}
}

// History refuses malformed decision versions, decisions and legacy records.
func TestQuestionHistoryRefusesInvalidDecisionAndLegacyRecords(t *testing.T) {
	storage := t.TempDir()
	issueDir := filepath.Join(storage, "proj", "1")
	writeQuestionFile(t, filepath.Join(issueDir, "state", "workflow.json"), `{"issue":"o/p#1"}`)
	for name, body := range map[string]string{
		"ticket-1-v0.json":    `{"v":0,"issue":"o/p#1","decision":"authorize","authorizedBy":"human:operator"}`,
		"ticket-2-bogus.json": `{"v":1,"issue":"o/p#1","decision":"bogus","authorizedBy":"human:operator"}`,
		"ticket-3-extra.json": `{"v":1,"issue":"o/p#1","decision":"authorize","authorizedBy":"human:operator","extra":1}`,
	} {
		writeQuestionFile(t, filepath.Join(issueDir, "decisions", name), body)
	}
	writeQuestionFile(t, filepath.Join(issueDir, "logs", "run-a", "steps", "s-1", "question.json"),
		`{"version":0,"at":"2026-12-21T10:00:00Z","step":"s-1","question":"Old?"}`)
	writeQuestionFile(t, filepath.Join(issueDir, "logs", "run-b", "steps", "s-1", "query.response.json"),
		`{"version":1,"at":"2026-12-21T10:01:00Z","step":"s-1","request":{"questions":[{"question":"Old?"}]},"response":{"decision":""}}`)
	rows := (liveState{}).questionHistory(storage)
	if len(rows) != 5 {
		t.Fatalf("rows = %d, want five unreadable records: %+v", len(rows), rows)
	}
	for _, row := range rows {
		if row.Status != "unreadable" || row.Error == "" {
			t.Fatalf("row = %+v, want unreadable", row)
		}
	}
}

// A @session.storage issueDir reference is preferred over the derived layout:
// history reads the recorded storage directory even when it is outside the
// storage root tree.
func TestQuestionHistoryUsesWriterPublishedStorageReferences(t *testing.T) {
	storage := t.TempDir()
	customIssueDir := t.TempDir()
	runDir := filepath.Join(customIssueDir, "logs", "run-custom")
	writeQuestionFile(t, filepath.Join(runDir, "steps", "planned-1", "question.json"),
		`{"version":1,"at":"2026-12-21T08:00:00Z","step":"planned-1","question":{"questions":[{"question":"Custom storage question?"}]}}`)
	leafDir := t.TempDir()
	session := `{"v":1,"ts":"2026-12-21T10:00:00Z","kind":"ready","issue":"o/p#1","storage":{"issueDir":"` + customIssueDir + `","runDir":"` + runDir + `"}}` + "\n" + attemptMeta
	if err := os.WriteFile(filepath.Join(leafDir, "@session"), []byte(session), 0o600); err != nil {
		t.Fatal(err)
	}
	state := liveState{
		leaves:    map[string]*registry.Leaf{"k": {Path: leafDir}},
		instances: map[string]render.Instance{"k": {Key: "k", Issue: "o/p#1"}},
	}
	rows := state.questionHistory(storage)
	if len(rows) != 1 || rows[0].Question != "Custom storage question?" || rows[0].Issue != "o/p#1" {
		t.Fatalf("rows = %+v, want the custom storage question", rows)
	}
}

// Historical escalate/stop records are unresolved with no actor; a live queue
// suspension is OPEN with actor human; unresolved rows are not counted pending.
func TestQuestionHistoryStatusAndActor(t *testing.T) {
	storage := t.TempDir()
	issueDir := filepath.Join(storage, "proj", "1")
	writeQuestionFile(t, filepath.Join(issueDir, "state", "workflow.json"), `{"issue":"o/p#1"}`)
	runDir := filepath.Join(issueDir, "logs", "run-1")
	writeQuestionFile(t, filepath.Join(runDir, "steps", "s-1", "question.json"),
		`{"version":1,"correlationId":"q-wait","at":"2026-12-21T10:00:00Z","step":"s-1","question":{"questions":[{"question":"Waiting?"}]}}`)
	writeQuestionFile(t, filepath.Join(runDir, "steps", "s-2", "query.response.json"),
		`{"version":1,"correlationId":"q-stop","at":"2026-12-21T10:01:00Z","step":"s-2","request":{"questions":[{"question":"Stopped?"}]},"response":{"decision":"stop","reason":"blocked"}}`)
	writeQuestionFile(t, filepath.Join(runDir, "steps", "s-3", "escalation.json"),
		`{"version":1,"correlationId":"q-esc","at":"2026-12-21T10:02:00Z","step":"s-3","question":"Escalated?","decision":"escalate","owner":"human:operator"}`)
	rows := (liveState{}).questionHistory(storage)
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want waiting, unresolved and unresolved: %+v", len(rows), rows)
	}
	byQuestion := map[string]render.Question{}
	for _, row := range rows {
		byQuestion[row.Question] = row
	}
	if row := byQuestion["Waiting?"]; row.Status != "waiting" || row.Actor != "arbiter" {
		t.Fatalf("waiting row = %+v", row)
	}
	for _, question := range []string{"Stopped?", "Escalated?"} {
		row := byQuestion[question]
		if row.Status != "unresolved" || row.Actor != "" {
			t.Fatalf("unresolved row = %+v, want unresolved with blank actor", row)
		}
	}
	document := questionsDocument("/r", "now", rows)
	if document.Open != 1 || document.Escalations != 0 || document.Decisions != 0 || document.Resolved != 0 {
		t.Fatalf("document = %+v, want one pending question from waiting and no resolved", document)
	}
}

// A missing decisionFile is unknown with no actor, not OPEN; a policy
// authorization records actor policy.
func TestQuestionStatusUnknownAndPolicyActor(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "decisions", "ticket-9-abc.json")
	state := questionState(t, t.TempDir(), "", missing)
	queue := state.document.Instances[0].Queue
	queue.Suspension = nil
	queue.Status = records.StatusQueued
	queue.Ticket = 9
	rows := state.questionsOf()
	if len(rows) != 1 || rows[0].Status != "unknown" || rows[0].Actor != "" || rows[0].Error == "" {
		t.Fatalf("rows = %+v, want unknown with no actor and an error", rows)
	}
	policyPath := filepath.Join(t.TempDir(), "decisions", "ticket-9-policy.json")
	writeQuestionFile(t, policyPath,
		`{"v":1,"issue":"o/p#1","decision":"authorize","authorizedBy":"policy:supersede","reason":"newer","decidedAt":"2026-12-22T13:10:22Z"}`)
	state = questionState(t, t.TempDir(), "", policyPath)
	queue = state.document.Instances[0].Queue
	queue.Suspension = nil
	queue.Status = records.StatusQueued
	queue.Ticket = 9
	rows = state.questionsOf()
	if len(rows) != 1 || rows[0].Status != "resolved" || rows[0].Actor != "policy" {
		t.Fatalf("rows = %+v, want resolved with actor policy", rows)
	}
}

// Every active issue in the Workflow pane has one row in the current list even
// when it has never raised a question, and duplicate instances collapse to one
// row per issue.
func TestQuestionsOfListsEveryActiveIssueOnce(t *testing.T) {
	state := liveState{document: render.Live{Instances: []render.Instance{
		{Key: "a-1", Issue: "o/p#1", Verdict: render.SuspendedVerdict, Step: "disposition-1",
			Workflow: &records.Workflow{Issue: "o/p#1", Status: records.StatusSuspended, State: "disposition", Step: "disposition-1", TS: "2026-12-22T10:00:00Z"}},
		{Key: "a-2", Issue: "o/p#1", Verdict: "working", Step: "implemented-1",
			Workflow: &records.Workflow{Issue: "o/p#1", Status: records.StatusRunning, State: "implemented", Step: "implemented-1", TS: "2026-12-22T10:05:00Z"}},
		{Key: "b", Issue: "o/p#2", Verdict: "working", Step: "planned-1",
			Workflow: &records.Workflow{Issue: "o/p#2", Status: records.StatusRunning, State: "planned", Step: "planned-1", TS: "2026-12-22T10:01:00Z"}},
		{Key: "done", Issue: "o/p#3", Verdict: render.SucceededVerdict,
			Workflow: &records.Workflow{Issue: "o/p#3", Status: records.StatusTerminal, State: "closed", TS: "2026-12-22T09:00:00Z"}},
	}}}
	rows := state.questionsOf()
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want one per active issue: %+v", len(rows), rows)
	}
	byIssue := map[string]render.Question{}
	for _, row := range rows {
		byIssue[row.Issue] = row
	}
	for _, issue := range []string{"o/p#1", "o/p#2"} {
		row, ok := byIssue[issue]
		if !ok || row.Status != "unknown" || row.Actor != "" || row.Step == "" || row.At == "" {
			t.Fatalf("row for %s = %+v, want unknown placeholder with state/step/time", issue, row)
		}
	}
	if _, ok := byIssue["o/p#3"]; ok {
		t.Fatalf("terminal issue appeared in the current list: %+v", rows)
	}
}

// The current list follows the Workflows pane order (open rows by instance key,
// then completed rows by key), not the question timestamps or scan order.
func TestQuestionsOfOrdersLikeWorkflowsRows(t *testing.T) {
	state := liveState{document: render.Live{Instances: []render.Instance{
		{Key: "proj-00000003", Issue: "o/p#3", Verdict: "working", Workflow: &records.Workflow{Status: records.StatusRunning, TS: "2026-12-22T12:00:00Z"}},
		{Key: "proj-00000000", Issue: "o/p#0", Verdict: render.SucceededVerdict, Workflow: &records.Workflow{Status: records.StatusTerminal, StateKind: records.StateKindTerminal}},
		{Key: "proj-00000001", Issue: "o/p#1", Verdict: "working", Workflow: &records.Workflow{Status: records.StatusRunning, TS: "2026-12-22T08:00:00Z"}},
		{Key: "proj-00000002", Issue: "o/p#2", Verdict: "working", Workflow: &records.Workflow{Status: records.StatusRunning, TS: "2026-12-22T10:00:00Z"}},
	}}}
	rows := state.questionsOf()
	want := []string{"proj-00000001", "proj-00000002", "proj-00000003"}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %d: %+v", len(rows), len(want), rows)
	}
	for index, key := range want {
		if rows[index].Key != key {
			t.Fatalf("row %d = %q (%s), want %q (rows = %+v)", index, rows[index].Key, rows[index].Issue, key, rows)
		}
	}
	workflow := state.rowsOf()
	openKeys := []string{}
	for _, row := range workflow {
		if !row.Completed() {
			openKeys = append(openKeys, row.Key)
		}
	}
	for index, key := range want {
		if openKeys[index] != key {
			t.Fatalf("Workflows pane open order = %v, questions order = %v", openKeys, want)
		}
	}
}

// A placeholder current row filters to the issue's real history, including an
// arbiter decision, and the placeholder itself is not inserted into history.
func TestQuestionHistoryKeepsArbiterDecisionForPlaceholderIssue(t *testing.T) {
	storage := t.TempDir()
	issueDir := filepath.Join(storage, "proj", "1")
	writeQuestionFile(t, filepath.Join(issueDir, "state", "workflow.json"), `{"issue":"o/p#1"}`)
	runDir := filepath.Join(issueDir, "logs", "run-1")
	arbiterDir := filepath.Join(runDir, "steps", "s-1", "arbiter", "arb-1")
	writeQuestionFile(t, filepath.Join(arbiterDir, "decision.json"),
		`{"questionId":"arb-1","at":"2026-12-21T12:00:00Z","decision":"answer","answer":"Use the narrow path.","reason":"checked"}`)
	writeQuestionFile(t, filepath.Join(arbiterDir, "prompt.txt"),
		"## The question\n\nquestionId: arb-1\n\n```json\n{\"questions\":[{\"question\":\"Arbiter question?\"}]}\n```\n")
	state := liveState{
		document: render.Live{Instances: []render.Instance{{
			Key: "a", Issue: "o/p#1", Verdict: "working",
			Workflow: &records.Workflow{Issue: "o/p#1", Status: records.StatusRunning, State: "implemented", TS: "2026-12-22T10:00:00Z"},
		}}},
	}
	current := state.questionsOf()
	if len(current) != 1 || current[0].Status != "unknown" {
		t.Fatalf("current = %+v, want one unknown placeholder", current)
	}
	history := state.questionHistory(storage)
	if len(history) != 1 || history[0].Question != "Arbiter question?" ||
		history[0].Status != "resolved" || history[0].Actor != "arbiter" {
		t.Fatalf("history = %+v, want the arbiter decision only", history)
	}
}

// An unresolved record from an older run becomes expired when a newer run
// exists for the same issue; an unresolved record in the newest run stays
// unresolved.
func TestQuestionHistoryMarksSupersededRunsExpired(t *testing.T) {
	storage := t.TempDir()
	issueDir := filepath.Join(storage, "proj", "1")
	writeQuestionFile(t, filepath.Join(issueDir, "state", "workflow.json"), `{"issue":"o/p#1"}`)
	oldRun := filepath.Join(issueDir, "logs", "20261221T100000Z-old")
	newRun := filepath.Join(issueDir, "logs", "20261221T110000Z-new")
	writeQuestionFile(t, filepath.Join(oldRun, "steps", "s-1", "query.response.json"),
		`{"version":1,"correlationId":"q-old","at":"2026-12-21T10:00:00Z","step":"s-1","request":{"questions":[{"question":"Old stopped?"}]},"response":{"decision":"stop","reason":"blocked"}}`)
	writeQuestionFile(t, filepath.Join(newRun, "steps", "s-2", "query.response.json"),
		`{"version":1,"correlationId":"q-new","at":"2026-12-21T11:00:00Z","step":"s-2","request":{"questions":[{"question":"New stopped?"}]},"response":{"decision":"stop","reason":"blocked"}}`)
	rows := (liveState{}).questionHistory(storage)
	byQuestion := map[string]render.Question{}
	for _, row := range rows {
		byQuestion[row.Question] = row
	}
	if old := byQuestion["Old stopped?"]; old.Status != "expired" || old.Actor != "" {
		t.Fatalf("old row = %+v, want expired with blank actor", old)
	}
	if fresh := byQuestion["New stopped?"]; fresh.Status != "unresolved" || fresh.Actor != "" {
		t.Fatalf("new row = %+v, want unresolved with blank actor", fresh)
	}
}
