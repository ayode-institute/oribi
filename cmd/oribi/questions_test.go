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
		row.Status != "open" || row.CorrelationID != "q-1" || row.Step != "implemented-1" ||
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
	if row.Status != "answered" || row.Open || row.Answerable || row.Answer != "The narrow one." ||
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
	if row.Status != "answered" || row.Answer != "The narrow one." ||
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
		Root: "/r", ReadAt: "2026-12-21T10:00:00Z", Count: 1, Answered: 1,
		Rows: []render.Question{{
			Issue: "o/p#1", Ticket: 7, Step: "implemented-1", Status: "answered",
			Question: "Which path?", Answer: "The narrow one.", Decision: "answer",
			QuestionRecord: "/r/question.json", ResponseRecord: "/r/query.response.json",
		}},
	})
	text := out.String()
	for _, want := range []string{"1 question(s)", "o/p#1", "Which path?", "response  answer: The narrow one.", "responseRecord", "/r/query.response.json"} {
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
