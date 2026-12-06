// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

// Package decide applies the contract's liveness decision to rows that are
// already on disk.
//
// The package contains no threshold, no timer and no heuristic. Every question
// it could be tempted to answer by inference — is the process alive, has enough
// time passed, is a socket busy — is answered by the writer's own `verdict`
// field. This package's whole job is to read that field honestly, in the
// declared order, and to say which record the answer came from.
//
// It also refuses to report idleness alone. A stalled step that was never helped
// and a stalled step that was helped and did not respond are different
// situations, and only the intervention record can tell them apart. Silence
// about a failed intervention is how a stalled step gets mistaken for a stubborn
// one.
package decide

import (
	"fmt"
	"time"

	"github.com/ayode-institute/oribi/internal/records"
)

// Reason names the record and rule a verdict came from, so every report can
// cite its evidence instead of asserting a conclusion.
type Reason string

const (
	// ReasonWorking is the writer's verdict, with no contrary supervision record.
	ReasonWorking Reason = "verdict-working"
	// ReasonStalled is the writer's verdict that no progress was made.
	ReasonStalled Reason = "verdict-stalled"
	// ReasonDead is the writer's own verdict that the instance is dead.
	ReasonDead Reason = "verdict-dead"
	// ReasonSupervisorNotAlive is a working verdict overruled by its supervisor.
	// The supervisor wins: a process the supervisor reports gone is gone,
	// whatever its last progress row said.
	ReasonSupervisorNotAlive Reason = "supervisor-not-alive"
	// ReasonNoLiveness is a leaf with no `@liveness` row at all. It is reported
	// as dead rather than guessed at, because there is no other source for the
	// answer.
	ReasonNoLiveness Reason = "no-liveness-row"
)

// InterventionVerdict is what the intervention record says about the step.
type InterventionVerdict string

const (
	// InterventionAbsent means nothing tried to help.
	InterventionAbsent InterventionVerdict = "absent"
	// InterventionDelivered means an attempt reached the session. The step was
	// helped and did not respond.
	InterventionDelivered InterventionVerdict = "delivered"
	// InterventionFailed means every attempt failed to reach the session. The
	// step was never helped.
	InterventionFailed InterventionVerdict = "failed"
)

// RefusalSubject is what a refusal is about, and is the whole reason the
// intervention record is read: the same idleness means something different
// depending on whether anyone tried to help.
type RefusalSubject string

const (
	// SubjectAgent means the refusal is about the agent: either nothing tried to
	// help, or it was helped and did not respond.
	SubjectAgent RefusalSubject = "agent"
	// SubjectAttempt means the refusal is about the attempt: the step was never
	// helped, so the idleness is not evidence that the agent would not respond.
	SubjectAttempt RefusalSubject = "attempt"
)

// Decision is the outcome of applying the contract to one leaf.
type Decision struct {
	// Verdict is the conclusion. It is always one the contract defines.
	Verdict records.Verdict
	// Reason names the record and rule behind the verdict.
	Reason Reason
	// Refusal is the refusal text the contract requires, set only for a stalled
	// verdict. A caller that refuses a step prints it verbatim.
	Refusal string
	// Liveness is the row the verdict was read from, absent only when there was
	// none.
	Liveness *records.Liveness
	// Supervision is the row that overruled the verdict, when one did.
	Supervision *records.Supervision
	// Intervention is the newest `@interventions` row, absent when nothing tried
	// to help.
	Intervention *records.Intervention
	// InterventionVerdict says whether an attempt landed, for every verdict.
	InterventionVerdict InterventionVerdict
	// Subject says what a stalled refusal is about; empty for other verdicts.
	Subject RefusalSubject
}

// Decide applies the contract to one leaf's rows.
//
// liveness is nil when the leaf has no `@liveness` row. supervision is nil when
// the leaf has no `@supervision` row. intervention is nil when nothing tried to
// help. The parameters are the reader's evidence, not inputs to a calculation.
func Decide(liveness *records.Liveness, supervision *records.Supervision, intervention *records.Intervention) (Decision, error) {
	if liveness == nil {
		return Decision{
			Verdict:             records.VerdictDead,
			Reason:              ReasonNoLiveness,
			Refusal:             "dead: no @liveness row — the leaf records nothing about this instance",
			Intervention:        intervention,
			InterventionVerdict: interventionVerdict(intervention),
		}, nil
	}
	if !liveness.Verdict.Known() {
		return Decision{}, fmt.Errorf("unrecognized verdict %q: this reader will not coerce a verdict it does not know", liveness.Verdict)
	}

	decision := Decision{
		Verdict:             liveness.Verdict,
		Liveness:            liveness,
		Intervention:        intervention,
		InterventionVerdict: interventionVerdict(intervention),
	}

	switch liveness.Verdict {
	case records.VerdictWorking:
		if supervision != nil && supervision.Alive != nil && !*supervision.Alive {
			decision.Verdict = records.VerdictDead
			decision.Reason = ReasonSupervisorNotAlive
			decision.Supervision = supervision
			decision.Refusal = "dead: @supervision reports alive:false — the supervisor wins over the instance's own verdict"
			return decision, nil
		}
		decision.Reason = ReasonWorking
		return decision, nil

	case records.VerdictStalled:
		decision.Reason = ReasonStalled
		decision.Subject = subjectOf(intervention)
		decision.Refusal = RefusalText(liveness, intervention)
		return decision, nil

	case records.VerdictDead:
		decision.Reason = ReasonDead
		decision.Refusal = fmt.Sprintf("dead: the instance declared itself dead at %s (idle %s)",
			liveness.LastProgressAt, Idleness(liveness.IdleMs))
		return decision, nil
	}

	return Decision{}, fmt.Errorf("unrecognized verdict %q", liveness.Verdict)
}

func interventionVerdict(intervention *records.Intervention) InterventionVerdict {
	if intervention == nil {
		return InterventionAbsent
	}
	if intervention.Outcome.Delivered() {
		return InterventionDelivered
	}
	return InterventionFailed
}

// subjectOf applies the contract's three-row table: only a delivered attempt
// makes the refusal about the agent.
func subjectOf(intervention *records.Intervention) RefusalSubject {
	if intervention != nil && !intervention.Outcome.Delivered() {
		return SubjectAttempt
	}
	return SubjectAgent
}

// RefusalText renders the refusal shape the contract requires for a stalled
// verdict: the idleness, the timestamp a refusal may cite, every progress
// counter, and what was done to help.
func RefusalText(l *records.Liveness, intervention *records.Intervention) string {
	return fmt.Sprintf(
		"refused: agent declared stalled — idle %s since %s\n (reasoning %d, content %d, toolArgs %d, endedToolCalls %d, turns %d)\n %s",
		Idleness(l.IdleMs),
		Clock(l.LastProgressAt),
		l.SinceStart.ReasoningChars,
		l.SinceStart.ContentChars,
		l.SinceStart.ToolArgChars,
		l.SinceStart.EndedToolCalls,
		l.SinceStart.Turns,
		InterventionLine(intervention),
	)
}

// InterventionLine states what was done to help, in the terms the contract uses
// for each case, and quotes the reason whenever the step was never helped.
func InterventionLine(intervention *records.Intervention) string {
	if intervention == nil {
		return "tried: nothing — no intervention was attempted, so the refusal is about the agent"
	}
	when := Clock(intervention.TS)
	if intervention.Outcome.Delivered() {
		return fmt.Sprintf(
			"tried: %s (%s) at %s — delivered, so the agent was helped and did not respond: the refusal is about the agent",
			intervention.Kind, intervention.Source, when,
		)
	}
	return fmt.Sprintf(
		"tried: %s (%s) at %s — %s: %s — the step was never helped, so the refusal is about the attempt",
		intervention.Kind, intervention.Source, when, intervention.Outcome, intervention.Reason,
	)
}

// Idleness renders a millisecond idleness as a rounded-down duration, so a
// report never overstates how long the agent has been idle.
func Idleness(ms int64) string {
	if ms < 0 {
		return "unknown"
	}
	return (time.Duration(ms) * time.Millisecond).Truncate(time.Second).String()
}

// Clock renders the timestamp of last progress.
//
// The contract's refusal shape cites a time of day, while the row carries a full
// instant. Both are rendered when the value parses, so a refusal is quotable and
// still unambiguous across a day boundary.
func Clock(rfc3339 string) string {
	parsed, err := time.Parse(time.RFC3339Nano, rfc3339)
	if err != nil {
		return rfc3339
	}
	return parsed.UTC().Format("15:04:05Z")
}
