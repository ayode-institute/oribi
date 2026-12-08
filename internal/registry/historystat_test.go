// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package registry

import (
	"path/filepath"
	"testing"
	"time"
)

// The instance's tokens are the last measured usage of each provider attempt;
// an attempt's earlier unknown row is not a zero and must not hide the measured
// finish. Tool calls are distinct call ids, not rows.
func TestHistoryStatSumsAttemptsAndCountsToolCalls(t *testing.T) {
	_, registryRoot := storageTree(t)
	leafDir := filepath.Join(registryRoot, "proj", "00", "00", "00", "09", "proj-00000009")
	runDir := filepath.Join(t.TempDir(), "run")
	logDir := filepath.Join(t.TempDir(), "logs")
	instance := "120000s000001Z-100-fixer"
	write(t, filepath.Join(leafDir, "@session"),
		`{"v":1,"ts":"2026-12-08T12:00:00Z","kind":"ready","issue":"o/proj#9",`+
			`"instance":"`+instance+`","agent":"fixer","step":"fixing-1",`+
			`"run":"host/20261208/120000s000002Z-101-fixer",`+
			`"storage":{"runDir":"`+runDir+`","logDir":"`+logDir+`"}}`+"\n"+
			`{"v":1,"ts":"2026-12-08T12:09:33Z","kind":"stop","instance":"`+instance+`","reason":"shutdown","wallMs":573000}`)
	journal := `{"collection":"lifecycle","data":{"kind":"provider-attempt","recordId":"attempt-1","providerAttempt":{"usage":{"input":{"state":"unknown"},"cached":{"state":"unknown"},"output":{"state":"unknown"},"reasoning":{"state":"unknown"}}}}}` + "\n" +
		`{"collection":"lifecycle","data":{"kind":"provider-attempt","recordId":"attempt-1","providerAttempt":{"usage":{"input":{"state":"known","value":100},"cached":{"state":"known","value":80},"output":{"state":"known","value":20},"reasoning":{"state":"known","value":5}},"costUSD":"0.0010"}}}` + "\n" +
		`{"collection":"lifecycle","data":{"kind":"provider-attempt","recordId":"attempt-2","providerAttempt":{"usage":{"input":{"state":"known","value":50},"cached":{"state":"known","value":10},"output":{"state":"known","value":7},"reasoning":{"state":"known","value":2}},"costUSD":"0.0020"}}}`
	writePlain(t, filepath.Join(runDir, "steps", "fixing-1", "klipspringer", "raw", "host", "20261208", instance, "journal", "s000.jsonl"), journal)
	writePlain(t, filepath.Join(logDir, "telemetry", "tools.jsonl"),
		`{"ts":"2026-12-08T12:00:01Z","instance":"`+instance+`","callId":"call-1","phase":"start"}`+"\n"+
			`{"ts":"2026-12-08T12:00:02Z","instance":"`+instance+`","callId":"call-1","phase":"end"}`+"\n"+
			`{"ts":"2026-12-08T12:00:03Z","instance":"`+instance+`","callId":"call-2","phase":"start"}`)

	leaf := openIssue(t, registryRoot, 9)
	stat, err := leaf.HistoryStat(instance)
	if err != nil {
		t.Fatal(err)
	}
	if stat.InputTokens != 150 || stat.CachedTokens != 90 || stat.OutputTokens != 27 || stat.ReasoningTokens != 7 {
		t.Fatalf("tokens = %+v", stat)
	}
	if stat.ToolCalls != 2 {
		t.Fatalf("tool calls = %d, want 2 distinct calls", stat.ToolCalls)
	}
	if stat.CostUSD == nil || *stat.CostUSD < 0.0029 || *stat.CostUSD > 0.0031 || stat.CostEstimated {
		t.Fatalf("cost = %v estimated=%v, want the recorded 0.0030", stat.CostUSD, stat.CostEstimated)
	}
	if stat.Running || stat.Wall != 573*time.Second {
		t.Fatalf("wall = %v running=%v", stat.Wall, stat.Running)
	}
	if stat.Start.IsZero() || stat.End.IsZero() {
		t.Fatalf("times = %v → %v", stat.Start, stat.End)
	}
}
