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
)

const attemptMeta = `{"_metadata":{"fileVersion":"0000000000000000000000000000000000000000000000000000000000000000"}}` + "\n"

// attemptRoot builds a storage-v2 tree: the registry at <base>/registry, so the
// storage root is <base> and the leaf's local state is <base>/proj/1/state.
func attemptRoot(t *testing.T) (rootDir, leafDir, stateDir string) {
	t.Helper()
	base := t.TempDir()
	rootDir = filepath.Join(base, "registry")
	leafDir = filepath.Join(rootDir, "proj", "00", "00", "00", "01", "proj-00000001")
	stateDir = filepath.Join(base, "proj", "1", "state")
	for _, dir := range []string{
		filepath.Join(rootDir, "_live"), filepath.Join(rootDir, "_index"),
		filepath.Join(rootDir, "_attention"), leafDir, stateDir,
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return rootDir, leafDir, stateDir
}

func writeAttemptFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeAttemptCollection(t *testing.T, dir, name string, rows ...string) {
	t.Helper()
	writeAttemptFile(t, filepath.Join(dir, name), strings.Join(rows, "\n")+"\n"+attemptMeta)
}

func openAttemptRoot(t *testing.T, rootDir string) *registry.Root {
	t.Helper()
	root, err := registry.Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// The masking bug: a leaf whose last step stopped must not hide a ticket
// admitted after it. The projection is the current attempt; the leaf's step
// stays visible in the row's own fields.
func TestScanLivePrefersTheCurrentAttemptOverAStaleWorkflowSnapshot(t *testing.T) {
	rootDir, leafDir, stateDir := attemptRoot(t)
	writeAttemptCollection(t, leafDir, "@liveness",
		`{"v":1,"ts":"2026-12-21T02:00:00Z","issue":"o/p#1","run":"run-1","host":"h","step":"planning-1","instance":"i","agent":"planner","state":"thinking","verdict":"working","idleMs":2}`)
	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-21T02:00:00Z","run":"run-1","issue":"o/p#1","state":"planned","stateKind":"work","status":"running","step":"planning-1"}`+"\n")
	writeAttemptCollection(t, leafDir, "@attempts",
		`{"version":2,"issue":"o/p#1","ticket":78,"kind":"author","state":"implemented","stateKind":"work","status":"running","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`)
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
	if instance.AttemptError != "" {
		t.Fatalf("attempt error = %s", instance.AttemptError)
	}
	if instance.Attempt == nil || instance.Attempt.Ticket != 78 {
		t.Fatalf("attempt = %+v, want ticket 78", instance.Attempt)
	}
	if instance.Workflow == nil || instance.Workflow.State != "implemented" ||
		instance.Workflow.Status != records.StatusRunning ||
		instance.WorkflowSource != "attempt" {
		t.Fatalf("workflow = %+v source=%s, want implemented from the attempt", instance.Workflow, instance.WorkflowSource)
	}
	// The last completed step is not erased: the liveness row still names it.
	if instance.Step != "planning-1" {
		t.Fatalf("step = %q, want planning-1", instance.Step)
	}
}

// The same masking through the attention index: a suspended leaf must not hide
// a newer queued attempt. The attempt row outranks the older snapshot.
func TestScanLivePrefersTheCurrentAttemptOverAFinishedRouteRow(t *testing.T) {
	rootDir, leafDir, stateDir := attemptRoot(t)
	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-21T02:00:00Z","run":"run-1","issue":"o/p#1","state":"planned","stateKind":"work","status":"suspended","suspension":{"reason":"failure","since":"2026-12-21T02:00:00Z","finding":"plan refused"}}`+"\n")
	writeAttemptCollection(t, leafDir, "@attempts",
		`{"version":2,"issue":"o/p#1","ticket":77,"kind":"route","status":"queued","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:01Z"}`)
	if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(rootDir, "_attention", "proj-00000001")); err != nil {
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
	if instance.Workflow == nil || instance.Workflow.Status != records.StatusQueued ||
		instance.WorkflowSource != "attempt" {
		t.Fatalf("workflow = %+v source=%s, want queued from the attempt", instance.Workflow, instance.WorkflowSource)
	}
	if instance.Attempt == nil || instance.Attempt.Ticket != 77 {
		t.Fatalf("attempt = %+v, want ticket 77", instance.Attempt)
	}
	// The bucket's verdict and the issue identity survive the attempt override.
	if instance.Issue != "o/p#1" {
		t.Fatalf("issue = %q, want o/p#1", instance.Issue)
	}
}

// A writer record newer than the projection wins: a question recorded after
// Eland's last ticket transition is not overridden by a stale attempt row.
func TestScanLiveKeepsANewerWorkflowSnapshot(t *testing.T) {
	rootDir, leafDir, stateDir := attemptRoot(t)
	writeAttemptCollection(t, leafDir, "@liveness",
		`{"v":1,"ts":"2026-12-21T03:00:00Z","issue":"o/p#1","run":"run-1","host":"h","step":"planned-1","instance":"i","agent":"planner","state":"question","verdict":"working","idleMs":2}`)
	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-21T03:00:00Z","run":"run-1","issue":"o/p#1","state":"disposition","stateKind":"holding","status":"suspended","suspension":{"reason":"question","since":"2026-12-21T03:00:00Z","question":"Continue?"}}`+"\n")
	writeAttemptCollection(t, leafDir, "@attempts",
		`{"version":2,"issue":"o/p#1","ticket":78,"kind":"author","state":"implemented","stateKind":"work","status":"running","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`)
	if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(rootDir, "_live", "proj-00000001")); err != nil {
		t.Fatal(err)
	}

	document, _, err := scanLive(openAttemptRoot(t, rootDir))
	if err != nil {
		t.Fatal(err)
	}
	instance := document.Instances[0]
	if instance.Workflow == nil || instance.Workflow.Status != records.StatusSuspended ||
		instance.Workflow.State != "disposition" || instance.WorkflowSource != "snapshot" {
		t.Fatalf("workflow = %+v source=%s, want the newer suspended snapshot", instance.Workflow, instance.WorkflowSource)
	}
	if instance.Attempt == nil || instance.Attempt.Ticket != 78 {
		t.Fatalf("attempt = %+v; the row is evidence even when it loses", instance.Attempt)
	}
}

// A projection that cannot be decoded is refused with its reason; the leaf's
// workflow is left standing rather than guessed around.
func TestScanLiveRefusesAnUnreadableAttempt(t *testing.T) {
	rootDir, leafDir, stateDir := attemptRoot(t)
	writeAttemptCollection(t, leafDir, "@liveness",
		`{"v":1,"ts":"2026-12-21T02:00:00Z","issue":"o/p#1","run":"run-1","host":"h","step":"planning-1","instance":"i","agent":"planner","state":"thinking","verdict":"working","idleMs":2}`)
	writeAttemptFile(t, filepath.Join(stateDir, "workflow.json"),
		`{"v":2,"ts":"2026-12-21T02:00:00Z","run":"run-1","issue":"o/p#1","state":"implemented","stateKind":"work","status":"running","step":"planning-1"}`+"\n")
	writeAttemptCollection(t, leafDir, "@attempts",
		`{"version":1,"issue":"o/p#1","ticket":78,"kind":"author","state":"active","requestedAt":"2026-12-21T02:30:00Z","ts":"2026-12-21T02:30:05Z"}`)
	if err := os.Symlink("../proj/00/00/00/01/proj-00000001", filepath.Join(rootDir, "_live", "proj-00000001")); err != nil {
		t.Fatal(err)
	}

	document, _, err := scanLive(openAttemptRoot(t, rootDir))
	if err != nil {
		t.Fatal(err)
	}
	instance := document.Instances[0]
	if !strings.Contains(instance.AttemptError, "decode @attempts") {
		t.Fatalf("attempt error = %q", instance.AttemptError)
	}
	if instance.Workflow == nil || instance.Workflow.State != "implemented" ||
		instance.WorkflowSource != "snapshot" {
		t.Fatalf("workflow = %+v source=%s, want the leaf's running record", instance.Workflow, instance.WorkflowSource)
	}
}
