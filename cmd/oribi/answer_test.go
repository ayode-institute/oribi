// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/render"
)

const answerEscalation = `{"version":1,"correlationId":"esc-1","step":"selected-1","at":"2026-12-21T10:00:00Z","question":"Which approach should the route take?","decision":"escalate","reason":"the record does not settle it","owner":"human:operator","response":{"decision":"escalate"}}`

func answerQueueRoot(t *testing.T, tickets ...uint64) (string, string) {
	t.Helper()
	rootDir, _, _ := attemptRoot(t)
	escalation := filepath.Join(t.TempDir(), "escalation.json")
	if err := os.WriteFile(escalation, []byte(answerEscalation), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := make([]string, 0, len(tickets))
	for _, ticket := range tickets {
		row := map[string]any{
			"version": 2, "ticket": ticket, "kind": "route",
			"path": "/route.json", "issue": "o/proj#1",
			"requiredResources": []string{},
			"state":             "selected", "stateKind": "work",
			"status": "suspended",
			"suspension": map[string]any{
				"reason": "question", "since": "2026-12-21T10:00:00Z",
				"question": "Which approach should the route take?",
				"finding":  "the record does not settle it", "decisionRef": escalation,
			},
			"requestedAt": "2026-12-21T09:00:00Z", "blockers": []string{},
		}
		body, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, string(body))
	}
	writeAttemptCollection(t, filepath.Join(rootDir, "_index"), "@pendingLeases", rows...)
	return rootDir, escalation
}

func captureStdout(t *testing.T, run func() error) (string, error) {
	t.Helper()
	original := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	defer func() { os.Stdout = original }()
	runErr := run()
	writer.Close()
	data, readErr := io.ReadAll(reader)
	if readErr != nil {
		t.Fatal(readErr)
	}
	return string(data), runErr
}

func TestAnswerCommandDisplaysAndSubmitsTheEscalation(t *testing.T) {
	rootDir, _ := answerQueueRoot(t, 7)
	var received map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		_ = json.Unmarshal(body, &received)
		io.WriteString(writer, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"ticket 7 queued"}],"structuredContent":{"ticket":7,"status":"queued"}}}`)
	}))
	defer server.Close()

	output, err := captureStdout(t, func() error {
		return answerCommand([]string{
			"--root", rootDir, "--ticket", "7",
			"--answer", "Use the narrow path.", "--eland", server.URL,
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"ticket 7 · question", "issue       o/proj#1",
		"correlation esc-1", "owner       human:operator",
		"question    Which approach should the route take?",
		"record      ",
		"ticket 7 queued",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, want %q", output, want)
		}
	}
	params, _ := received["params"].(map[string]any)
	if params["name"] != "answer_queue_entry" {
		t.Fatalf("params = %+v", params)
	}
	arguments, _ := params["arguments"].(map[string]any)
	if arguments["ticket"] != float64(7) || arguments["decision"] != "answer" ||
		arguments["answer"] != "Use the narrow path." || arguments["correlation_id"] != "esc-1" {
		t.Fatalf("arguments = %+v", arguments)
	}
}

func TestAnswerCommandJSONPrintsOnlyTheTicket(t *testing.T) {
	rootDir, _ := answerQueueRoot(t, 7)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		io.WriteString(writer, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"ticket 7 queued"}],"structuredContent":{"ticket":7,"status":"queued"}}}`)
	}))
	defer server.Close()
	output, err := captureStdout(t, func() error {
		return answerCommand([]string{
			"--root", rootDir, "--ticket", "7", "--answer", "A",
			"--eland", server.URL, "--json",
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "correlation") || strings.Contains(output, "question") {
		t.Fatalf("--json printed the human display: %q", output)
	}
	var ticket map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &ticket); err != nil {
		t.Fatalf("--json output is not JSON: %v\n%s", err, output)
	}
	if ticket["ticket"] != float64(7) || ticket["status"] != "queued" {
		t.Fatalf("ticket = %+v", ticket)
	}
}

func TestAnswerCommandRefusesAForeignCorrelationBeforeCallingEland(t *testing.T) {
	rootDir, _ := answerQueueRoot(t, 7)
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		called = true
	}))
	defer server.Close()

	_, err := captureStdout(t, func() error {
		return answerCommand([]string{
			"--root", rootDir, "--ticket", "7", "--answer", "A",
			"--correlation-id", "esc-other", "--eland", server.URL,
		})
	})
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("answer = %v, want a correlation mismatch", err)
	}
	if called {
		t.Fatal("the mismatched answer reached Eland")
	}
}

func TestAnswerCommandRefusesAnAmbiguousIssue(t *testing.T) {
	rootDir, _ := answerQueueRoot(t, 7, 8)
	_, err := captureStdout(t, func() error {
		return answerCommand([]string{"--root", rootDir, "--issue", "o/proj#1", "--answer", "A"})
	})
	if err == nil || !strings.Contains(err.Error(), "2 suspended tickets") ||
		!strings.Contains(err.Error(), "--ticket") {
		t.Fatalf("answer = %v, want an ambiguity refusal", err)
	}
}

func TestRowsOfCarriesAnAnswerableEscalation(t *testing.T) {
	escalationPath := filepath.Join(t.TempDir(), "escalation.json")
	if err := os.WriteFile(escalationPath, []byte(answerEscalation), 0o600); err != nil {
		t.Fatal(err)
	}
	workflow := &records.Workflow{
		V: 2, Run: "run-1", Issue: "o/proj#1",
		State: "selected", StateKind: records.StateKindWork, Status: records.StatusSuspended,
		Suspension: &records.Suspension{
			Reason: records.ReasonQuestion, Since: "2026-12-21T10:00:00Z",
			Question: "Which approach should the route take?", DecisionRef: escalationPath,
		},
	}
	state := liveState{document: render.Live{Instances: []render.Instance{{
		Key: "proj-00000001", Verdict: render.SuspendedVerdict, Issue: "o/proj#1",
		Queue: &records.PendingLease{Ticket: 7, Status: records.StatusSuspended, Suspension: workflow.Suspension}, Workflow: workflow,
	}}}}
	rows := state.rowsOf()
	if len(rows) != 1 || rows[0].Escalation == nil {
		t.Fatalf("rows = %+v, want an escalation", rows)
	}
	record := rows[0].Escalation
	if record.Ticket != 7 || record.CorrelationID != "esc-1" ||
		record.Owner != "human:operator" ||
		record.Question != "Which approach should the route take?" ||
		record.Reference != escalationPath {
		t.Fatalf("escalation = %+v", record)
	}
}

func TestSuspensionExplanationNamesTheEscalationAndTheAnswerPath(t *testing.T) {
	escalation := filepath.Join(t.TempDir(), "escalation.json")
	if err := os.WriteFile(escalation, []byte(answerEscalation), 0o600); err != nil {
		t.Fatal(err)
	}
	got := suspensionExplanation(render.Instance{
		Queue: &records.PendingLease{Ticket: 7, Status: records.StatusSuspended},
		Workflow: &records.Workflow{
			State: "selected", StateKind: records.StateKindWork, Status: records.StatusSuspended,
			Suspension: &records.Suspension{
				Reason: records.ReasonQuestion, Since: "2026-12-21T10:00:00Z",
				Question: "Which approach should the route take?", DecisionRef: escalation,
			},
		},
	})
	for _, want := range []string{
		"Reason: question", "Question: Which approach should the route take?",
		"Escalation correlation esc-1", "owner human:operator",
		"oribi answer --ticket 7", "press a",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("explanation = %q, want %q", got, want)
		}
	}
}
