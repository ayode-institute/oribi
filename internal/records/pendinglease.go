// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package records

import "fmt"

// PendingLeaseState is Eland's admission state for one queued run or route. It
// is a route-level scheduling state, not a liveness verdict.
type PendingLeaseState string

const (
	PendingLeasePending      PendingLeaseState = "pending"
	PendingLeaseStarting     PendingLeaseState = "starting"
	PendingLeaseRunning      PendingLeaseState = "running"
	PendingLeaseLeasePending PendingLeaseState = "lease-pending"
	PendingLeaseFailed       PendingLeaseState = "failed"
	PendingLeaseDone         PendingLeaseState = "done"
	PendingLeaseCancelled    PendingLeaseState = "cancelled"
)

// Known reports whether Eland may record this state. An unrecognized value is
// refused rather than coerced.
func (s PendingLeaseState) Known() bool {
	switch s {
	case PendingLeasePending, PendingLeaseStarting, PendingLeaseRunning,
		PendingLeaseLeasePending, PendingLeaseFailed, PendingLeaseDone, PendingLeaseCancelled:
		return true
	}
	return false
}

// Active reports whether the ticket is still in the queue.
func (s PendingLeaseState) Active() bool {
	switch s {
	case PendingLeasePending, PendingLeaseStarting, PendingLeaseRunning,
		PendingLeaseLeasePending, PendingLeaseFailed:
		return true
	}
	return false
}

// PendingLease is one newest queue row from `_index/@pendingLeases`. The row is
// Eland's full snapshot; older rows for the same ticket are its audit trail.
type PendingLease struct {
	Version           int               `json:"version"`
	Ticket            uint64            `json:"ticket"`
	IdempotencyKey    string            `json:"idempotencyKey"`
	Kind              string            `json:"kind"`
	Path              string            `json:"path"`
	RunDir            string            `json:"runDir,omitempty"`
	Issue             string            `json:"issue,omitempty"`
	Priority          int               `json:"priority,omitempty"`
	RequiredResources []string          `json:"requiredResources"`
	State             PendingLeaseState `json:"state"`
	Action            string            `json:"action,omitempty"`
	RequestedAt       string            `json:"requestedAt"`
	UpdatedAt         string            `json:"updatedAt,omitempty"`
	StartedAt         string            `json:"startedAt,omitempty"`
	Attempts          int               `json:"attempts"`
	LastError         string            `json:"lastError,omitempty"`
	Blockers          []string          `json:"blockers"`
	Position          int               `json:"position,omitempty"`
	PID               int               `json:"pid,omitempty"`
	LogPath           string            `json:"logPath,omitempty"`
}

// DecodePendingLease decodes one Eland queue row.
func DecodePendingLease(raw []byte) (PendingLease, error) {
	var row PendingLease
	if err := strict(raw, &row); err != nil {
		return PendingLease{}, fmt.Errorf("decode @pendingLeases: %w", err)
	}
	if row.Version != 1 {
		return PendingLease{}, fmt.Errorf("decode @pendingLeases: version %d is not 1", row.Version)
	}
	if row.Ticket == 0 {
		return PendingLease{}, fmt.Errorf("decode @pendingLeases: ticket is absent")
	}
	if !row.State.Known() {
		return PendingLease{}, fmt.Errorf("decode @pendingLeases: state %q is not recognized", row.State)
	}
	return row, nil
}
