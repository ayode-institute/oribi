// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package records

import (
	"strings"
	"testing"
)

func TestDecodeWorkflowEveryCanonicalState(t *testing.T) {
	for _, state := range []WorkflowState{
		WorkflowQueued, WorkflowActive, WorkflowWaitingForLease,
		WorkflowWaitingForDependency, WorkflowNeedsHuman, WorkflowFailed,
		WorkflowCompleted,
	} {
		raw := []byte(`{"v":1,"ts":"2026-12-18T20:00:00Z","run":"r","state":"` + string(state) + `"}`)
		row, err := DecodeWorkflow(raw)
		if err != nil || row.State != state || row.LegacyState != "" {
			t.Fatalf("%s = %+v err=%v", state, row, err)
		}
	}
	authorized := []byte(`{"v":1,"ts":"2026-12-18T20:00:00Z","run":"r","state":"abandoned","abandonedBy":"policy:retention","abandonReason":"scope withdrawn","decidedAt":"2026-12-18T20:00:00Z"}`)
	row, err := DecodeWorkflow(authorized)
	if err != nil || row.State != WorkflowAbandoned || row.AuthorityError != "" {
		t.Fatalf("abandoned = %+v err=%v", row, err)
	}
}

func TestDecodeWorkflowLegacyAndAmbiguousTokens(t *testing.T) {
	for raw, want := range map[string]WorkflowState{
		"pending":       WorkflowQueued,
		"starting":      WorkflowActive,
		"running":       WorkflowActive,
		"lease-pending": WorkflowWaitingForLease,
		"lease pending": WorkflowWaitingForLease,
		"done":          WorkflowCompleted,
		"cancelled":     WorkflowAbandoned,
	} {
		row, err := DecodeWorkflow([]byte(`{"v":1,"ts":"2026-12-18T20:00:00Z","run":"r","state":"` + raw + `"}`))
		if err != nil || row.State != want || row.LegacyState != raw {
			t.Fatalf("%q = %+v err=%v", raw, row, err)
		}
	}
	for _, raw := range []string{"suspended", "blocked", "gate-failed", "working", "stalled", "dead", "unmeasured", "paused"} {
		if _, err := DecodeWorkflow([]byte(`{"v":1,"ts":"2026-12-18T20:00:00Z","run":"r","state":"` + raw + `"}`)); err == nil {
			t.Fatalf("%q was accepted as a workflow state", raw)
		}
	}
}

func TestDecodeWorkflowFlagsUnauthorizedAbandoned(t *testing.T) {
	row, err := DecodeWorkflow([]byte(`{"v":1,"ts":"2026-12-18T20:00:00Z","run":"r","state":"abandoned","abandonReason":"scope","decidedAt":"2026-12-18T20:00:00Z"}`))
	if err != nil {
		t.Fatalf("an unauthorized abandoned row must be readable and flagged: %v", err)
	}
	if row.State != WorkflowAbandoned || !strings.Contains(row.AuthorityError, "abandonedBy") {
		t.Fatalf("row = %+v", row)
	}
}

func TestWorkflowAttributesRoundTrip(t *testing.T) {
	row, err := DecodeWorkflow([]byte(`{"v":1,"ts":"2026-12-18T20:00:00Z","run":"r","state":"waiting-for-lease","pendingLease":["build:global"],"heldBy":"hartebeest:#9","expiresAt":"2026-12-18T20:45:00Z","retryCount":2,"gate":"api-check","gateResult":"failed","lastError":"held","question":"which?","finding":"F1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(row.PendingLease) != 1 || row.HeldBy != "hartebeest:#9" || row.ExpiresAt == "" || row.RetryCount != 2 ||
		row.Gate != "api-check" || row.GateResult != "failed" || row.LastError != "held" || row.Question != "which?" || row.Finding != "F1" {
		t.Fatalf("row = %+v", row)
	}
}

func TestWorkflowFromLeaseMapsOnlyTheLegacyPendingState(t *testing.T) {
	lease := &Lease{
		V: 1, TS: "2026-12-18T20:00:00Z", Run: "r", State: LeasePending,
		Pending: &LeasePendingDetail{
			Keys: []string{"build:global"}, Attempt: 3,
			Blockers: []LeaseBlocker{{Resource: "build:global", Producer: "hartebeest", Subject: "o/p#9", ExpiresAt: "2026-12-18T20:45:00Z"}},
		},
	}
	row := WorkflowFromLease(lease)
	if row == nil || row.State != WorkflowWaitingForLease || row.LegacyState != "lease-pending" ||
		len(row.PendingLease) != 1 || row.HeldBy != "hartebeest:o/p#9" || row.RetryCount != 3 {
		t.Fatalf("row = %+v", row)
	}
	if row := WorkflowFromLease(&Lease{State: LeaseHeld}); row != nil {
		t.Fatalf("a held lease became a workflow row: %+v", row)
	}
}
