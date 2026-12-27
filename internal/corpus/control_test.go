// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package corpus_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/render"
)

// The control corpus is the Sassaby @control row vocabulary: the four states a
// producer can record, the compact ST codes and the full state phrases, plus a
// refusal for an unrecognized state.
func TestControlCorpus(t *testing.T) {
	dir := filepath.Join("testdata", "control")
	for name, want := range map[string]struct {
		state  records.ControlState
		code   string
		phrase string
	}{
		"pause-requested.json":  {records.ControlStatePauseRequested, "pr", "pause requested"},
		"pause-effective.json":  {records.ControlStatePauseEffective, "p", "paused"},
		"resume-requested.json": {records.ControlStateResumeRequested, "rr", "resume requested"},
		"running.json":          {records.ControlStateRunning, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			row, err := records.DecodeControl(body)
			if err != nil {
				t.Fatal(err)
			}
			if row.State != want.state {
				t.Fatalf("state = %q, want %q", row.State, want.state)
			}
			if got := render.ControlCode(string(row.State)); got != want.code {
				t.Fatalf("ControlCode = %q, want %q", got, want.code)
			}
			if got := render.ControlPhrase(string(row.State)); got != want.phrase {
				t.Fatalf("ControlPhrase = %q, want %q", got, want.phrase)
			}
		})
	}

	body, err := os.ReadFile(filepath.Join(dir, "unknown-state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := records.DecodeControl(body); err == nil || !strings.Contains(err.Error(), "state") {
		t.Fatalf("err = %v, want a refusal naming the state", err)
	}
}
