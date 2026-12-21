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

func wrappedText(rows []wrappedLine) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.text)
	}
	return out
}

// A labelled line breaks at a whitespace boundary and its continuation starts
// past the label column, so it cannot be mistaken for a new field.
func TestWrapLabelledPrefersWhitespaceAndIndentsContinuation(t *testing.T) {
	rows := wrappedText(wrapLabelled([]string{"progress  one two three four"}, 22))
	if len(rows) != 2 {
		t.Fatalf("rows = %q, want a wrapped line", rows)
	}
	if rows[0] != "progress  one two" {
		t.Fatalf("first row = %q", rows[0])
	}
	if !strings.HasPrefix(rows[1], "          ") || strings.TrimSpace(rows[1]) != "three four" {
		t.Fatalf("continuation = %q, want ten spaces and the remaining words", rows[1])
	}
	if strings.Contains(rows[0], "⤶") || strings.Contains(rows[1], "⤶") {
		t.Fatalf("a whitespace break must not carry the continuation mark: %q", rows)
	}
}

// A token with no whitespace boundary is split; the split row says so.
func TestWrapLabelledHardBreaksATokenWithContinuationMark(t *testing.T) {
	rows := wrappedText(wrapLabelled([]string{"abcdefghijklmnopqrstuvwxyz"}, 10))
	if len(rows) < 2 {
		t.Fatalf("rows = %q, want a hard-broken token", rows)
	}
	for index, row := range rows[:len(rows)-1] {
		if !strings.HasSuffix(row, "⤶") {
			t.Fatalf("row %d = %q, want the continuation mark", index, row)
		}
		if displayWidth(row) > 10 {
			t.Fatalf("row %d = %q, width %d > 10", index, row, displayWidth(row))
		}
	}
}

// A key=value token that fits on a continuation line is moved whole; it is not
// split at the value.
func TestWrapLabelledKeepsAKeyValueTokenWhole(t *testing.T) {
	rows := wrappedText(wrapLabelled([]string{"result    alpha beta=value"}, 22))
	if len(rows) != 2 {
		t.Fatalf("rows = %q, want two rows", rows)
	}
	if rows[0] != "result    alpha" {
		t.Fatalf("first row = %q", rows[0])
	}
	if strings.TrimSpace(rows[1]) != "beta=value" {
		t.Fatalf("continuation = %q, want the whole key=value token", rows[1])
	}
	if strings.Contains(rows[1], "⤶") {
		t.Fatalf("a whole key=value token must not be marked: %q", rows[1])
	}
}

// A token too wide even for a fresh continuation line keeps the marker on every
// hard-broken row and indents each continuation.
func TestWrapLabelledIndentsAHardBrokenContinuation(t *testing.T) {
	rows := wrappedText(wrapLabelled([]string{"          abcdefghijklmnopqrstuvwxyz"}, 18))
	if len(rows) < 2 {
		t.Fatalf("rows = %q, want a hard-broken continuance", rows)
	}
	for index, row := range rows {
		if index > 0 && !strings.HasPrefix(row, "          ") {
			t.Fatalf("row %d = %q, want the label-column indent", index, row)
		}
		if displayWidth(row) > 18 {
			t.Fatalf("row %d = %q, width %d > 18", index, row, displayWidth(row))
		}
	}
	if !strings.HasSuffix(rows[0], "⤶") {
		t.Fatalf("first row = %q, want the continuation mark", rows[0])
	}
}

func TestWrapLabelledKeepsAFittingLine(t *testing.T) {
	rows := wrappedText(wrapLabelled([]string{"verdict   working"}, 80))
	if len(rows) != 1 || rows[0] != "verdict   working" {
		t.Fatalf("rows = %q, want one unchanged line", rows)
	}
}
