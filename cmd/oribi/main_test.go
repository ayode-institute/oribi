// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"strings"
	"testing"

	"github.com/ayode-institute/oribi/internal/registry"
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

// TestBlesbokRecordDoesNotRepeatTheCollections pins that the record does not list
// the leaf's collections: the log strip above it is that list, and a second copy
// reused the "leaf" label for something that is not the leaf's address.
func TestBlesbokRecordDoesNotRepeatTheCollections(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir(), Rel: "proj/00/00/00/01/proj-00000001"}
	for _, line := range blesbokRecord(leaf, render.Instance{}) {
		if strings.HasPrefix(line, "leaf ") {
			t.Fatalf("record repeats the leaf's collections: %q", line)
		}
	}
}

// TestHartebeestRecordStillNamesTheLeaf pins that removing the collections line did
// not remove the leaf's address, which is an identity rather than a list.
func TestHartebeestRecordStillNamesTheLeaf(t *testing.T) {
	leaf := &registry.Leaf{Path: t.TempDir(), Rel: "proj/00/00/00/01/proj-00000001"}
	found := false
	for _, line := range hartebeestRecord(leaf, render.Instance{Issue: "proj#1"}) {
		if line == "leaf      proj/00/00/00/01/proj-00000001" {
			found = true
		}
	}
	if !found {
		t.Fatal("the record must still print the leaf's address")
	}
}
