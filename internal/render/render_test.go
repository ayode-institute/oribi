// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package render

import (
	"strings"
	"testing"

	"github.com/ayode-institute/oribi/internal/decide"
	"github.com/ayode-institute/oribi/internal/records"
)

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
			Refusal: decide.LeasePendingText(lease), Lease: lease,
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
		Root: "/r", ReadAt: "now", Links: 0,
		Instances: []Instance{{
			Key: "queue-9", Verdict: string(records.VerdictUnmeasured),
			Workflow: &records.Workflow{State: records.WorkflowQueued},
			Queue: &records.PendingLease{
				Ticket: 9, State: records.PendingLeaseQueued,
				RequiredResources: []string{"build:global"},
				Blockers:          []string{"build:global"},
			},
		}},
	})
	text := out.String()
	for _, want := range []string{"queued", "ticket 9 queued", "build:global"} {
		if !strings.Contains(text, want) {
			t.Errorf("live output lacks %q:\n%s", want, text)
		}
	}
}

// A blocked route is a parked route with a lease reason, and the console states
// the count apart from suspensions.
func TestWriteLivePrintsBlockedRoutes(t *testing.T) {
	var out strings.Builder
	WriteLive(&out, Live{
		Root: "/r", ReadAt: "now", Links: 0, Blocked: 1,
		Instances: []Instance{{Key: "proj-00000001", Verdict: BlockedVerdict,
			Reason: "lease: acquire [build:global]"}},
	})
	text := out.String()
	for _, want := range []string{"0 suspended, 1 blocked", "blocked"} {
		if !strings.Contains(text, want) {
			t.Errorf("live output lacks %q:\n%s", want, text)
		}
	}
}

// A dependency wait is displayed as "parked on <dependsOn>" with its wake
// condition; a field the writer did not record is stated, never inferred.
func TestWorkflowLinesShowAParkedDependency(t *testing.T) {
	workflow := &records.Workflow{
		State: records.WorkflowWaitingForDependency, DependsOn: "owner/project#42",
		WakeWhen: "completed", ParkedAt: "2026-12-18T20:00:00Z",
	}
	lines := strings.Join(WorkflowLines(workflow), "\n")
	for _, want := range []string{
		"parked on owner/project#42", "wake when completed", "parked at 2026-12-18T20:00:00Z",
	} {
		if !strings.Contains(lines, want) {
			t.Fatalf("lines = %q, want %q", lines, want)
		}
	}
	summary := WorkflowSummary(workflow)
	for _, want := range []string{"waiting for dependency", "parked on owner/project#42", "wake when completed"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary = %q, want %q", summary, want)
		}
	}
	partial := strings.Join(WorkflowLines(&records.Workflow{State: records.WorkflowWaitingForDependency}), "\n")
	if !strings.Contains(partial, "parked on not recorded") || !strings.Contains(partial, "wake when not recorded") {
		t.Fatalf("partial lines = %q, want not recorded", partial)
	}
}

// The queue's dependency wait states the same attributes as the workflow row.
func TestQueueLinesShowAParkedDependency(t *testing.T) {
	entry := &records.PendingLease{
		Ticket: 7, State: records.PendingLeaseWaitingForDependency,
		DependsOn: "owner/project#42", WakeWhen: "completed", ParkedAt: "2026-12-18T20:00:00Z",
	}
	lines := strings.Join(QueueLines(entry), "\n")
	for _, want := range []string{
		"parked on owner/project#42", "wake when completed", "parked at 2026-12-18T20:00:00Z",
	} {
		if !strings.Contains(lines, want) {
			t.Fatalf("lines = %q, want %q", lines, want)
		}
	}
	if summary := QueueSummary(entry); !strings.Contains(summary, "parked on owner/project#42") {
		t.Fatalf("summary = %q", summary)
	}
}
