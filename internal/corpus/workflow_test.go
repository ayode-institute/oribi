// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package corpus_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/render"
)

// The workflow corpus is the reader contract in bytes: every canonical state,
// every legacy token, the lease attributes, the needs-human question, both
// abandonment authority cases, and one unknown value.
func TestWorkflowCorpus(t *testing.T) {
	dir := filepath.Join("testdata", "workflow")
	for name, tc := range map[string]struct {
		state     records.WorkflowState
		legacy    string
		authority string
	}{
		"canonical-queued.json":                 {state: records.WorkflowQueued},
		"canonical-active.json":                 {state: records.WorkflowActive},
		"canonical-waiting-for-lease.json":      {state: records.WorkflowWaitingForLease},
		"canonical-waiting-for-dependency.json": {state: records.WorkflowWaitingForDependency},
		"canonical-needs-human.json":            {state: records.WorkflowNeedsHuman},
		"canonical-failed.json":                 {state: records.WorkflowFailed},
		"canonical-completed.json":              {state: records.WorkflowCompleted},
		"canonical-abandoned-authorized.json":   {state: records.WorkflowAbandoned},
		"canonical-abandoned-unauthorized.json": {state: records.WorkflowAbandoned, authority: "abandonedBy"},
		"legacy-pending.json":                   {state: records.WorkflowQueued, legacy: "pending"},
		"legacy-starting.json":                  {state: records.WorkflowActive, legacy: "starting"},
		"legacy-running.json":                   {state: records.WorkflowActive, legacy: "running"},
		"legacy-lease-pending.json":             {state: records.WorkflowWaitingForLease, legacy: "lease-pending"},
		"legacy-lease-pending-space.json":       {state: records.WorkflowWaitingForLease, legacy: "lease pending"},
		"legacy-done.json":                      {state: records.WorkflowCompleted, legacy: "done"},
		"legacy-cancelled.json":                 {state: records.WorkflowAbandoned, legacy: "cancelled"},
	} {
		t.Run(name, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			row, err := records.DecodeWorkflow(body)
			if err != nil {
				t.Fatal(err)
			}
			if row.State != tc.state || row.LegacyState != tc.legacy {
				t.Fatalf("row = %+v, want %s legacy=%q", row, tc.state, tc.legacy)
			}
			if tc.authority != "" && !strings.Contains(row.AuthorityError, tc.authority) {
				t.Fatalf("authority = %q, want %q", row.AuthorityError, tc.authority)
			}
			// Every canonical state round-trips through the writer's own encoding.
			encoded, err := json.Marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			again, err := records.DecodeWorkflow(encoded)
			if err != nil {
				t.Fatalf("round trip: %v", err)
			}
			if again.State != row.State || again.DependsOn != row.DependsOn ||
				again.WakeWhen != row.WakeWhen || again.ParkedAt != row.ParkedAt {
				t.Fatalf("round trip = %+v, want %+v", again, row)
			}
		})
	}
	if _, err := records.DecodeWorkflow([]byte(`{"v":1,"run":"r","state":"paused"}`)); err == nil {
		t.Fatal("the unknown fixture must be refused")
	}
}

func TestWorkflowCorpusAttributes(t *testing.T) {
	waiting, err := os.ReadFile(filepath.Join("testdata", "workflow", "canonical-waiting-for-lease.json"))
	if err != nil {
		t.Fatal(err)
	}
	row, err := records.DecodeWorkflow(waiting)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"build:global", "stack:development/x/blue"} {
		if !containsWorkflow(row.PendingLease, want) {
			t.Fatalf("pending lease = %v, want %q", row.PendingLease, want)
		}
	}
	if row.HeldBy != "hartebeest:owner/project#9" || row.ExpiresAt == "" || row.RetryCount != 3 {
		t.Fatalf("attributes = %+v", row)
	}
	needs, err := os.ReadFile(filepath.Join("testdata", "workflow", "canonical-needs-human.json"))
	if err != nil {
		t.Fatal(err)
	}
	row, err = records.DecodeWorkflow(needs)
	if err != nil {
		t.Fatal(err)
	}
	if row.Question == "" || row.Finding == "" || row.Gate != "api-check" || row.GateResult != "failed" {
		t.Fatalf("needs-human = %+v", row)
	}
}

func TestWorkflowCorpusDependencyAttributes(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("testdata", "workflow", "canonical-waiting-for-dependency.json"))
	if err != nil {
		t.Fatal(err)
	}
	row, err := records.DecodeWorkflow(body)
	if err != nil {
		t.Fatal(err)
	}
	if row.DependsOn != "owner/project#42" || row.WakeWhen != "completed" || row.ParkedAt == "" {
		t.Fatalf("dependency attributes = %+v", row)
	}
	lines := strings.Join(render.WorkflowLines(&row), "\n")
	for _, want := range []string{
		"parked on owner/project#42", "wake when completed", "parked at ",
	} {
		if !strings.Contains(lines, want) {
			t.Fatalf("lines = %q, want %q", lines, want)
		}
	}
	summary := render.WorkflowSummary(&row)
	for _, want := range []string{"waiting for dependency", "parked on owner/project#42", "wake when completed"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary = %q, want %q", summary, want)
		}
	}
}

func containsWorkflow(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
