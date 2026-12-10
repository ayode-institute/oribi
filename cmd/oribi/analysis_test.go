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
)

// fixtureRun writes one run record: a journal, two plan reviews, and the same
// blocked finding recorded by two feature reviews.
func fixtureRun(t *testing.T) string {
	t.Helper()
	issueDir := filepath.Join(t.TempDir(), "project", "1")
	runDir := filepath.Join(issueDir, "logs", "20261210T000000Z-test")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(runDir, "journal.jsonl"), strings.Join([]string{
		`{"at":"2026-12-10T00:00:00Z","stepId":"planned-1","outcome":"completed"}`,
		`{"at":"2026-12-10T00:05:00Z","stepId":"plan-reviewed-1","outcome":"completed"}`,
		`{"at":"2026-12-10T00:10:00Z","stepId":"plan-reviewed-2","outcome":"completed"}`,
		`{"at":"2026-12-10T00:15:00Z","stepId":"implemented-1","outcome":"completed"}`,
		`{"at":"2026-12-10T00:20:00Z","stepId":"feature-reviewed-1","outcome":"stopped","reason":"handoff refused"}`,
		`{"at":"2026-12-10T00:25:00Z","outcome":"routed","reason":"plan-review.verdict.routing equals \"approve\""}`,
	}, "\n"))
	write(filepath.Join(runDir, "steps", "plan-reviewed-1", "plan-review.verdict.json"),
		`{"step":"plan-reviewed-1","verdict":"request_changes","findings":[{"id":"G1"}]}`)
	write(filepath.Join(runDir, "steps", "plan-reviewed-2", "plan-review.verdict.json"),
		`{"step":"plan-reviewed-2","verdict":"approve","findings":[]}`)
	write(filepath.Join(runDir, "steps", "feature-reviewed-1", "feature-review.verdict"),
		`{"step":"feature-reviewed-1","verdict":"blocked","summary":"reads like an approval","blockers":[{"id":"REVIEW-CONTINUITY-1","failure":"the prior review record is not present"}],"findings":[{"id":"IMPLEMENTED1-APICHECK-MCP-UNAVAILABLE"}]}`)
	write(filepath.Join(runDir, "steps", "feature-reviewed-2", "feature-review.verdict"),
		`{"step":"feature-reviewed-2","verdict":"blocked","summary":"BVT still unavailable","findings":[{"id":"IMPLEMENTED1-APICHECK-MCP-UNAVAILABLE"}]}`)
	return issueDir
}

// The analysis is read from the record: the phases, how many revisions the plan
// took, the blocked verdicts, and the finding that came back.
func TestAnalyseRunStatesTheRecord(t *testing.T) {
	lines := analyseRun(fixtureRun(t), "owner/project#1")
	joined := strings.Join(lines, "\n")
	for _, want := range []string{
		"owner/project#1",
		"PHASES",
		"planned×1",
		"plan-reviewed×2",
		"implemented×1",
		"approved at plan-reviewed-2 after 1 revision",
		"IMPLEMENTED1-APICHECK-MCP-UNAVAILABLE · 2 reviews",
		"REVIEW-CONTINUITY-1: the prior review record is not present",
		"routed by",
		"handoff refused",
		`plan-review.verdict.routing equals "approve"`,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("analysis lacks %q:\n%s", want, joined)
		}
	}
	// A blocked verdict's summary is its narrative, not its reason.
	if strings.Contains(joined, "reads like an approval") {
		t.Fatalf("the analysis quoted a blocked verdict's summary as its reason:\n%s", joined)
	}
	// A single finding is not a loop.
	if strings.Contains(joined, "LOOP      G1") {
		t.Fatalf("a single finding was reported as a loop:\n%s", joined)
	}
}

// An issue with no run record says so rather than rendering an empty pane.
func TestAnalyseRunWithoutARecordSaysSo(t *testing.T) {
	lines := analyseRun(t.TempDir(), "owner/project#1")
	if len(lines) < 2 || !strings.Contains(strings.Join(lines, "\n"), "no run record") {
		t.Fatalf("analysis = %q, want a stated absence", lines)
	}
}
