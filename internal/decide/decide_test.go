// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package decide

import (
	"strings"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/records"
)

func alive(value bool) *records.Supervision { return &records.Supervision{Alive: &value} }

func row(verdict records.Verdict) *records.Liveness {
	return &records.Liveness{
		State: "thinking", Verdict: verdict, IdleMs: 20 * 60 * 1000,
		LastProgressAt: "2026-12-05T04:42:33Z",
		SinceStart: records.SinceStart{
			ReasoningChars: 10963, ContentChars: 0, ToolArgChars: 5579, EndedToolCalls: 6, Turns: 0,
		},
	}
}

func attempt(outcome records.InterventionOutcome, reason string) *records.Intervention {
	return &records.Intervention{
		Kind: records.InterventionNudge, Source: records.SourceHarness, Delivery: records.DeliverySteer,
		Outcome: outcome, Reason: reason, TS: "2026-12-05T04:44:00Z",
	}
}

// TestWorkingIsNeverRefused is the scenario the contract exists for: a turn
// writing a large tool-call argument over 20 minutes is working, and elapsed
// time is irrelevant.
func TestWorkingIsNeverRefused(t *testing.T) {
	decision, err := Decide(row(records.VerdictWorking), alive(true), nil)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Verdict != records.VerdictWorking {
		t.Fatalf("verdict = %s", decision.Verdict)
	}
	if decision.Refusal != "" {
		t.Fatalf("a working verdict must not produce a refusal, got %q", decision.Refusal)
	}
	if decision.Reason != ReasonWorking {
		t.Fatalf("reason = %s", decision.Reason)
	}
}

func TestStalledCarriesItsEvidence(t *testing.T) {
	decision, err := Decide(row(records.VerdictStalled), alive(true), nil)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Verdict != records.VerdictStalled {
		t.Fatalf("verdict = %s", decision.Verdict)
	}
	// The refusal must carry the idleness, the timestamp a refusal may cite, and
	// every counter, in the shape the contract declares.
	for _, want := range []string{
		"refused: agent declared stalled",
		"idle 20m0s",
		"since 04:42:33Z",
		"(reasoning 10963, content 0, toolArgs 5579, endedToolCalls 6, turns 0)",
	} {
		if !strings.Contains(decision.Refusal, want) {
			t.Errorf("refusal %q must contain %q", decision.Refusal, want)
		}
	}
}

// TestStalledNamesWhatWasTried is §5.5's table.
func TestStalledNamesWhatWasTried(t *testing.T) {
	t.Run("nothing tried", func(t *testing.T) {
		decision, err := Decide(row(records.VerdictStalled), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if decision.Subject != SubjectAgent {
			t.Fatalf("subject = %s, want agent", decision.Subject)
		}
		if decision.InterventionVerdict != InterventionAbsent {
			t.Fatalf("intervention verdict = %s", decision.InterventionVerdict)
		}
		if !strings.Contains(decision.Refusal, "no intervention was attempted") {
			t.Fatalf("refusal must say nothing was attempted: %q", decision.Refusal)
		}
	})

	t.Run("helped and did not respond", func(t *testing.T) {
		decision, err := Decide(row(records.VerdictStalled), nil, attempt(records.OutcomeDelivered, ""))
		if err != nil {
			t.Fatal(err)
		}
		if decision.Subject != SubjectAgent {
			t.Fatalf("subject = %s, want agent", decision.Subject)
		}
		if decision.InterventionVerdict != InterventionDelivered {
			t.Fatalf("intervention verdict = %s", decision.InterventionVerdict)
		}
		if !strings.Contains(decision.Refusal, "the agent was helped and did not respond") {
			t.Fatalf("refusal must say the agent was helped: %q", decision.Refusal)
		}
	})

	t.Run("never helped", func(t *testing.T) {
		for _, outcome := range []records.InterventionOutcome{records.OutcomeRefused, records.OutcomeUndelivered} {
			decision, err := Decide(row(records.VerdictStalled), nil, attempt(outcome, "no live instance"))
			if err != nil {
				t.Fatal(err)
			}
			if decision.Subject != SubjectAttempt {
				t.Fatalf("%s: subject = %s, want attempt", outcome, decision.Subject)
			}
			if decision.InterventionVerdict != InterventionFailed {
				t.Fatalf("%s: intervention verdict = %s", outcome, decision.InterventionVerdict)
			}
			// The reason must be quoted verbatim, or a later reader cannot tell
			// whether to retry.
			if !strings.Contains(decision.Refusal, "no live instance") {
				t.Fatalf("%s: refusal must quote the reason: %q", outcome, decision.Refusal)
			}
			if !strings.Contains(decision.Refusal, "the refusal is about the attempt") {
				t.Fatalf("%s: refusal must say it is about the attempt: %q", outcome, decision.Refusal)
			}
		}
	})
}

// TestInterventionNeverCountsAsProgress pins §1.4's rule: an intervention is a
// fact about the run, not about the work, so it cannot turn a stalled verdict
// into a working one.
func TestInterventionNeverCountsAsProgress(t *testing.T) {
	decision, err := Decide(row(records.VerdictStalled), alive(true), attempt(records.OutcomeDelivered, ""))
	if err != nil {
		t.Fatal(err)
	}
	if decision.Verdict != records.VerdictStalled {
		t.Fatalf("verdict = %s: a delivered intervention must not change the verdict", decision.Verdict)
	}
}

func TestSupervisorWins(t *testing.T) {
	decision, err := Decide(row(records.VerdictWorking), alive(false), nil)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Verdict != records.VerdictDead {
		t.Fatalf("verdict = %s, want dead", decision.Verdict)
	}
	if decision.Reason != ReasonSupervisorNotAlive {
		t.Fatalf("reason = %s", decision.Reason)
	}
	if decision.Supervision == nil {
		t.Fatal("the overruling supervision row must be reported")
	}
}

func TestNoLivenessIsDeadNotGuessed(t *testing.T) {
	decision, err := Decide(nil, alive(true), nil)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Verdict != records.VerdictDead {
		t.Fatalf("verdict = %s, want dead", decision.Verdict)
	}
	if decision.Reason != ReasonNoLiveness {
		t.Fatalf("reason = %s", decision.Reason)
	}
	if !strings.Contains(decision.Refusal, "no @liveness row") {
		t.Fatalf("refusal must name the missing record: %q", decision.Refusal)
	}
}

func TestWriterDeadIsDead(t *testing.T) {
	decision, err := Decide(row(records.VerdictDead), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Verdict != records.VerdictDead || decision.Reason != ReasonDead {
		t.Fatalf("verdict = %s reason = %s", decision.Verdict, decision.Reason)
	}
}

// TestUnknownVerdictIsRefused pins that a reader will not coerce a verdict it
// does not know: a new value is a contract change, not a guess.
func TestUnknownVerdictIsRefused(t *testing.T) {
	if _, err := Decide(row("sleeping"), nil, nil); err == nil {
		t.Fatal("an unrecognized verdict must be refused")
	}
}

func TestIdlenessNeverOverstates(t *testing.T) {
	if got := Idleness(1999); got != "1s" {
		t.Fatalf("Idleness(1999) = %s, want 1s", got)
	}
	if got := Idleness(-1); got != "unknown" {
		t.Fatalf("Idleness(-1) = %s", got)
	}
}

func TestClockFallsBack(t *testing.T) {
	if got := Clock("not a time"); got != "not a time" {
		t.Fatalf("Clock fallback = %q", got)
	}
	if got := Clock(time.Time{}.Format(time.RFC3339Nano)); got != "00:00:00Z" {
		t.Fatalf("Clock zero = %q", got)
	}
}
