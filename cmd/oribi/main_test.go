// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"reflect"
	"testing"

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
					State: records.LeaseHeld,
					Keys:  []string{"z:lease", "a:lease"},
				},
			},
			{
				Key: "repo-00000002",
				Lease: &records.Lease{
					State: records.LeasePending,
					Pending: &records.LeasePendingDetail{
						Keys: []string{"pending:z", "pending:a"},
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
	for _, row := range state.rows {
		if !reflect.DeepEqual(row.HeldLeases, wantHeld[row.Key]) {
			t.Fatalf("row %s held leases = %q, want %q", row.Key, row.HeldLeases, wantHeld[row.Key])
		}
		if !reflect.DeepEqual(row.WaitingLeases, wantWaiting[row.Key]) {
			t.Fatalf("row %s waiting leases = %q, want %q", row.Key, row.WaitingLeases, wantWaiting[row.Key])
		}
	}
	for _, row := range state.previousRows() {
		if !reflect.DeepEqual(row.HeldLeases, wantHeld[row.Key]) {
			t.Fatalf("previous row %s held leases = %q, want %q", row.Key, row.HeldLeases, wantHeld[row.Key])
		}
		if !reflect.DeepEqual(row.WaitingLeases, wantWaiting[row.Key]) {
			t.Fatalf("previous row %s waiting leases = %q, want %q", row.Key, row.WaitingLeases, wantWaiting[row.Key])
		}
	}
}
