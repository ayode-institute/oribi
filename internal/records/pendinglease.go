// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package records

import "fmt"

// PendingLeaseState is Eland's canonical admission state for one queued run or
// route. It is a workflow state, not a liveness verdict.
type PendingLeaseState string

const (
	PendingLeaseQueued               PendingLeaseState = PendingLeaseState(WorkflowQueued)
	PendingLeaseActive               PendingLeaseState = PendingLeaseState(WorkflowActive)
	PendingLeaseWaitingForLease      PendingLeaseState = PendingLeaseState(WorkflowWaitingForLease)
	PendingLeaseWaitingForDependency PendingLeaseState = PendingLeaseState(WorkflowWaitingForDependency)
	PendingLeaseNeedsHuman           PendingLeaseState = PendingLeaseState(WorkflowNeedsHuman)
	PendingLeaseFailed               PendingLeaseState = PendingLeaseState(WorkflowFailed)
	PendingLeaseCompleted            PendingLeaseState = PendingLeaseState(WorkflowCompleted)
	PendingLeaseAbandoned            PendingLeaseState = PendingLeaseState(WorkflowAbandoned)
)

// CanonicalPendingLeaseState maps a persisted queue token to the canonical
// state. Legacy tokens are accepted for one release; ambiguous tokens are
// refused with the reason.
func CanonicalPendingLeaseState(raw string) (state PendingLeaseState, legacy bool, phase string, err error) {
	switch raw {
	case string(PendingLeaseQueued), string(PendingLeaseActive), string(PendingLeaseWaitingForLease),
		string(PendingLeaseWaitingForDependency), string(PendingLeaseNeedsHuman),
		string(PendingLeaseFailed), string(PendingLeaseCompleted), string(PendingLeaseAbandoned):
		return PendingLeaseState(raw), false, "", nil
	case "pending":
		return PendingLeaseQueued, true, "", nil
	case "starting":
		return PendingLeaseActive, true, "starting", nil
	case "running":
		return PendingLeaseActive, true, "running", nil
	case "lease-pending", "lease pending":
		return PendingLeaseWaitingForLease, true, "", nil
	case "done":
		return PendingLeaseCompleted, true, "", nil
	case "cancelled":
		return PendingLeaseAbandoned, true, "", nil
	}
	return "", false, "", fmt.Errorf("decode @pendingLeases: state %q is not recognized", raw)
}

// Known reports whether Eland may record this canonical state.
func (s PendingLeaseState) Known() bool {
	switch s {
	case PendingLeaseQueued, PendingLeaseActive, PendingLeaseWaitingForLease,
		PendingLeaseWaitingForDependency, PendingLeaseNeedsHuman,
		PendingLeaseFailed, PendingLeaseCompleted, PendingLeaseAbandoned:
		return true
	}
	return false
}

// Active reports whether the ticket is still in the queue. failed is resumable;
// completed and abandoned are terminal.
func (s PendingLeaseState) Active() bool {
	switch s {
	case PendingLeaseQueued, PendingLeaseActive, PendingLeaseWaitingForLease,
		PendingLeaseWaitingForDependency, PendingLeaseNeedsHuman, PendingLeaseFailed:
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
	Phase             string            `json:"phase,omitempty"`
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
	Gate              string            `json:"gate,omitempty"`
	GateResult        string            `json:"gateResult,omitempty"`
	Question          string            `json:"question,omitempty"`
	Finding           string            `json:"finding,omitempty"`
	PendingLease      []string          `json:"pendingLease,omitempty"`
	HeldBy            string            `json:"heldBy,omitempty"`
	ExpiresAt         string            `json:"expiresAt,omitempty"`
	DependsOn         string            `json:"dependsOn,omitempty"`
	WakeWhen          string            `json:"wakeWhen,omitempty"`
	ParkedAt          string            `json:"parkedAt,omitempty"`
	RetryCount        int               `json:"retryCount,omitempty"`
	AbandonedBy       string            `json:"abandonedBy,omitempty"`
	AbandonReason     string            `json:"abandonReason,omitempty"`
	DecidedAt         string            `json:"decidedAt,omitempty"`
	LegacyState       string            `json:"legacyState,omitempty"`
	AuthorityError    string            `json:"authorityError,omitempty"`
}

// DecodePendingLease decodes one Eland queue row. Old tokens are mapped and
// named; an abandoned row without an authorized actor is flagged, not invented.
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
	state, legacy, phase, err := CanonicalPendingLeaseState(string(row.State))
	if err != nil {
		return PendingLease{}, err
	}
	if legacy {
		row.LegacyState = string(row.State)
		if row.Phase == "" {
			row.Phase = phase
		}
	}
	row.State = state
	if row.State == PendingLeaseAbandoned {
		if err := ValidateAbandonment(row.AbandonedBy, row.AbandonReason, row.DecidedAt); err != nil {
			row.AuthorityError = err.Error()
		}
	}
	return row, nil
}
