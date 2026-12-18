// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package records

import (
	"fmt"
	"strings"
	"time"
)

// WorkflowState is the writer's canonical workflow state. It is not a liveness
// verdict and not a route-machine state.
type WorkflowState string

const (
	WorkflowQueued               WorkflowState = "queued"
	WorkflowActive               WorkflowState = "active"
	WorkflowWaitingForLease      WorkflowState = "waiting-for-lease"
	WorkflowWaitingForDependency WorkflowState = "waiting-for-dependency"
	WorkflowNeedsHuman           WorkflowState = "needs-human"
	WorkflowFailed               WorkflowState = "failed"
	WorkflowCompleted            WorkflowState = "completed"
	WorkflowAbandoned            WorkflowState = "abandoned"
)

// Known reports whether a state is canonical. A legacy token is mapped by
// CanonicalWorkflowState, not accepted where a canonical value is required.
func (s WorkflowState) Known() bool {
	switch s {
	case WorkflowQueued, WorkflowActive, WorkflowWaitingForLease,
		WorkflowWaitingForDependency, WorkflowNeedsHuman, WorkflowFailed,
		WorkflowCompleted, WorkflowAbandoned:
		return true
	}
	return false
}

// Terminal reports whether the canonical state is an end state. failed is not
// terminal: it is resumable after repair.
func (s WorkflowState) Terminal() bool {
	return s == WorkflowCompleted || s == WorkflowAbandoned
}

// CanonicalWorkflowState maps a persisted or legacy token. Ambiguous values are
// refused with the reason the caller must address; a reader never guesses.
func CanonicalWorkflowState(raw string) (state WorkflowState, legacy bool, err error) {
	value := strings.TrimSpace(raw)
	switch value {
	case string(WorkflowQueued), string(WorkflowActive), string(WorkflowWaitingForLease),
		string(WorkflowWaitingForDependency), string(WorkflowNeedsHuman), string(WorkflowFailed),
		string(WorkflowCompleted), string(WorkflowAbandoned):
		return WorkflowState(value), false, nil
	case "pending":
		return WorkflowQueued, true, nil
	case "starting", "running":
		return WorkflowActive, true, nil
	case "lease-pending", "lease pending":
		return WorkflowWaitingForLease, true, nil
	case "done":
		return WorkflowCompleted, true, nil
	case "cancelled":
		return WorkflowAbandoned, true, nil
	case "gate-failed":
		return "", false, fmt.Errorf("gate-failed is not a state; read gateResult=failed on active or needs-human")
	case "suspended":
		return "", false, fmt.Errorf("suspended is ambiguous; classify by the recorded reason")
	case "blocked":
		return "", false, fmt.Errorf("blocked is ambiguous; a review/external block is needs-human, another issue/route wait is waiting-for-dependency, and a lease hold is waiting-for-lease")
	case "working", "stalled", "dead", "unmeasured":
		return "", false, fmt.Errorf("%s is a liveness verdict, not a workflow state", value)
	}
	return "", false, fmt.Errorf("workflow state %q is not recognized", raw)
}

// ValidateAbandonment is the authority guard for a written abandoned state.
func ValidateAbandonment(actor, reason, decidedAt string) error {
	actor = strings.TrimSpace(actor)
	if !strings.HasPrefix(actor, "human:") && !strings.HasPrefix(actor, "policy:") {
		return fmt.Errorf("abandonedBy %q must be human:<identity> or policy:<name>", actor)
	}
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("abandonReason is required for abandoned")
	}
	if _, err := time.Parse(time.RFC3339, strings.TrimSpace(decidedAt)); err != nil {
		return fmt.Errorf("decidedAt %q is not RFC3339: %v", decidedAt, err)
	}
	return nil
}

// Workflow is one `state/workflow.json` snapshot. Every attribute is optional;
// a missing field is "not recorded", never inferred.
type Workflow struct {
	V             int           `json:"v"`
	TS            string        `json:"ts"`
	Issue         string        `json:"issue,omitempty"`
	Run           string        `json:"run"`
	Step          string        `json:"step,omitempty"`
	Instance      string        `json:"instance,omitempty"`
	State         WorkflowState `json:"state"`
	Phase         string        `json:"phase,omitempty"`
	Gate          string        `json:"gate,omitempty"`
	GateResult    string        `json:"gateResult,omitempty"`
	LastError     string        `json:"lastError,omitempty"`
	RetryCount    int           `json:"retryCount,omitempty"`
	PendingLease  []string      `json:"pendingLease,omitempty"`
	HeldBy        string        `json:"heldBy,omitempty"`
	ExpiresAt     string        `json:"expiresAt,omitempty"`
	DependsOn     string        `json:"dependsOn,omitempty"`
	WakeWhen      string        `json:"wakeWhen,omitempty"`
	ParkedAt      string        `json:"parkedAt,omitempty"`
	Question      string        `json:"question,omitempty"`
	Finding       string        `json:"finding,omitempty"`
	AbandonedBy   string        `json:"abandonedBy,omitempty"`
	AbandonReason string        `json:"abandonReason,omitempty"`
	DecidedAt     string        `json:"decidedAt,omitempty"`
	// LegacyState and AuthorityError are reader annotations, never written.
	LegacyState    string `json:"-"`
	AuthorityError string `json:"-"`
}

// DecodeWorkflow decodes one workflow snapshot. An unknown state is refused;
// an abandoned row without an authorized actor is decoded and flagged, because
// the reader must show what the writer recorded without inventing authority.
func DecodeWorkflow(raw []byte) (Workflow, error) {
	var row Workflow
	if err := strict(raw, &row); err != nil {
		return Workflow{}, fmt.Errorf("decode workflow: %w", err)
	}
	if row.V != 1 {
		return Workflow{}, fmt.Errorf("decode workflow: version %d is not 1", row.V)
	}
	state, legacy, err := CanonicalWorkflowState(string(row.State))
	if err != nil {
		return Workflow{}, fmt.Errorf("decode workflow: %w", err)
	}
	if legacy {
		row.LegacyState = string(row.State)
	}
	row.State = state
	if row.State == WorkflowAbandoned {
		if err := ValidateAbandonment(row.AbandonedBy, row.AbandonReason, row.DecidedAt); err != nil {
			row.AuthorityError = err.Error()
		}
	}
	return row, nil
}

// WorkflowFromLease maps a legacy lease-pending snapshot to the canonical state
// with the attributes the lease recorded. It is a read-boundary mapping, not an
// inference: the writer explicitly recorded lease-pending.
func WorkflowFromLease(lease *Lease) *Workflow {
	if lease == nil || lease.State != LeasePending {
		return nil
	}
	row := &Workflow{
		V: 1, TS: lease.TS, Issue: lease.Issue, Run: lease.Run,
		Step: lease.Step, Instance: lease.Instance,
		State: WorkflowWaitingForLease, LegacyState: "lease-pending",
	}
	if lease.Pending != nil {
		row.PendingLease = append([]string(nil), lease.Pending.Keys...)
		row.RetryCount = lease.Pending.Attempt
		if len(lease.Pending.Blockers) > 0 {
			blocker := lease.Pending.Blockers[0]
			if blocker.Producer != "" {
				row.HeldBy = blocker.Producer
				if blocker.Subject != "" {
					row.HeldBy += ":" + blocker.Subject
				}
			}
			row.ExpiresAt = blocker.ExpiresAt
			for _, b := range lease.Pending.Blockers {
				if b.ExpiresAt != "" && (row.ExpiresAt == "" || b.ExpiresAt < row.ExpiresAt) {
					row.ExpiresAt = b.ExpiresAt
				}
			}
			for _, b := range lease.Pending.Blockers {
				if b.Resource != "" && !containsString(row.PendingLease, b.Resource) {
					row.PendingLease = append(row.PendingLease, b.Resource)
				}
			}
		}
	}
	return row
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
