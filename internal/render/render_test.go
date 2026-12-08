// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package render

import (
	"strings"
	"testing"

	"github.com/ayode-institute/oribi/internal/records"
)

// TestWriteInterventionsCitesTheNewestHelp pins that a bounded row list still
// cites the newest help row over the whole collection, and that lifecycle action
// rows are displayed without being called help attempts.
func TestWriteInterventionsCitesTheNewestHelp(t *testing.T) {
	wake := records.InterventionLog{
		Action: "wake-refused", Source: "eland", Reason: "no wake target", TS: "2026-12-08T00:00:01Z",
	}
	var out strings.Builder
	WriteInterventions(&out, Interventions{
		Root: "/r", ReadAt: "now", Issue: "o/p#1", Leaf: "p/00/00/00/01/p-00000001",
		Count: 1, Recorded: true, Newest: &wake,
		Rows: []records.InterventionLog{{Action: "adopted", Source: "eland", Outcome: "adopted", TS: "2026-12-08T00:00:02Z"}},
	})
	text := out.String()
	if !strings.Contains(text, "adopted") {
		t.Fatalf("output must display the lifecycle row:\n%s", text)
	}
	if !strings.Contains(text, "newest: tried: wake-refused (eland)") {
		t.Fatalf("output must cite the newest help row:\n%s", text)
	}
	if !strings.Contains(text, "no wake target") {
		t.Fatalf("output must quote the refusal reason:\n%s", text)
	}
}

// TestWriteInterventionsSaysWhenNoHelpWasAttempted pins the lifecycle-only case.
func TestWriteInterventionsSaysWhenNoHelpWasAttempted(t *testing.T) {
	var out strings.Builder
	WriteInterventions(&out, Interventions{
		Root: "/r", ReadAt: "now", Issue: "o/p#1", Leaf: "p/00/00/00/01/p-00000001",
		Count: 1, Recorded: true,
		Rows: []records.InterventionLog{{Action: "adopted", Source: "eland", Outcome: "adopted"}},
	})
	if !strings.Contains(out.String(), "newest: no help attempt") {
		t.Fatalf("output = %q, want the no-help statement", out.String())
	}
}
