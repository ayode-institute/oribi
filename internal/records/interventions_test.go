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

// TestInterventionRefusalMustSayWhy pins the rule that makes a failed attempt
// usable later: a refusal is a record, and it must carry enough for the next
// reader to know whether to retry or to stop retrying.
func TestInterventionRefusalMustSayWhy(t *testing.T) {
	for _, outcome := range []string{"refused", "undelivered"} {
		row := `{"v":1,"ts":"2026-12-06T02:18:59.736Z","issue":"o/r#1","run":"r","host":"h","step":"s","instance":"i","agent":"a","kind":"nudge","source":"harness","outcome":"` + outcome + `"}`
		if _, err := DecodeIntervention([]byte(row)); err == nil {
			t.Errorf("outcome %q without a reason must be refused", outcome)
		}
		withReason := `{"v":1,"ts":"2026-12-06T02:18:59.736Z","issue":"o/r#1","run":"r","host":"h","step":"s","instance":"i","agent":"a","kind":"nudge","source":"harness","outcome":"` + outcome + `","reason":"no live instance"}`
		decoded, err := DecodeIntervention([]byte(withReason))
		if err != nil {
			t.Errorf("outcome %q with a reason must decode: %v", outcome, err)
			continue
		}
		if decoded.Outcome.Delivered() {
			t.Errorf("outcome %q must not read as delivered", outcome)
		}
	}
}

func TestDeliveredInterventionNeedsNoReason(t *testing.T) {
	row := `{"v":1,"ts":"2026-12-06T02:18:59.736Z","issue":"o/r#1","run":"r","host":"h","step":"s","instance":"i","agent":"a","kind":"steer","source":"operator","delivery":"steer","outcome":"delivered"}`
	decoded, err := DecodeIntervention([]byte(row))
	if err != nil {
		t.Fatal(err)
	}
	if !decoded.Outcome.Delivered() {
		t.Fatal("delivered must read as delivered")
	}
}

func TestUnrecognizedInterventionVocabularyIsRefused(t *testing.T) {
	base := `{"v":1,"ts":"t","issue":"o/r#1","run":"r","host":"h","step":"s","instance":"i","agent":"a"`
	for _, tc := range []struct{ name, fields string }{
		{"kind", `"kind":"shove","source":"harness","outcome":"delivered"`},
		{"source", `"kind":"nudge","source":"robot","outcome":"delivered"`},
		{"delivery", `"kind":"nudge","source":"harness","delivery":"shout","outcome":"delivered"`},
		{"outcome", `"kind":"nudge","source":"harness","outcome":"maybe"`},
	} {
		if _, err := DecodeIntervention([]byte(base + "," + tc.fields + "}")); err == nil {
			t.Errorf("unrecognized %s must be refused, not coerced", tc.name)
		}
	}
}

func TestInterventionTextNeedsItsDigest(t *testing.T) {
	row := Intervention{Kind: InterventionNudge, Source: SourceHarness, Outcome: OutcomeDelivered, Text: "re-read the plan"}
	if detail := row.Validate(); !strings.Contains(detail, "textDigest") {
		t.Fatalf("Validate() = %q, want a textDigest finding", detail)
	}
	row.TextDigest = "cf2691dc"
	if detail := row.Validate(); detail != "" {
		t.Fatalf("Validate() = %q, want no finding", detail)
	}
}

func TestInterventionValidateIsClean(t *testing.T) {
	clean := Intervention{
		Kind: InterventionSteer, Source: SourceOperator, Delivery: DeliveryQueue,
		Outcome: OutcomeUndelivered, Reason: "inbox item never accepted",
	}
	if detail := clean.Validate(); detail != "" {
		t.Fatalf("Validate() = %q", detail)
	}
	failed := Intervention{Kind: InterventionInterrupt, Source: SourceHarness, Outcome: OutcomeRefused}
	if detail := failed.Validate(); !strings.Contains(detail, "no reason") {
		t.Fatalf("Validate() = %q, want a reason finding", detail)
	}
}
