// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"strings"

	"github.com/clipperhouse/uax29/v2/graphemes"

	"github.com/ayode-institute/oribi/internal/textwidth"
)

// displayWidth is the number of columns the text occupies.
func displayWidth(text string) int { return textwidth.DisplayWidth(text) }

// padEllipsis pads text to exactly width columns, truncating with an ellipsis
// when it does not fit. A cell is never left short: a short cell would shift
// every column after it.
func padEllipsis(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidth(text) <= width {
		return text + strings.Repeat(" ", width-displayWidth(text))
	}
	if width == 1 {
		return "…"
	}
	var out strings.Builder
	used := 0
	clusters := graphemes.FromString(text)
	for clusters.Next() {
		cluster := clusters.Value()
		clusterWidth := displayWidth(cluster)
		if used+clusterWidth > width-1 {
			break
		}
		out.WriteString(cluster)
		used += clusterWidth
	}
	return out.String() + "…" + strings.Repeat(" ", width-1-used)
}

// line sanitises control characters and fits the result to width.
func line(value string, width int) string {
	return padEllipsis(clean(value), width)
}

// padVisible fits text that already carries style escapes to width without
// sanitising it: clean() would strip the escapes. The text must already be
// sanitised and measured; only the padding is added here.
func padVisible(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if used := displayWidth(text); used < width {
		return text + strings.Repeat(" ", width-used)
	}
	return text
}

// clean replaces control characters, which would otherwise move the cursor.
func clean(value string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, value)
}

// value renders a field that may be absent. An empty field reads "unavailable",
// never as a blank that could be mistaken for a real empty value.
func value(text string) string {
	text = strings.TrimSpace(clean(text))
	if text == "" {
		return "unavailable"
	}
	return text
}

// wrapWords breaks prose at word boundaries, so a description never splits a
// word across two rows. A single word wider than the column is the one exception:
// it is broken by the same cluster rule the record uses rather than truncated.
func wrapWords(text string, width int) []string {
	if width <= 0 {
		return nil
	}
	var lines []string
	var current strings.Builder
	flush := func() {
		if current.Len() > 0 {
			lines = append(lines, current.String())
			current.Reset()
		}
	}
	for _, word := range strings.Fields(text) {
		if displayWidth(word) > width {
			flush()
			for _, row := range wrapLabelled([]string{word}, width) {
				lines = append(lines, row.text)
			}
			continue
		}
		if current.Len() > 0 && displayWidth(current.String())+1+displayWidth(word) > width {
			flush()
		}
		if current.Len() > 0 {
			current.WriteByte(' ')
		}
		current.WriteString(word)
	}
	flush()
	return lines
}

// wrappedLine is one rendered line of the details pane, with the label of the
// source line it came from and the source line itself, so a change is attributed
// to a section rather than to a screen row and a wrapped line can still be read
// as the line it belongs to.
type wrappedLine struct {
	text   string
	label  string
	source string
	// line is the index of the source line this row came from. Rows of one
	// logical line share it; the text cannot be compared instead, because two
	// adjacent lines may be identical (two blank lines, two equal records).
	line int
}

// labelOf is the section a detail line belongs to: its first word. An indented
// line has no label of its own; it is a continuation.
func labelOf(text string) string {
	trimmed := strings.TrimLeft(text, " ")
	if len(trimmed) != len(text) {
		return ""
	}
	if index := strings.IndexAny(trimmed, " \t"); index > 0 {
		return trimmed[:index]
	}
	return trimmed
}

// wrapLabelled breaks detail lines at the pane width, one cluster at a time so a
// wide character is never split, keeping each line's label.
func wrapLabelled(details []string, width int) []wrappedLine {
	if width <= 0 {
		return nil
	}
	var lines []wrappedLine
	for index, text := range details {
		label := labelOf(text)
		var current strings.Builder
		columns := 0
		clusters := graphemes.FromString(clean(text))
		for clusters.Next() {
			cluster := clusters.Value()
			clusterWidth := displayWidth(cluster)
			if columns+clusterWidth > width && columns > 0 {
				lines = append(lines, wrappedLine{text: current.String(), label: label, source: text, line: index})
				current.Reset()
				columns = 0
			}
			if clusterWidth > width {
				lines = append(lines, wrappedLine{text: "…", label: label, source: text, line: index})
				continue
			}
			current.WriteString(cluster)
			columns += clusterWidth
		}
		lines = append(lines, wrappedLine{text: current.String(), label: label, source: text, line: index})
	}
	return lines
}

// padEllipsisTail fits text to exactly width columns, truncating at the HEAD and
// keeping the end. An instance key ends in the issue number, which is what tells
// two leaves apart, so a narrow pane must not hide the tail.
func padEllipsisTail(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidth(text) <= width {
		return text + strings.Repeat(" ", width-displayWidth(text))
	}
	if width == 1 {
		return "…"
	}
	var clusters []string
	iter := graphemes.FromString(text)
	for iter.Next() {
		clusters = append(clusters, iter.Value())
	}
	kept := make([]string, 0, len(clusters))
	used := 0
	for index := len(clusters) - 1; index >= 0; index-- {
		clusterWidth := displayWidth(clusters[index])
		if used+clusterWidth > width-1 {
			break
		}
		kept = append(kept, clusters[index])
		used += clusterWidth
	}
	for left, right := 0, len(kept)-1; left < right; left, right = left+1, right-1 {
		kept[left], kept[right] = kept[right], kept[left]
	}
	return "…" + strings.Join(kept, "") + strings.Repeat(" ", width-1-used)
}

// wrapHard preserves every character: it breaks a line at the column width even
// inside a long token, so a details column shows the complete value rather than
// truncating it. Breaks fall on grapheme clusters, so a combining sequence or an
// emoji is never split between rows.
func wrapHard(text string, width int) []string {
	if width <= 0 {
		return nil
	}
	var out []string
	var current strings.Builder
	used := 0
	clusters := graphemes.FromString(text)
	for clusters.Next() {
		cluster := clusters.Value()
		clusterWidth := displayWidth(cluster)
		if used+clusterWidth > width && current.Len() > 0 {
			out = append(out, current.String())
			current.Reset()
			used = 0
		}
		current.WriteString(cluster)
		used += clusterWidth
	}
	if current.Len() > 0 {
		out = append(out, current.String())
	}
	return out
}
