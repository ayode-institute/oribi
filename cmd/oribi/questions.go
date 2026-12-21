// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/render"
)

// questionsCommand prints every question, escalation and response the live rows
// and their current runs record.
func questionsCommand(args []string) error {
	flags := flag.NewFlagSet("questions", flag.ExitOnError)
	rootPath := rootFlag(flags)
	storageRoot := storageRootFlag(flags)
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	root, err := openRoot(*rootPath, *storageRoot)
	if err != nil {
		return err
	}
	state := readLive(root)
	if state.err != nil {
		return state.err
	}
	rows := state.questionsOf()
	document := render.Questions{Root: root.Path(), ReadAt: stamp(), Count: len(rows), Rows: rows}
	for _, row := range rows {
		if row.Open {
			document.Open++
		}
		if row.Status == "answered" {
			document.Answered++
		}
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteQuestions(os.Stdout, document)
	return nil
}

// questionsOf builds the visible question list. The queue row is the authority
// for the ticket and its open/answered state; the run's step records supply the
// question text, the arbiter decision and the response path. One correlation is
// one row, whichever records mention it.
func (s liveState) questionsOf() []render.Question {
	entries := map[string]*render.Question{}
	order := []string{}
	add := func(question render.Question) {
		key := questionKey(question)
		if existing, known := entries[key]; known {
			mergeQuestion(existing, question)
			return
		}
		copy := question
		entries[key] = &copy
		order = append(order, key)
	}

	if s.document.QueueError != "" {
		add(render.Question{
			Issue: "queue", Status: "unreadable", Record: "_index/@pendingLeases",
			Error: s.document.QueueError,
		})
	}

	for _, instance := range s.document.Instances {
		issue := instance.Issue
		if issue == "" && instance.Queue != nil {
			issue = instance.Queue.Issue
		}
		if strings.TrimSpace(issue) == "" {
			continue
		}
		base := render.Question{
			Key: instance.Key, Issue: issue,
		}
		if instance.Queue == nil {
			continue
		}
		queue := *instance.Queue
		base.Ticket = queue.Ticket
		base.State = queue.State
		base.RunDir = queue.RunDir

		if queue.Suspension != nil && (queue.Suspension.Reason == records.ReasonQuestion || queue.Suspension.Reason == records.ReasonDecision) {
			question := base
			question.Open = true
			question.Answerable = queue.Ticket > 0
			question.Question = queue.Suspension.Question
			question.Finding = queue.Suspension.Finding
			question.DecisionRef = queue.Suspension.DecisionRef
			question.Record = queue.Suspension.DecisionRef
			question.At = queue.Suspension.Since
			escalation, reference, err := escalationFor(workflowFromPendingLease(queue))
			switch {
			case err != nil:
				question.Error = err.Error()
				if reference != "" {
					question.Record = reference
					question.DecisionRef = reference
				}
			case escalation != nil:
				question.CorrelationID = escalation.CorrelationID
				question.At = escalation.At
				question.Question = escalation.Question
				question.Decision = escalation.Decision
				question.Reason = escalation.Reason
				question.Owner = escalation.Owner
				question.Record = reference
				question.DecisionRef = reference
			}
			add(question)
		}

		if queue.DecisionFile != "" {
			question := base
			question.DecisionFile = queue.DecisionFile
			question.Record = queue.DecisionFile
			if !cleanAbsolute(queue.DecisionFile) {
				question.Status = "unreadable"
				question.Error = fmt.Sprintf("decision file %q must be a clean absolute path", queue.DecisionFile)
			} else if raw, err := os.ReadFile(queue.DecisionFile); err != nil {
				question.Status = "unreadable"
				question.Error = err.Error()
			} else if decision, err := records.DecodeDecision(raw); err != nil {
				question.Status = "unreadable"
				question.Error = err.Error()
			} else {
				question.CorrelationID = decision.CorrelationID
				question.Question = decision.Question
				question.Decision = decision.Decision
				question.Answer = decision.Answer
				question.Outcome = decision.Outcome
				question.AuthorizedBy = decision.AuthorizedBy
				question.Reason = decision.Reason
				question.DecidedAt = decision.DecidedAt
				question.Status = "answered"
			}
			add(question)
		}

		runDir := queue.RunDir
		if runDir == "" && s.leaves[instance.Key] != nil {
			if storage, err := s.leaves[instance.Key].StorageRefs(); err == nil && storage != nil {
				runDir = storage.RunDir
			}
		}
		if runDir != "" {
			if cleanAbsolute(runDir) {
				addRunQuestions(runDir, issue, instance.Key, base, add)
			} else {
				question := base
				question.Record = runDir
				question.Status = "unreadable"
				question.Error = fmt.Sprintf("run directory %q must be a clean absolute path", runDir)
				add(question)
			}
		}
	}

	rows := make([]render.Question, 0, len(order))
	for _, key := range order {
		question := *entries[key]
		finishQuestion(&question)
		rows = append(rows, question)
	}
	sort.SliceStable(rows, func(left, right int) bool {
		leftAt, leftOK := questionInstant(rows[left].At)
		rightAt, rightOK := questionInstant(rows[right].At)
		if leftOK && rightOK && !leftAt.Equal(rightAt) {
			return leftAt.After(rightAt)
		}
		if leftOK != rightOK {
			return leftOK
		}
		if rows[left].Issue != rows[right].Issue {
			return rows[left].Issue < rows[right].Issue
		}
		return rows[left].Ticket > rows[right].Ticket
	})
	return rows
}

// addRunQuestions reads one current run's step records. The run is the queue
// row's run: a reader does not walk every session of every leaf to answer this.
func addRunQuestions(runDir, issue, key string, base render.Question, add func(render.Question)) {
	if _, err := os.Stat(filepath.Join(runDir, "steps")); err != nil {
		if !os.IsNotExist(err) {
			question := base
			question.Record = runDir
			question.Status = "unreadable"
			question.Error = err.Error()
			add(question)
		}
		return
	}
	// A step directory is interesting only when it wrote a question or a
	// response. Glob those two files rather than reading every step in the run:
	// a run can carry dozens of agent steps with no question at all.
	stepDirs := map[string]bool{}
	for _, name := range []string{"question.json", "query.response.json"} {
		paths, _ := filepath.Glob(filepath.Join(runDir, "steps", "*", name))
		for _, path := range paths {
			stepDirs[filepath.Dir(path)] = true
		}
	}
	for stepDir := range stepDirs {
		stepBase := base
		stepBase.Step = filepath.Base(stepDir)
		stepBase.RunDir = runDir
		stepBase.StepDir = stepDir
		stepBase.LaunchFile = filepath.Join(stepDir, "launch.json")
		stepEntryName := filepath.Base(stepDir)

		questionPath := filepath.Join(stepDir, "question.json")
		if raw, err := os.ReadFile(questionPath); err == nil {
			if question, err := records.DecodeQuestion(raw); err != nil {
				bad := stepBase
				bad.Record = questionPath
				bad.Status = "unreadable"
				bad.Error = err.Error()
				add(bad)
			} else {
				row := stepBase
				row.CorrelationID = question.CorrelationID
				row.At = question.At
				row.Question = question.Text()
				row.QuestionRecord = questionPath
				row.Record = questionPath
				row.Status = "asked"
				add(row)
			}
		} else if !os.IsNotExist(err) {
			bad := stepBase
			bad.Record = questionPath
			bad.Status = "unreadable"
			bad.Error = err.Error()
			add(bad)
		}

		responsePath := filepath.Join(stepDir, "query.response.json")
		if raw, err := os.ReadFile(responsePath); err == nil {
			if response, err := records.DecodeQueryResponse(raw); err != nil {
				bad := stepBase
				bad.Record = responsePath
				bad.ResponseRecord = responsePath
				bad.Status = "unreadable"
				bad.Error = err.Error()
				add(bad)
			} else {
				row := stepBase
				row.CorrelationID = response.CorrelationID
				row.Question = records.QuestionText(response.Request)
				row.Decision = response.Response.Decision
				row.Answer = response.Response.Answer
				row.Artifacts = response.Response.Artifacts
				row.Reason = response.Response.Reason
				row.Owner = response.Response.Owner
				row.DecidedAt = response.At
				row.ResponseRecord = responsePath
				row.Status = "answered"
				add(row)
			}
		} else if !os.IsNotExist(err) {
			bad := stepBase
			bad.Record = responsePath
			bad.Status = "unreadable"
			bad.Error = err.Error()
			add(bad)
		}

		escalationPath := filepath.Join(stepDir, "escalation.json")
		if raw, err := os.ReadFile(escalationPath); err == nil {
			if escalation, err := records.DecodeEscalation(raw); err != nil {
				bad := stepBase
				bad.Record = escalationPath
				bad.Status = "unreadable"
				bad.Error = err.Error()
				add(bad)
			} else {
				row := stepBase
				row.CorrelationID = escalation.CorrelationID
				row.At = escalation.At
				row.Question = escalation.Question
				row.Decision = escalation.Decision
				row.Reason = escalation.Reason
				row.Owner = escalation.Owner
				row.Record = escalationPath
				row.DecisionRef = escalationPath
				row.Open = true
				add(row)
			}
		} else if !os.IsNotExist(err) {
			bad := stepBase
			bad.Record = escalationPath
			bad.Status = "unreadable"
			bad.Error = err.Error()
			add(bad)
		}

		arbiter, err := readArbiterRecords(runDir, stepEntryName)
		if err != nil {
			bad := stepBase
			bad.Record = filepath.Join(stepDir, "arbiter")
			bad.Status = "unreadable"
			bad.Error = err.Error()
			add(bad)
			continue
		}
		for _, record := range arbiter {
			if record.inFlight != "" {
				row := stepBase
				row.CorrelationID = record.inFlight
				row.Record = filepath.Join(stepDir, "arbiter", record.inFlight)
				row.Status = "arbiter"
				if strings.Contains(record.inFlight, "unreadable") {
					row.Status = "unreadable"
					row.Error = record.inFlight
				}
				add(row)
				continue
			}
			decision := record.decision
			row := stepBase
			row.CorrelationID = decision.QuestionID
			row.Decision = decision.Decision
			row.Answer = decision.Answer
			row.Artifacts = decision.Artifacts
			row.Reason = decision.Reason
			row.Owner = decision.Owner
			row.DecidedAt = decision.At
			row.Record = record.path
			row.ResponseRecord = record.path
			if decision.Decision == "answer" {
				row.Status = "answered"
			} else {
				row.Open = true
			}
			add(row)
		}
	}
}

// cleanAbsolute reports whether a writer-supplied path is absolute and already
// clean. A relative path would be resolved against the reader's working
// directory, which is not the tree the writer recorded.
func cleanAbsolute(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path
}

// questionKey is the correlation when one is recorded, and the record path
// otherwise. A queue escalation and the run's question/escalation records for
// the same correlation therefore merge into one row.
func questionKey(question render.Question) string {
	if question.CorrelationID != "" {
		return question.Issue + "\x00" + question.CorrelationID
	}
	if question.Record != "" {
		return question.Issue + "\x00" + question.Record
	}
	return question.Issue + "\x00" + question.Step + "\x00" + question.At + "\x00" + question.Question
}

// mergeQuestion fills the fields the queue row could not record and keeps the
// queue's ticket, open state and answerability.
func mergeQuestion(target *render.Question, source render.Question) {
	if target.Key == "" {
		target.Key = source.Key
	}
	if target.Issue == "" {
		target.Issue = source.Issue
	}
	if target.Ticket == 0 {
		target.Ticket = source.Ticket
	}
	if target.Step == "" {
		target.Step = source.Step
	}
	if target.State == "" {
		target.State = source.State
	}
	if target.CorrelationID == "" {
		target.CorrelationID = source.CorrelationID
	}
	if target.At == "" {
		target.At = source.At
	}
	if target.Owner == "" {
		target.Owner = source.Owner
	}
	if target.Question == "" {
		target.Question = source.Question
	}
	if target.Finding == "" {
		target.Finding = source.Finding
	}
	if target.Decision == "" {
		target.Decision = source.Decision
	}
	if target.Answer == "" {
		target.Answer = source.Answer
	}
	if target.Outcome == "" {
		target.Outcome = source.Outcome
	}
	if len(target.Artifacts) == 0 {
		target.Artifacts = source.Artifacts
	}
	if target.Reason == "" {
		target.Reason = source.Reason
	}
	if target.AuthorizedBy == "" {
		target.AuthorizedBy = source.AuthorizedBy
	}
	if target.DecidedAt == "" {
		target.DecidedAt = source.DecidedAt
	}
	if target.Record == "" {
		target.Record = source.Record
	}
	if target.QuestionRecord == "" {
		target.QuestionRecord = source.QuestionRecord
	}
	if target.ResponseRecord == "" {
		target.ResponseRecord = source.ResponseRecord
	}
	if target.RunDir == "" {
		target.RunDir = source.RunDir
	}
	if target.StepDir == "" {
		target.StepDir = source.StepDir
	}
	if target.LaunchFile == "" {
		target.LaunchFile = source.LaunchFile
	}
	if target.DecisionRef == "" {
		target.DecisionRef = source.DecisionRef
	}
	if target.DecisionFile == "" {
		target.DecisionFile = source.DecisionFile
	}
	if target.Error == "" {
		target.Error = source.Error
	}
	target.Open = target.Open || source.Open
	target.Answerable = target.Answerable || source.Answerable
}

// finishQuestion derives the status from the recorded fields; it never turns an
// absent response into an answer.
func finishQuestion(question *render.Question) {
	switch {
	case question.Answer != "":
		question.Status = "answered"
		question.Open = false
	case question.Decision == "answer" || question.Decision == "revise":
		question.Status = "answered"
		question.Open = false
	case question.Decision == "repair" || question.Decision == "disposition":
		question.Status = "answered"
		question.Open = false
	case question.Open:
		question.Status = "open"
	case question.Error != "" && question.Question == "":
		question.Status = "unreadable"
	case question.Decision == "escalate" || question.Decision == "stop":
		question.Status = "open"
		question.Open = true
	case question.Question != "":
		question.Status = "asked"
	case question.Status == "":
		question.Status = "recorded"
	}
	if !question.Open || question.CorrelationID == "" || question.DecisionRef == "" {
		question.Answerable = false
	}
}

func questionInstant(value string) (time.Time, bool) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, false
	}
	instant, err := time.Parse(time.RFC3339, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, false
	}
	return instant, true
}
