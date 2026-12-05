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
}

// Decide applies the contract to one leaf's rows.
//
// liveness is nil when the leaf has no `@liveness` row. supervision is nil when
// the leaf has no `@supervision` row. The parameters are the reader's evidence,
// not inputs to a calculation.
func Decide(liveness *records.Liveness, supervision *records.Supervision) (Decision, error) {
	if liveness == nil {
		return Decision{
			Verdict: records.VerdictDead,
			Reason:  ReasonNoLiveness,
			Refusal: "dead: no @liveness row — the leaf records nothing about this instance",
		}, nil
	}
	if !liveness.Verdict.Known() {
		return Decision{}, fmt.Errorf("unrecognized verdict %q: this reader will not coerce a verdict it does not know", liveness.Verdict)
	}

	decision := Decision{Verdict: liveness.Verdict, Liveness: liveness}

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
		decision.Refusal = RefusalText(liveness)
		return decision, nil

	case records.VerdictDead:
		decision.Reason = ReasonDead
		decision.Refusal = fmt.Sprintf("dead: the instance declared itself dead at %s (idle %s)",
			liveness.LastProgressAt, Idleness(liveness.IdleMs))
		return decision, nil
	}

	return Decision{}, fmt.Errorf("unrecognized verdict %q", liveness.Verdict)
}

// RefusalText renders the refusal shape the contract requires for a stalled
// verdict: the idleness, the timestamp a refusal may cite, and every progress
// counter, so the refusal itself carries the evidence that nothing moved.
func RefusalText(l *records.Liveness) string {
	return fmt.Sprintf(
		"refused: agent declared stalled — idle %s since %s\n (reasoning %d, content %d, toolArgs %d, endedToolCalls %d, turns %d)",
		Idleness(l.IdleMs),
		Clock(l.LastProgressAt),
		l.SinceStart.ReasoningChars,
		l.SinceStart.ContentChars,
		l.SinceStart.ToolArgChars,
		l.SinceStart.EndedToolCalls,
		l.SinceStart.Turns,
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
