// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package registry

import (
	"path/filepath"
	"strings"
	"testing"
)

// A history entry's log is that instance's telemetry, not the leaf's newest
// activity: the rows are filtered by the instance the row displays.
func TestHistoryLogReadsOneInstancesTelemetry(t *testing.T) {
	_, registryRoot := storageTree(t)
	leafDir := filepath.Join(registryRoot, "proj", "00", "00", "00", "08", "proj-00000008")
	runDir := filepath.Join(t.TempDir(), "run")
	logDir := filepath.Join(t.TempDir(), "logs")
	instance := "120000s000001Z-100-fixer"
	write(t, filepath.Join(leafDir, "@session"),
		`{"v":1,"ts":"2026-12-08T12:00:00Z","kind":"ready","issue":"o/proj#8",`+
			`"instance":"`+instance+`","agent":"fixer","step":"fixing-1",`+
			`"run":"host/20261208/120000s000002Z-101-fixer",`+
			`"storage":{"runDir":"`+runDir+`","logDir":"`+logDir+`"}}`+"\n"+
			`{"v":1,"ts":"2026-12-08T12:09:33Z","kind":"stop","reason":"shutdown","wallMs":573000}`)
	writePlain(t, filepath.Join(runDir, "steps", "fixing-1", "launch.log"), `{"ready":"ok"}`)
	writePlain(t, filepath.Join(logDir, "telemetry", "summary.jsonl"),
		`{"ts":"2026-12-08T12:05:00Z","instance":"`+instance+`","turns":2,"modelCalls":2,"toolCalls":1,"longestTurnMs":900,"longestGapMs":20}`+"\n"+
			`{"ts":"2026-12-08T12:06:00Z","instance":"other","turns":99}`)
	writePlain(t, filepath.Join(logDir, "telemetry", "tools.jsonl"),
		`{"ts":"2026-12-08T12:05:01Z","instance":"`+instance+`","tool":"shell","phase":"start","callId":"call-1"}`)

	leaf := openIssue(t, registryRoot, 8)
	lines, err := leaf.Log("history/"+instance+".log", 10)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"=== instance " + instance + " ===", "turn summary turns=2", "tool=shell", "launch.log"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("history log lacks %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "turns=99") {
		t.Fatalf("another instance's telemetry leaked in:\n%s", joined)
	}
	// The identity banner ends the oldest-first read, so the log pane's
	// newest-first draw puts it at the top.
	start := len(lines) - 8
	if start < 0 {
		start = 0
	}
	if !strings.Contains(strings.Join(lines[start:], "\n"), "=== instance ") {
		t.Fatalf("banner is not at the end of the read: %q", lines[start:])
	}
}
