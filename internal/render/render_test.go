// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package render

import (
	"strings"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/records"
)

func TestControlCodesAndPhrases(t *testing.T) {
	for state, want := range map[string]struct {
		code   string
		phrase string
	}{
		"pause-requested":  {"pr", "pause requested"},
		"pause-effective":  {"p", "paused"},
		"resume-requested": {"rr", "resume requested"},
		"running":          {"", ""},
		"":                 {"", ""},
		"unknown":          {"", ""},
	} {
		if got := ControlCode(state); got != want.code {
			t.Errorf("ControlCode(%q) = %q, want %q", state, got, want.code)
		}
		if got := ControlPhrase(state); got != want.phrase {
			t.Errorf("ControlPhrase(%q) = %q, want %q", state, got, want.phrase)
		}
	}
}

// TestWriteInterventionsCitesTheNewestHelp pins that a bounded row list still
// cites the newest help row over the whole collection, and that lifecycle action
// rows are displayed without being called help attempts.
func TestWriteInterventionsCitesTheNewestHelp(t *testing.T) {
	wake := records.InterventionLog{
		Action: "wake-refused", Source: "eland", Reason: "no wake target", TS: "2026-12-08T00:00:01Z",
	}
	var out strings.Builder
	WriteInterventions(&out, Interventions{
		Root: "/r", ReadAt: "now", Issue: "o/p#1", Leaf: "p/00/00/00/01/p-00000001",
		Count: 1, Recorded: true, Newest: &wake,
		Rows: []records.InterventionLog{{Action: "adopted", Source: "eland", Outcome: "adopted", TS: "2026-12-08T00:00:02Z"}},
	})
	text := out.String()
	if !strings.Contains(text, "adopted") {
		t.Fatalf("output must display the lifecycle row:\n%s", text)
	}
	if !strings.Contains(text, "newest: tried: wake-refused (eland)") {
		t.Fatalf("output must cite the newest help row:\n%s", text)
	}
	if !strings.Contains(text, "no wake target") {
		t.Fatalf("output must quote the refusal reason:\n%s", text)
	}
}

// TestWriteInterventionsSaysWhenNoHelpWasAttempted pins the lifecycle-only case.
func TestWriteInterventionsSaysWhenNoHelpWasAttempted(t *testing.T) {
	var out strings.Builder
	WriteInterventions(&out, Interventions{
		Root: "/r", ReadAt: "now", Issue: "o/p#1", Leaf: "p/00/00/00/01/p-00000001",
		Count: 1, Recorded: true,
		Rows: []records.InterventionLog{{Action: "adopted", Source: "eland", Outcome: "adopted"}},
	})
	if !strings.Contains(out.String(), "newest: no help attempt") {
		t.Fatalf("output = %q, want the no-help statement", out.String())
	}
}

// TestWriteShowNamesTheRunInRouteHistory pins that a show history spanning two
// runs names each row's run, because @state is per issue and a leaf can be re-run.
func TestWriteShowNamesTheRunInRouteHistory(t *testing.T) {
	var out strings.Builder
	WriteShow(&out, Show{
		Root: "/r", ReadAt: "now", Issue: "o/p#1", Leaf: "p/00/00/00/01/p-00000001", Found: true,
		StateTotal: 2,
		State: []records.RouteState{
			{Common: records.Common{TS: "2026-12-08T00:00:00Z", Run: "run-b"}, Seq: 9, From: "triaged", To: "implemented-1", Outcome: records.RouteCompleted},
			{Common: records.Common{TS: "2026-12-07T00:00:00Z", Run: "run-a"}, Seq: 2, From: "implemented-1", To: "archived", Outcome: records.RouteCompleted, Terminal: true},
		},
	})
	text := out.String()
	if !strings.Contains(text, "run=run-b") || !strings.Contains(text, "run=run-a") {
		t.Fatalf("route history must name each run:\n%s", text)
	}
}

// TestWriteLiveLabelsLeasePending pins the console half of the contract: the
// writer's `lease-pending` is shown as `lease pending`, and the refusal names
// the waiting key instead of reading as a failure.
func TestWriteLiveLabelsLeasePending(t *testing.T) {
	lease := &records.Lease{
		State: records.LeasePending,
		Pending: &records.LeasePendingDetail{
			Keys: []string{"build:global"},
			Blockers: []records.LeaseBlocker{{
				Resource: "build:global", LeaseID: "lse_2", Producer: "hartebeest",
				ExpiresAt: "2026-12-18T05:52:52Z",
			}},
		},
	}
	var out strings.Builder
	WriteLive(&out, Live{
		Root: "/r", ReadAt: "now", Links: 1,
		Instances: []Instance{{
			Key: "job-1", Verdict: string(records.VerdictLeasePending),
			Refusal: renderLeasePendingText(lease), Lease: lease,
		}},
	})
	text := out.String()
	for _, want := range []string{"lease pending", "build:global", "hartebeest", "lse_2"} {
		if !strings.Contains(text, want) {
			t.Errorf("live output lacks %q:\n%s", want, text)
		}
	}
}

// TestLeaseLinesDistinguishesNoLeaseFromNoRecord pins the difference the reader
// must never collapse: an empty hold is a recorded row; a missing snapshot is
// not a zero.
func TestLeaseLinesDistinguishesNoLeaseFromNoRecord(t *testing.T) {
	if got := strings.Join(LeaseLines(nil), "\n"); !strings.Contains(got, "not recorded") {
		t.Fatalf("missing snapshot = %q, want not recorded", got)
	}
	if got := strings.Join(LeaseLines(&records.Lease{State: records.LeaseNone}), "\n"); !strings.Contains(got, "no lease held") {
		t.Fatalf("empty hold = %q, want no lease held", got)
	}
}

// An unreadable lease is reported as a refused lease, and the instance's
// liveness verdict stands.
func TestWriteLiveReportsAnUnreadableLease(t *testing.T) {
	var out strings.Builder
	WriteLive(&out, Live{
		Root: "/r", ReadAt: "now", Links: 1,
		Instances: []Instance{{
			Key: "job-1", Verdict: string(records.VerdictWorking),
			LeaseError: `decode lease: state "paused" is not recognized`,
		}},
	})
	text := out.String()
	if !strings.Contains(text, "working") {
		t.Fatalf("the liveness verdict must stand:\n%s", text)
	}
	if !strings.Contains(text, "lease refused") || !strings.Contains(text, "not recognized") {
		t.Fatalf("the lease refusal must be reported:\n%s", text)
	}
}

// A queued row states Eland's ticket, resources and blockers without claiming a
// liveness verdict.
func TestWriteLivePrintsThePendingLease(t *testing.T) {
	var out strings.Builder
	WriteLive(&out, Live{
		Root: "/r", ReadAt: "2026-12-21T12:00:00Z", Links: 0,
		Instances: []Instance{{
			Key: "queue-9", Verdict: string(records.VerdictUnmeasured),
			Workflow: &records.Workflow{Status: records.StatusQueued},
			Queue: &records.PendingLease{
				Ticket: 9, Status: records.StatusQueued,
				RequiredResources: []string{"build:global"},
				Blockers:          []string{"build:global"},
			},
		}},
	})
	text := out.String()
	for _, want := range []string{"queued", "ticket 9", "build:global"} {
		if !strings.Contains(text, want) {
			t.Errorf("live output lacks %q:\n%s", want, text)
		}
	}
}

// A suspended work state is stated with its elapsed time, and age is display
// only: a very old suspension is still suspended, never closed.
func TestDisplayWorkflowSuspendedWork(t *testing.T) {
	workflow := &records.Workflow{
		State: "implemented", StateKind: records.StateKindWork, Status: records.StatusSuspended,
		Suspension: &records.Suspension{Reason: records.ReasonQuestion, Since: "2026-12-20T07:30:00Z"},
	}
	at, _ := time.Parse(time.RFC3339, "2026-12-21T12:00:00Z")
	if got := DisplayWorkflow(workflow, at); got != "suspended 28h 30m" {
		t.Fatalf("display = %q", got)
	}
	// Thirty days later the status and therefore the display are unchanged.
	if got := DisplayWorkflow(workflow, at.Add(30*24*time.Hour)); !strings.HasPrefix(got, "suspended ") {
		t.Fatalf("an old suspension changed status: %q", got)
	}
}

// A suspended holding state names the holding state beside the elapsed time.
func TestDisplayWorkflowSuspendedHolding(t *testing.T) {
	workflow := &records.Workflow{
		State: "disposition", StateKind: records.StateKindHolding, Status: records.StatusSuspended,
		Suspension: &records.Suspension{Reason: records.ReasonDecision, Since: "2026-12-21T09:00:00Z"},
	}
	at, _ := time.Parse(time.RFC3339, "2026-12-21T12:00:00Z")
	if got := DisplayWorkflow(workflow, at); got != "suspended 3h · holding: disposition" {
		t.Fatalf("display = %q", got)
	}
}

// A question may suspend the route in a terminal state. Terminality comes from
// status plus the terminal object, so this is suspended, never closed.
func TestDisplayWorkflowSuspendedAtATerminalState(t *testing.T) {
	workflow := &records.Workflow{
		State: "closed", StateKind: records.StateKindTerminal, Status: records.StatusSuspended,
		Suspension: &records.Suspension{Reason: records.ReasonQuestion, Since: "2026-12-21T11:30:00Z"},
	}
	at, _ := time.Parse(time.RFC3339, "2026-12-21T12:00:00Z")
	if got := DisplayWorkflow(workflow, at); got != "suspended 30m" {
		t.Fatalf("display = %q, want suspended despite the terminal state name", got)
	}
}

// A missing suspension timestamp is displayed as suspended with no age, not as
// a guessed duration. The decoder refuses such a row; this pins the display's
// own last line of defense.
func TestDisplayWorkflowWithoutASuspensionTimestamp(t *testing.T) {
	workflow := &records.Workflow{
		State: "implemented", StateKind: records.StateKindWork, Status: records.StatusSuspended,
		Suspension: &records.Suspension{Reason: records.ReasonQuestion},
	}
	at, _ := time.Parse(time.RFC3339, "2026-12-21T12:00:00Z")
	if got := DisplayWorkflow(workflow, at); got != "suspended" {
		t.Fatalf("display = %q, want suspended with no invented age", got)
	}
}

// Terminal display is the declared state plus its outcome.
func TestDisplayWorkflowTerminal(t *testing.T) {
	at, _ := time.Parse(time.RFC3339, "2026-12-21T12:00:00Z")
	delivered := &records.Workflow{
		State: "closed", StateKind: records.StateKindTerminal, Status: records.StatusTerminal,
		Terminal: &records.TerminalCompletion{Outcome: records.TerminalDelivered, Delivered: true},
	}
	if got := DisplayWorkflow(delivered, at); got != "closed delivered" {
		t.Fatalf("delivered display = %q", got)
	}
	closed := &records.Workflow{
		State: "closed", StateKind: records.StateKindTerminal, Status: records.StatusTerminal,
		Terminal: &records.TerminalCompletion{
			Outcome: records.TerminalSuperseded, Delivered: false,
			AuthorizedBy: "human:operator", Reason: "replaced", DecidedAt: "2026-12-21T11:00:00Z",
		},
	}
	if got := DisplayWorkflow(closed, at); got != "closed superseded" {
		t.Fatalf("closed display = %q", got)
	}
}

// A dependency wait is displayed as "parked on <dependsOn>" with its wake
// condition; a field the writer did not record is stated, never inferred.
func TestWorkflowLinesShowAParkedDependency(t *testing.T) {
	workflow := &records.Workflow{
		State: "planned", StateKind: records.StateKindWork, Status: records.StatusSuspended,
		Suspension: &records.Suspension{
			Reason: records.ReasonDependency, Since: "2026-12-18T20:00:00Z",
			Dependency: &records.DependencySuspension{DependsOn: "owner/project#42", WakeWhen: "terminal"},
		},
	}
	at, _ := time.Parse(time.RFC3339, "2026-12-21T12:00:00Z")
	lines := strings.Join(WorkflowLines(workflow, at), "\n")
	for _, want := range []string{
		"parked on owner/project#42", "wake when terminal", "reason dependency",
	} {
		if !strings.Contains(lines, want) {
			t.Fatalf("lines = %q, want %q", lines, want)
		}
	}
	summary := WorkflowSummary(workflow, at)
	for _, want := range []string{"suspended", "parked on owner/project#42", "wake when terminal"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary = %q, want %q", summary, want)
		}
	}
	partial := strings.Join(WorkflowLines(&records.Workflow{
		Status: records.StatusSuspended,
		Suspension: &records.Suspension{
			Reason: records.ReasonDependency, Since: "2026-12-18T20:00:00Z",
			Dependency: &records.DependencySuspension{},
		},
	}, at), "\n")
	if !strings.Contains(partial, "parked on not recorded") || !strings.Contains(partial, "wake when not recorded") {
		t.Fatalf("partial lines = %q, want not recorded", partial)
	}
}

// The queue's dependency wait states the same attributes as the workflow row.
func TestQueueLinesShowAParkedDependency(t *testing.T) {
	entry := &records.PendingLease{
		Ticket: 7, Status: records.StatusSuspended,
		State: "planned", StateKind: records.StateKindWork,
		Suspension: &records.Suspension{
			Reason: records.ReasonDependency, Since: "2026-12-18T20:00:00Z",
			Dependency: &records.DependencySuspension{DependsOn: "owner/project#42", WakeWhen: "terminal"},
		},
	}
	at, _ := time.Parse(time.RFC3339, "2026-12-21T12:00:00Z")
	lines := strings.Join(QueueLines(entry, at), "\n")
	for _, want := range []string{
		"parked on owner/project#42", "wake when terminal", "reason dependency",
	} {
		if !strings.Contains(lines, want) {
			t.Fatalf("lines = %q, want %q", lines, want)
		}
	}
	if summary := QueueSummary(entry, at); !strings.Contains(summary, "parked on owner/project#42") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestWriteShowPrintsTheEscalation(t *testing.T) {
	var out strings.Builder
	WriteShow(&out, Show{
		Issue: "o/p#1", Root: "/registry", ReadAt: "2026-12-21T10:00:00Z",
		Workflow: &records.Workflow{
			V: 2, TS: "2026-12-21T10:00:00Z", Run: "run-1", Issue: "o/p#1",
			State: "selected", StateKind: records.StateKindWork, Status: records.StatusSuspended,
			Suspension: &records.Suspension{
				Reason: records.ReasonQuestion, Since: "2026-12-21T10:00:00Z",
				Question: "Which approach?", DecisionRef: "/run/state/escalation.json",
			},
		},
		Escalation: &records.Escalation{
			Version: 1, CorrelationID: "esc-1", Step: "selected-1",
			At: "2026-12-21T10:00:00Z", Question: "Which approach?",
			Decision: "escalate", Reason: "needs a human", Owner: "human:operator",
		},
		EscalationRef: "/run/state/escalation.json",
	})
	text := out.String()
	for _, want := range []string{
		"escalation correlation esc-1", "owner human:operator",
		"decision escalate", "question Which approach?",
		"reason needs a human", "step selected-1",
		"record /run/state/escalation.json",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("show output = %q, want %q", text, want)
		}
	}
}

func TestWriteShowPrintsAnUnreadableEscalation(t *testing.T) {
	var out strings.Builder
	WriteShow(&out, Show{
		Issue: "o/p#1", Root: "/registry", ReadAt: "2026-12-21T10:00:00Z",
		EscalationError: "open /run/state/escalation.json: no such file or directory",
	})
	if !strings.Contains(out.String(), "escalation refused: open /run/state/escalation.json") {
		t.Fatalf("show output = %q", out.String())
	}
}

func TestWriteShowPrintsSupersededPreviousWorkflow(t *testing.T) {
	workflow := &records.Workflow{
		V: 2, TS: "2026-12-30T10:01:57Z", Run: "run-new", State: "author", StateKind: records.StateKindWork,
		Status: records.StatusSuspended,
		Suspension: &records.Suspension{
			Reason: records.ReasonDependency, Since: "2026-12-30T10:01:57Z",
			Dependency: &records.DependencySuspension{DependsOn: "org/repo#8957", WakeWhen: "delivered"},
		},
	}
	previous := &records.Workflow{
		V: 2, TS: "2026-12-30T05:54:49Z", Run: "run-old", State: "disposition", StateKind: records.StateKindHolding,
		Status: records.StatusSuspended,
		Suspension: &records.Suspension{
			Reason: records.ReasonDecision, Since: "2026-12-30T05:54:49Z",
			Finding: "a decision owner must accept the work, cut a new route, or abandon",
		},
	}
	var out strings.Builder
	WriteShow(&out, Show{
		Issue: "org/repo#6576", Root: "/registry", ReadAt: "2026-12-30T11:00:00Z",
		Workflow: workflow, WorkflowSource: "attempt",
		PreviousWorkflow: previous, PreviousWorkflowSource: "snapshot",
	})
	text := out.String()
	for _, want := range []string{
		"workflow   suspended",
		"reason dependency",
		"parked on org/repo#8957",
		"superseded suspended",
		"reason decision",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("show output missing %q:\n%s", want, text)
		}
	}
}
