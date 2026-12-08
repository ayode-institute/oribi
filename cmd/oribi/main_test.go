// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayode-institute/oribi/internal/address"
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

// TestBlesbokRecordReadsLocalTelemetry pins the storage v2 detail: the selected
// job's turn, summary and tool come from the run's telemetry directory, not from
// the legacy collections that a new leaf does not have.
func TestBlesbokRecordReadsLocalTelemetry(t *testing.T) {
	storage := t.TempDir()
	registryRoot := filepath.Join(storage, "registry")
	leafDir := filepath.Join(registryRoot, "proj", "00", "00", "00", "01", "proj-00000001")
	telemetryDir := filepath.Join(storage, "proj", "1", "logs", "run1", "telemetry")
	if err := os.MkdirAll(leafDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(telemetryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	session := `{"v":1,"ts":"2026-12-08T00:00:00Z","kind":"ready","issue":"o/proj#1",` +
		`"storage":{"root":"` + storage + `","issueDir":"` + filepath.Join(storage, "proj", "1") + `",` +
		`"logDir":"` + telemetryDir + `","stateDir":"` + filepath.Join(storage, "proj", "1", "state") + `"}}` +
		"\n" + `{"_metadata":{"fileVersion":"0000000000000000000000000000000000000000000000000000000000000000"}}` + "\n"
	if err := os.WriteFile(filepath.Join(leafDir, "@session"), []byte(session), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"provider.jsonl": `{"v":1,"ts":"2026-12-08T00:00:20Z","kind":"finish","reqId":"gen","outcome":"success","finishReason":"stop","chars":{"reasoning":0,"content":10,"toolArgs":0},"terminal":{"kind":"stop","source":"upstream"}}`,
		"summary.jsonl":  `{"v":1,"ts":"2026-12-08T00:00:20Z","turns":2,"modelCalls":3,"toolCalls":4}`,
		"tools.jsonl":    `{"v":1,"ts":"2026-12-08T00:00:20Z","callId":"c","tool":"read","phase":"end"}`,
	} {
		if err := os.WriteFile(filepath.Join(telemetryDir, name), []byte(body+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := registry.Open(registryRoot)
	if err != nil {
		t.Fatal(err)
	}
	issue, err := address.Parse("o/proj#1")
	if err != nil {
		t.Fatal(err)
	}
	leaf, found, err := root.Leaf(issue)
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	lines := strings.Join(blesbokRecord(leaf, render.Instance{}), "\n")
	for _, want := range []string{"turn      final-answer", "summary   turns=2", "tools     read phase=end"} {
		if !strings.Contains(lines, want) {
			t.Errorf("record must contain %q:\n%s", want, lines)
		}
	}
}
