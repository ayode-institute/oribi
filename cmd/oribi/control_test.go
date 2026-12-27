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

	"github.com/ayode-institute/oribi/internal/render"
)

func controlCollectionRow(instance, event, state string) string {
	return `{"v":1,"eventId":"evt-1","ts":"2026-12-27T02:00:00Z","issue":"o/p#1","run":"run-1","host":"h","step":"planning-1","instance":"` +
		instance + `","agent":"planner","event":"` + event + `","state":"` + state + `","activeRequests":0}`
}

// The live row carries the newest Sassaby @control row for its own instance,
// and that state drives both the ST input and the selected record's state line.
func TestScanLiveAttachesSassabyControlState(t *testing.T) {
	for _, tc := range []struct {
		state  string
		phrase string
	}{
		{"pause-requested", "pause requested"},
		{"pause-effective", "paused"},
		{"resume-requested", "resume requested"},
		{"running", "executing"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			rootDir, leafDir, stateDir := attemptRoot(t)
			name := "inst-current"
			writeAttemptCollection(t, leafDir, "@liveness",
				`{"v":1,"ts":"2026-12-27T02:00:00Z","issue":"o/p#1","run":"run-1","host":"h","step":"planning-1","instance":"`+name+`","agent":"planner","state":"thinking","verdict":"working","idleMs":2}`)
			writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
				`{"v":2,"ts":"2026-12-27T02:00:00Z","run":"run-1","issue":"o/p#1","state":"planned","stateKind":"work","status":"running","step":"planning-1","instance":"`+name+`"}`+"\n")
			writeAttemptCollection(t, leafDir, "@control",
				controlCollectionRow(name, "running", "running"),
				controlCollectionRow("inst-old", "pause-effective", "pause-effective"),
				controlCollectionRow(name, tc.state, tc.state))
			if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(rootDir, "_live", "proj-00000001")); err != nil {
				t.Fatal(err)
			}

			document, _, err := scanLive(openAttemptRoot(t, rootDir))
			if err != nil {
				t.Fatal(err)
			}
			if len(document.Instances) != 1 {
				t.Fatalf("instances = %+v", document.Instances)
			}
			instance := document.Instances[0]
			if instance.ControlError != "" {
				t.Fatalf("control error = %s", instance.ControlError)
			}
			if instance.Control == nil || string(instance.Control.State) != tc.state || instance.Control.Instance != name {
				t.Fatalf("control = %+v, want %s for %s", instance.Control, tc.state, name)
			}
			rows := liveState{
				document:  document,
				instances: map[string]render.Instance{instance.Key: instance},
			}.rowsOf()
			if len(rows) != 1 || rows[0].ControlState != tc.state {
				t.Fatalf("row = %+v, want ControlState %s", rows, tc.state)
			}
			record := gatewayRecord(instance)
			if len(record) == 0 || record[0] != "state     "+tc.phrase {
				t.Fatalf("top state line = %q, want %q", record, "state     "+tc.phrase)
			}
		})
	}
}

// A @control collection that cannot be decoded is reported without replacing
// the writer's ordinary state phrase.
func TestScanLiveReportsUnreadableControl(t *testing.T) {
	rootDir, leafDir, stateDir := attemptRoot(t)
	writeAttemptCollection(t, leafDir, "@liveness",
		`{"v":1,"ts":"2026-12-27T02:00:00Z","issue":"o/p#1","run":"run-1","host":"h","step":"planning-1","instance":"inst-1","agent":"planner","state":"thinking","verdict":"working","idleMs":2}`)
	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-27T02:00:00Z","run":"run-1","issue":"o/p#1","state":"planned","stateKind":"work","status":"running","step":"planning-1","instance":"inst-1"}`+"\n")
	writeAttemptCollection(t, leafDir, "@control",
		`{"v":1,"ts":"2026-12-27T02:00:00Z","instance":"inst-1","event":"running","state":"paused"}`)
	if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(rootDir, "_live", "proj-00000001")); err != nil {
		t.Fatal(err)
	}
	document, _, err := scanLive(openAttemptRoot(t, rootDir))
	if err != nil {
		t.Fatal(err)
	}
	instance := document.Instances[0]
	if instance.Control != nil || instance.ControlError == "" {
		t.Fatalf("instance control = %+v error=%q, want a reported refusal", instance.Control, instance.ControlError)
	}
	record := gatewayRecord(instance)
	if len(record) == 0 || record[0] != "state     executing" {
		t.Fatalf("state line = %q, want the ordinary executing phrase", record)
	}
	if !strings.Contains(strings.Join(record, "\n"), "control   refused:") {
		t.Fatalf("record = %q, want the control refusal reported", record)
	}
}
