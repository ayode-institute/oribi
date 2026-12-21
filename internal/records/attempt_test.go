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

func TestDecodeAttemptCanonical(t *testing.T) {
	row, err := DecodeAttempt([]byte(`{"version":1,"issue":"o/p#1","ticket":78,"kind":"author","state":"active","phase":"running","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	if row.Ticket != 78 || row.Kind != "author" || row.State != PendingLeaseActive ||
		row.Phase != "running" || row.RequestedAt == "" || row.TS == "" {
		t.Fatalf("row = %+v", row)
	}
	if row.AuthorityError != "" {
		t.Fatalf("a non-abandoned row carries authority error %q", row.AuthorityError)
	}
}

// The projection is a new record: a legacy token belongs to the admission log's
// history, not here. Refusing it keeps the two contracts from blurring.
func TestDecodeAttemptRefusesALegacyState(t *testing.T) {
	_, err := DecodeAttempt([]byte(`{"version":1,"issue":"o/p#1","ticket":78,"kind":"author","state":"running","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`))
	if err == nil || !strings.Contains(err.Error(), "legacy") {
		t.Fatalf("err = %v, want a legacy-token refusal", err)
	}
}

func TestDecodeAttemptRefusesAnUnknownState(t *testing.T) {
	_, err := DecodeAttempt([]byte(`{"version":1,"issue":"o/p#1","ticket":78,"kind":"author","state":"paused","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`))
	if err == nil || !strings.Contains(err.Error(), "not recognized") {
		t.Fatalf("err = %v, want an unknown-state refusal", err)
	}
}

func TestDecodeAttemptRequiresItsIdentity(t *testing.T) {
	for name, body := range map[string]string{
		"no ticket":    `{"version":1,"issue":"o/p#1","kind":"author","state":"active","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`,
		"no issue":     `{"version":1,"ticket":78,"kind":"author","state":"active","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`,
		"no kind":      `{"version":1,"issue":"o/p#1","ticket":78,"state":"active","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`,
		"no requested": `{"version":1,"issue":"o/p#1","ticket":78,"kind":"author","state":"active","ts":"2026-12-21T02:30:05Z"}`,
		"no updated":   `{"version":1,"issue":"o/p#1","ticket":78,"kind":"author","state":"active","requestedAt":"2026-12-21T02:30:00Z"}`,
		"bad version":  `{"version":2,"issue":"o/p#1","ticket":78,"kind":"author","state":"active","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeAttempt([]byte(body)); err == nil {
				t.Fatalf("%s must be refused", name)
			}
		})
	}
}

// An abandoned attempt is shown, but the projection carries no actor. The
// reader flags that rather than inventing authority or dropping the row.
func TestDecodeAttemptFlagsAnAbandonedRowWithoutAuthority(t *testing.T) {
	row, err := DecodeAttempt([]byte(`{"version":1,"issue":"o/p#1","ticket":78,"kind":"author","state":"abandoned","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	if row.AuthorityError == "" || !strings.Contains(row.AuthorityError, "abandonedBy") {
		t.Fatalf("authority = %q", row.AuthorityError)
	}
}
