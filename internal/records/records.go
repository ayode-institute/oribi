// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

// Package records models the registry's row vocabulary exactly as the contract
// declares it.
//
// This package reads. It never derives a verdict, recomputes a counter or
// repairs a row: the writer owns the verdict, and a reader that forms a second
// opinion about whether an agent is working is the defect the contract exists
// to remove.
package records

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Common is the identity every projection row carries: `v`, `issue`, `run`,
// `host`, `step`, `instance`, `agent` and `ts`, plus `srcSeq` where the row
// projects a chained-journal entry.
//
// `@supervision` and `@pointer` rows carry none of these, which is why they do
// not embed this type.
type Common struct {
	V        int    `json:"v"`
	SrcSeq   uint64 `json:"srcSeq,omitempty"`
	TS       string `json:"ts"`
	Issue    string `json:"issue"`
	Run      string `json:"run"`
	Host     string `json:"host"`
	Step     string `json:"step"`
	Instance string `json:"instance"`
	Agent    string `json:"agent"`
}

// Missing reports the first identity field the row omits, or "" when the row is
// complete. It is the check behind the contract's leaf-totality invariant.
func (c Common) Missing() string {
	for _, field := range []struct {
		name  string
		value string
	}{
		{"ts", c.TS},
		{"issue", c.Issue},
		{"run", c.Run},
		{"host", c.Host},
		{"step", c.Step},
		{"instance", c.Instance},
		{"agent", c.Agent},
	} {
		if field.value == "" {
			return field.name
		}
	}
	if c.V == 0 {
		return "v"
	}
	return ""
}

// State is the `@liveness` state vocabulary. `thinking` and `tool_input` are
// both working states.
type State string

const (
	StateStarting  State = "starting"
	StateThinking  State = "thinking"
	StateToolInput State = "tool_input"
	StateToolRun   State = "tool_run"
	StateIdle      State = "idle"
	StateStopping  State = "stopping"
)

// Known reports whether s is a state this contract defines.
func (s State) Known() bool {
	switch s {
	case StateStarting, StateThinking, StateToolInput, StateToolRun, StateIdle, StateStopping:
		return true
	}
	return false
}

// Verdict is the writer's authoritative liveness conclusion. A reader renders
// it; it never recomputes one.
type Verdict string

const (
	VerdictWorking Verdict = "working"
	VerdictStalled Verdict = "stalled"
	VerdictDead    Verdict = "dead"
)

// Known reports whether v is a verdict this contract defines. An unrecognized
// verdict is refused rather than coerced: a reader that guesses at a new value
// reports a fiction.
func (v Verdict) Known() bool {
	switch v {
	case VerdictWorking, VerdictStalled, VerdictDead:
		return true
	}
	return false
}

// SinceStart is the five components of the progress counter P. P is monotone;
// every component only ever grows.
type SinceStart struct {
	ReasoningChars int64 `json:"reasoningChars"`
	ContentChars   int64 `json:"contentChars"`
	ToolArgChars   int64 `json:"toolArgChars"`
	EndedToolCalls int64 `json:"endedToolCalls"`
	Turns          int64 `json:"turns"`
}

// Sum is the progress counter P itself.
func (s SinceStart) Sum() int64 {
	return s.ReasoningChars + s.ContentChars + s.ToolArgChars + s.EndedToolCalls + s.Turns
}

// Message is the shape of the message being generated, not a measurement.
type Message struct {
	Turns       int64            `json:"turns"`
	Bytes       int64            `json:"bytes"`
	PartsByType map[string]int64 `json:"partsByType"`
}

// Model is the model identity, carried as provenance.
type Model struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
}

// Liveness is one `@liveness` row.
//
// Rows are written every ten seconds and immediately on any state change, so a
// row's own `ts` is not evidence of liveness on its own: `lastProgressAt` is the
// only timestamp a refusal may cite.
type Liveness struct {
	Common
	PID            int        `json:"pid"`
	SessionID      string     `json:"sessionId"`
	State          State      `json:"state"`
	ProgressSeq    uint64     `json:"progressSeq"`
	LastProgressAt string     `json:"lastProgressAt"`
	IdleMs         int64      `json:"idleMs"`
	SinceStart     SinceStart `json:"sinceStart"`
	Message        Message    `json:"message"`
	Model          Model      `json:"model"`
	LogFailures    int64      `json:"logFailures"`
	Verdict        Verdict    `json:"verdict"`
}

// DecodeLiveness decodes one `@liveness` row.
func DecodeLiveness(raw []byte) (Liveness, error) {
	var row Liveness
	if err := strict(raw, &row); err != nil {
		return Liveness{}, fmt.Errorf("decode @liveness: %w", err)
	}
	return row, nil
}

// SessionKind is the `@session` row kind. A `stop` row ends the step regardless
// of any other read.
type SessionKind string

const (
	SessionReady SessionKind = "ready"
	SessionStop  SessionKind = "stop"
)

// Session is one `@session` row.
type Session struct {
	Common
	Kind     SessionKind `json:"kind"`
	Covers   []string    `json:"covers,omitempty"`
	LiveLink *bool       `json:"liveLink,omitempty"`
}

// DecodeSession decodes one `@session` row.
func DecodeSession(raw []byte) (Session, error) {
	var row Session
	if err := strict(raw, &row); err != nil {
		return Session{}, fmt.Errorf("decode @session: %w", err)
	}
	return row, nil
}

// ToolPhase is the `@tools` phase. An `input` phase means a tool input is still
// being generated, which is work, not idleness.
type ToolPhase string

const (
	ToolStart ToolPhase = "start"
	ToolInput ToolPhase = "input"
	ToolEnd   ToolPhase = "end"
)

// Tools is one `@tools` row.
type Tools struct {
	Common
	Tool            string    `json:"tool,omitempty"`
	CallID          string    `json:"callId,omitempty"`
	Phase           ToolPhase `json:"phase"`
	InputCharsSoFar int64     `json:"inputCharsSoFar,omitempty"`
}

// DecodeTools decodes one `@tools` row.
func DecodeTools(raw []byte) (Tools, error) {
	var row Tools
	if err := strict(raw, &row); err != nil {
		return Tools{}, fmt.Errorf("decode @tools: %w", err)
	}
	return row, nil
}

// Summary is one `@summary` row. Token keys are carried uninterpreted, because
// the contract names `tokens.*` without fixing the members.
type Summary struct {
	Common
	Turns         int64            `json:"turns"`
	ModelCalls    int64            `json:"modelCalls"`
	ToolCalls     int64            `json:"toolCalls"`
	LongestTurnMs int64            `json:"longestTurnMs"`
	LongestGapMs  int64            `json:"longestGapMs"`
	Tokens        map[string]int64 `json:"tokens"`
}

// DecodeSummary decodes one `@summary` row.
func DecodeSummary(raw []byte) (Summary, error) {
	var row Summary
	if err := strict(raw, &row); err != nil {
		return Summary{}, fmt.Errorf("decode @summary: %w", err)
	}
	return row, nil
}

// Supervision is one `@supervision` row. It carries none of the common identity
// fields, so it cannot be attributed to an instance by itself — it is read from
// the leaf it sits in.
type Supervision struct {
	Alive *bool `json:"alive"`
}

// DecodeSupervision decodes one `@supervision` row.
func DecodeSupervision(raw []byte) (Supervision, error) {
	var row Supervision
	if err := strict(raw, &row); err != nil {
		return Supervision{}, fmt.Errorf("decode @supervision: %w", err)
	}
	if row.Alive == nil {
		return Supervision{}, fmt.Errorf("decode @supervision: alive is absent")
	}
	return row, nil
}

// Pointer is one `@pointer` row: a covered issue pointing at the umbrella's
// leaf. It carries none of the common identity fields.
type Pointer struct {
	V        int    `json:"v"`
	Issue    string `json:"issue"`
	Umbrella string `json:"umbrella"`
	Leaf     string `json:"leaf"`
}

// DecodePointer decodes one `@pointer` row.
func DecodePointer(raw []byte) (Pointer, error) {
	var row Pointer
	if err := strict(raw, &row); err != nil {
		return Pointer{}, fmt.Errorf("decode @pointer: %w", err)
	}
	if row.Leaf == "" {
		return Pointer{}, fmt.Errorf("decode @pointer: leaf is absent")
	}
	return row, nil
}

// IndexAgent is one `_index/@agents` row: an instance, and the leaf it wrote.
type IndexAgent struct {
	V        int    `json:"v"`
	Run      string `json:"run"`
	Agent    string `json:"agent"`
	Role     string `json:"role"`
	Step     string `json:"step"`
	Instance string `json:"instance"`
	Leaf     string `json:"leaf"`
	Host     string `json:"host"`
	TS       string `json:"ts"`
}

// DecodeIndexAgent decodes one `_index/@agents` row.
func DecodeIndexAgent(raw []byte) (IndexAgent, error) {
	var row IndexAgent
	if err := strict(raw, &row); err != nil {
		return IndexAgent{}, fmt.Errorf("decode _index/@agents: %w", err)
	}
	return row, nil
}

// IndexRun is one `_index/@runs` row: a run, and the leaves it touched.
type IndexRun struct {
	V      int      `json:"v"`
	Run    string   `json:"run"`
	Leaves []string `json:"leaves"`
	Host   string   `json:"host"`
	TS     string   `json:"ts"`
}

// DecodeIndexRun decodes one `_index/@runs` row.
func DecodeIndexRun(raw []byte) (IndexRun, error) {
	var row IndexRun
	if err := strict(raw, &row); err != nil {
		return IndexRun{}, fmt.Errorf("decode _index/@runs: %w", err)
	}
	return row, nil
}

// strict decodes one JSON object and refuses anything it cannot use: a value
// that is not an object, or trailing content after it.
func strict(raw []byte, target any) error {
	if len(raw) == 0 {
		return fmt.Errorf("empty row")
	}
	if raw[0] != '{' {
		return fmt.Errorf("row is not a JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.More() {
		return fmt.Errorf("trailing content after the row")
	}
	return nil
}
