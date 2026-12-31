// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/elandview"
	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/render"
	"github.com/ayode-institute/oribi/internal/tui"
)

func TestViewStateAttachesHeldAndWaitingLeaseKeysToRows(t *testing.T) {
	state := &viewState{}
	payload := elandview.LivePayload{
		Document: render.Live{Instances: []render.Instance{
			{
				Key: "repo-00000001",
				Lease: &records.Lease{
					State:      records.LeaseHeld,
					Keys:       []string{"z:lease", "a:lease"},
					AcquiredAt: "2026-12-30T10:00:00Z",
				},
			},
			{
				Key: "repo-00000002",
				Lease: &records.Lease{
					State: records.LeasePending,
					Pending: &records.LeasePendingDetail{
						Keys:  []string{"pending:z", "pending:a"},
						Since: "2026-12-30T10:05:00Z",
					},
				},
			},
			{
				Key: "repo-00000003",
				Lease: &records.Lease{
					State: records.LeaseNone,
				},
			},
		}},
		Rows: []tui.Row{
			{Key: "repo-00000001", Issue: "org/repo#1"},
			{Key: "repo-00000002", Issue: "org/repo#2"},
			{Key: "repo-00000003", Issue: "org/repo#3"},
		},
	}
	state.update(payload)
	wantHeld := map[string][]string{
		"repo-00000001": {"a:lease", "z:lease"},
		"repo-00000002": nil,
		"repo-00000003": nil,
	}
	wantWaiting := map[string][]string{
		"repo-00000001": nil,
		"repo-00000002": {"pending:a", "pending:z"},
		"repo-00000003": nil,
	}
	wantAcquiredAt := map[string]string{
		"repo-00000001": "2026-12-30T10:00:00Z",
		"repo-00000002": "",
		"repo-00000003": "",
	}
	wantWaitingSince := map[string]string{
		"repo-00000001": "",
		"repo-00000002": "2026-12-30T10:05:00Z",
		"repo-00000003": "",
	}
	for _, row := range state.rows {
		if !reflect.DeepEqual(row.HeldLeases, wantHeld[row.Key]) {
			t.Fatalf("row %s held leases = %q, want %q", row.Key, row.HeldLeases, wantHeld[row.Key])
		}
		if row.HeldLeaseAcquiredAt != wantAcquiredAt[row.Key] {
			t.Fatalf("row %s held lease acquiredAt = %q, want %q", row.Key, row.HeldLeaseAcquiredAt, wantAcquiredAt[row.Key])
		}
		if !reflect.DeepEqual(row.WaitingLeases, wantWaiting[row.Key]) {
			t.Fatalf("row %s waiting leases = %q, want %q", row.Key, row.WaitingLeases, wantWaiting[row.Key])
		}
		if row.WaitingLeaseSince != wantWaitingSince[row.Key] {
			t.Fatalf("row %s waiting lease since = %q, want %q", row.Key, row.WaitingLeaseSince, wantWaitingSince[row.Key])
		}
	}
	for _, row := range state.previousRows() {
		if !reflect.DeepEqual(row.HeldLeases, wantHeld[row.Key]) {
			t.Fatalf("previous row %s held leases = %q, want %q", row.Key, row.HeldLeases, wantHeld[row.Key])
		}
		if row.HeldLeaseAcquiredAt != wantAcquiredAt[row.Key] {
			t.Fatalf("previous row %s held lease acquiredAt = %q, want %q", row.Key, row.HeldLeaseAcquiredAt, wantAcquiredAt[row.Key])
		}
		if !reflect.DeepEqual(row.WaitingLeases, wantWaiting[row.Key]) {
			t.Fatalf("previous row %s waiting leases = %q, want %q", row.Key, row.WaitingLeases, wantWaiting[row.Key])
		}
		if row.WaitingLeaseSince != wantWaitingSince[row.Key] {
			t.Fatalf("previous row %s waiting lease since = %q, want %q", row.Key, row.WaitingLeaseSince, wantWaitingSince[row.Key])
		}
	}
	if warned := state.rows[1].WaitersAhead; warned != nil {
		t.Fatalf("pending lease without a queue ticket waiters ahead = %d, want nil", *warned)
	}
}

func TestViewStateAttachesRecordedFIFOWaitersAheadToRows(t *testing.T) {
	state := &viewState{}
	payload := elandview.LivePayload{
		Document: render.Live{Instances: []render.Instance{
			{
				Key: "repo-00000001",
				Lease: &records.Lease{
					State: records.LeasePending,
					Pending: &records.LeasePendingDetail{
						Keys:         []string{"build:global"},
						TicketID:     "tkt_1",
						WaitersAhead: 2,
					},
				},
			},
			{
				Key: "repo-00000002",
				Lease: &records.Lease{
					State: records.LeasePending,
					Pending: &records.LeasePendingDetail{
						Keys: []string{"build:global"},
						Tickets: []records.LeaseQueueTicket{{
							Keys: []string{"build:global"}, TicketID: "tkt_2", WaitersAhead: 1,
						}},
					},
				},
			},
			{
				Key: "repo-00000003",
				Lease: &records.Lease{
					State: records.LeasePending,
					Pending: &records.LeasePendingDetail{
						Keys:     []string{"build:global"},
						TicketID: "tkt_3",
					},
				},
			},
			{
				Key:   "repo-00000004",
				Lease: &records.Lease{State: records.LeaseNone},
				Workflow: &records.Workflow{
					Status: records.StatusSuspended,
					Suspension: &records.Suspension{
						Reason: records.ReasonLease,
						Lease: &records.LeaseSuspension{
							Pending: []string{"build:global"}, TicketID: "tkt_4", WaitersAhead: 3,
						},
					},
				},
			},
		}},
		Rows: []tui.Row{
			{Key: "repo-00000001"}, {Key: "repo-00000002"},
			{Key: "repo-00000003"}, {Key: "repo-00000004"},
		},
	}
	state.update(payload)
	want := map[string]*int{
		"repo-00000001": intPointer(2),
		"repo-00000002": intPointer(1),
		"repo-00000003": intPointer(0),
		"repo-00000004": nil,
	}
	for _, row := range state.rows {
		if !reflect.DeepEqual(row.WaitersAhead, want[row.Key]) {
			t.Fatalf("row %s waiters ahead = %v, want %v", row.Key, derefInt(row.WaitersAhead), derefInt(want[row.Key]))
		}
	}
}

func TestViewStateAttachesWaitingLeaseSinceFromWorkflowFallback(t *testing.T) {
	state := &viewState{}
	payload := elandview.LivePayload{
		Document: render.Live{Instances: []render.Instance{
			{
				Key: "repo-00000001",
				Lease: &records.Lease{
					State: records.LeasePending,
					Pending: &records.LeasePendingDetail{
						Keys: []string{"build:global"},
					},
				},
				Workflow: &records.Workflow{
					Status: records.StatusSuspended,
					Suspension: &records.Suspension{
						Reason: records.ReasonLease,
						Since:  "2026-12-30T11:00:00Z",
						Lease:  &records.LeaseSuspension{Pending: []string{"build:global"}},
					},
				},
			},
			{
				Key: "repo-00000002",
				Lease: &records.Lease{
					State: records.LeasePending,
					Pending: &records.LeasePendingDetail{
						Keys: []string{"build:global"},
					},
				},
				Workflow: &records.Workflow{
					Status: records.StatusSuspended,
					Suspension: &records.Suspension{
						Reason: records.ReasonQuestion,
						Since:  "2026-12-30T11:30:00Z",
					},
				},
			},
		}},
		Rows: []tui.Row{
			{Key: "repo-00000001"}, {Key: "repo-00000002"},
		},
	}
	state.update(payload)
	if got := state.rows[0].WaitingLeaseSince; got != "2026-12-30T11:00:00Z" {
		t.Fatalf("row 1 waiting lease since = %q, want workflow lease suspension instant", got)
	}
	if got := state.rows[1].WaitingLeaseSince; got != "" {
		t.Fatalf("row 2 waiting lease since = %q, want empty for non-lease suspension", got)
	}
}

func intPointer(value int) *int { return &value }

func derefInt(value *int) any {
	if value == nil {
		return nil
	}
	return *value
}

func TestViewStateAttachesRecordedDependenciesToRows(t *testing.T) {
	state := &viewState{}
	payload := elandview.LivePayload{
		Document: render.Live{Instances: []render.Instance{
			{
				Key: "repo-00000001",
				Workflow: &records.Workflow{
					Status: records.StatusSuspended,
					Suspension: &records.Suspension{
						Reason: records.ReasonDependency,
						Dependency: &records.DependencySuspension{
							DependsOn: "org/repo#100", WakeWhen: "terminal",
						},
					},
				},
			},
			{
				Key: "repo-00000002",
				// A queue suspension is already resolved into Workflow by Eland. A
				// stale queue-only dependency must not override the canonical
				// running workflow.
				Workflow: &records.Workflow{
					Status: records.StatusRunning,
				},
				Queue: &records.PendingLease{
					Status: records.StatusSuspended,
					Suspension: &records.Suspension{
						Reason: records.ReasonDependency,
						Dependency: &records.DependencySuspension{
							DependsOn: "org/repo#200", WakeWhen: "delivered",
						},
					},
				},
			},
			{
				Key: "repo-00000003",
				Workflow: &records.Workflow{
					Status: records.StatusRunning,
				},
			},
		}},
		Rows: []tui.Row{
			{Key: "repo-00000001"}, {Key: "repo-00000002"}, {Key: "repo-00000003"},
		},
	}
	state.update(payload)
	want := map[string]*tui.DependencyWait{
		"repo-00000001": {DependsOn: "org/repo#100", WakeWhen: "terminal"},
		"repo-00000002": nil,
		"repo-00000003": nil,
	}
	for _, row := range state.rows {
		if !reflect.DeepEqual(row.Dependency, want[row.Key]) {
			t.Fatalf("row %s dependency = %+v, want %+v", row.Key, row.Dependency, want[row.Key])
		}
	}
	for _, row := range state.previousRows() {
		if !reflect.DeepEqual(row.Dependency, want[row.Key]) {
			t.Fatalf("previous row %s dependency = %+v, want %+v", row.Key, row.Dependency, want[row.Key])
		}
	}
}

func TestViewStateUsesElandReadAtForFreshness(t *testing.T) {
	state := &viewState{}
	state.update(elandview.LivePayload{
		Document: render.Live{ReadAt: "2026-12-30T10:01:57Z"},
	})
	got := state.previousReadAt()
	want := time.Date(2026, 12, 30, 10, 1, 57, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("readAt = %v, want %v", got, want)
	}
	// A later failed read must not claim a newer time; the stored Eland readAt
	// remains the last successful freshness marker.
	if !state.previousReadAt().Equal(want) {
		t.Fatalf("readAt changed without a successful payload: %v", state.previousReadAt())
	}
}
