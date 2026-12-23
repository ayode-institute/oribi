// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"strings"
	"testing"
	"time"
)

// The job list's t)ext and g)raphic keys switch the right column between the
// progress text and the selected job's route graphic. The keys act only while
// the job list holds the cursor, and the graphic is shown only there too.
func TestJobListKeysSwitchRightColumnTextAndGraphic(t *testing.T) {
	model := jobModel()
	model.Analyse = func(string) []AnalysisLine {
		return []AnalysisLine{{Text: "PROGRESS TEXT"}}
	}
	calls := 0
	model.GraphFor = func(key string, width int, now time.Time) []AnalysisLine {
		calls++
		return []AnalysisLine{
			{Text: "ROUTE GRAPH  🟩 current · 🟦 visited · ⬜ future"},
			{Text: "🟩 " + key + " → agent-disposition, agent-pr-reviewer"},
		}
	}
	render := func() string {
		return model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	}

	if !strings.Contains(render(), "PROGRESS TEXT") {
		t.Fatal("the default right column does not show the progress text")
	}
	model.key("graphic")
	if !model.Graphic {
		t.Fatal("g did not select graphic mode in the job list")
	}
	out := render()
	if !strings.Contains(out, "ROUTE GRAPH") || !strings.Contains(out, "🟩 job-1") {
		t.Fatalf("graphic mode did not show the route graphic:\n%s", out)
	}
	for index, row := range split(out) {
		if got := displayWidth(row); got != 160 {
			t.Fatalf("graphic row %d is %d columns, want 160: %q", index+1, got, row)
		}
	}
	if strings.Contains(out, "PROGRESS TEXT") {
		t.Fatal("graphic mode still shows the progress text")
	}

	// Moving to another pane puts the selection details back and ignores g/t.
	model.key("tab")
	model.key("text")
	if !model.Graphic {
		t.Fatal("t outside the job list changed the graphic mode")
	}
	if strings.Contains(render(), "ROUTE GRAPH") {
		t.Fatal("the graphic is still shown while the records pane holds the cursor")
	}

	model.key("back-tab")
	model.key("text")
	if model.Graphic {
		t.Fatal("t did not return the job list to text mode")
	}
	if !strings.Contains(render(), "PROGRESS TEXT") {
		t.Fatal("text mode did not restore the progress text")
	}

	// A second job recomputes the graphic for the new selection.
	model.Rows = append(model.Rows, Row{Key: "job-2", Verdict: "working", Idle: "2s", Step: "implemented-1"})
	model.key("graphic")
	render()
	model.key("down")
	out = render()
	if !strings.Contains(out, "🟩 job-2") {
		t.Fatalf("the graphic did not follow the selected job:\n%s", out)
	}
	if calls < 2 {
		t.Fatalf("GraphFor calls = %d, want one per selected job", calls)
	}
}

// A graphic mode with no graph reader states that absence rather than drawing a
// blank right column.
func TestGraphicModeWithoutReaderStatesTheAbsence(t *testing.T) {
	model := jobModel()
	model.Graphic = true
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(rows, "\n")
	if !strings.Contains(joined, "no route graph available for this job") {
		t.Fatalf("graphic mode without a reader = %q", joined)
	}
}

// The route graphic is recomputed with the frame's clock on each second even
// when the registry read has not changed, so an active visit's wall time ticks.
func TestGraphicModeRedrawsActiveWallTimeOnEachSecond(t *testing.T) {
	model := jobModel()
	base := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	calls := 0
	model.GraphFor = func(key string, width int, now time.Time) []AnalysisLine {
		calls++
		return []AnalysisLine{
			{Text: "ROUTE GRAPH"},
			{Text: "🟩 agent-planning x 1. " + formatTestElapsed(now.Sub(base)) + " / " + formatTestElapsed(now.Sub(base))},
		}
	}
	model.Graphic = true
	first := model.Render(160, 30, sampleStats(), &hostSampler{}, base, false)
	if !strings.Contains(first, "agent-planning x 1. 0s / 0s") {
		t.Fatalf("first graphic frame lacks the zero elapsed time:\n%s", first)
	}
	second := model.Render(160, 30, sampleStats(), &hostSampler{}, base.Add(time.Second), false)
	if !strings.Contains(second, "agent-planning x 1. 1s / 1s") {
		t.Fatalf("second graphic frame did not tick to 1s:\n%s", second)
	}
	if calls != 2 {
		t.Fatalf("GraphFor calls = %d, want 2 redraws with distinct clocks", calls)
	}
	// Another frame inside the same second reuses the cached graphic.
	_ = model.Render(160, 30, sampleStats(), &hostSampler{}, base.Add(time.Second+200*time.Millisecond), false)
	if calls != 2 {
		t.Fatalf("GraphFor calls = %d, want the same-second frame cached", calls)
	}
}

func formatTestElapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	hours := total / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60
	switch {
	case hours > 0:
		return itoa(hours) + "h " + itoa(minutes) + "m " + itoa(seconds) + "s"
	case minutes > 0:
		return itoa(minutes) + "m " + itoa(seconds) + "s"
	default:
		return itoa(seconds) + "s"
	}
}

func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}
