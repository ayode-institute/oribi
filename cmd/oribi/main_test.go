// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"testing"

	"github.com/ayode-institute/oribi/internal/render"
)

// TestRecordsCallbackSeesEveryRefresh pins the wiring defect that left the details
// pane empty: a method value taken from a value receiver captures a COPY, so a
// callback bound before the first read kept answering from the zero state.
func TestRecordsCallbackSeesEveryRefresh(t *testing.T) {
	current := liveState{}
	details := recordsFunc(&current)
	if record := details("job"); len(record.Whole) != 0 {
		t.Fatalf("an empty state must yield no record, got %+v", record)
	}
	current = liveState{instances: map[string]render.Instance{"job": {Key: "job", Error: "boom"}}}
	record := details("job")
	if len(record.Whole) != 1 || record.Whole[0] != "unreadable: boom" {
		t.Fatalf("the callback must see the refreshed state, got %+v", record.Whole)
	}
}
