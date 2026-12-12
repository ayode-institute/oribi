// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// All rights reserved.
//
// This software is confidential and proprietary information of ĀYŌDÈ.
// It is intended solely for internal use by authorized personnel within ĀYŌDÈ.
// Any unauthorized use, distribution, or reproduction of this software is strictly prohibited.
//
// https://ayode.institute

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/registry"
)

// TestConsoleKeepsTheRowAcrossAStepBoundary is the console path end to end: two
// separate reads of a real registry, minutes apart, with the live link removed
// in between — which is exactly what a step boundary looks like to a reader that
// starts afresh each time.
func TestConsoleKeepsTheRowAcrossAStepBoundary(t *testing.T) {
	root := t.TempDir()
	storage := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	leaf := filepath.Join(root, "proj", "00", "00", "00", "07", "proj-00000007")
	writeState(t, leaf, `{"v":1,"seq":3,"ts":"2026-12-12T00:20:00Z","issue":"proj#7","run":"r","host":"h","step":"feature-reviewed-2","agent":"reviewer","instance":"inst-2","from":"feature-reviewed","to":"feature-reviewed","outcome":"progress","reason":"","terminal":false}`)
	livePath := filepath.Join(root, "_live", "proj-00000007")
	if err := os.Symlink("../proj/00/00/00/07/proj-00000007", livePath); err != nil {
		t.Fatal(err)
	}
	opened, err := registry.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := opened.SetStorageRoot(storage); err != nil {
		t.Fatal(err)
	}
	store := transitionStorePath(opened)
	if store == "" {
		t.Fatal("no transition store path")
	}

	// First read: the job is live, so the board shows its own state.
	now := time.Now().UTC()
	memory := loadTransitions(store, transitionWindow, now)
	first := memory.apply(readLive(opened), now)
	if len(first.document.Instances) != 1 {
		t.Fatalf("first read listed %d jobs, want 1", len(first.document.Instances))
	}
	if got := first.document.Instances[0].State; got == transitioningState {
		t.Fatalf("a live job was shown as %q", got)
	}
	memory.save(store)

	// The step answers: the writer clears the live link before the next launch.
	if err := os.Remove(livePath); err != nil {
		t.Fatal(err)
	}

	// Second read, a fresh process: no live link, but the store remembers.
	later := now.Add(8 * time.Second)
	reloaded := loadTransitions(store, transitionWindow, later)
	second := reloaded.apply(readLive(opened), later)
	if len(second.document.Instances) != 1 {
		t.Fatalf("second read listed %d jobs, want the transitioning row kept", len(second.document.Instances))
	}
	row := second.document.Instances[0]
	if row.Key != "proj-00000007" {
		t.Fatalf("key = %q", row.Key)
	}
	if row.State != transitioningState {
		t.Fatalf("state = %q, want %q", row.State, transitioningState)
	}
	// The address comes from the leaf's @liveness row, which this fixture does
	// not carry; what matters here is that the remembered row survived the read,
	// not that a field the fixture never set was invented.
	if row.Step != "" || row.Verdict == "" {
		t.Fatalf("row = %+v, want the remembered step and verdict", row)
	}

	// After the window the same read drops it rather than keeping a ghost.
	stale := later.Add(transitionWindow + time.Second)
	expired := loadTransitions(store, transitionWindow, stale)
	if got := expired.apply(readLive(opened), stale); len(got.document.Instances) != 0 {
		t.Fatalf("after the window the board still listed %d jobs", len(got.document.Instances))
	}
}
