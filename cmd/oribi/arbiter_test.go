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

	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/registry"
	"github.com/ayode-institute/oribi/internal/render"
)

func writeArbiterFixture(t *testing.T, runDir, question, body string) string {
	t.Helper()
	directory := filepath.Join(runDir, "steps", "selected-1", "arbiter", question)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if body == "" {
		return directory
	}
	path := filepath.Join(directory, "decision.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func arbiterLeaf(t *testing.T, runDir string) *registry.Leaf {
	t.Helper()
	leafDir := t.TempDir()
	session := `{"v":1,"ts":"2026-12-21T10:00:00Z","kind":"ready","issue":"o/proj#1","storage":{"runDir":"` + runDir + `"}}` + "\n" + attemptMeta
	if err := os.WriteFile(filepath.Join(leafDir, "@session"), []byte(session), 0o600); err != nil {
		t.Fatal(err)
	}
	return &registry.Leaf{Path: leafDir}
}

func TestArbiterLinesShowsTheRecordedDecision(t *testing.T) {
	runDir := t.TempDir()
	path := writeArbiterFixture(t, runDir, "q-1",
		`{"questionId":"q-1","role":"agent-arbiter","at":"2026-12-21T10:00:00Z","decision":"answer","answer":"Use the narrow path.","artifacts":["docs/readme.md"]}`)
	lines := arbiterLines(arbiterLeaf(t, runDir), render.Instance{Step: "selected-1"}, 5)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{
		"arbiter   question q-1 · answer · agent-arbiter",
		"answer Use the narrow path.",
		"artifacts docs/readme.md",
		"record " + path,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("lines = %q, want %q", joined, want)
		}
	}
}

func TestArbiterLinesShowsEscalationAndInProgress(t *testing.T) {
	runDir := t.TempDir()
	writeArbiterFixture(t, runDir, "q-2",
		`{"questionId":"q-2","role":"agent-arbiter","at":"2026-12-21T10:01:00Z","decision":"escalate","reason":"needs the owner","owner":"human:operator"}`)
	writeArbiterFixture(t, runDir, "q-3", "")
	lines := arbiterLines(arbiterLeaf(t, runDir), render.Instance{Step: "selected-1"}, 5)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{
		"arbiter   question q-2 · escalate · agent-arbiter",
		"reason needs the owner",
		"owner human:operator",
		"arbiter   in progress · q-3",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("lines = %q, want %q", joined, want)
		}
	}
}

func TestArbiterLinesReportsAnUnreadableDecision(t *testing.T) {
	runDir := t.TempDir()
	writeArbiterFixture(t, runDir, "q-1", "{not json")
	joined := strings.Join(arbiterLines(arbiterLeaf(t, runDir), render.Instance{Step: "selected-1"}, 5), "\n")
	if !strings.Contains(joined, "decision unreadable") {
		t.Fatalf("lines = %q, want the unreadable record named", joined)
	}
}

func TestArbiterLinesIsSilentWithoutAnArbiterDirectory(t *testing.T) {
	runDir := t.TempDir()
	if lines := arbiterLines(arbiterLeaf(t, runDir), render.Instance{Step: "selected-1"}, 5); len(lines) != 0 {
		t.Fatalf("lines = %v, want none", lines)
	}
}

func TestArbiterLinesOrdersNewestFirstAndBoundsTheBlock(t *testing.T) {
	runDir := t.TempDir()
	writeArbiterFixture(t, runDir, "q-old",
		`{"questionId":"q-old","role":"agent-arbiter","at":"2026-12-21T10:00:00Z","decision":"answer","answer":"old","artifacts":["a"]}`)
	writeArbiterFixture(t, runDir, "q-new",
		`{"questionId":"q-new","role":"agent-arbiter","at":"2026-12-21T10:05:00Z","decision":"answer","answer":"new","artifacts":["b"]}`)
	lines := arbiterLines(arbiterLeaf(t, runDir), render.Instance{Step: "selected-1"}, 1)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "q-new") || strings.Contains(joined, "q-old") {
		t.Fatalf("lines = %q, want only the newest", joined)
	}
}

func TestWriteShowPrintsTheArbiterBlock(t *testing.T) {
	var out strings.Builder
	render.WriteShow(&out, render.Show{
		Issue: "o/proj#1", Root: "/registry", ReadAt: "2026-12-21T10:00:00Z",
		Workflow: &records.Workflow{
			V: 2, TS: "2026-12-21T10:00:00Z", Run: "run-1", Issue: "o/proj#1",
			State: "selected", StateKind: records.StateKindWork, Status: records.StatusSuspended,
		},
		Arbiter: []string{"arbiter   question q-1 · answer · agent-arbiter", "           answer A"},
	})
	if !strings.Contains(out.String(), "arbiter   question q-1 · answer · agent-arbiter") {
		t.Fatalf("show output = %q", out.String())
	}
}

// An observer session (transition validator or arbiter) writes its own
// @session row with its own storage. The worker's storage is the step's run,
// even when the observer row is newer.
func TestStorageRefsIgnoresAnObserverSession(t *testing.T) {
	runDir := t.TempDir()
	observerRun := t.TempDir()
	leafDir := t.TempDir()
	leafName := "codermerlin-academy-backend-00008751"
	worker := `{"v":1,"ts":"2026-12-21T10:00:00Z","kind":"ready","issue":"o/proj#1","liveKey":"` + leafName + `","storage":{"runDir":"` + runDir + `"}}`
	observer := `{"v":1,"ts":"2026-12-21T10:01:00Z","kind":"ready","issue":"o/proj#1","liveKey":"` + leafName + `-observer-0123456789abcdef","storage":{"runDir":"` + observerRun + `"}}`
	if err := os.WriteFile(filepath.Join(leafDir, "@session"), []byte(worker+"\n"+observer+"\n"+attemptMeta), 0o600); err != nil {
		t.Fatal(err)
	}
	leaf := &registry.Leaf{Path: leafDir}
	storage, err := leaf.StorageRefs()
	if err != nil {
		t.Fatal(err)
	}
	if storage == nil || storage.RunDir != runDir {
		t.Fatalf("storage = %+v, want the worker run %q", storage, runDir)
	}
	writeArbiterFixture(t, runDir, "q-1",
		`{"questionId":"q-1","role":"agent-arbiter","at":"2026-12-21T10:02:00Z","decision":"answer","answer":"A","artifacts":["x"]}`)
	lines := arbiterLines(leaf, render.Instance{Step: "selected-1"}, 5)
	if !strings.Contains(strings.Join(lines, "\n"), "question q-1") {
		t.Fatalf("lines = %v, want the worker's arbiter decision", lines)
	}
}
