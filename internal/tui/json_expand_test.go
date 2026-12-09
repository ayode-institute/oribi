// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"strings"
	"testing"
)

// A JSON document carried as a string is decoded and laid out, not left as an
// escaped one-liner.
func TestExpandEmbeddedJSONStringValue(t *testing.T) {
	line := `    "command": "node -e '\nconst handoffObj = {\n  \"version\": 1,\n  \"step\": \"disposition-3\"\n};\nconsole.log(1);'"`
	got := strings.Join(expandEmbeddedJSONText(line), "\n")
	for _, want := range []string{
		`"command": node -e '`,
		"const handoffObj = {",
		`  "version": 1,`,
		`  "step": "disposition-3"`,
		"};",
		"console.log(1);'",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expanded line lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `\n`) || strings.Contains(got, `\"`) {
		t.Fatalf("expanded line still carries JSON escapes:\n%s", got)
	}
}

// A JSON object embedded in a shell command is laid out in place, keeping the
// permission prefix and the shell suffix.
func TestExpandEmbeddedJSONInShellCommand(t *testing.T) {
	line := `permission: shell: allow node -e ' const handoffObj = { "version": 1, "step": "disposition-3" }; console.log("ok"); '`
	got := strings.Join(expandEmbeddedJSONText(line), "\n")
	for _, want := range []string{
		`permission: shell: allow node -e ' const handoffObj = {`,
		`  "version": 1,`,
		`  "step": "disposition-3"`,
		`}; console.log("ok"); '`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expanded command lacks %q:\n%s", want, got)
		}
	}
}

// A plain line, and a JSON string value with no embedded document, are left
// alone.
func TestExpandEmbeddedJSONLeavesPlainLinesAlone(t *testing.T) {
	for _, line := range []string{
		"2026-12-09T21:29:36Z tool=shell phase=end callId=call-1",
		`    "path": "/home/david-ben-yaakov/eland/file.json"`,
	} {
		got := expandEmbeddedJSONText(line)
		if len(got) != 1 || got[0] != line {
			t.Fatalf("expandEmbeddedJSONText(%q) = %q, want the line unchanged", line, got)
		}
	}
}

// The details pane expands the JSON inside a journal input before it wraps the
// line, so the embedded document is readable in the selected-call view.
func TestLogDetailsExpandEmbeddedJournalJSON(t *testing.T) {
	model := treeModel()
	instance := "173139s917397Z-3846944-merge-reviewer"
	model.LogName = "history/" + instance + ".log"
	model.Log = []string{"2026-12-09T21:29:36Z tool=shell phase=end callId=call-1 status=ok"}
	model.DetailLogs = true
	model.JournalFor = model.journalID("call-1")
	model.Journal = []string{`    "command": "node -e '\nconst handoffObj = {\n  \"version\": 1,\n  \"step\": \"disposition-3\"\n};\nconsole.log(1);'"`}
	joined := strings.Join(model.logDetailLines(80), "\n")
	for _, want := range []string{
		`"command": node -e '`,
		"const handoffObj = {",
		`  "version": 1,`,
		`  "step": "disposition-3"`,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("log details lack %q:\n%s", want, joined)
		}
	}
}
