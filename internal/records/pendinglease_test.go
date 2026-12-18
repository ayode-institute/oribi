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

func TestDecodePendingLease(t *testing.T) {
	row, err := DecodePendingLease([]byte(`{"version":1,"ticket":1842,"idempotencyKey":"run:/x","kind":"run","path":"/x","issue":"o/p#1","requiredResources":["build:global"],"state":"pending","action":"enqueue","requestedAt":"2026-12-18T18:00:00Z","blockers":["build:global"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if row.Ticket != 1842 || row.State != PendingLeasePending || len(row.Blockers) != 1 {
		t.Fatalf("row = %+v", row)
	}
	if !row.State.Active() {
		t.Fatal("a pending ticket is not active")
	}
}

func TestDecodePendingLeaseRefusesUnknownStateAndMissingTicket(t *testing.T) {
	if _, err := DecodePendingLease([]byte(`{"version":1,"ticket":1,"state":"paused"}`)); err == nil || !strings.Contains(err.Error(), "not recognized") {
		t.Fatalf("unknown state = %v", err)
	}
	if _, err := DecodePendingLease([]byte(`{"version":1,"state":"pending"}`)); err == nil || !strings.Contains(err.Error(), "ticket") {
		t.Fatalf("missing ticket = %v", err)
	}
}
