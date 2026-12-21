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

// Attempt is one row of Eland's `@attempts` projection: the issue's current
// attempt, as the writer recorded it. The newest row is the current attempt.
//
// The projection is not route history. The leaf's `@state` collection remains
// the last completed step, and a reader shows the attempt beside it rather than
// letting the previous attempt's terminal record mask a new ticket.
type Attempt struct {
	Version     int               `json:"version"`
	Issue       string            `json:"issue"`
	Ticket      uint64            `json:"ticket"`
	Kind        string            `json:"kind"`
	State       PendingLeaseState `json:"state"`
	Phase       string            `json:"phase,omitempty"`
	RequestedAt string            `json:"requestedAt"`
	TS          string            `json:"ts"`
	// AuthorityError is a reader annotation, never written. The projection is
	// deliberately small and carries no abandonedBy, so an abandoned attempt is
	// shown with a pointer to the admission row that recorded the decision.
	AuthorityError string `json:"-"`
}

// DecodeAttempt decodes one current-attempt row. The projection is written by
// Eland in canonical states only; a legacy token or an unknown value is
// refused rather than mapped, because a new record has no legacy history.
func DecodeAttempt(raw []byte) (Attempt, error) {
	var row Attempt
	if err := strict(raw, &row); err != nil {
		return Attempt{}, fmt.Errorf("decode @attempts: %w", err)
	}
	if row.Version != 1 {
		return Attempt{}, fmt.Errorf("decode @attempts: version %d is not 1", row.Version)
	}
	if row.Ticket == 0 {
		return Attempt{}, fmt.Errorf("decode @attempts: ticket is absent")
	}
	if strings.TrimSpace(row.Issue) == "" {
		return Attempt{}, fmt.Errorf("decode @attempts: issue is absent")
	}
	if strings.TrimSpace(row.Kind) == "" {
		return Attempt{}, fmt.Errorf("decode @attempts: kind is absent")
	}
	state, legacy, _, err := CanonicalPendingLeaseState(string(row.State))
	if err != nil {
		return Attempt{}, fmt.Errorf("decode @attempts: %w", err)
	}
	if legacy {
		return Attempt{}, fmt.Errorf("decode @attempts: state %q is a legacy token; the projection writes canonical states only", row.State)
	}
	row.State = state
	if err := validateAttemptInstant("requestedAt", row.RequestedAt); err != nil {
		return Attempt{}, err
	}
	if err := validateAttemptInstant("ts", row.TS); err != nil {
		return Attempt{}, err
	}
	if row.State == PendingLeaseAbandoned {
		row.AuthorityError = "the @attempts projection carries no abandonedBy; read the admission row for the decision"
	}
	return row, nil
}

func validateAttemptInstant(field, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("decode @attempts: %s is absent", field)
	}
	if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
		return fmt.Errorf("decode @attempts: %s %q is not RFC3339: %v", field, value, err)
	}
	return nil
}
