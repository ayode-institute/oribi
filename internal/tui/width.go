// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"strings"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/mattn/go-runewidth"
)

// widthCondition measures printable width with East Asian ambiguity resolved to
// one column and emoji neutral, which is what a terminal does for the fleet's
// own names.
var widthCondition = &runewidth.Condition{EastAsianWidth: false, StrictEmojiNeutral: false}

// stripANSI removes escape sequences so width is measured on what is drawn.
func stripANSI(text string) string {
	var out strings.Builder
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		if runes[i] == 0x1b && i+1 < len(runes) && runes[i+1] == '[' {
			i += 2
			for i < len(runes) && !(runes[i] >= '@' && runes[i] <= '~') {
				i++
			}
			continue
		}
		out.WriteRune(runes[i])
	}
	return out.String()
}

// displayWidth is the number of columns the text occupies.
func displayWidth(text string) int {
	width := 0
	clusters := graphemes.FromString(stripANSI(text))
	for clusters.Next() {
		width += widthCondition.StringWidth(clusters.Value())
	}
	return width
}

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

// wrappedLine is one rendered line of the details pane, with the label of the
// source line it came from, so a change is attributed to a section rather than to
// a screen row.
type wrappedLine struct {
	text  string
	label string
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
	for _, text := range details {
		label := labelOf(text)
		var current strings.Builder
		columns := 0
		clusters := graphemes.FromString(clean(text))
		for clusters.Next() {
			cluster := clusters.Value()
			clusterWidth := displayWidth(cluster)
			if columns+clusterWidth > width && columns > 0 {
				lines = append(lines, wrappedLine{text: current.String(), label: label})
				current.Reset()
				columns = 0
			}
			if clusterWidth > width {
				lines = append(lines, wrappedLine{text: "…", label: label})
				continue
			}
			current.WriteString(cluster)
			columns += clusterWidth
		}
		lines = append(lines, wrappedLine{text: current.String(), label: label})
	}
	return lines
}
