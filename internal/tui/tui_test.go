// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleStats() hostStats {
	cpu, memory, swap, disk := 42.0, 71.5, 12.0, 2.5
	root, home, tmp := 55.0, 81.0, 95.0
	processes, load := 421, [3]float64{1.2, 1.1, 0.9}
	return hostStats{
		CPU: &cpu, Memory: &memory, Swap: &swap, SwapTotal: 1024, SwapKnown: true,
		Processes: &processes, Load: &load,
		Filesystems: [filesystemMaxRows]*float64{&root, &home, &tmp},
		Disk:        &disk,
	}
}

func testModel() *Model {
	return &Model{
		Root:   "/srv/registry",
		ReadAt: time.Date(2026, 12, 7, 21, 50, 12, 0, time.UTC),
		Rows: []Row{
			{Key: "blesbok-00000002", Verdict: "working", Idle: "5s", Step: "api-checked-1"},
			{Key: "blesbok-00000014", Verdict: "stalled", Idle: "20m0s", Step: "api-checked-2"},
			{Key: "blesbok-00000017", Verdict: "unmeasured", Idle: "-", Step: "-"},
		},
		Records: Record{Whole: []string{"issue     ayode-institute/blesbok#2"}},
	}
}

func split(frame string) []string { return strings.Split(frame, "\r\n") }

// splitPaneCells cuts a rendered row on its pane dividers, accepting both the
// plain separator and the title-bar-styled separator used with colour.
func splitPaneCells(row string, count int) []string {
	for _, separator := range []string{paneDivider(" | ", true), " | "} {
		if strings.Contains(row, separator) {
			return strings.SplitN(row, separator, count)
		}
	}
	return []string{row}
}

// TestTooNarrowPrintsTheNotice pins the exact message the board prints.
func TestTooNarrowPrintsTheNotice(t *testing.T) {
	frame := testModel().Render(142, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.HasPrefix(frame, WidthNotice) {
		t.Fatalf("frame = %q, want the width notice", frame)
	}
	if strings.Contains(frame, "\r\n") {
		t.Fatal("a too-narrow screen renders exactly one line")
	}
}

func TestTooShortPrintsTheHeightNotice(t *testing.T) {
	frame := testModel().Render(160, 13, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.Contains(frame, "requires at least 14 rows") {
		t.Fatalf("frame = %q", frame)
	}
}

// TestHeaderBandLayout pins the nine-row band, the divider column, and what
// occupies each row, which is the whole point of duplicating the board.
func TestHeaderBandLayout(t *testing.T) {
	const width, height = 160, 30
	rows := split(testModel().Render(width, height, sampleStats(), &hostSampler{}, time.Now(), false))
	if len(rows) != height {
		t.Fatalf("rendered %d rows, want %d", len(rows), height)
	}
	if !strings.HasPrefix(rows[0], "ORIBI · root: /srv/registry · read 21:50:12 UTC") {
		t.Errorf("row 1 = %q", rows[0])
	}
	left, center, right := columnWidths(width)
	for index := 1; index < HeaderBandRows; index++ {
		if index == HeaderBandRows-2 {
			// The tab layer is one full-width row, not a three-column band.
			if got := displayWidth(rows[index]); got != width {
				t.Errorf("tab row is %d columns, want %d", got, width)
			}
			continue
		}
		divider := strings.Index(rows[index], " | ")
		if divider < 0 {
			t.Errorf("row %d has no divider: %q", index+1, rows[index])
			continue
		}
		if got := displayWidth(rows[index][:divider]); got != left {
			t.Errorf("row %d left column is %d columns, want %d", index+1, got, left)
		}
		rest := rows[index][divider+3:]
		second := strings.Index(rest, " | ")
		if second < 0 {
			t.Errorf("row %d has no second divider: %q", index+1, rows[index])
			continue
		}
		if got := displayWidth(rest[:second]); got != center {
			t.Errorf("row %d centre column is %d columns, want %d", index+1, got, center)
		}
		if got := displayWidth(rest[second+3:]); got != right {
			t.Errorf("row %d right column is %d columns, want %d", index+1, got, right)
		}
		if got := displayWidth(rows[index]); got != width {
			t.Errorf("row %d is %d columns, want %d", index+1, got, width)
		}
	}
	// Row 2 carries the question tally; the remaining rows above the live tally
	// leave the third column blank.
	for index := 2; index < HeaderBandRows-3; index++ {
		divider := strings.Index(rows[index], " | ")
		rest := rows[index][divider+3:]
		third := rest[strings.Index(rest, " | ")+3:]
		if strings.TrimSpace(third) != "" {
			t.Errorf("row %d third column = %q, want blank", index+1, third)
		}
	}
	tally := rows[HeaderBandRows-3]
	divider := strings.Index(tally, " | ")
	rest := tally[divider+3:]
	third := rest[strings.Index(rest, " | ")+3:]
	if !strings.Contains(third, "live") {
		t.Errorf("row 7 third column = %q, want the live tally", third)
	}
	if !strings.Contains(rows[1], "0q") || !strings.Contains(rows[1], "pending") || !strings.Contains(rows[1], "0 resolved") {
		t.Errorf("row 2 = %q, want the zero question tally", rows[1])
	}
	if !strings.Contains(rows[1], "CPU") || !strings.Contains(rows[1], "/") {
		t.Errorf("row 2 = %q", rows[1])
	}
	if !strings.Contains(rows[4], "Processes 421/1000 (5s)") || !strings.Contains(rows[4], "Disk /64") || !strings.Contains(rows[4], "2.5") {
		t.Errorf("row 5 = %q, want the process chart and the disk queue gauge", rows[4])
	}
	if !strings.Contains(rows[4], "█") || !strings.Contains(rows[4], "░") {
		t.Errorf("row 5 = %q, want a disk queue bar graph", rows[4])
	}
	if !strings.Contains(rows[5], "Load 1.2/1.1/0.9 /") || !strings.Contains(rows[5], "Disk 2.5 avgq (5s)") {
		t.Errorf("row 6 = %q, want the load chart and the disk queue history", rows[5])
	}
	if !strings.Contains(rows[6], "Net KB/s") {
		t.Errorf("row 7 = %q, want the byte-rate band", rows[6])
	}
	if !strings.Contains(rows[7], "Workflows") || !strings.Contains(rows[7], "Escalations") { // plain frame
		t.Errorf("row 8 = %q, want the tab layer", rows[7])
	}
	if !strings.Contains(rows[8], "WORKFLOW") || !strings.Contains(rows[8], "SELECTED DETAILS") || !strings.Contains(rows[8], "SELECTION DETAILS") {
		t.Errorf("row 9 = %q, want the title bar", rows[8])
	}
	// The body starts at row 10 and the legend is the last row.
	if !strings.Contains(rows[9], "x") || !strings.Contains(rows[9], "working") {
		t.Errorf("row 10 = %q, want the first body row", rows[9])
	}
	if !strings.Contains(rows[len(rows)-1], "q quit") {
		t.Errorf("last row = %q, want the legend", rows[len(rows)-1])
	}
}

// TestHeaderBandShowsConfiguredFilesystemPaths pins that one to four configured
// paths replace the fixed gauge list: the first three occupy rows 2-4's centre
// column and the fourth occupies row 7's centre cell; unconfigured slots stay
// blank and never claim a value.
func TestHeaderBandShowsConfiguredFilesystemPaths(t *testing.T) {
	values := []float64{11, 22, 33, 44}
	stats := sampleStats()
	stats.Filesystems = [filesystemMaxRows]*float64{&values[0], &values[1], &values[2], &values[3]}
	model := testModel()
	model.FilesystemPaths = []string{"/srv", "/mnt/data", "/var", "/boot"}
	rows := split(model.Render(160, 30, stats, &hostSampler{}, time.Now(), false))
	for index, want := range map[int]string{1: "/srv", 2: "/mnt/data", 3: "/var", 6: "/boot"} {
		center := splitPaneCells(rows[index], 3)[1]
		if !strings.Contains(center, want) {
			t.Errorf("row %d centre = %q, want %q", index+1, center, want)
		}
	}
	for _, old := range []string{"/home", "/tmp"} {
		if strings.Contains(rows[2], old) || strings.Contains(rows[3], old) {
			t.Errorf("default path %q still rendered: row3=%q row4=%q", old, rows[2], rows[3])
		}
	}

	single := testModel()
	single.FilesystemPaths = []string{"/data"}
	oneStats := sampleStats()
	oneStats.Filesystems = [filesystemMaxRows]*float64{&values[0]}
	rows = split(single.Render(160, 30, oneStats, &hostSampler{}, time.Now(), false))
	if center := splitPaneCells(rows[1], 3)[1]; !strings.Contains(center, "/data") {
		t.Errorf("row 2 centre = %q, want /data", center)
	}
	for _, index := range []int{2, 3, 6} {
		if center := splitPaneCells(rows[index], 3)[1]; strings.TrimSpace(center) != "" {
			t.Errorf("row %d centre = %q, want blank for an unconfigured slot", index+1, center)
		}
	}
}

// TestRowSevenIsTheTitleBar pins that the pane title bar is one black-on-cyan
// band across both panes when colour is on, and plain text when it is off.
func TestRowEightIsTheTitleBar(t *testing.T) {
	const width, height = 160, 30
	const row = 8 // row 9 of the screen
	colour := split(testModel().Render(width, height, sampleStats(), &hostSampler{}, time.Now(), true))
	plain := split(testModel().Render(width, height, sampleStats(), &hostSampler{}, time.Now(), false))

	if !strings.Contains(colour[row], titleBarStyle) {
		t.Fatalf("row 7 is not the title bar style: %q", colour[row])
	}
	if strings.Contains(colour[row], selectStyle) {
		t.Fatalf("the title bar must not use reverse video: %q", colour[row])
	}
	// One style for the whole row: no second colour can split it in half.
	if got := strings.Count(colour[row], "\x1b["); got != 2 {
		t.Fatalf("row 7 carries %d escape sequences, want exactly the open and the reset: %q", got, colour[row])
	}
	if strings.Contains(plain[row], "\x1b[") {
		t.Fatalf("row 7 carries an escape with colour disabled: %q", plain[row])
	}
	if displayWidth(colour[row]) != width || displayWidth(plain[row]) != width {
		t.Fatalf("row 7 width = %d/%d, want %d", displayWidth(colour[row]), displayWidth(plain[row]), width)
	}
	if strings.Contains(colour[row], cyanStyle) {
		t.Fatalf("the title bar must not also be cyan: %q", colour[row])
	}
	// The bar spans both panes: the divider is inside it too, sharing the style.
	if !strings.Contains(colour[row], " | ") {
		t.Fatalf("row 7 has no divider: %q", colour[row])
	}
}

// TestGaugeCarriesTheSharedMarks pins the 80% and 90% scale marks and the
// unavailable placeholder.
func TestGaugeCarriesTheSharedMarks(t *testing.T) {
	if ticks := gaugeTicks(40); len(ticks) != 2 || ticks[0] != 32 || ticks[1] != 36 {
		t.Fatalf("gaugeTicks(40) = %v, want [32 36]", ticks)
	}
	if ticks := gaugeTicks(1); ticks != nil {
		t.Fatalf("a bar too narrow for distinct marks must omit them, got %v", ticks)
	}
	value := 50.0
	rendered := metric("CPU", &value, "", 60)
	if !strings.Contains(rendered, " 50.0% ") || !strings.Contains(rendered, "|") {
		t.Fatalf("metric = %q", rendered)
	}
	if got := metric("CPU", nil, "", 60); !strings.Contains(got, unavailableText) {
		t.Fatalf("unavailable metric = %q", got)
	}
	if got := metric("Swap", nil, "no swap configured", 60); !strings.Contains(got, "no swap configured") {
		t.Fatalf("noted metric = %q", got)
	}
}

// TestDiskQueueGaugeIsABarGraph pins the Disk gauge's bar graph scale: the
// value prints against the fixed 64-request ceiling, the bar fills and marks
// 80%/90%, an over-ceiling queue clips at the top, and no value is unavailable
// rather than zero.
func TestDiskQueueGaugeIsABarGraph(t *testing.T) {
	half := 32.0
	rendered := diskQueueMetric("Disk", &half, 40)
	if !strings.Contains(rendered, "Disk /64") || strings.Contains(rendered, "32.0/64") {
		t.Fatalf("half gauge = %q, want /64 in the label, not inside the bar", rendered)
	}
	if !strings.Contains(rendered, " 32.0") || !strings.Contains(rendered, "█") || !strings.Contains(rendered, "░") {
		t.Fatalf("half gauge = %q, want a scaled bar graph", rendered)
	}
	if !strings.Contains(rendered, "|") {
		t.Fatalf("half gauge = %q, want the 80%%/90%% scale marks", rendered)
	}
	over := 96.0
	rendered = diskQueueMetric("Disk", &over, 40)
	if !strings.Contains(rendered, " 96.0") || strings.Contains(rendered, "96.0/64") {
		t.Fatalf("over-ceiling gauge = %q, want the actual value", rendered)
	}
	_, bar, ok := strings.Cut(rendered, " 96.0")
	if !ok || strings.Contains(bar, "░") || !strings.Contains(bar, "█") {
		t.Fatalf("over-ceiling bar = %q, want a clipped bar", bar)
	}
	zero := 0.0
	rendered = diskQueueMetric("Disk", &zero, 40)
	if !strings.Contains(rendered, "  0.0") || strings.Contains(rendered, "█") {
		t.Fatalf("zero gauge = %q, want an empty bar graph", rendered)
	}
	rendered = diskQueueMetric("Disk", nil, 40)
	if !strings.Contains(rendered, unavailableText) || strings.Contains(rendered, "█") || strings.Contains(rendered, "░") {
		t.Fatalf("unavailable gauge = %q, want no bar graph", rendered)
	}
}

// Every bar graph in a pane shares the same left and right bracket columns, so
// the gauges and history graphs form aligned blocks rather than staggered bars.
func TestHeaderBarGraphEdgesAlign(t *testing.T) {
	for _, width := range []int{160, 243} {
		rows := split(testModel().Render(width, 30, sampleStats(), &hostSampler{}, time.Now(), false))
		left, center, _ := columnWidths(width)
		cells := map[string][]string{"left": {}, "center": {}}
		for index := 1; index <= 5; index++ {
			parts := strings.SplitN(rows[index], " | ", 3)
			if len(parts) != 3 {
				t.Fatalf("width %d row %d = %q, want three columns", width, index+1, rows[index])
			}
			cells["left"] = append(cells["left"], parts[0])
			cells["center"] = append(cells["center"], parts[1])
		}
		for name, wantWidth := range map[string]int{"left": left, "center": center} {
			leftEdge, rightEdge := -1, -1
			longestLabel := 0
			for _, cell := range cells[name] {
				open := strings.Index(cell, "[")
				close := strings.LastIndex(cell, "]")
				if open < 0 || close < 0 {
					t.Fatalf("width %d %s cell = %q, want a bar graph", width, name, cell)
				}
				openColumn := displayWidth(cell[:open])
				closeColumn := displayWidth(cell[:close])
				if label := displayWidth(strings.TrimRight(cell[:open], " ")); label > longestLabel {
					longestLabel = label
				}
				if leftEdge < 0 {
					leftEdge, rightEdge = openColumn, closeColumn
				}
				if openColumn != leftEdge || closeColumn != rightEdge {
					t.Fatalf("width %d %s graph edges [%d,%d] do not align with [%d,%d]", width, name, openColumn, closeColumn, leftEdge, rightEdge)
				}
				if displayWidth(cell) != wantWidth || closeColumn != wantWidth-1 {
					t.Fatalf("width %d %s cell = %q, right edge %d does not match pane width %d", width, name, cell, closeColumn, wantWidth)
				}
			}
			if width == 243 && leftEdge != longestLabel {
				t.Fatalf("width %d %s graphs start at column %d after a %d-column label, want no padding", width, name, leftEdge, longestLabel)
			}
		}
		// The 80% and 90% scale marks occupy the same columns on every gauge in
		// the centre column: filesystem gauges and the Disk queue gauge alike.
		markColumns := ""
		for _, cell := range cells["center"][:4] {
			columns := []string{}
			for index, r := range []rune(cell) {
				if r == '|' {
					columns = append(columns, fmt.Sprint(index))
				}
			}
			join := strings.Join(columns, ",")
			if markColumns == "" {
				markColumns = join
			}
			if join != markColumns {
				t.Fatalf("width %d scale marks at [%s], want [%s] on row %q", width, join, markColumns, cell)
			}
		}
	}
}

// TestHistoryDotsAreGaps pins that a missing sample is a dot, never a value.
func TestHistoryDotsAreGaps(t *testing.T) {
	now := time.Now()
	slot := now.UnixNano() / int64(historyInterval)
	graph := historyGraph([]historySample{{slot: slot, value: 4, valid: true}}, 5, now, 0, historyInterval)
	if !strings.HasSuffix(graph, "█") {
		t.Fatalf("graph = %q, want the newest bucket filled", graph)
	}
	if strings.Count(graph, "·") != 4 {
		t.Fatalf("graph = %q, want four gaps", graph)
	}
}

// TestFixedScaleMeansAValue pins that a chart with a ceiling maps height to a
// value, rather than rescaling to whatever the window happens to contain.
func TestFixedScaleMeansAValue(t *testing.T) {
	now := time.Now()
	slot := now.UnixNano() / int64(historyInterval)
	half := historyGraph([]historySample{{slot: slot, value: 500, valid: true}}, 1, now, 1000, historyInterval)
	if half != "▄" {
		t.Fatalf("500 of a 1000 ceiling = %q, want the middle level", half)
	}
	// The same value with no ceiling fills the bar, which is why a chart that has
	// a natural maximum must state it.
	relative := historyGraph([]historySample{{slot: slot, value: 500, valid: true}}, 1, now, 0, historyInterval)
	if relative != "█" {
		t.Fatalf("window-relative 500 = %q, want the top level", relative)
	}
}

// TestNetDevTotalSumsEveryInterface pins the machine-total byte counter.
func TestNetDevTotalSumsEveryInterface(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev")
	body := "Inter-|   Receive                                                |  Transmit\n" +
		" face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n" +
		"    lo:    1000       5    0    0    0     0          0         0     2000       5    0    0    0     0       0          0\n" +
		"  eth0:    3000       9    0    0    0     0          0         0     4000       9    0    0    0     0       0          0\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	total, ok := readNetDevTotal(path)
	if !ok {
		t.Fatal("readNetDevTotal reported no interfaces")
	}
	if total != 10000 {
		t.Fatalf("total = %d, want rx+tx across both interfaces = 10000", total)
	}
}

// TestNetworkLabelStatesItsScale pins the band's label: the unit, the current
// rate against the ceiling it is drawn on, and its own cadence.
func TestNetworkLabelStatesItsScale(t *testing.T) {
	now := time.Now()
	sampler := &hostSampler{}
	sampler.nets = []historySample{{slot: now.UnixNano() / int64(networkInterval), value: 1234, valid: true}}
	rows := split(testModel().Render(160, 30, sampleStats(), sampler, now, false))
	if !strings.Contains(rows[6], "Net 1234/4000 KB/s (10s)") {
		t.Fatalf("row 7 = %q, want the byte rate with its unit and scale", rows[6])
	}
}

// jobModel is one job: the single line the board shows for it.
func jobModel() *Model {
	return &Model{
		Root:   "/srv/registry",
		ReadAt: time.Date(2026, 12, 8, 0, 3, 15, 0, time.UTC),
		Rows: []Row{{
			Key: "job-1", Verdict: "working", Idle: "1s", Step: "api-checked-2",
		}},
	}
}

// TestBoardShowsOneLinePerJob pins the board: a job is exactly one line, with no
// producer rows beneath it, and the record pane carries what those rows used to
// say.
func TestBoardShowsOneLinePerJob(t *testing.T) {
	model := jobModel()
	model.Rows = append(model.Rows, Row{
		Key: "job-2", Verdict: "succeeded", Idle: "-", Step: "deployed-1-archive",
	})
	model.Records = Record{Whole: []string{
		"verdict   working (verdict-working)",
		"issue     o/p#1",
		"role      implementer",
		"step      step-2",
	}}
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	left := func(row string) string { return strings.SplitN(row, " | ", 2)[0] }
	if !strings.Contains(left(rows[9]), "job-1") {
		t.Fatalf("row 10 = %q, want the first job line", rows[9])
	}
	if !strings.Contains(left(rows[10]), "job-2") {
		t.Fatalf("row 11 = %q, want the second job line", rows[10])
	}
	if !strings.Contains(left(rows[11]), "TOTAL open") {
		t.Fatalf("row 12 = %q, want the open subtotal below the jobs", rows[11])
	}
	for _, removed := range []string{"▾", "▸", "Hartebeest", "Klipspringer", "Blesbok"} {
		if strings.Contains(strings.Join(rows[HeaderBandRows:], "\n"), removed) {
			t.Fatalf("body still carries %q", removed)
		}
	}
	// Every producer's fact the removed lines named is in the record pane.
	pane := strings.Join(rows[9:], "\n")
	for _, want := range []string{"issue     o/p#1", "role      implementer", "step      step-2"} {
		if !strings.Contains(pane, want) {
			t.Errorf("the record pane lost %q", want)
		}
	}
}

// TestJobLineAlignsWithTheColumnHeading pins that the one line per job lines up
// with the ST/workflow heading above it, and that a selected line's brackets take
// the status pad without moving the columns.
func TestJobLineAlignsWithTheColumnHeading(t *testing.T) {
	model := jobModel()
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.HasPrefix(rows[8], "ST  WORKFLOW") {
		t.Fatalf("row 9 = %q, want the status gutter in the heading", rows[8])
	}
	// The selected row opens its bracket in the last status cell: x, two pads,
	// then the bracket where the workflow column starts.
	if !strings.HasPrefix(rows[9], "x  [working") {
		t.Fatalf("row 10 = %q, want the selected job line under the heading", rows[9])
	}
}

// A read that changes a job line does not add a recent-change bold mark.
func TestChangedLineIsNotMarkedBold(t *testing.T) {
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	model := jobModel()
	model.Rows = append(model.Rows, Row{
		Key: "job-2", Verdict: "succeeded", Idle: "-", Step: "deployed-1-archive",
	})
	model.ReadAt, model.RecordAt = base, base
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}
	render()
	model.Selected = 1
	model.Rows[0].Step = "api-checked-1"
	model.ReadAt = base.Add(time.Second)
	rows := render()
	if boldInBody(rows) {
		t.Fatalf("a changed job line was marked bold: %q", rows[9])
	}
}

// TestLogColourFollowsJQ pins the log palette: keys bold blue, strings green,
// numbers and booleans in the default colour, and the pane's absent marker grey
// where jq puts null.
func TestLogColourFollowsJQ(t *testing.T) {
	key := func(text string) string { return jqKey + text + resetStyle }
	str := func(text string) string { return jqString + text + resetStyle }

	got := logColour("00:00:00 liveness thinking verdict=working idleMs=5000 alive=true missing=-")
	want := "00:00:00 " + key("liveness") + " " + str("thinking") + " " +
		key("verdict=") + str("working") + " " + key("idleMs=") + "5000 " +
		key("alive=") + "true " + key("missing=") + jqNull + "-" + resetStyle
	if got != want {
		t.Fatalf("logColour =\n%q\nwant\n%q", got, want)
	}

	// A line without a clock: its first field is the collection, not a value.
	got = logColour("summary turns=1")
	want = key("summary") + " " + key("turns=") + "1"
	if got != want {
		t.Fatalf("logColour = %q, want %q", got, want)
	}

	// The zero-time line is prefixed with blanks, which must survive untouched.
	got = logColour("        session ready")
	want = "        " + key("session") + " " + str("ready")
	if got != want {
		t.Fatalf("logColour = %q, want %q", got, want)
	}
}

// TestLogPaneUsesJQColours pins that the pane applies the palette to a rendered
// row, and that --no-color emits none of it.
func TestLogPaneUsesJQColours(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha"}}
	model.LogNames = []string{"@liveness"}
	model.LogName = "@liveness"
	model.Log = []string{"00:00:05 liveness thinking verdict=working idleMs=5000"}
	render := func(colour bool) string {
		return model.Render(220, 30, sampleStats(), &hostSampler{}, time.Now(), colour)
	}

	coloured := render(true)
	if !strings.Contains(coloured, jqKey+"liveness"+resetStyle) {
		t.Fatal("the collection must be a jq key")
	}
	if !strings.Contains(coloured, jqString+"working"+resetStyle) {
		t.Fatal("a string value must be green")
	}
	if strings.Contains(coloured, jqString+"5000") || strings.Contains(coloured, jqKey+"5000") {
		t.Fatal("a number must stay in the default colour")
	}

	plain := render(false)
	for _, escape := range []string{jqKey, jqString, jqNull} {
		if strings.Contains(plain, escape) {
			t.Fatalf("--no-color must emit no palette, found %q", escape)
		}
	}
}

// TestRecordPaneUsesJQColours pins the records pane's palette: a row's label is
// a key, a plain value is a string, a number stays in the default colour, and a
// wrapped continuation is never repainted as a new label.
func TestRecordPaneUsesJQColours(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{
		"queue     ticket 11 failed",
		"role      agent-delivery",
		"pid       2540103 alive=true",
		"          history-row",
		"lease     " + strings.Repeat("x", 60),
	}}
	render := func(colour bool) string {
		return model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), colour)
	}

	coloured := render(true)
	for _, want := range []string{
		jqKey + "queue" + resetStyle,
		jqString + "ticket" + resetStyle,
		jqKey + "role" + resetStyle,
		jqString + "agent-delivery" + resetStyle,
		jqKey + "alive=" + resetStyle,
	} {
		if !strings.Contains(coloured, want) {
			t.Errorf("record palette lacks %q", want)
		}
	}
	if strings.Contains(coloured, jqString+"11"+resetStyle) || strings.Contains(coloured, jqKey+"11"+resetStyle) {
		t.Error("a number must stay in the default colour")
	}
	// An indented section row has no label: its first token is a value.
	if strings.Contains(coloured, jqKey+"history-row"+resetStyle) {
		t.Error("an indented row repainted its first token as a key")
	}
	if !strings.Contains(coloured, jqString+"history-row"+resetStyle) {
		t.Error("an indented row's first token must be a value")
	}
	// Nor does the continuation of a wrapped value start a new key.
	if strings.Contains(coloured, jqKey+"xxx") {
		t.Error("a wrapped continuation repainted its first token as a key")
	}
	// The cursor is one surface: its row drops the palette and is inverse.
	model.Focus = FocusDetails
	model.DetailCursor = 1
	rows := split(render(true))
	cursorRow := rows[HeaderBandRows+1] // the strip is the pane's first row
	if !strings.Contains(cursorRow, selectStyle) {
		t.Fatalf("cursor row = %q, want the inverse style", cursorRow)
	}
	if strings.Contains(cursorRow, jqKey) || strings.Contains(cursorRow, jqString) {
		t.Fatalf("cursor row = %q, must drop the palette", cursorRow)
	}

	plain := render(false)
	for _, escape := range []string{jqKey, jqString, jqNull} {
		if strings.Contains(plain, escape) {
			t.Fatalf("--no-color must emit no palette, found %q", escape)
		}
	}
}

// TestUnreadableLogLineIsAMessage pins that a row the reader could not decode is
// painted as a warning rather than as a value.
func TestUnreadableLogLineIsAMessage(t *testing.T) {
	got := logLine("@summary unreadable: decode @summary: bad row", 80, true)
	if !strings.HasPrefix(got, yellowStyle) || !strings.HasSuffix(got, resetStyle) {
		t.Fatalf("logLine = %q, want the warning colour", got)
	}
}

// TestLogStripChoosesTheLog pins that the log is chosen on the records pane's
// first row: Left and Right run along it, and the choice is held by name.
func TestLogStripChoosesTheLog(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha", "beta"}}
	model.LogNames = []string{"@interventions", "@liveness", "@provider"}
	model.LogName = "@liveness"
	model.Focus = FocusDetails
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	model.setDetailLineCursor(model.logStripRow())

	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if strip := rowContaining(rows, "[@liveness]"); !strings.Contains(strip, "logs  ") {
		t.Fatalf("strip row = %q, want the log strip", strip)
	}

	model.key("right")
	if got := model.SelectedLog(); got != "@provider" {
		t.Fatalf("log = %q, want @provider", got)
	}
	model.key("left")
	model.key("left")
	if got := model.SelectedLog(); got != "@interventions" {
		t.Fatalf("log = %q, want @interventions", got)
	}
	model.key("left")
	if got := model.SelectedLog(); got != "@interventions" {
		t.Fatalf("log = %q, the first collection is the end of the row", got)
	}

	// Up leaves the strip for the record, and the choice stays with the reader.
	strip := model.logStripRow()
	model.key("up")
	if model.DetailCursor != strip-1 {
		t.Fatalf("cursor = %d, want the record line before the strip", model.DetailCursor)
	}
	model.key("right")
	if got := model.SelectedLog(); got != "@interventions" {
		t.Fatalf("log = %q, the arrows choose only on the strip", got)
	}
	// End brings the cursor back to the strip, where the log is chosen.
	model.key("end")
	if model.DetailCursor != strip {
		t.Fatalf("cursor = %d, want the strip after End", model.DetailCursor)
	}
}

// TestLogStripShowsTheCursor pins that the chosen collection is inverse only while
// the strip holds the cursor, and bracketed either way.
func TestLogStripShowsTheCursor(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha"}}
	model.LogNames = []string{"@liveness", "@provider"}
	model.LogName = "@liveness"
	model.Log = []string{"one"}
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}

	rows := render()
	inverse := 0
	for _, row := range rows[HeaderBandRows:] {
		inverse += strings.Count(row, selectStyle)
	}
	if inverse != 1 {
		t.Fatalf("the job cursor must be the only inverse line, got %d", inverse)
	}

	model.Focus = FocusDetails
	model.setDetailLineCursor(model.logStripRow())
	rows = render()
	var strip string
	for _, row := range rows {
		if strings.Contains(row, "[@liveness]") {
			strip = row
		}
	}
	if !strings.Contains(strip, selectStyle) {
		t.Fatalf("strip = %q, want the cursor on the chosen collection", strip)
	}
	inverse = 0
	for _, row := range rows[HeaderBandRows:] {
		inverse += strings.Count(row, selectStyle)
	}
	if inverse != 1 {
		t.Fatalf("the pane cursor must be the only inverse line, got %d", inverse)
	}
}

// TestLogChoiceIsHeldByName pins that the choice travels with the reader between
// jobs, and falls back only when a leaf does not publish that collection.
func TestLogChoiceIsHeldByName(t *testing.T) {
	model := jobModel()
	model.LogName = "@liveness"

	if model.adoptLogNames([]string{"@interventions", "@liveness", "@tools"}) {
		t.Fatal("a leaf that publishes the chosen log must not change it")
	}
	if got := model.SelectedLog(); got != "@liveness" {
		t.Fatalf("log = %q, want @liveness", got)
	}

	if !model.adoptLogNames([]string{"@interventions", "@tools"}) {
		t.Fatal("a leaf without the chosen log must report the change")
	}
	if got := model.SelectedLog(); got != "@interventions" {
		t.Fatalf("log = %q, want the leaf's first collection", got)
	}

	if !model.adoptLogNames(nil) || model.SelectedLog() != "" {
		t.Fatalf("a leaf publishing nothing must clear the choice, got %q", model.SelectedLog())
	}
}

// TestLogStripWindowsToTheChosenName pins that a strip wider than its pane keeps
// the chosen collection on screen, and still fills the pane exactly.
func TestLogStripWindowsToTheChosenName(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha"}}
	model.LogNames = []string{
		"@interventions", "@liveness", "@pointer", "@provider",
		"@session", "@summary", "@supervision", "@tools",
	}
	model.LogName = "@tools"
	model.Focus = FocusDetails
	model.Render(MinimumWidth, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	model.setDetailLineCursor(model.logStripRow())
	rows := split(model.Render(MinimumWidth, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	strip := rowContaining(rows, "[@tools]")
	if strip == "" {
		t.Fatal("the chosen collection is not on screen")
	}
	parts := strings.SplitN(strip, " | ", 3)
	if len(parts) != 3 {
		t.Fatalf("strip = %q, want the three columns", strip)
	}
	_, want, _ := columnWidths(MinimumWidth)
	if got := displayWidth(parts[1]); got != want {
		t.Fatalf("the strip is %d cells, want the centre's %d", got, want)
	}
}

// TestShiftTabMovesFocusBackwards pins the reverse cycle: forward reaches the
// selection details through the record and the log, and back-tab returns the
// same way it came.
func TestShiftTabMovesFocusBackwards(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha"}}
	model.LogNames = []string{"@liveness"}
	model.LogName = "@liveness"

	model.key("tab")
	if model.Focus != FocusDetails {
		t.Fatalf("focus = %d, want the records pane", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusLogs {
		t.Fatalf("focus = %d, want the log pane", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusSelection {
		t.Fatalf("focus = %d, want the selection details pane", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusLogs {
		t.Fatalf("focus = %d, want the log pane", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusDetails {
		t.Fatalf("focus = %d, want the records pane", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusJobs {
		t.Fatalf("focus = %d, want the job list", model.Focus)
	}
	// From the job list it wraps to the selection details, the last pane in the cycle.
	model.key("back-tab")
	if model.Focus != FocusTabs {
		t.Fatalf("focus = %d, want the tab layer", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusSelection {
		t.Fatalf("focus = %d, want the selection details pane", model.Focus)
	}
}

// TestLogPaneCursorIsALineSelector pins the log's cursor: inverse is drawn on one
// log line while the pane has focus, it moves with the arrows, and the jq colours
// survive the selection rather than cancelling it at the first field.
func TestLogPaneCursorIsALineSelector(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha"}}
	model.LogNames = []string{"@liveness"}
	model.LogName = "@liveness"
	model.Log = []string{
		"00:00:00 liveness thinking verdict=working idleMs=1",
		"00:00:05 liveness thinking verdict=working idleMs=2",
		"00:00:10 liveness thinking verdict=working idleMs=3",
	}
	render := func() []string {
		return split(model.Render(220, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}

	// Unfocused: no line in the log pane is inverse.
	rows := render()
	for _, row := range rows {
		if strings.Contains(row, "idleMs=") && strings.Contains(row, selectStyle) {
			t.Fatalf("row %q: an unfocused log pane must not show a cursor", row)
		}
	}

	model.Focus = FocusLogs
	rows = render()
	cursor := -1
	for index, row := range rows {
		if strings.Contains(row, "idleMs=") && strings.Contains(row, selectStyle) {
			if cursor >= 0 {
				t.Fatal("the log pane must show exactly one cursor line")
			}
			cursor = index
		}
	}
	if cursor < 0 {
		t.Fatal("the focused log pane must show its cursor")
	}
	// Newest first: the cursor starts on the newest row.
	if !strings.Contains(rows[cursor], "00:00:10") {
		t.Fatalf("row %d = %q, want the newest line", cursor+1, rows[cursor])
	}
	// The cursor is one surface: plain inverse across the whole line, with no
	// palette inside it, so the highlight reads as a bar rather than as ragged
	// colours.
	parts := splitPaneCells(rows[cursor], 3)
	if len(parts) != 3 {
		t.Fatalf("row %d = %q, want the three columns", cursor+1, rows[cursor])
	}
	center := parts[1]
	if !strings.HasPrefix(center, selectStyle) || !strings.HasSuffix(center, resetStyle) {
		t.Fatalf("row %d = %q, want the whole line inverse", cursor+1, rows[cursor])
	}
	if count := strings.Count(center, selectStyle); count != 1 {
		t.Fatalf("row %d = %q, want one inverse span, got %d", cursor+1, rows[cursor], count)
	}
	for _, escape := range []string{jqKey, jqString, jqNull} {
		if strings.Contains(center, escape) {
			t.Fatalf("row %d = %q, the cursor must not carry %q", cursor+1, rows[cursor], escape)
		}
	}

	model.key("down")
	rows = render()
	if !strings.Contains(rows[cursor+1], "00:00:05") || !strings.Contains(rows[cursor+1], selectStyle) {
		t.Fatalf("row %d = %q, want the next older line selected", cursor+2, rows[cursor+1])
	}
	if strings.Contains(rows[cursor], selectStyle) {
		t.Fatal("only the cursor line may be inverse")
	}
	// The line it left gets its palette back: the plain inverse is the cursor's, not
	// the row's.
	if !strings.Contains(rows[cursor], jqKey+"liveness"+resetStyle) {
		t.Fatalf("row %d = %q, want the palette back on the unselected line", cursor+1, rows[cursor])
	}

	model.key("up")
	rows = render()
	if !strings.Contains(rows[cursor], "00:00:10") || !strings.Contains(rows[cursor], selectStyle) {
		t.Fatalf("row %d = %q, want the newest line selected again", cursor+1, rows[cursor])
	}
}

// TestReadKeysDecodesEveryBinding pins the decoder against the legend.
//
// A key the handler knows but the decoder never emits is invisible to the user:
// that is how a key stopped working while the legend still advertised it, and no
// test could see it because the tests drove the handler directly.
func TestReadKeysDecodesEveryBinding(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"tab", "\t", "tab"},
		{"shift tab", "\x1b[Z", "back-tab"},
		{"f", "f", "follow"},
		{"F", "F", "follow"},
		{"e", "e", "escalations"},
		{"E", "E", "escalations"},
		{"ctrl-w", "\x17", "ctrl-w"},
		{"ctrl-e", "\x05", "ctrl-e"},
		{"ctrl-l", "\x0c", "ctrl-l"},
		{"ctrl-m modifyOtherKeys", "\x1b[27;5;109~", "ctrl-m"},
		{"ctrl-m csi-u", "\x1b[109;5u", "ctrl-m"},
		{"ctrl-w modifyOtherKeys", "\x1b[27;5;119~", "ctrl-w"},
		{"ctrl-e csi-u", "\x1b[101;5u", "ctrl-e"},
		{"ctrl-l modifyOtherKeys", "\x1b[27;5;108~", "ctrl-l"},
		{"t", "t", "text"},
		{"T", "T", "text"},
		{"g", "g", "graphic"},
		{"G", "G", "graphic"},
		{"a", "a", "answer"},
		{"A", "A", "assistant"},
		{"q", "q", "quit"},
		{"j", "j", "down"},
		{"k", "k", "up"},
		{"r", "r", "remove"},
		{"p", "p", "pause"},
		{"R", "R", "refresh"},
		{"y", "y", "yes"},
		{"n", "n", "no"},
		{"arrow up", "\x1b[A", "up"},
		{"arrow down", "\x1b[B", "down"},
		{"arrow right", "\x1b[C", "right"},
		{"arrow left", "\x1b[D", "left"},
		{"page up", "\x1b[5~", "page-up"},
		{"page down", "\x1b[6~", "page-down"},
		{"home", "\x1b[H", "home"},
		{"end", "\x1b[F", "end"},
		{"home vt", "\x1b[1~", "home"},
		{"end vt", "\x1b[4~", "end"},
		{"enter", "\r", "enter"},
		{"enter line feed", "\n", "enter"},
		{"escape", "\x1b", "escape"},
		{"wheel up", "\x1b[<64;10;10M", "up"},
		{"wheel down", "\x1b[<65;10;10M", "down"},
		{"wheel up x10", "\x1b[M`\x0a\x0a", "up"},
		{"wheel down x10", "\x1b[Ma\x0a\x0a", "down"},
	} {
		keys := make(chan string, 4)
		go readKeys(strings.NewReader(tc.input), keys)
		select {
		case got := <-keys:
			if got != tc.want {
				t.Errorf("%s: decoded %q, want %q", tc.name, got, tc.want)
			}
		case <-time.After(time.Second):
			t.Errorf("%s: produced no key at all", tc.name)
		}
	}
}

// A lone ESC is a key, not the start of an escape sequence that never comes.
// When a byte does follow it, the pair is an escape sequence or an escape plus
// the next key, and the next key is not dropped.
func TestReadKeysEmitsALoneEscape(t *testing.T) {
	keys := make(chan string, 1)
	go readKeys(strings.NewReader("\x1b"), keys)
	select {
	case got := <-keys:
		if got != "escape" {
			t.Fatalf("decoded %q, want escape", got)
		}
	case <-time.After(time.Second):
		t.Fatal("a lone ESC produced no key")
	}
}

func TestReadKeysKeepsTheKeyAfterEscape(t *testing.T) {
	keys := make(chan string, 2)
	go readKeys(strings.NewReader("\x1be"), keys)
	for index, want := range []string{"escape", "escalations"} {
		select {
		case got := <-keys:
			if got != want {
				t.Fatalf("key %d = %q, want %q", index, got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("key %d produced nothing", index)
		}
	}
}

// TestDetailsHeadingMarksAPendingRead pins that a pane showing an older read says
// so, and that the plain heading carries no marker.
func TestDetailsHeadingMarksAPendingRead(t *testing.T) {
	model := jobModel()
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)

	if got := model.detailsHeading(); got != "SELECTED DETAILS" {
		t.Fatalf("heading = %q", got)
	}
	model.RecordPending = true
	model.RecordKey = "job-1" // the selected job's own record, one read behind
	if got := model.detailsHeading(); !strings.HasSuffix(got, "· reading…") {
		t.Fatalf("heading = %q, want the reading marker", got)
	}

	// Text left on screen from another job must not be silently attributed to this
	// one: the heading names whose it is.
	model.RecordKey = "job-0"
	if got := model.detailsHeading(); !strings.Contains(got, "job-0") || !strings.HasSuffix(got, "· reading…") {
		t.Fatalf("heading = %q, want the shown job named", got)
	}
}

// TestCursorFollowsTheFocusedPane pins that exactly one pane shows the cursor, and
// that Tab moves it rather than adding a second one.
func TestCursorFollowsTheFocusedPane(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha", "beta", "gamma"}}
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}
	cursors := func(rows []string) int {
		count := 0
		for _, row := range rows {
			count += strings.Count(row, selectStyle)
		}
		return count
	}

	rows := render()
	if got := cursors(rows); got != 1 {
		t.Fatalf("the job list must show exactly one cursor, got %d", got)
	}
	if !strings.Contains(rows[9], selectStyle) {
		t.Fatalf("row 10 = %q, want the job cursor", rows[9])
	}

	model.key("tab") // move to the records pane; the cursor lands on the log strip
	rows = render()
	if got := cursors(rows); got != 1 {
		t.Fatalf("the pane must take over the cursor, not add a second: got %d", got)
	}
	if !strings.Contains(rows[9], selectStyle) || !strings.Contains(rows[9], "alpha") {
		t.Fatalf("row 10 = %q, want the pane cursor on the first record line", rows[9])
	}

	model.key("down")
	rows = render()
	if !strings.Contains(rows[10], "beta") || !strings.Contains(rows[10], selectStyle) {
		t.Fatalf("row 11 = %q, want the pane cursor on the second record line", rows[10])
	}
	if strings.Contains(rows[9], selectStyle) {
		t.Fatal("only the cursor line may be inverse")
	}

	// Tab cycles jobs → details → logs → selection → tabs → jobs.
	model.key("tab")
	model.key("tab")
	model.key("tab")
	if model.Focus != FocusTabs {
		t.Fatalf("after three tabs the focus is %d, want the tab layer", model.Focus)
	}
	model.key("tab")
	rows = render()
	if model.Focus != FocusJobs {
		t.Fatalf("after a full cycle the focus is %d, want the job list", model.Focus)
	}
	if !strings.Contains(rows[9], selectStyle) {
		t.Fatalf("row 10 = %q, want the job cursor back", rows[9])
	}
}

// TestTabMovesPanesWithoutAlteringTheRows pins the key split: Tab moves between
// the panes, and moving the cursor does not alter the job list.
func TestTabMovesPanesWithoutAlteringTheRows(t *testing.T) {
	model := jobModel()
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	before := model.entries

	focus := model.Focus
	if !model.key("tab") {
		t.Fatal("Tab must not quit")
	}
	if model.Focus == focus {
		t.Fatal("Tab must move between the panes")
	}
	if len(model.entries) != len(before) || model.entries[0].text != before[0].text {
		t.Fatal("moving panes must not alter the rows")
	}
}

// TestPaneShowsTheWholeRecord pins that the one job line shows every producer's
// record: the pane's content is the whole record, and its heading says so.
func TestPaneShowsTheWholeRecord(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{
		"verdict   working (verdict-working)",
		"issue     o/p#1",
		"role      implementer",
		"step      step-2",
	}}
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.Contains(rows[8], "SELECTED DETAILS") {
		t.Fatalf("row 9 heading = %q, want SELECTED DETAILS", rows[8])
	}
	body := strings.Join(rows[9:], "\n")
	for _, want := range []string{"verdict   working", "issue     o/p#1", "role      implementer", "step      step-2"} {
		if !strings.Contains(body, want) {
			t.Errorf("the pane lost %q", want)
		}
	}
}

// boldInBody reports whether any body row (below the header band) carries bold.
func boldInBody(rows []string) bool {
	for _, row := range rows[HeaderBandRows:] {
		if strings.Contains(row, boldStyle) {
			return true
		}
	}
	return false
}

// A changed registry read or record read does not bold lines or sections.
func TestChangesDoNotAddBoldMarks(t *testing.T) {
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	model := jobModel()
	model.Rows = append(model.Rows, Row{
		Key: "job-2", Verdict: "succeeded", Idle: "-", Step: "deployed-1-archive",
	})
	model.ReadAt, model.RecordAt = base, base
	model.Records = Record{Whole: []string{"progress  reasoning=1", "model     a/b"}}
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, base, true))
	}
	render()
	model.Selected = 1
	model.Rows[0].Verdict = "stalled"
	model.Records = Record{Whole: []string{"progress  reasoning=2", "model     a/b"}}
	model.ReadAt = base.Add(time.Second)
	model.RecordAt = base.Add(time.Second)
	rows := render()
	if boldInBody(rows) {
		t.Fatalf("changed row/detail was marked bold:\n%s", strings.Join(rows, "\n"))
	}
}

// TestRightPaneSplitsIntoDetailsAndLog pins the horizontal split: the log strip on
// the records pane's first row, the record under it, and the log in its own pane
// beneath them, newest first.
func TestRightPaneSplitsIntoDetailsAndLog(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha"}}
	model.LogNames = []string{"@liveness", "@provider"}
	model.LogName = "@liveness"
	model.Log = []string{"one", "two", "three"} // oldest first
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))

	strip := rowContaining(rows, "[@liveness]")
	if !strings.Contains(strip, "logs  ") || !strings.Contains(strip, "@provider") {
		t.Fatalf("strip = %q, want the collections", strip)
	}
	if !strings.Contains(strings.Join(rows[8:], "\n"), "alpha") {
		t.Fatal("the record is not on screen")
	}

	heading := -1
	for index, row := range rows {
		if strings.Contains(row, "── logs · @liveness ") {
			heading = index
		}
	}
	if heading < 0 {
		t.Fatal("the log pane has no heading rule")
	}
	// Newest first, like a history: the newest row is the top of the log pane.
	if !strings.Contains(rows[heading+1], "three") {
		t.Fatalf("row %d = %q, want the newest log line first", heading+2, rows[heading+1])
	}
	if !strings.Contains(rows[heading+2], "two") {
		t.Fatalf("row %d = %q, want the next newest beneath it", heading+3, rows[heading+2])
	}
}

// TestRecordsPaneSplitsIntoRecordAndDescription pins the vertical split of the
// records pane: the record keeps the left half, and the right half carries the
// static description of the field the details cursor is on.
func TestRecordsPaneSplitsIntoRecordAndDescription(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{
		"issue     ayode-institute/blesbok#2",
		"verdict   working (progress)",
	}}
	model.Focus = FocusDetails
	model.DetailCursor = 1 // the verdict line
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))

	if !strings.Contains(rows[10], "verdict   working (progress)") {
		t.Fatalf("row 11 = %q, want the verdict on the left", rows[10])
	}
	panel := strings.Join(rows[9:12], "\n")
	if !strings.Contains(panel, "The verdict the writer recorded") {
		t.Fatalf("description column = %q, want the verdict description", panel)
	}
	// Two dividers on the record-pane rows: the pane divider and the one inside it.
	var note strings.Builder
	for index := 9; index < 13; index++ {
		cells := strings.SplitN(rows[index], " | ", 3)
		if len(cells) != 3 {
			t.Fatalf("row %d = %q, want the pane divider and the description divider", index+1, rows[index])
		}
		note.WriteString(cells[2])
		note.WriteByte('\n')
	}
	if strings.Contains(note.String(), "working (progress)") {
		t.Fatalf("the description column repeats a value: %q", note.String())
	}
}

// TestDescriptionFollowsTheDetailsCursor pins that the description column is
// chosen by the selected line's label, not by the record's order or value.
func TestDescriptionFollowsTheDetailsCursor(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{
		"issue     ayode-institute/blesbok#2",
		"verdict   working (progress)",
	}}
	model.Focus = FocusDetails
	render := func() string {
		return model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	}

	model.DetailCursor = 0
	if got := render(); !strings.Contains(got, "canonical owner/repository#number") {
		t.Fatalf("issue description missing: %q", got)
	}
	model.DetailCursor = 1
	got := render()
	if !strings.Contains(got, "The verdict the writer recorded") {
		t.Fatalf("verdict description missing: %q", got)
	}
	if strings.Contains(got, "canonical owner/repository#number") {
		t.Fatal("the previous line's description stayed on screen")
	}
}

// A history row names the MCP servers of its step, and the arrows walk from the
// instance to each server: the log pane follows the choice, so the server's own
// detail can be read in the pane that shows logs.
func TestHistoryRowArrowsReachTheMCPServers(t *testing.T) {
	model := jobModel()
	model.Records = Record{
		Collections: []string{"@state"},
		HistoryLogs: []string{"history/inst-2.log"},
		History: []HistoryEntry{
			{Step: "pull-request-2", Agent: "deliverer", Instance: "inst-2"},
			{Step: "implemented-2", Agent: "implementer", Instance: "inst-1"},
		},
		Whole: []string{
			"history   2 instance(s), newest first",
			"          pull-request-2  deliverer    stopped shutdown  mcp  api-check  infra",
			"          implemented-2   implementer  stopped shutdown",
		},
	}
	model.Focus = FocusDetails
	// The details are built when the pane renders; the cursor lands on the row
	// after that, as a reader's would.
	model.Render(160, 40, sampleStats(), &hostSampler{}, time.Now(), false)
	model.DetailCursor = 1

	// The row names the servers.
	if got := model.selectedHistoryServers(); len(got) != 2 || got[0] != "api-check" {
		t.Fatalf("servers = %v", got)
	}

	// Right walks to the first server, then the second.
	if !model.key("right") {
		t.Fatal("right was not handled")
	}
	if model.LogName != "mcp/inst-2/api-check" {
		t.Fatalf("first node = %q", model.LogName)
	}
	model.key("right")
	if model.LogName != "mcp/inst-2/infra" {
		t.Fatalf("second node = %q", model.LogName)
	}
	// Left walks back to the instance, which is the history log.
	model.key("left")
	model.key("left")
	if model.LogName != "history/inst-2.log" {
		t.Fatalf("back at the instance = %q", model.LogName)
	}
}

// The arrows act on the history row while the cursor is on it: the row is the
// instance, then each MCP server it names, and the log pane follows the choice.
// The strip stays the leaf's collections; the selection lives in the history
// list, where the reader is.
func TestHistoryRowArrowsAreTheSelection(t *testing.T) {
	model := jobModel()
	model.Records = Record{
		Collections: []string{"@interventions", "@state"},
		HistoryLogs: []string{"history/inst-2.log"},
		History: []HistoryEntry{
			{Step: "feature-reviewed-2", Agent: "reviewer", Instance: "inst-2"},
		},
		Whole: []string{
			"history   2 instance(s), newest first",
			"          feature-reviewed-2  reviewer  stopped shutdown  mcp  api-check  infra",
		},
	}
	model.LogNames = model.Records.Collections
	model.LogName = model.LogNames[0]
	model.Focus = FocusDetails
	model.Render(160, 40, sampleStats(), &hostSampler{}, time.Now(), false)
	model.DetailCursor = 1

	// The cursor on the row chooses its own log first, as before.
	if !model.adoptHistoryLog() || model.LogName != "history/inst-2.log" {
		t.Fatalf("the instance node = %q", model.LogName)
	}
	// Right walks to the servers; the strip is not where the choice is made.
	model.key("right")
	if model.LogName != "mcp/inst-2/api-check" {
		t.Fatalf("first server = %q", model.LogName)
	}
	model.key("right")
	if model.LogName != "mcp/inst-2/infra" {
		t.Fatalf("second server = %q", model.LogName)
	}
	model.key("left")
	model.key("left")
	if model.LogName != "history/inst-2.log" {
		t.Fatalf("back at the instance = %q", model.LogName)
	}
	// The strip still lists only the leaf's collections.
	if strip := model.logStrip(120, false); strings.Contains(strip, "mcp/") || strings.Contains(strip, "history/") {
		t.Fatalf("the strip gained a row node: %q", strip)
	}
}

// TestDescriptionColumnNamesTheStripAndUnknownLines pins the two non-field
// cases: the strip has its own gloss, and a label the reader does not know is
// reported as having no description rather than guessed at.
func TestDescriptionColumnNamesTheStripAndUnknownLines(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{
		"mystery   value",
		"history   2 instance(s), newest first",
		"          plan  agent",
	}}
	model.Focus = FocusDetails
	render := func() string {
		return model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	}

	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	model.DetailCursor = model.logStripRow()
	if got := render(); !strings.Contains(got, "The leaf's collections.") {
		t.Fatalf("strip description missing: %q", got)
	}
	model.DetailCursor = 0
	if got := render(); !strings.Contains(got, "No description is recorded") {
		t.Fatalf("unknown label was given a description: %q", got)
	}
	// An indented continuation keeps the description of the section it continues.
	model.DetailCursor = 2
	if got := render(); !strings.Contains(got, "The instances that have worked this") {
		t.Fatalf("continuation description missing: %q", got)
	}
}

// TestDescriptionWrapsAtWordBoundaries pins that prose in the description column
// keeps its words whole.
func TestDescriptionWrapsAtWordBoundaries(t *testing.T) {
	const width = 38
	text := "The newest @state row: its run, the states it moved between."
	lines := wrapWords(text, width)
	for _, line := range lines {
		if got := displayWidth(line); got > width {
			t.Fatalf("line %q is %d columns, want at most %d", line, got, width)
		}
	}
	if got := strings.Join(lines, " "); got != text {
		t.Fatalf("wrapWords = %q, want the words whole", got)
	}
}

// TestDescriptionShowsARolesPurpose pins the role line: below the field's own
// gloss, the description column carries the purpose the agents configuration
// records for the role named on the line.
func TestDescriptionShowsARolesPurpose(t *testing.T) {
	model := jobModel()
	model.Records = Record{
		Whole:            []string{"role      plan-reviewer", "step      plan-reviewed-2"},
		RoleDescriptions: map[string]string{"plan-reviewer": "Judges whether one plan is feasible, bounded and decidable."},
	}
	model.Focus = FocusDetails
	model.DetailCursor = 0 // the role line
	got := model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.Contains(got, "The agent role the Klipspringer") {
		t.Fatalf("role gloss missing: %q", got)
	}
	if !strings.Contains(got, "Judges whether one plan is feasible") {
		t.Fatalf("role purpose missing: %q", got)
	}
}

// TestDescriptionShowsTheRolesPurposeForAHistorySpan pins the history rows: a
// span names the agent that served it, and the purpose of that agent follows the
// section's own gloss. The span's header names no agent, so it carries none.
func TestDescriptionShowsTheRolesPurposeForAHistorySpan(t *testing.T) {
	model := jobModel()
	model.Records = Record{
		Whole: []string{
			"history   1 instance(s), newest first",
			"          plan-reviewed-2  plan-reviewer  running",
		},
		History:          []HistoryEntry{{Step: "plan-reviewed-2", Agent: "plan-reviewer", Instance: "151234s027049Z-1915328-plan-reviewer"}},
		RoleDescriptions: map[string]string{"plan-reviewer": "Judges whether one plan is feasible."},
	}
	model.Focus = FocusDetails
	render := func() string {
		return model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	}

	model.DetailCursor = 0 // the history header
	if got := render(); strings.Contains(got, "Judges whether one plan is feasible.") {
		t.Fatal("the history header was given a role purpose it does not name")
	}
	model.DetailCursor = 1 // the span
	got := render()
	if !strings.Contains(got, "The instances that have worked this") {
		t.Fatalf("history gloss missing: %q", got)
	}
	if !strings.Contains(got, "Judges whether one plan is feasible.") {
		t.Fatalf("history span purpose missing: %q", got)
	}
}

// A span wider than the column wraps; the purpose belongs to the span, so a
// cursor on a wrapped fragment must still find the agent the source line names.
func TestDescriptionReadsTheRolesPurposeThroughAWrappedSpan(t *testing.T) {
	model := jobModel()
	model.Records = Record{
		Whole: []string{
			"history   1 instance(s), newest first",
			"          planned-2  planner  150840s460853Z-1912418-planner  stopped shutdown wall=9m48s",
		},
		RoleDescriptions: map[string]string{"planner": "Produces the reviewable plan for exactly one issue."},
	}
	model.Focus = FocusDetails
	model.DetailCursor = 3 // the second fragment of the wrapped span
	got := model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.Contains(got, "Produces the reviewable plan for") {
		t.Fatalf("wrapped span purpose missing: %q", got)
	}
}

// TestLogHeadingIsAPaneTitleBar pins the log pane's heading in the same band as
// the top headings: black on cyan, the full width of the pane, so the right side
// reads as two panes rather than one long list.
func TestLogHeadingIsAPaneTitleBar(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha"}}
	model.LogNames = []string{"@liveness"}
	model.LogName = "@liveness"
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))

	var heading string
	for _, row := range rows {
		if strings.Contains(row, "logs · @liveness") {
			heading = row
		}
	}
	if heading == "" {
		t.Fatal("the log pane has no heading")
	}
	parts := splitPaneCells(heading, 3)
	if len(parts) != 3 {
		t.Fatalf("heading = %q, want the three columns", heading)
	}
	center := parts[1]
	if !strings.HasPrefix(center, titleBarStyle) || !strings.HasSuffix(center, resetStyle) {
		t.Fatalf("heading = %q, want the black-on-cyan band", center)
	}
	plain := strings.TrimSuffix(strings.TrimPrefix(center, titleBarStyle), resetStyle)
	_, want, _ := columnWidths(160)
	if got := displayWidth(plain); got != want {
		t.Fatalf("the title bar is %d cells, want the centre column's %d", got, want)
	}
}

// TestLogPaneSurvivesTheMinimumHeight pins that the split does not consume the
// record pane at the smallest supported screen: the strip, a record line, the log
// heading and a log line all fit.
func TestLogPaneSurvivesTheMinimumHeight(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha"}}
	model.LogNames = []string{"@liveness"}
	model.LogName = "@liveness"
	model.Log = []string{"one"}
	rows := split(model.Render(160, MinimumHeight, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(rows, "\n")
	if !strings.Contains(joined, "[@liveness]") {
		t.Fatal("the log strip must still render at the minimum height")
	}
	if !strings.Contains(joined, "alpha") {
		t.Fatal("the record pane must keep at least one row at the minimum height")
	}
	if !strings.Contains(joined, "── logs · @liveness ") || !strings.Contains(joined, "one") {
		t.Fatal("the log pane must keep its heading and a line at the minimum height")
	}
}

// TestLogPaneSaysWhenACollectionIsEmpty pins that an empty answer is reported as
// empty: a loaded log with no rows must not look like a read in flight.
func TestLogPaneSaysWhenACollectionIsEmpty(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha"}}
	model.LogNames = []string{"@interventions"}
	model.LogName = "@interventions"
	model.Log = nil
	model.LogPending = false
	joined := model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.Contains(joined, "(no rows)") {
		t.Fatal("an empty collection must say so")
	}

	model.LogPending = true
	joined = model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if strings.Contains(joined, "(no rows)") {
		t.Fatal("a read in flight must not be reported as an empty collection")
	}
}

func TestColumnsFitThePane(t *testing.T) {
	row := Row{Key: "example-project-00004979", Verdict: "unmeasured", Idle: "20m0s", Step: "api-checked-1"}
	rendered := columns(row, 70, time.Now())
	if got := displayWidth(rendered); got != 70 {
		t.Fatalf("columns width = %d, want 70 (%q)", got, rendered)
	}
	if !strings.Contains(rendered, "unmeasured") {
		t.Fatalf("columns = %q", rendered)
	}
}

// A suspended route is parked, not live: the header tally counts it apart and
// the job list colours it with its own style.
func TestFinishedRoutesAreCountedApartFromLive(t *testing.T) {
	model := jobModel()
	model.Rows = append(model.Rows,
		Row{Key: "parked-00000001", Verdict: "suspended", Idle: "-", Step: "plan-reviewed-2"},
		Row{Key: "done-00000001", Verdict: "succeeded", Idle: "-", Step: "deployed-1"})
	tally := model.tally()
	for _, want := range []string{"1 live", "1 succeeded", "1 suspended"} {
		if !strings.Contains(tally, want) {
			t.Fatalf("tally = %q, want %q", tally, want)
		}
	}
	if verdictStyle("suspended") != yellowStyle || verdictStyle("succeeded") != yellowStyle {
		t.Fatal("the finished statuses do not carry their specified colours")
	}
}

// The ST letter is one value per row, chosen in a fixed precedence: queued,
// suspended, terminal, authoring, holding, executing, unknown.
func TestWorkflowLetterPrecedence(t *testing.T) {
	for _, tc := range []struct {
		row  Row
		want string
	}{
		{Row{Verdict: "queued"}, "q"},
		{Row{QueueStatus: "queued", Kind: "author"}, "q"},
		{Row{WorkflowStatus: "suspended", SuspensionReason: "question"}, "sq"},
		{Row{WorkflowStatus: "suspended", SuspensionReason: "failure"}, "sf"},
		{Row{WorkflowStatus: "suspended", SuspensionReason: "lease"}, "sl"},
		{Row{WorkflowStatus: "suspended", SuspensionReason: "decision"}, "sd"},
		{Row{WorkflowStatus: "suspended", SuspensionReason: "dependency"}, "se"},
		{Row{WorkflowStatus: "suspended", StateKind: "holding"}, "s"},
		{Row{QueueStatus: "suspended", Kind: "author", SuspensionReason: "question"}, "sq"},
		{Row{QueueStatus: "suspended", Kind: "author"}, "s"},
		{Row{WorkflowStatus: "terminal", Outcome: "delivered"}, "t"},
		{Row{WorkflowStatus: "terminal", Outcome: "superseded"}, "t"},
		{Row{WorkflowStatus: "running", Verdict: "working", ControlState: "pause-requested"}, "pr"},
		{Row{WorkflowStatus: "running", Verdict: "working", ControlState: "pause-effective"}, "p"},
		{Row{WorkflowStatus: "running", Verdict: "stalled", ControlState: "pause-effective"}, "p"},
		{Row{WorkflowStatus: "running", Verdict: "working", ControlState: "resume-requested"}, "rr"},
		{Row{WorkflowStatus: "running", Verdict: "working", ControlState: "running", StateKind: "work"}, "x"},
		{Row{Verdict: "working", ControlState: "pause-requested"}, "pr"},
		{Row{Verdict: "working", ControlState: "pause-effective"}, "p"},
		{Row{Verdict: "working", ControlState: "resume-requested"}, "rr"},
		{Row{WorkflowStatus: "suspended", SuspensionReason: "question", ControlState: "pause-effective"}, "sq"},
		{Row{WorkflowStatus: "terminal", Outcome: "delivered", ControlState: "pause-effective"}, "t"},
		{Row{WorkflowStatus: "running", Verdict: "dead", ControlState: "pause-effective"}, "?"},
		{Row{WorkflowStatus: "running", Verdict: "working", Kind: "author"}, "r"},
		{Row{WorkflowStatus: "running", Verdict: "working", StateKind: "holding"}, "h"},
		{Row{WorkflowStatus: "running", Verdict: "working", StateKind: "work"}, "x"},
		{Row{WorkflowStatus: "running", Kind: "author"}, "r"},
		{Row{WorkflowStatus: "running", StateKind: "holding"}, "h"},
		{Row{WorkflowStatus: "running", StateKind: "work"}, "x"},
		{Row{WorkflowStatus: "running", Verdict: "dead", StateKind: "work"}, "?"},
		{Row{WorkflowStatus: "running", Verdict: "stalled", StateKind: "work"}, "?"},
		{Row{WorkflowStatus: "running", Verdict: "unmeasured", Kind: "author"}, "?"},
		{Row{WorkflowStatus: "running", Verdict: "dead", StateKind: "holding"}, "?"},
		{Row{Verdict: "working"}, "x"},
		{Row{Verdict: "dead"}, "?"},
		{Row{Verdict: "succeeded"}, "t"},
		{Row{Verdict: "closed"}, "t"},
		{Row{Verdict: "unmeasured"}, "?"},
	} {
		if got, _ := workflowLetter(tc.row); got != tc.want {
			t.Fatalf("workflowLetter(%+v) = %q, want %q", tc.row, got, tc.want)
		}
	}
}

// Active Sassaby @control states use the pause/resume codes in the warning
// tone, while running or an absent row keeps the ordinary execution code.
func TestControlLetterCodesAndTone(t *testing.T) {
	for state, code := range map[string]string{
		"pause-requested":  "pr",
		"pause-effective":  "p",
		"resume-requested": "rr",
	} {
		letter, tone := workflowLetter(Row{WorkflowStatus: "running", Verdict: "working", StateKind: "work", ControlState: state})
		if letter != code || tone != yellowStyle {
			t.Fatalf("workflowLetter(control=%s) = %q/%q, want %q/%q", state, letter, tone, code, yellowStyle)
		}
		author, _ := workflowLetter(Row{WorkflowStatus: "running", Verdict: "working", Kind: "author", ControlState: state})
		if author != code {
			t.Fatalf("authoring control=%s letter = %q, want %q", state, author, code)
		}
	}
	letter, tone := workflowLetter(Row{WorkflowStatus: "running", Verdict: "working", StateKind: "work", ControlState: "running"})
	if letter != "x" || tone == yellowStyle {
		t.Fatalf("running control letter = %q/%q, want x without the warning tone", letter, tone)
	}
}

// A stale running workflow record does not show as executing when the liveness
// verdict says the task is not working; its status cell keeps the verdict tone.
func TestStaleRunningWorkflowDoesNotClaimExecuting(t *testing.T) {
	for verdict, tone := range map[string]string{
		"dead":       redStyle,
		"failed":     redStyle,
		"stalled":    yellowStyle,
		"suspended":  yellowStyle,
		"unmeasured": cyanStyle,
	} {
		for _, row := range []Row{
			{WorkflowStatus: "running", StateKind: "work", Verdict: verdict},
			{WorkflowStatus: "running", StateKind: "holding", Verdict: verdict},
			{WorkflowStatus: "running", Kind: "author", Verdict: verdict},
		} {
			letter, gotTone := workflowLetter(row)
			if letter != "?" || gotTone != tone {
				t.Fatalf("workflowLetter(%+v) = %q/%q, want ?/%q", row, letter, gotTone, tone)
			}
		}
	}
}

// A lease-pending route is working, not parked: it stays in the live tally and
// its status is labelled in the prose form the writer's vocabulary does not use.
func TestLeasePendingIsLiveAndLabelled(t *testing.T) {
	model := jobModel()
	model.Rows = append(model.Rows,
		Row{Key: "lease-00000001", Verdict: "lease-pending", Idle: "-", Step: "waiting-1"})
	tally := model.tally()
	for _, want := range []string{"2 live", "1 lease pending"} {
		if !strings.Contains(tally, want) {
			t.Fatalf("tally = %q, want %q", tally, want)
		}
	}
	if verdictLabel("lease-pending") != "lease pending" {
		t.Fatalf("label = %q", verdictLabel("lease-pending"))
	}
	if verdictStyle("lease-pending") != cyanStyle {
		t.Fatal("a pending lease must read as informational, not as a fault")
	}
	if letter, _ := workflowLetter(Row{Verdict: "lease-pending"}); letter != "sl" {
		t.Fatalf("lease-pending letter = %q, want sl", letter)
	}
	if rendered := columns(Row{Key: "lease-00000001", Verdict: "lease-pending", Idle: "-", Step: "waiting-1"}, 120, time.Now()); !strings.Contains(rendered, "lease pending") {
		t.Fatalf("columns = %q", rendered)
	}
}

// detailRecordCell is the record half of one details-pane row: the cell between
// the pane divider and the description divider.
func detailRecordCell(t *testing.T, row string) string {
	t.Helper()
	parts := strings.SplitN(row, " | ", 2)
	if len(parts) != 2 {
		t.Fatalf("row has no pane divider: %q", row)
	}
	halves := strings.SplitN(parts[1], " | ", 2)
	if len(halves) != 2 {
		t.Fatalf("row has no record divider: %q", row)
	}
	return halves[0]
}

// The scrollbar is the record column's last cell, and only a record taller than
// the pane has one. Its thumb maps the visible window.
func TestScrollbarAppearsOnlyWhenTheRecordOverflows(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"short"}}
	model.Focus = FocusDetails
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	}
	rows := render()
	if cell := detailRecordCell(t, rows[9]); strings.HasSuffix(cell, "█") || strings.HasSuffix(cell, "│") {
		t.Fatalf("a short record drew a scrollbar: %q", cell)
	}

	model.Records = Record{Whole: make([]string, 40)}
	rows = render()
	if cell := detailRecordCell(t, rows[9]); !strings.HasSuffix(cell, "█") {
		t.Fatalf("the first record row = %q, want the thumb at the top", cell)
	}
	if cell := detailRecordCell(t, rows[9+model.paneRows-1]); !strings.HasSuffix(cell, "│") {
		t.Fatalf("the last record row = %q, want the track while the window is at the top", cell)
	}

	model.key("end")
	rows = render()
	if cell := detailRecordCell(t, rows[9+model.paneRows-1]); !strings.HasSuffix(cell, "█") {
		t.Fatalf("after End the last record row = %q, want the thumb", cell)
	}
}

// Page Up and Page Down move one visible page, and the pane reaches both ends of
// the wrapped record.
func TestDetailPagingAndBoundaries(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: make([]string, 40)}
	model.Focus = FocusDetails
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	}
	render()
	page := model.paneRows
	if page < 2 {
		t.Fatalf("pane rows = %d", page)
	}
	model.key("page-down")
	if model.DetailCursor != page {
		t.Fatalf("cursor = %d, want one page (%d)", model.DetailCursor, page)
	}
	model.key("page-down")
	if model.DetailCursor != 2*page {
		t.Fatalf("cursor = %d, want two pages (%d)", model.DetailCursor, 2*page)
	}
	model.key("end")
	if model.DetailCursor != model.detailLines-1 {
		t.Fatalf("cursor = %d, want the last wrapped line (%d)", model.DetailCursor, model.detailLines-1)
	}
	if model.DetailOffset != model.detailLines-page {
		t.Fatalf("offset = %d, want the last page (%d)", model.DetailOffset, model.detailLines-page)
	}
	model.key("down")
	if model.DetailCursor != model.detailLines-1 {
		t.Fatal("down past the last line moved the cursor")
	}
	model.key("home")
	if model.DetailCursor != 0 || model.DetailOffset != 0 {
		t.Fatalf("home = cursor %d offset %d, want the top", model.DetailCursor, model.DetailOffset)
	}
	model.key("up")
	if model.DetailCursor != 0 {
		t.Fatal("up past the first line moved the cursor")
	}
}

func TestScrollThumbMapsTheWindow(t *testing.T) {
	if start, size := scrollThumb(10, 20, 0); start != 0 || size != 5 {
		t.Fatalf("top thumb = %d,%d", start, size)
	}
	if start, size := scrollThumb(10, 20, 10); start != 5 || size != 5 {
		t.Fatalf("bottom thumb = %d,%d", start, size)
	}
	if start, size := scrollThumb(10, 5, 0); start != 0 || size != 0 {
		t.Fatalf("a record that fits has a thumb: %d,%d", start, size)
	}
	if start, size := scrollThumb(12, 40, 28); start+size != 12 {
		t.Fatalf("the last page's thumb ends at %d, want 12", start+size)
	}
}

// The history's columns are padded, so the gap between a step and a short agent
// name is wider than the two spaces the writer placed there. The role is still
// the row's second field.
func TestDescriptionReadsAPaddedHistorySpan(t *testing.T) {
	model := &Model{DetailCursor: 2}
	details := []wrappedLine{
		{label: "history", source: "history   2 instance(s), newest first"},
		{source: "          feature-reviewed-3  reviewer  stopped shutdown wall=23m25s"},
		{source: "          planned-1           planner   stopped shutdown wall= 3m11s"},
	}
	if got := model.selectedRole(details, "history"); got != "planner" {
		t.Fatalf("selectedRole = %q, want the padded row's agent", got)
	}
}

// A suspended job is parked until the operator acts, so the pane says why it is
// suspended whichever line the cursor is on: here the leaf line, not the verdict.
func TestDescriptionExplainsWhyASuspendedJobIsParked(t *testing.T) {
	model := jobModel()
	model.Records = Record{
		Whole: []string{
			"verdict   suspended (reply refused: the reply contains no JSON object)",
			"leaf      proj/00/00/00/01/proj-00000001",
		},
		Suspension: "Run run-1 stopped at fixing-4 (fixer) after 3m49s: reply refused: the reply contains no JSON object.",
	}
	model.Focus = FocusDetails
	model.DetailCursor = 2 // the leaf line
	got := model.Render(200, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.Contains(got, "Why this job is suspended") || !strings.Contains(got, "fixing-4") {
		t.Fatalf("suspension reason missing: %q", got)
	}
	model.Records.Suspension = ""
	if strings.Contains(model.Render(200, 30, sampleStats(), &hostSampler{}, time.Now(), false), "Why this job is suspended") {
		t.Fatal("a running job must not carry a suspension reason")
	}
}

// A markdown log is a report, not a history. It reads from the top: the header
// first, then the body, and the cursor starts on the header.
func TestMarkdownLogDrawsTopDown(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha"}}
	model.LogNames = []string{"history/20261208T000303Z-1-archivist.md"}
	model.LogName = "history/20261208T000303Z-1-archivist.md"
	model.Log = []string{"===== header =====", "# Archive record", "finding F2 remains open"}
	render := func(colour bool) []string {
		return split(model.Render(220, 30, sampleStats(), &hostSampler{}, time.Now(), colour))
	}
	rows := render(false)
	heading := -1
	for index, row := range rows {
		if strings.Contains(row, "── logs · history/20261208T000303Z-1-archivist.md ") {
			heading = index
		}
	}
	if heading < 0 {
		t.Fatal("the report heading is missing")
	}
	if !strings.Contains(rows[heading+1], "===== header =====") {
		t.Fatalf("row %d = %q, want the header at the top", heading+2, rows[heading+1])
	}
	if !strings.Contains(rows[heading+2], "# Archive record") {
		t.Fatalf("row %d = %q, want the report body beneath it", heading+3, rows[heading+2])
	}
	model.Focus = FocusLogs
	rows = render(true)
	cursor := -1
	for index, row := range rows {
		if strings.Contains(row, selectStyle) && strings.Contains(row, "===== header =====") {
			cursor = index
		}
	}
	if cursor < 0 {
		t.Fatal("the report cursor must start on the header")
	}
}

// Selecting a history row is selecting that instance's log. The header names
// no instance, so it leaves the current log alone.
func TestSelectingAHistoryRowChoosesItsLog(t *testing.T) {
	model := jobModel()
	instance := "202309s795644Z-2639607-fixer"
	model.Records = Record{
		Whole: []string{
			"history   1 instance(s), newest first",
			"          fixing-6  fixer  stopped shutdown wall= 9m33s",
		},
		HistoryLogs: []string{"history/" + instance + ".log"},
		History:     []HistoryEntry{{Step: "fixing-6", Agent: "fixer", Instance: instance}},
	}
	model.LogNames = []string{"@interventions"}
	model.LogName = "@interventions"
	model.DetailCursor = 1
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !model.adoptHistoryLog() {
		t.Fatal("selecting the history row did not select its log")
	}
	if model.LogName != "history/"+instance+".log" {
		t.Fatalf("LogName = %q", model.LogName)
	}
	// The header has no instance: keep the reader's current choice.
	model.LogName = "@interventions"
	model.DetailCursor = 0
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if model.adoptHistoryLog() || model.LogName != "@interventions" {
		t.Fatalf("the header changed the log to %q", model.LogName)
	}
}

// The metric block is a table: every value ends at the same cell, and the
// counts use the units the right pane states.
func TestHistoryStatBlockAlignsValues(t *testing.T) {
	cost := 12.34
	start := time.Date(2026, 12, 8, 12, 34, 56, 0, time.UTC)
	stat := HistoryStat{
		Start: start, End: start.Add(12*time.Hour + 34*time.Minute + 12*time.Second),
		Wall: 12*time.Hour + 34*time.Minute + 12*time.Second, CostUSD: &cost, CostEstimated: true,
		InputTokens: 1000, CachedTokens: 10, OutputTokens: 0, ReasoningTokens: 1234567, ToolCalls: 15,
	}
	lines := historyStatLines(stat, 70, time.Now())
	want := []string{
		"Start time:", "End time:", "Wall time:", "Cost:", "Input tokens:",
		"Cached tokens:", "Cache rate:", "Output tokens:", "Reasoning tokens:", "Tool calls:",
	}
	if len(lines) != len(want) {
		t.Fatalf("lines = %d, want %d: %q", len(lines), len(want), lines)
	}
	for index, line := range lines {
		if !strings.Contains(line, want[index]) {
			t.Fatalf("line %d = %q, want label %q", index, line, want[index])
		}
		if displayWidth(line) != 38 {
			t.Fatalf("line %d = %q, width %d, want the 36-column table", index, line, displayWidth(line))
		}
	}
	for index, suffix := range map[int]string{
		0: "20261208T12:34:56Z", 1: "20261209T01:09:08Z", 2: "12h 34m 12s",
		3: "$12.34 * estimated", 4: "1,000", 5: "10", 6: "1%", 7: "0", 8: "1,234,567", 9: "15",
	} {
		if !strings.HasSuffix(lines[index], suffix) {
			t.Fatalf("line %d = %q, want suffix %q", index, lines[index], suffix)
		}
	}
}

// A fully recorded provider cost carries no estimate marker.
func TestHistoryStatRecordedCostHasNoMarker(t *testing.T) {
	cost := 12.34
	lines := historyStatLines(HistoryStat{CostUSD: &cost, CostEstimated: false}, 70, time.Now())
	if !strings.HasSuffix(lines[3], "$12.34") || strings.Contains(lines[3], "estimated") {
		t.Fatalf("cost line = %q", lines[3])
	}
}

// Selecting a history row puts the selected instance's metrics in the right
// pane, not another instance's.
func TestDescriptionShowsSelectedHistoryStat(t *testing.T) {
	instance := "202309s795644Z-2639607-fixer"
	model := jobModel()
	model.Records = Record{
		Whole: []string{
			"history   1 instance(s), newest first",
			"          fixing-6  fixer  stopped shutdown wall= 9m33s",
		},
		History: []HistoryEntry{{Step: "fixing-6", Agent: "fixer", Instance: instance}},
	}
	model.HistoryStat = &HistoryStat{InputTokens: 12456, CachedTokens: 12, ToolCalls: 15}
	model.HistoryStatInstance = instance
	model.DetailCursor = 1
	got := model.Render(220, 40, sampleStats(), &hostSampler{}, time.Now(), false)
	for _, want := range []string{"Start time:", "Input tokens:", "12,456", "Tool calls:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("description lacks %q", want)
		}
	}
	// A different selected row must not inherit these numbers.
	model.DetailCursor = 0
	if got := model.Render(220, 40, sampleStats(), &hostSampler{}, time.Now(), false); strings.Contains(got, "12,456") {
		t.Fatal("the header inherited the history row's metrics")
	}
}

// TestColumnsShowTheStep pins the STEP column: it is the step the newest
// instance served, keeps its tail when elided, and replaces the old gateway
// STATE column.
func TestColumnsShowTheStep(t *testing.T) {
	const left = 70 // the columns area at the 160-column layout
	body := columns(Row{Key: "proj-00004117", Verdict: "working", Idle: "5s", Step: "api-checked-1"}, left, time.Now())
	if !strings.Contains(body, "api-checked-1") {
		t.Fatalf("columns = %q, want the step", body)
	}
	if heading := columnHeading(left); !strings.Contains(heading, "STEP") || strings.Contains(heading, "STATE") {
		t.Fatalf("heading = %q, want STEP and no STATE", heading)
	}
	long := columns(Row{Key: "proj-00004117", Verdict: "working", Idle: "5s", Step: "feature-reviewed-12"}, left, time.Now())
	if !strings.Contains(long, "…-reviewed-12") {
		t.Fatalf("columns = %q, want the step's distinguishing tail kept", long)
	}
	absent := columns(Row{Key: "proj-00004117", Verdict: "working", Idle: "5s"}, left, time.Now())
	if got := absent[verdictWidth+1+idleWidth+1:][:stepWidth]; strings.TrimSpace(got) != "-" {
		t.Fatalf("step cell = %q, want a dash for an absent step", got)
	}
}

// The board states what each instance has used without opening it: total
// tokens, tool calls and cost, the cost starred when any attempt had to be
// priced from the catalog. Each value is right aligned in the cell its heading
// names, and an unreadable log is a dash, never a zero.
func TestUsageColumnsStateTokensToolsAndCost(t *testing.T) {
	const left = 70 // the columns area at the 160-column layout
	heading := columnHeading(left)
	widths := map[string]int{"TTOK": ttokWidth, "TOOL": toolWidth, "COST": costWidth}
	positions := map[string]int{}
	for label, width := range widths {
		at := strings.Index(heading, label)
		if at < 0 {
			t.Fatalf("heading %q does not name %s", heading, label)
		}
		// A numeric heading is right aligned in its cell, so its text starts
		// after the cell's own start.
		positions[label] = at + len(label) - width
	}
	positions["KEY"] = strings.Index(heading, "KEY")
	if positions["KEY"] < 0 {
		t.Fatalf("heading %q does not name KEY", heading)
	}
	if !(positions["TTOK"] < positions["TOOL"] && positions["TOOL"] < positions["COST"] && positions["COST"] < positions["KEY"]) {
		t.Fatalf("heading %q does not order TTOK TOOL COST before KEY", heading)
	}
	cost := 0.28
	body := columns(Row{Key: "proj-00004117", Verdict: "working", Idle: "1s", Step: "api-checked-2",
		Usage: &JobUsage{TotalTokens: 4_938_718, ToolCalls: 98, CostUSD: &cost, CostEstimated: true}}, left, time.Now())
	cells := map[string]string{
		"TTOK": body[positions["TTOK"] : positions["TTOK"]+ttokWidth],
		"TOOL": body[positions["TOOL"] : positions["TOOL"]+toolWidth],
		"COST": body[positions["COST"] : positions["COST"]+costWidth],
	}
	if cells["TTOK"] != "  4.9M" || cells["TOOL"] != "   98" || cells["COST"] != "  $0.28*" {
		t.Fatalf("cells = %#v in %q", cells, body)
	}
	if key := body[positions["KEY"]:]; !strings.HasPrefix(key, "…") || !strings.Contains(key, "0004117") {
		t.Fatalf("key cell = %q, want the issue number kept and the head elided", key)
	}

	unknown := columns(Row{Key: "proj-00004117", Verdict: "working", Idle: "1s", Step: "api-checked-2"}, left, time.Now())
	for label, width := range map[string]int{"TTOK": ttokWidth, "TOOL": toolWidth, "COST": costWidth} {
		if got := unknown[positions[label] : positions[label]+width]; strings.TrimSpace(got) != "-" {
			t.Fatalf("%s cell without a readable log = %q, want a dash", label, got)
		}
	}
}

// The cost star is the estimate marker: a measured charge has none.
func TestCostColumnMarksOnlyEstimatedCharges(t *testing.T) {
	cost := 1.5
	measured := columns(Row{Usage: &JobUsage{TotalTokens: 1200, CostUSD: &cost}}, 66, time.Now())
	if strings.Contains(measured, "*") || !strings.Contains(measured, "$1.50") {
		t.Fatalf("measured charge = %q", measured)
	}
	estimated := columns(Row{Usage: &JobUsage{TotalTokens: 1200, CostUSD: &cost, CostEstimated: true}}, 66, time.Now())
	if !strings.Contains(estimated, "$1.50*") {
		t.Fatalf("estimated charge = %q", estimated)
	}
}

// An archivist history row selects its own markdown report, not a synthetic
// tool log.
func TestSelectingAnArchivistHistoryRowChoosesItsReport(t *testing.T) {
	model := jobModel()
	instance := "000303s186727Z-2850084-archivist"
	model.Records = Record{
		Whole: []string{
			"history   1 instance(s), newest first",
			"          abandoned-1  archivist  stopped shutdown wall= 3m 7s",
		},
		HistoryLogs: []string{"history/" + instance + ".md"},
		History:     []HistoryEntry{{Step: "abandoned-1", Agent: "archivist", Instance: instance}},
	}
	model.LogNames = []string{"@interventions"}
	model.LogName = "@interventions"
	model.DetailCursor = 1
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !model.adoptHistoryLog() {
		t.Fatal("selecting the archivist history row did not select its report")
	}
	if model.LogName != "history/"+instance+".md" {
		t.Fatalf("LogName = %q", model.LogName)
	}
}

// When the pane can fit them, AGENTS and WALL follow COST and precede KEY;
// the narrow layout keeps its six columns.
func TestAgentTotalsColumns(t *testing.T) {
	narrow := columnHeading(70)
	if strings.Contains(narrow, "AGENTS") || strings.Contains(narrow, "WALL") {
		t.Fatalf("the 160-column layout grew columns it cannot fit: %q", narrow)
	}
	const left = 91
	heading := columnHeading(left)
	widths := map[string]int{"TTOK": ttokWidth, "TOOL": toolWidth, "COST": costWidth, "AGENTS": agentsWidth, "WALL": wallWidth}
	positions := map[string]int{}
	for label, width := range widths {
		at := strings.Index(heading, label)
		if at < 0 {
			t.Fatalf("heading %q does not name %s", heading, label)
		}
		positions[label] = at + len(label) - width
	}
	positions["KEY"] = strings.Index(heading, "KEY")
	if !(positions["COST"] < positions["AGENTS"] && positions["AGENTS"] < positions["WALL"] && positions["WALL"] < positions["KEY"]) {
		t.Fatalf("heading %q does not order COST AGENTS WALL KEY", heading)
	}
	cost := 0.26
	wall := 9*time.Hour + 12*time.Minute
	body := columns(Row{Key: "proj-00004117", Verdict: "working", Idle: "1s", Step: "api-checked-2",
		Usage: &JobUsage{TotalTokens: 1_100_000, ToolCalls: 20, Agents: 34, Wall: wall, CostUSD: &cost}}, left, time.Now())
	for label, want := range map[string]string{"AGENTS": "    34", "WALL": " 9h12m00s"} {
		width := widths[label]
		if got := body[positions[label] : positions[label]+width]; got != want {
			t.Fatalf("%s cell = %q, want %q in %q", label, got, want, body)
		}
	}
}

// The left WALL and the right history wall advance while the instance is
// running, without waiting for a registry refresh.
func TestRunningWallsTickWithTheClock(t *testing.T) {
	const left = 91
	base := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	usage := &JobUsage{
		TotalTokens: 1_100_000, ToolCalls: 20, Agents: 69,
		Wall: 49*time.Minute + 33*time.Second, WallAt: base, Running: true,
	}
	heading := columnHeading(left)
	wallAt := strings.Index(heading, "WALL") - (wallWidth - len("WALL"))
	cell := func(now time.Time) string {
		body := columns(Row{Key: "proj-00004117", Verdict: "working", Idle: "1s", Step: "api-checked-2", Usage: usage}, left, now)
		return body[wallAt : wallAt+wallWidth]
	}
	if got := cell(base); got != "   49m33s" {
		t.Fatalf("WALL at base = %q", got)
	}
	if got := cell(base.Add(5 * time.Second)); got != "   49m38s" {
		t.Fatalf("WALL after five seconds = %q", got)
	}

	stat := HistoryStat{Start: base.Add(-49*time.Minute - 33*time.Second), Wall: 49*time.Minute + 33*time.Second, Running: true}
	lines := historyStatLines(stat, 70, base.Add(5*time.Second))
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "49m 38s") {
		t.Fatalf("history wall did not tick: %q", joined)
	}
	// A stopped instance's wall is its recorded total, not the clock.
	stat.Running = false
	lines = historyStatLines(stat, 70, base.Add(time.Hour))
	if !strings.Contains(strings.Join(lines, "\n"), "49m 33s") {
		t.Fatalf("stopped wall moved: %q", strings.Join(lines, "\n"))
	}
}

// The selected job line stays bracketed when the pane loses the cursor, so the
// selection is readable after tabbing into the records or log pane.
func TestSelectedJobRowKeepsItsBracketsWhenUnfocused(t *testing.T) {
	model := jobModel()
	model.Selected = 0
	model.Focus = FocusDetails
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.Contains(rows[9], "x  [") || !strings.Contains(rows[9], "job-1]") {
		t.Fatalf("row 10 = %q, want a bracketed selection while the pane is unfocused", rows[9])
	}
	// The summary line under the job carries no selection bracket.
	if got := strings.SplitN(rows[10], " | ", 2)[0]; strings.Contains(got, "[") {
		t.Fatalf("row 11 = %q, the summary line must not be bracketed", got)
	}
}

// Tab into the records pane lands on a real collection. A history row can choose
// history/<instance>.log, which is not a strip entry; the strip would then have
// no chosen name and its cursor would be invisible.
func TestTabToDetailsChoosesTheFirstCollection(t *testing.T) {
	model := jobModel()
	model.LogNames = []string{"@interventions", "@liveness"}
	model.LogName = "history/instance.log"
	model.Records.HistoryLogs = []string{"history/instance.log"}
	model.Focus = FocusJobs
	model.DetailCursor = 0
	model.key("tab")
	if model.Focus != FocusDetails || model.SelectedLog() != "@interventions" {
		t.Fatalf("focus=%d log=%q, want details and @interventions", model.Focus, model.SelectedLog())
	}
	// A chosen collection is kept: tabbing must not override the reader's choice.
	model.Focus = FocusJobs
	model.LogName = "@liveness"
	model.key("tab")
	if model.SelectedLog() != "@liveness" {
		t.Fatalf("log = %q, a chosen collection must survive the tab", model.SelectedLog())
	}
}

// The selected history row is bracketed in its indent and its pad, so the
// instance/agent/status columns keep their positions. The bracket survives the
// cursor leaving the pane; inverse is only the cursor.
func TestSelectedHistoryRowIsBracketed(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{
		"history   2 instance(s), newest first",
		"          plan  agent  instance-one  running",
		"          plan  agent  instance-two  stopped",
	}}
	model.Focus = FocusDetails
	model.DetailCursor = 2
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(rows, "\n")
	if !strings.Contains(joined, "[") || !strings.Contains(joined, "]") {
		t.Fatalf("selected history row is not bracketed:\n%s", joined)
	}
	// The unselected sibling keeps its plain row.
	if strings.Contains(joined, "instance-two") && strings.Contains(joined, "[plan  agent  instance-two") {
		t.Fatalf("an unselected history row was bracketed:\n%s", joined)
	}
}

// The stable selection is bright white and the cursor is black on white, so the
// two read differently: a bracketed line stays marked while the cursor is in
// another pane, and the focused line is unmistakable.
func TestSelectionIsBrightWhiteAndTheCursorIsInverse(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{
		"history   1 instance(s), newest first",
		"          plan  agent  instance  running",
	}}
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}
	model.Focus = FocusDetails
	listPart := func(row string) string { return strings.SplitN(row, " | ", 2)[0] }
	rows := render()
	if !strings.Contains(listPart(rows[9]), selectionStyle) {
		t.Fatalf("unfocused selected line = %q, want the selection style", rows[9])
	}
	if strings.Contains(listPart(rows[9]), selectStyle) {
		t.Fatalf("unfocused selected line = %q, the cursor style belongs to the focused pane", rows[9])
	}
	model.Focus = FocusJobs
	rows = render()
	if !strings.Contains(listPart(rows[9]), selectStyle) {
		t.Fatalf("focused selected line = %q, want the cursor style", rows[9])
	}
}

// The body is three columns: the job list, the records/log centre, and the
// details that follow the centre's selection. At a width that fits them the
// columns are even thirds; the job list never falls below its column floor.
func TestColumnWidthsAreEvenThirds(t *testing.T) {
	left, center, right := columnWidths(240)
	if left != 78 || center != 78 || right != 78 {
		t.Fatalf("columnWidths(240) = %d, %d, %d, want 78 each", left, center, right)
	}
	for width := MinimumWidth; width <= 320; width++ {
		left, center, right := columnWidths(width)
		if left < minJobsWidth {
			t.Fatalf("width %d: job list is %d columns, below its %d floor", width, left, minJobsWidth)
		}
		if left+center+right+6 != width {
			t.Fatalf("width %d: columns %d+%d+%d plus dividers = %d", width, left, center, right, left+center+right+6)
		}
	}
}

// The details column follows the centre cursor: the records line while that pane
// holds it, the log line after Tab moves there.
func TestDetailsColumnFollowsTheCentreSelection(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha", "beta"}}
	model.LogNames = []string{"@liveness"}
	model.LogName = "@liveness"
	model.Log = []string{"00:00:07 liveness marker-only-line"}
	render := func() []string {
		return split(model.Render(220, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	}
	rightOf := func(row string) string {
		parts := strings.SplitN(row, " | ", 3)
		if len(parts) != 3 {
			return ""
		}
		return parts[2]
	}

	render()
	model.key("tab") // records
	model.setDetailLineCursor(model.logStripRow())
	rows := render()
	found := false
	for _, row := range rows[HeaderBandRows : len(rows)-1] {
		if strings.Contains(rightOf(row), "leaf's collections") {
			found = true
		}
	}
	if !found {
		t.Fatal("the records description is not shown while the records pane has the cursor")
	}

	model.key("tab") // logs
	rows = render()
	var details strings.Builder
	for _, row := range rows[HeaderBandRows : len(rows)-1] {
		details.WriteString(rightOf(row))
		details.WriteString("\n")
	}
	if !strings.Contains(details.String(), "SELECTED LINE") || !strings.Contains(details.String(), "marker-only-line") {
		t.Fatalf("details = %q, want the selected log line after Tab reaches the logs", details.String())
	}
}

// A log line is shown whole in the details column even when the log pane had to
// truncate it.
func TestLogDetailsShowTheCompleteLine(t *testing.T) {
	model := jobModel()
	long := "00:00:01 liveness " + strings.Repeat("word ", 40)
	model.Log = []string{long}
	model.LogName = "@liveness"
	model.DetailLogs = true
	joined := strings.Join(model.logDetailLines(24), "")
	if !strings.Contains(joined, strings.TrimSpace(long)) {
		t.Fatalf("details do not carry the complete line:\n%s", joined)
	}
	if strings.Contains(joined, "…") {
		t.Fatalf("details truncate the line:\n%s", joined)
	}
}

// A tool line in a history log names a call; the details column adds the raw
// journal entry the telemetry measured but does not carry.
func TestLogDetailsShowTheJournalEntry(t *testing.T) {
	model := jobModel()
	instance := "170906s204883Z-3828177-deliverer"
	model.LogName = "history/" + instance + ".log"
	model.Log = []string{"2026-12-09T17:14:16.523063226Z tool=patch phase=input callId=call-1 chars=4482"}
	model.DetailLogs = true
	model.JournalFor = model.journalID("call-1")
	model.Journal = []string{"tool: patch", "status: completed", "input:", `  {"file": "a.txt"}`}
	joined := strings.Join(model.logDetailLines(80), "\n")
	for _, want := range []string{
		"at: 2026-12-09T17:14:16.523063226Z", "tool: patch", "chars: 4482",
		"JOURNAL ENTRY", "status: completed", `"file": "a.txt"`,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("details lack %q:\n%s", want, joined)
		}
	}

	model.Journal, model.JournalPending = nil, false
	joined = strings.Join(model.logDetailLines(80), "\n")
	if !strings.Contains(joined, "no entry recorded") {
		t.Fatalf("an empty journal entry must say so:\n%s", joined)
	}
}

// A selected row whose key fills the job list column still shows the whole key tail
// and the closing bracket: it borrows the divider's leading space rather than
// truncating either.
func TestFullSelectedRowKeepsTheKeyAndTheClosingBracket(t *testing.T) {
	model := jobModel()
	model.Rows[0].Key = "example-project-00004117"
	rows := split(model.Render(220, 30, sampleStats(), &hostSampler{}, time.Now(), false))

	for _, row := range rows {
		if !strings.Contains(row, "4117") {
			continue
		}
		if !strings.Contains(row, "]|") {
			t.Fatalf("row = %q, want the closing bracket before the divider", row)
		}
		if got := displayWidth(row); got != 220 {
			t.Fatalf("row is %d columns, want 220", got)
		}
		return
	}
	t.Fatal("the selected row is missing")
}

// The details column colours JSON the way jq does: names blue, string values
// green, null bright black, and numbers in the terminal's default colour.
func TestLogDetailsColourJSONWithTheJQPalette(t *testing.T) {
	model := jobModel()
	model.LogName = "@liveness"
	model.Log = []string{`{"tool":"write","status":"ok","count":3,"missing":null}`}
	model.DetailLogs = true
	rows := split(model.Render(220, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	var details strings.Builder
	for _, row := range rows[HeaderBandRows : len(rows)-1] {
		parts := strings.SplitN(row, " | ", 3)
		if len(parts) == 3 {
			details.WriteString(parts[2])
		}
	}
	got := details.String()
	for _, want := range []string{
		jqKey + `"tool"` + resetStyle,
		jqString + `"write"` + resetStyle,
		jqNull + "null" + resetStyle,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("details lack %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, jqString+`"tool"`+resetStyle) {
		t.Fatal("a JSON key must use the key colour, not the string colour")
	}
	if strings.Contains(got, jqString+"3"+resetStyle) {
		t.Fatal("a JSON number must stay in the default colour")
	}
}

// The selection details pane is a fourth stop in the Tab cycle, and it scrolls
// with the arrows and page keys. Its scrollbar is drawn when the text outgrows
// the body.
func TestSelectionDetailsPaneScrolls(t *testing.T) {
	model := jobModel()
	model.LogName = "@liveness"
	model.Log = []string{"00:00:01 liveness " + strings.Repeat("long-value ", 120)}
	model.DetailLogs = true
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}
	rightOf := func(row string) (string, bool) {
		parts := strings.SplitN(row, " | ", 3)
		if len(parts) != 3 {
			return "", false
		}
		return parts[2], true
	}

	rows := render()
	if model.selectionLines <= model.selectionRows {
		t.Fatalf("test text did not overflow: %d lines in %d rows", model.selectionLines, model.selectionRows)
	}
	sawThumb, sawTrack := false, false
	for _, row := range rows[HeaderBandRows : len(rows)-1] {
		right, ok := rightOf(row)
		if !ok {
			t.Fatalf("row = %q, want three columns", row)
		}
		if _, want, _ := columnWidths(160); displayWidth(right) != want {
			t.Fatalf("details cell is %d cells, want %d", displayWidth(right), want)
		}
		sawThumb = sawThumb || strings.Contains(right, "█")
		sawTrack = sawTrack || strings.Contains(right, "│")
	}
	if !sawThumb || !sawTrack {
		t.Fatalf("scrollbar missing: thumb=%v track=%v", sawThumb, sawTrack)
	}

	model.key("tab") // records
	model.key("tab") // logs
	model.key("tab") // selection
	if model.Focus != FocusSelection {
		t.Fatalf("focus = %d, want the selection details pane", model.Focus)
	}
	if model.DetailLogs != true {
		t.Fatal("entering the selection pane must not switch away from the log details")
	}
	cursorRow := func(rows []string) int {
		at := -1
		for index, row := range rows[HeaderBandRows : len(rows)-1] {
			right, _ := rightOf(row)
			if strings.Contains(right, selectStyle) {
				if at >= 0 {
					t.Fatal("the selection pane must show exactly one cursor row")
				}
				at = index
			}
		}
		return at
	}

	rows = render()
	if model.SelectionOffset != 0 || model.SelectionCursor != 0 {
		t.Fatalf("cursor/offset = %d/%d, want the top", model.SelectionCursor, model.SelectionOffset)
	}
	if got := cursorRow(rows); got != 0 {
		t.Fatalf("cursor row = %d, want the first body row", got)
	}

	model.key("down")
	rows = render()
	if model.SelectionCursor != 1 || model.SelectionOffset != 0 {
		t.Fatalf("cursor/offset = %d/%d after Down, want 1/0", model.SelectionCursor, model.SelectionOffset)
	}
	if got := cursorRow(rows); got != 1 {
		t.Fatalf("cursor row = %d after Down, want row 2", got)
	}

	page := model.selectionPage()
	maxOffset := model.selectionLines - model.selectionRows
	model.key("page-down")
	rows = render()
	wantCursor := 1 + page
	if wantCursor >= model.selectionLines {
		wantCursor = model.selectionLines - 1
	}
	wantOffset := wantCursor - model.selectionRows + 1
	if wantOffset < 0 {
		wantOffset = 0
	}
	if wantOffset > maxOffset {
		wantOffset = maxOffset
	}
	if model.SelectionCursor != wantCursor || model.SelectionOffset != wantOffset {
		t.Fatalf("cursor/offset = %d/%d after Page Down, want %d/%d",
			model.SelectionCursor, model.SelectionOffset, wantCursor, wantOffset)
	}
	if got := cursorRow(rows); got != wantCursor-wantOffset {
		t.Fatalf("cursor row = %d, want %d", got, wantCursor-wantOffset)
	}

	model.key("end")
	if model.SelectionCursor != model.selectionLines-1 || model.SelectionOffset != maxOffset {
		t.Fatalf("cursor/offset = %d/%d after End, want %d/%d",
			model.SelectionCursor, model.SelectionOffset, model.selectionLines-1, maxOffset)
	}
	model.key("home")
	if model.SelectionCursor != 0 || model.SelectionOffset != 0 {
		t.Fatalf("cursor/offset = %d/%d after Home, want 0/0", model.SelectionCursor, model.SelectionOffset)
	}

	// Moving the centre selection makes new text; the pane starts at the top.
	model.key("down")
	model.key("tab") // tab layer
	model.key("tab") // job list
	model.key("tab") // records, a different detail source
	if model.SelectionOffset != 0 || model.SelectionCursor != 0 {
		t.Fatalf("cursor/offset = %d/%d after the centre selection changed, want 0/0",
			model.SelectionCursor, model.SelectionOffset)
	}
}

// A selection pane whose text fits shows no scrollbar, and its cursor is still
// visible when the pane has focus.
func TestSelectionDetailsWithoutOverflowHasNoScrollbar(t *testing.T) {
	model := jobModel()
	model.LogName = "@liveness"
	model.Log = []string{"00:00:01 liveness short"}
	model.DetailLogs = true
	model.Focus = FocusSelection
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	cursors := 0
	for _, row := range rows[HeaderBandRows : len(rows)-1] {
		parts := strings.SplitN(row, " | ", 3)
		if len(parts) != 3 {
			t.Fatalf("row = %q, want three columns", row)
		}
		if strings.Contains(parts[2], "█") || strings.Contains(parts[2], "│") {
			t.Fatalf("details cell carries a scrollbar without overflow: %q", parts[2])
		}
		if strings.Contains(parts[2], selectStyle) {
			cursors++
		}
	}
	if cursors != 1 {
		t.Fatalf("selection pane cursors = %d, want exactly one", cursors)
	}
}

// A selected job below the window scrolls the list so that job's own line is
// visible. There is no producer block to keep together: the job is one line.
func TestWindowKeepsTheSelectedJobVisible(t *testing.T) {
	model := &Model{}
	for index := 0; index < 40; index++ {
		key := fmt.Sprintf("job-%02d", index)
		model.Rows = append(model.Rows, Row{Key: key, Verdict: "working", Idle: "1s", Step: "api-checked-2"})
	}
	model.Selected, model.ListOffset = 30, 0
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	left := func(row string) string { return strings.SplitN(row, " | ", 2)[0] }
	last := len(rows) - 2 // the last body row, above the legend
	if !strings.Contains(left(rows[last]), "job-30") {
		t.Fatalf("last body row = %q, want the selected job", rows[last])
	}
	wantOffset := 30 - (30 - HeaderBandRows - 1 - 1)
	if model.ListOffset != wantOffset {
		t.Fatalf("list offset = %d, want %d (job-30 at the last body row)", model.ListOffset, wantOffset)
	}
}

// The hint bar states the keys that act where the cursor is. Paging works in
// every pane, so it is always named; choosing a collection and the records
// pane's top row are each named only where they act.
func TestHintBarFollowsTheCursor(t *testing.T) {
	const width, height = 160, 30
	cases := []struct {
		focus   int
		want    []string
		notWant []string
	}{
		{FocusJobs, []string{"PgUp/Dn page", "Home/End", "Tab→logs"}, []string{"←/→ log", "Space fold", "←/→ fold"}},
		{FocusDetails, []string{"PgUp/Dn page", "←/→ log", "Tab→selection"}, []string{"Space fold", "←/→ fold"}},
		{FocusLogs, []string{"PgUp/Dn page", "←/→ log", "Tab→details"}, []string{"Space fold", "←/→ fold"}},
		{FocusSelection, []string{"PgUp/Dn page", "⇧Tab→details"}, []string{"Space fold", "←/→ fold", "←/→ log"}},
	}
	for _, item := range cases {
		model := testModel()
		model.Focus = item.focus
		rows := split(model.Render(width, height, sampleStats(), &hostSampler{}, time.Now(), false))
		hint := rows[len(rows)-1]
		for _, want := range item.want {
			if !strings.Contains(hint, want) {
				t.Errorf("%s hint lacks %q: %q", model.focusName(), want, hint)
			}
		}
		for _, unwanted := range item.notWant {
			if strings.Contains(hint, unwanted) {
				t.Errorf("%s hint names %q, which does not act there: %q", model.focusName(), unwanted, hint)
			}
		}
	}
}

// The bar is the widest it can be at the narrowest supported screen, so the
// last hint must survive it: a truncated bar would lose the way out.
func TestHintBarFitsTheMinimumWidth(t *testing.T) {
	for _, focus := range []int{FocusJobs, FocusDetails, FocusLogs, FocusSelection} {
		model := testModel()
		model.Focus = focus
		rows := split(model.Render(MinimumWidth, 30, sampleStats(), &hostSampler{}, time.Now(), false))
		hint := rows[len(rows)-1]
		if !strings.Contains(hint, "q quit") {
			t.Fatalf("%s hint truncated at the minimum width: %q", model.focusName(), hint)
		}
	}
}

// The cursor is on the logical line, but the mark is the node: a wrapped history
// row selects the step it records — or the server the arrows walked to — with the
// same bracket the strip puts around a chosen collection, not a bracket around
// the whole line.
func TestWrappedHistoryLineMarksTheNode(t *testing.T) {
	model := testModel()
	long := "           feature-reviewed-5  reviewer  stopped shutdown wall= 0h 4m22s  mcp  api-check"
	model.Records.History = []HistoryEntry{{Step: "feature-reviewed-5", Agent: "reviewer", Instance: "010806s690328Z-191268-reviewer"}}
	model.Records.Whole = []string{"history   1 instance(s), newest first", long}

	model.Focus = FocusDetails
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)

	at := -1
	for index, line := range model.details {
		if strings.Contains(line.text, "feature-reviewed-5") {
			at = index
			break
		}
	}
	if at < 0 {
		t.Fatal("the fixture line is not in the details")
	}
	firstRow, lastRow := detailSpan(model.details, at)
	if lastRow == firstRow {
		t.Fatalf("the fixture line did not wrap: %q", model.details[firstRow].text)
	}
	model.DetailCursor = at + 1

	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	// The instance node is the step, and the step is marked on the row it is on.
	markedStep := false
	for _, row := range rows {
		if strings.Contains(row, "[feature-reviewed-5]") {
			markedStep = true
		}
		// The line is not bracketed as a whole: no row opens a bracket at the
		// history indent and closes it at the end.
		if strings.Contains(row, "          [feature-reviewed-5") && strings.HasSuffix(strings.TrimRight(row, " "), "]") {
			t.Fatalf("the whole line was bracketed: %q", row)
		}
	}
	if !markedStep {
		t.Fatalf("the step is not marked as the node:\n%s", strings.Join(rows, "\n"))
	}

	// Every row of the logical line is still marked as the cursor's: the line is
	// one selection even though the mark is on one node. The centre cell begins
	// after the divider, so status-cell colours cannot shift the check.
	marked := 0
	for _, row := range split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true)) {
		parts := splitPaneCells(row, 3)
		if len(parts) >= 2 && strings.HasPrefix(parts[1], selectStyle) {
			marked++
		}
	}
	if marked < lastRow-firstRow+1 {
		t.Fatalf("%d of %d rows of the selected line are marked", marked, lastRow-firstRow+1)
	}

	// The server is the mark once the arrows walk to it.
	model.key("right")
	if label := model.historyNodeLabel(); label != "api-check" {
		t.Fatalf("node label = %q", label)
	}
}

// A wrapped line is one step: Down from the line above lands on the next
// logical line's first row, not on the second row of the line it is already on.
func TestCursorStepsByLogicalLine(t *testing.T) {
	model := testModel()
	long := "           beta " + strings.Repeat("x", 100)
	model.Records.Whole = []string{"alpha", long, "gamma"}
	model.Focus = FocusDetails
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)

	first := func(source int) int {
		for index, line := range model.details {
			if line.line == source {
				return index
			}
		}
		t.Fatalf("source line %d is not in the details", source)
		return -1
	}
	last := func(source int) int {
		end := -1
		for index, line := range model.details {
			if line.line == source {
				end = index
			}
		}
		return end
	}
	if last(1) == first(1) {
		t.Fatalf("the fixture line did not wrap: %q", model.details[first(1)].text)
	}

	model.DetailCursor = first(0)
	model.key("down")
	if want := first(1); model.DetailCursor != want {
		t.Fatalf("down from alpha: cursor = %d, want %d (beta's first row)", model.DetailCursor, want)
	}
	model.key("down")
	if want := first(2); model.DetailCursor != want {
		t.Fatalf("down from beta: cursor = %d, want %d (gamma's first row, past beta's %d rows)",
			model.DetailCursor, want, last(1)-first(1)+1)
	}
	model.key("up")
	if want := first(1); model.DetailCursor != want {
		t.Fatalf("up from gamma: cursor = %d, want %d (beta's first row)", model.DetailCursor, want)
	}
}

// Scrolling keeps the whole logical line in the window, not just its first row.
func TestScrollShowsTheWholeSelectedLine(t *testing.T) {
	model := testModel()
	lines := make([]string, 0, 16)
	for index := 0; index < 10; index++ {
		lines = append(lines, "filler")
	}
	long := "           beta " + strings.Repeat("x", 100)
	lines = append(lines, long, "gamma", "delta")
	model.Records.Whole = lines
	model.Focus = FocusDetails
	model.Render(160, 14, sampleStats(), &hostSampler{}, time.Now(), false)

	start, end := -1, -1
	for index, line := range model.details {
		if line.line == 10 {
			if start < 0 {
				start = index
			}
			end = index
		}
	}
	if end == start {
		t.Fatalf("the fixture line did not wrap: %q", model.details[start].text)
	}
	for model.DetailCursor != start {
		before := model.DetailCursor
		model.key("down")
		if model.DetailCursor == before {
			t.Fatalf("the cursor stopped at %d before the wrapped line", before)
		}
	}
	if end-start+1 >= model.paneRows {
		// Taller than the window: show where the line begins, never only its
		// tail.
		if model.DetailOffset != start {
			t.Fatalf("a line taller than the window (offset %d, rows %d) should start at its first row %d",
				model.DetailOffset, model.paneRows, start)
		}
		return
	}
	if end >= model.DetailOffset+model.paneRows {
		t.Fatalf("the wrapped line's last row (%d) is below the window (offset %d, rows %d)",
			end, model.DetailOffset, model.paneRows)
	}
	if start < model.DetailOffset {
		t.Fatalf("the wrapped line's first row (%d) is above the window (offset %d)",
			start, model.DetailOffset)
	}
}

// When the selected line fits, scrolling brings all of it into the window.
func TestScrollShowsTheWholeSelectedLineWhenItFits(t *testing.T) {
	model := testModel()
	lines := make([]string, 0, 20)
	for index := 0; index < 12; index++ {
		lines = append(lines, "filler")
	}
	lines = append(lines, "           beta "+strings.Repeat("x", 80), "gamma", "delta")
	model.Records.Whole = lines
	model.Focus = FocusDetails
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)

	start, end := -1, -1
	for index, line := range model.details {
		if strings.HasPrefix(line.source, "           beta ") {
			if start < 0 {
				start = index
			}
			end = index
		}
	}
	if end == start {
		t.Fatalf("the fixture line did not wrap: %q", model.details[start].text)
	}
	if end-start+1 >= model.paneRows {
		t.Fatalf("the fixture does not fit the window: %d rows of %d", end-start+1, model.paneRows)
	}
	for model.DetailCursor != start {
		before := model.DetailCursor
		model.key("down")
		if model.DetailCursor == before {
			t.Fatalf("the cursor stopped at %d before the wrapped line", before)
		}
	}
	if start < model.DetailOffset || end >= model.DetailOffset+model.paneRows {
		t.Fatalf("the selected line (%d..%d) is not wholly in the window (offset %d, rows %d)",
			start, end, model.DetailOffset, model.paneRows)
	}
}

// The analysis is cached state supplied off the event loop: a frame draws the
// selected job's analysis without calling the reader, and an analysis for the
// previous job is never shown against the new selection.
func TestAnalysisFollowsTheTopLevelSelection(t *testing.T) {
	model := testModel()
	calls := 0
	model.Analyse = func(context.Context, string) []AnalysisLine {
		calls++
		return []AnalysisLine{{Text: "unexpected reader call"}}
	}
	model.SetAnalysis("blesbok-00000002", []AnalysisLine{{Text: "job blesbok-00000002"}})
	frame := model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.Contains(frame, "job blesbok-00000002") {
		t.Fatalf("the analysis is not shown:\n%s", frame)
	}
	// A second frame at the same read draws the same cached analysis.
	frame = model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.Contains(frame, "job blesbok-00000002") {
		t.Fatalf("the cached analysis disappeared:\n%s", frame)
	}
	// Moving to the next job must not attribute the previous job's analysis to it.
	model.key("down")
	frame = model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if strings.Contains(frame, "job blesbok-00000002") {
		t.Fatalf("the previous job's analysis was shown against the next job:\n%s", frame)
	}
	model.SetAnalysis("blesbok-00000014", []AnalysisLine{{Text: "job blesbok-00000014"}})
	if frame := model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false); !strings.Contains(frame, "job blesbok-00000014") {
		t.Fatalf("the analysis did not follow the cursor to the next job:\n%s", frame)
	}
	if calls != 0 {
		t.Fatalf("Render called Analyse %d times; rendering must only draw cached state", calls)
	}
}

// An adverse line is red, and only when colour is on. The right column is
// examined on its own: the usage gauges use red for a full filesystem.
func TestAdverseAnalysisLinesAreRed(t *testing.T) {
	model := testModel()
	model.SetAnalysis("blesbok-00000002", []AnalysisLine{
		{Text: "now       implemented-1 · running"},
		{Text: "blocked   feature-reviewed-1", Adverse: true},
		{Text: "          no authorized partition", Adverse: true},
	})
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	left, center, _ := columnWidths(160)
	cells := func(colour bool) []string {
		var out []string
		for _, row := range split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), colour)) {
			runes := []rune(row)
			start := left + 3 + center + 3
			if len(runes) <= start {
				continue
			}
			out = append(out, string(runes[start:]))
		}
		return out
	}
	red := 0
	for _, cell := range cells(true) {
		if strings.Contains(cell, adverseStyle) {
			red++
		}
	}
	if red != 2 {
		t.Fatalf("%d details rows are red, want the two adverse lines", red)
	}
	for _, cell := range cells(false) {
		if strings.Contains(cell, "\x1b[") {
			t.Fatalf("a plain frame carries an escape: %q", cell)
		}
	}
}

// The legend no longer names a key for the analysis: it is always current.
func TestHintNamesNoAnalysisKey(t *testing.T) {
	model := testModel()
	model.Analyse = func(context.Context, string) []AnalysisLine { return []AnalysisLine{{Text: "x"}} }
	model.SetAnalysis("blesbok-00000002", []AnalysisLine{{Text: "x"}})
	for _, focus := range []int{FocusJobs, FocusDetails, FocusLogs, FocusSelection} {
		model.Focus = focus
		rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
		if hint := rows[len(rows)-1]; strings.Contains(hint, "s analyse") {
			t.Fatalf("%s legend still names the analysis key: %q", model.focusName(), hint)
		}
	}
}

// The analysis is a property of the job list: it shows while the cursor is there,
// and the details column reverts to the selection while it is elsewhere.
func TestAnalysisShowsOnlyFromTheJobList(t *testing.T) {
	model := testModel()
	model.Analyse = func(context.Context, string) []AnalysisLine { return []AnalysisLine{{Text: "job"}} }
	model.SetAnalysis("blesbok-00000002", []AnalysisLine{{Text: "job"}})
	render := func() string {
		return model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	}
	if !strings.Contains(render(), "PROGRESS ANALYSIS") {
		t.Fatal("the analysis is not shown with the job list focused")
	}
	model.Focus = FocusDetails
	if strings.Contains(render(), "PROGRESS ANALYSIS") {
		t.Fatal("the analysis is still shown with the records focused")
	}
	model.Focus = FocusJobs
	if !strings.Contains(render(), "PROGRESS ANALYSIS") {
		t.Fatal("the analysis did not return with the job list focus")
	}
}

// A selected history row names its step, and the details column states the MCP
// servers that step declared.
func TestHistoryRowNamesItsDeclaredMCP(t *testing.T) {
	model := testModel()
	long := "           feature-reviewed-5  reviewer  running"
	model.Records.Whole = []string{"history   1 instance(s), newest first", long}
	model.Records.History = []HistoryEntry{{Step: "feature-reviewed-5", Agent: "reviewer", Instance: "003217s384394Z-66902-reviewer"}}
	model.Focus = FocusDetails
	calls := 0
	model.MCPFor = func(ctx context.Context, key, step string) []string {
		calls++
		if step == "feature-reviewed-5" {
			return []string{"api-check", "ops-console"}
		}
		return nil
	}
	model.SetMCPServers("blesbok-00000002", "feature-reviewed-5", []string{"api-check", "ops-console"})
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	at := -1
	for index, line := range model.details {
		if strings.HasPrefix(line.source, " ") && strings.Contains(line.source, "feature-reviewed-5") {
			at = index
			break
		}
	}
	if at < 0 {
		t.Fatal("the fixture history row is not in the details")
	}
	model.DetailCursor = at + 1

	frame := model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	for _, want := range []string{"MCP SERVERS", "api-check", "ops-console"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("the details column lacks %q:\n%s", want, frame)
		}
	}

	model.SetMCPServers("blesbok-00000002", "feature-reviewed-5", nil)
	if frame := model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false); !strings.Contains(frame, "none declared") {
		t.Fatalf("an empty declaration is not stated:\n%s", frame)
	}
	if calls != 0 {
		t.Fatalf("Render called MCPFor %d times; rendering must only draw cached state", calls)
	}
}

// Adopting the row's log must not undo the walk: the next keystroke and the next
// refresh both call it, and a server choice has to survive them.
func TestRefreshKeepsTheChosenServerNode(t *testing.T) {
	model := jobModel()
	model.Records = Record{
		Collections: []string{"@interventions"},
		HistoryLogs: []string{"history/inst-2.log"},
		History:     []HistoryEntry{{Step: "pull-request-4", Agent: "deliverer", Instance: "inst-2"}},
		Whole: []string{
			"history   1 instance(s), newest first",
			"          pull-request-4  deliverer  running  mcp api-check",
		},
	}
	model.LogNames = model.Records.Collections
	model.LogName = model.LogNames[0]
	model.Focus = FocusDetails
	model.Render(160, 40, sampleStats(), &hostSampler{}, time.Now(), false)
	model.DetailCursor = 1

	model.key("right")
	if model.LogName != "mcp/inst-2/api-check" {
		t.Fatalf("the server node was not chosen: %q", model.LogName)
	}
	// A keystroke elsewhere runs the same adoption the key loop runs.
	model.key("down")
	model.key("up")
	if model.LogName != "mcp/inst-2/api-check" {
		t.Fatalf("a keystroke undid the node choice: %q", model.LogName)
	}
	// And so does a refresh, which adopts the row's log for the cursor.
	if model.adoptHistoryLog() {
		t.Fatalf("the refresh adopted the row log over the node: %q", model.LogName)
	}
}

// TestNewLogRowsLeaveTheCursorOnItsLine pins the default: a log read does not
// move the cursor off the row being read. The cursor is held by the row's
// content, not by its distance from the newest row.
func TestNewLogRowsLeaveTheCursorOnItsLine(t *testing.T) {
	model := jobModel()
	model.Log = []string{"one", "two", "three"} // oldest first
	model.LogCursor = 1                         // "two"
	model.adoptLog([]string{"one", "two", "three", "four"})
	if got := model.Log[model.logDataIndex()]; got != "two" {
		t.Fatalf("cursor is on %q, want the row it was reading (%q)", got, "two")
	}
}

// TestFollowLogsMovesTheCursorToTheNewestLine pins the mode: while the cursor is
// on the newest row and follow is on, a new row takes the cursor with it.
func TestFollowLogsMovesTheCursorToTheNewestLine(t *testing.T) {
	model := jobModel()
	model.Log = []string{"one", "two"}
	model.LogCursor = 0 // newest
	model.FollowLogs = true
	model.adoptLog([]string{"one", "two", "three"})
	if got := model.Log[model.logDataIndex()]; got != "three" {
		t.Fatalf("cursor is on %q, want the newest row", got)
	}
}

// TestFollowLogsDoesNotDragACursorThatWasNotOnTheNewestRow pins the limit of the
// mode: follow never moves a cursor that was reading an older row.
func TestFollowLogsDoesNotDragACursorThatWasNotOnTheNewestRow(t *testing.T) {
	model := jobModel()
	model.Log = []string{"one", "two", "three"}
	model.LogCursor = 2 // oldest: "one"
	model.FollowLogs = true
	model.adoptLog([]string{"one", "two", "three", "four"})
	if got := model.Log[model.logDataIndex()]; got != "one" {
		t.Fatalf("cursor is on %q, want the row it was reading (%q)", got, "one")
	}
}

// TestMovingOffTheNewestLineCancelsFollow pins that scrolling back is the cancel:
// a pane must not drag a reader forward after they moved.
func TestMovingOffTheNewestLineCancelsFollow(t *testing.T) {
	model := jobModel()
	model.Focus = FocusLogs
	model.Log = []string{"one", "two", "three"}
	model.LogCursor = 0
	model.FollowLogs = true
	model.key("down")
	if model.FollowLogs {
		t.Fatal("moving off the newest row left follow on")
	}
}

// TestFollowKeyTogglesOnlyThePaneHoldingTheCursor pins that `f` acts on the pane
// under the cursor and not on the other one.
func TestFollowKeyTogglesOnlyThePaneHoldingTheCursor(t *testing.T) {
	model := jobModel()
	model.Log = []string{"one"}
	model.Focus = FocusLogs
	model.key("follow")
	if !model.FollowLogs || model.FollowDetails {
		t.Fatalf("f on the log pane set logs=%v details=%v, want only the log", model.FollowLogs, model.FollowDetails)
	}
	model.key("follow")
	if model.FollowLogs {
		t.Fatal("a second f did not stop follow")
	}
	model.Records = Record{Whole: []string{"alpha", "beta"}}
	model.Focus = FocusDetails
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	model.setDetailLineCursor(model.detailNewestRow())
	model.key("follow")
	if !model.FollowDetails || model.FollowLogs {
		t.Fatalf("f on the records pane set details=%v logs=%v, want only the records", model.FollowDetails, model.FollowLogs)
	}
}

// TestFollowIsBrightYellowAndThePlainCursorIsWhite pins the whole visible
// difference between a pane that follows and one that does not.
func TestFollowIsBrightYellowAndThePlainCursorIsWhite(t *testing.T) {
	model := jobModel()
	model.LogNames = []string{"@liveness"}
	model.LogName = "@liveness"
	model.Log = []string{"older-row", "newest-row"} // oldest first
	model.Focus = FocusLogs
	model.LogCursor = 0
	rowWith := func(rows []string, want string) string {
		for _, row := range rows {
			if strings.Contains(row, want) {
				return row
			}
		}
		return ""
	}
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}
	model.FollowLogs = true
	row := rowWith(render(), "newest-row")
	if !strings.Contains(row, followStyle) {
		t.Fatalf("cursor row = %q, want the follow style", row)
	}
	if strings.Contains(row, selectStyle) {
		t.Fatalf("cursor row = %q, a following pane must not use the plain cursor", row)
	}
	model.FollowLogs = false
	row = rowWith(render(), "newest-row")
	if !strings.Contains(row, selectStyle) {
		t.Fatalf("cursor row = %q, want the plain cursor when not following", row)
	}
	if strings.Contains(row, followStyle) {
		t.Fatalf("cursor row = %q, the follow style is still applied", row)
	}
}

// TestFollowDetailsMovesTheCursorToTheNewestRecordLine pins the mode on the
// records pane: the newest line is the last one, and follow takes it.
func TestFollowDetailsMovesTheCursorToTheNewestRecordLine(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha", "beta"}}
	model.Focus = FocusDetails
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	}
	render()
	model.setDetailLineCursor(model.detailNewestRow())
	if !model.detailAtNewest() {
		t.Fatalf("cursor is not on the newest records line: cursor %d of %d rows", model.DetailCursor, len(model.details))
	}
	model.FollowDetails = true
	model.adoptRecords(Record{Whole: []string{"alpha", "beta", "gamma"}}, "job-1")
	render()
	if got := model.details[model.DetailCursor].source; got != "gamma" {
		t.Fatalf("cursor is on %q, want the newest line (%q)", got, "gamma")
	}
}

// TestANewRecordLeavesTheRecordsCursorOnItsLine pins the default on the records
// pane: a read that puts a line ABOVE the cursor does not move the cursor to a
// different line. Appending alone would not prove it, because an index that does
// not shift still lands on the same text.
func TestANewRecordLeavesTheRecordsCursorOnItsLine(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha", "beta"}}
	model.Focus = FocusDetails
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	}
	render()
	model.setDetailLineCursor(1)
	before := model.details[model.DetailCursor].source
	if before != "beta" {
		t.Fatalf("cursor starts on %q, want %q", before, "beta")
	}
	model.adoptRecords(Record{Whole: []string{"landed-above", "alpha", "beta"}}, "job-1")
	render()
	if got := model.details[model.DetailCursor].source; got != before {
		t.Fatalf("cursor moved from %q to %q after a read inserted a line above it", before, got)
	}
}

// TestANewJobAboveTheSelectionLeavesTheJobCursorOnItsKey pins the list half:
// the cursor is held by the job key, not by the row index.
func TestANewJobAboveTheSelectionLeavesTheJobCursorOnItsKey(t *testing.T) {
	model := jobModel()
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	}
	render()
	want := model.entries[0].key
	model.Selected = 0
	model.Rows = append([]Row{{
		Key: "job-0", Verdict: "working", Idle: "0s", Step: "api-checked-2",
	}}, model.Rows...)
	render()
	if model.Selected < 0 || model.Selected >= len(model.entries) {
		t.Fatalf("job cursor is out of range: %d of %d", model.Selected, len(model.entries))
	}
	if got := model.entries[model.Selected].key; got != want {
		t.Fatalf("job cursor is on %q, want %q", got, want)
	}
}

// TestSelectionDetailsAreAnchoredByTextNotIndex pins the selection column's
// anchor: it is found by what the line says, with its styling ignored, and the
// occurrence nearest the old position wins when a line repeats.
func TestSelectionDetailsAreAnchoredByTextNotIndex(t *testing.T) {
	lines := []string{
		redStyle + "verdict" + resetStyle,
		boldStyle + "state" + resetStyle,
		"model",
		"state",
	}
	if got := indexInStripped(lines, "state", 1); got != 1 {
		t.Fatalf("indexInStripped(state) = %d, want the nearest occurrence at 1", got)
	}
	if got := indexInStripped(lines, "state", 4); got != 3 {
		t.Fatalf("indexInStripped(state, near 4) = %d, want 3", got)
	}
	if got := indexInStripped(lines, "absent", 0); got != -1 {
		t.Fatalf("indexInStripped(absent) = %d, want -1", got)
	}
	stripped := strippedLines(lines)
	if stripped[0] != "verdict" || stripped[1] != "state" {
		t.Fatalf("strippedLines = %q, want the text without escapes", stripped)
	}
}

// TestFollowOnTheRecordsPaneIsBrightYellow pins the records half of the colour:
// a following records cursor is black on bright yellow, not black on white.
func TestFollowOnTheRecordsPaneIsBrightYellow(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"alpha", "beta"}}
	model.Focus = FocusDetails
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}
	render()
	model.setDetailLineCursor(model.detailNewestRow())
	model.FollowDetails = true
	rows := render()
	row := ""
	for _, candidate := range rows {
		if strings.Contains(candidate, "beta") {
			row = candidate
		}
	}
	if row == "" {
		t.Fatal("the newest record line is not on screen")
	}
	if !strings.Contains(row, followStyle) {
		t.Fatalf("newest row = %q, want the follow style", row)
	}
	if strings.Contains(row, selectStyle) {
		t.Fatalf("newest row = %q, a following pane must not use the plain cursor", row)
	}
}

// historyRecord is a records pane carrying a history table, newest entry first,
// the way historyLines writes it.
func historyRecord() Record {
	return Record{
		History: []HistoryEntry{
			{Step: "planned-1", Agent: "planner", Instance: "inst-1"},
			{Step: "fixing-2", Agent: "fixer", Instance: "inst-2"},
			{Step: "fixing-1", Agent: "fixer", Instance: "inst-3"},
		},
		Whole: []string{
			"verdict   working",
			"history   3 instance(s), newest first",
			"          planned-1  planner  running",
			"          fixing-2   fixer    stopped shutdown",
			"          fixing-1   fixer    stopped shutdown",
		},
	}
}

// TestFollowStayOnTheNewestHistoryEntry reproduces the report: the records pane
// lists a history newest first, so the newest entry is the FIRST row under the
// heading. Pressing f on it must keep the cursor there, not carry it to the
// bottom of the table, which is the oldest entry.
func TestFollowStayOnTheNewestHistoryEntry(t *testing.T) {
	model := jobModel()
	model.Records = historyRecord()
	model.Focus = FocusDetails
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}
	render()
	newest := -1
	for at, row := range model.details {
		if strings.Contains(row.source, "planned-1") {
			newest = at
		}
	}
	if newest < 0 {
		t.Fatal("the newest entry is not in the record")
	}
	model.setDetailLineCursor(newest)
	model.key("follow")
	if !model.FollowDetails {
		t.Fatal("f did not enable follow on the records pane")
	}
	if at := model.DetailCursor; at < 0 || at >= len(model.details) ||
		!strings.Contains(model.details[at].source, "planned-1") {
		t.Fatalf("cursor moved to %q, want it to stay on the newest history entry",
			model.details[max(at, 0)].source)
	}
}

// TestFollowTakesANewHistoryEntryAtTheTop pins the follow itself on a history: a
// new instance lands at the top of the table, and the cursor goes with it.
func TestFollowTakesANewHistoryEntryAtTheTop(t *testing.T) {
	model := jobModel()
	model.Records = historyRecord()
	model.Focus = FocusDetails
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}
	render()
	for at, row := range model.details {
		if strings.Contains(row.source, "planned-1") {
			model.setDetailLineCursor(at)
		}
	}
	if !model.detailAtNewest() {
		t.Fatal("the newest history entry was not recognised as the newest row")
	}
	model.FollowDetails = true
	model.adoptRecords(Record{
		History: []HistoryEntry{
			{Step: "planned-2", Agent: "planner", Instance: "inst-4"},
			{Step: "planned-1", Agent: "planner", Instance: "inst-1"},
			{Step: "fixing-2", Agent: "fixer", Instance: "inst-2"},
			{Step: "fixing-1", Agent: "fixer", Instance: "inst-3"},
		},
		Whole: []string{
			"verdict   working",
			"history   4 instance(s), newest first",
			"          planned-2  planner  running",
			"          planned-1  planner  stopped shutdown",
			"          fixing-2   fixer    stopped shutdown",
			"          fixing-1   fixer    stopped shutdown",
		},
	}, "job-1")
	rows := render()
	at := model.DetailCursor
	if at < 0 || at >= len(model.details) || !strings.Contains(model.details[at].source, "planned-2") {
		t.Fatalf("cursor is on row %d, want the new top entry (planned-2)", at)
	}
	row := ""
	for _, candidate := range rows {
		if strings.Contains(candidate, "planned-2") {
			row = candidate
		}
	}
	if !strings.Contains(row, followStyle) {
		t.Fatalf("new top entry = %q, want the follow style", row)
	}
}

// TestFollowIsOfferedOnlyOnTheNewestRow pins the rule the key has to obey: f acts
// only on the newest row, and the legend names it only there. A key that would do
// nothing is not offered, so its absence is the signal that the cursor is not on
// the newest entry.
func TestFollowIsOfferedOnlyOnTheNewestRow(t *testing.T) {
	model := jobModel()
	model.Records = historyRecord()
	model.Focus = FocusDetails
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)

	// The strip is not a record row at all.
	model.setDetailCursor(0)
	model.key("follow")
	if model.FollowDetails {
		t.Fatal("f enabled follow with the cursor on the log strip")
	}
	if bar := model.hintBar(); strings.Contains(bar, "f)ollow") {
		t.Fatalf("legend = %q, want no follow key off the newest row", bar)
	}

	// An older history entry is not the newest row either.
	oldest := -1
	for at, row := range model.details {
		if strings.Contains(row.source, "fixing-1") {
			oldest = at
		}
	}
	model.setDetailLineCursor(oldest)
	model.key("follow")
	if model.FollowDetails {
		t.Fatal("f enabled follow on an older history entry")
	}
	if bar := model.hintBar(); strings.Contains(bar, "f)ollow") {
		t.Fatalf("legend = %q, want no follow key on an older entry", bar)
	}

	// On the newest entry it is offered, and it works.
	model.setDetailLineCursor(model.detailNewestRow())
	if bar := model.hintBar(); !strings.Contains(bar, "f)ollow") {
		t.Fatalf("legend = %q, want the follow key on the newest entry", bar)
	}
	model.key("follow")
	if !model.FollowDetails {
		t.Fatal("f did not enable follow on the newest entry")
	}
	if bar := model.hintBar(); !strings.Contains(bar, "f)ollow=on") {
		t.Fatalf("legend = %q, want f)ollow=on", bar)
	}

	// The log pane follows the same rule.
	model.Focus = FocusLogs
	model.Log = []string{"one", "two", "three"}
	model.LogCursor = 1 // an older row
	model.key("follow")
	if model.FollowLogs {
		t.Fatal("f enabled follow on an older log row")
	}
	model.LogCursor = 0 // the newest row
	model.key("follow")
	if !model.FollowLogs {
		t.Fatal("f did not enable follow on the newest log row")
	}
}

// historyLogPane is the slice historyLog returns for history/<instance>.log:
// activity oldest first, with the identity banner appended last so that it reads
// first once the pane reverses the log.
func historyLogPane() []string {
	return []string{
		"=== launch.log ===",
		"launch line",
		"",
		"=== tool calls and turns ===",
		"2026-12-12T20:12:52.169926898Z tool=execute phase=end",
		"2026-12-12T20:13:02.051470224Z tool=api-check_run_specs phase=start",
		"",
		"=== instance i-1 ===",
		"step: pull-request-1",
		"agent: agent-delivery",
		"run: apollo/x",
		"started: 2026-12-12T20:02:33Z",
		"stopped: no stop row recorded",
		"telemetry: /tmp/t",
	}
}

// TestFollowFromTheIdentityBannerTakesTheNewestActivity reproduces the report:
// the top rows of a history log are its identity banner, not activity, so the
// newest line is below them. Asking for follow on the banner must take it.
func TestFollowFromTheIdentityBannerTakesTheNewestActivity(t *testing.T) {
	model := jobModel()
	model.LogName = "history/i-1.log"
	model.Log = historyLogPane()
	model.Focus = FocusLogs
	model.LogCursor = 0 // the top row is the banner
	if !model.logOffersFollow() {
		t.Fatal("follow is not offered on the identity banner")
	}
	model.key("follow")
	if !model.FollowLogs {
		t.Fatal("f did not enable follow from the banner")
	}
	if !model.logAtNewest() {
		t.Fatalf("cursor is at %d, want the newest activity row (%d)", model.LogCursor, model.logNewestCursor())
	}
	if got := model.Log[model.logDataIndex()]; !strings.Contains(got, "api-check_run_specs") {
		t.Fatalf("cursor is on %q, want the newest activity row", got)
	}
	if model.logOffersFollow() && model.LogCursor > model.logNewestCursor() {
		t.Fatal("follow is offered below the newest activity row")
	}
}

// TestFollowTakesANewActivityRowBelowTheBanner pins the follow itself: a new line
// lands under the banner, and the cursor goes with it.
func TestFollowTakesANewActivityRowBelowTheBanner(t *testing.T) {
	model := jobModel()
	model.LogName = "history/i-1.log"
	model.Log = historyLogPane()
	model.Focus = FocusLogs
	model.LogCursor = model.logNewestCursor()
	model.FollowLogs = true
	// A new activity row is appended to the activity block, before the "" that
	// separates it from the banner.
	next := append([]string{}, model.Log[:6]...)
	next = append(next, "2026-12-12T20:13:09.0Z tool=execute phase=start")
	next = append(next, model.Log[6:]...)
	model.adoptLog(next)
	if !model.logAtNewest() {
		t.Fatalf("cursor is at %d, want the newest activity row (%d)", model.LogCursor, model.logNewestCursor())
	}
	if got := model.Log[model.logDataIndex()]; !strings.Contains(got, "20:13:09") {
		t.Fatalf("cursor is on %q, want the new activity row", got)
	}
}

// Remove is offered only on a completed job line in the closed group, and only
// while the job list holds the cursor.
func TestRemoveIsOfferedOnlyOnACompletedJobLine(t *testing.T) {
	model := jobModel()
	model.Rows[0].Verdict = "closed"
	model.Rows[0].WorkflowStatus = "terminal"
	model.Rows[0].Outcome = "not-reproducible"
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !model.CanRemove() {
		t.Fatal("a completed closed job line does not offer remove")
	}
	if hint := model.hintBar(); !strings.Contains(hint, "r)emove") || !strings.Contains(hint, "R refresh") || strings.Contains(hint, "r refresh") {
		t.Fatalf("hint = %q, want the remove and uppercase refresh bindings only", hint)
	}

	model.Focus = FocusLogs
	if model.CanRemove() {
		t.Fatal("another pane offered remove")
	}
	model.Focus = FocusJobs
	model.Rows[0].Verdict = "working"
	model.Rows[0].WorkflowStatus = "running"
	model.Rows[0].Outcome = ""
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if model.CanRemove() {
		t.Fatal("a working issue offered remove")
	}
	if hint := model.hintBar(); !strings.Contains(hint, "R refresh") || strings.Contains(hint, "r refresh") || strings.Contains(hint, "r)emove") {
		t.Fatalf("hint = %q, want only uppercase refresh on a working issue", hint)
	}
}

// Removing requires the y/n confirmation; declining leaves the callback
// untouched, and a failure is reported rather than counted as a removal.
func TestRemoveRequiresConfirmation(t *testing.T) {
	model := jobModel()
	model.Rows[0].Verdict = "succeeded"
	model.Rows[0].WorkflowStatus = "terminal"
	model.Rows[0].Outcome = "delivered"
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	calledLink, calledKey := "", ""
	model.Remove = func(link, key string) error {
		calledLink, calledKey = link, key
		return nil
	}
	if !model.key("remove") {
		t.Fatal("remove ended the loop")
	}
	if model.RemovePrompt != "job-1" || model.RemoveLink != "_succeeded" {
		t.Fatalf("prompt = %q/%q, want _succeeded/job-1", model.RemoveLink, model.RemovePrompt)
	}
	if hint := model.hintBar(); !strings.Contains(hint, "remove _succeeded/job-1? y/n") {
		t.Fatalf("hint = %q, want the confirmation prompt", hint)
	}
	if !model.key("no") {
		t.Fatal("declining ended the loop")
	}
	if calledKey != "" || model.RemovePrompt != "" || model.RemoveLink != "" {
		t.Fatalf("declining removed %q/%q with prompt %q/%q", calledLink, calledKey, model.RemoveLink, model.RemovePrompt)
	}

	model.key("remove")
	model.Remove = func(link, key string) error {
		calledLink, calledKey = link, key
		return errors.New("index unavailable")
	}
	model.key("yes")
	if calledKey != "job-1" || !strings.Contains(model.RemoveNotice, "remove failed") {
		t.Fatalf("failure = called %q/%q notice %q", calledLink, calledKey, model.RemoveNotice)
	}
	if model.RemoveRequested {
		t.Fatal("a failed removal requested a refresh")
	}

	model.Remove = func(link, key string) error {
		calledLink, calledKey = link, key
		return nil
	}
	model.key("remove")
	model.key("yes")
	if calledLink != "_succeeded" || calledKey != "job-1" || !model.RemoveRequested || model.RemovePrompt != "" || model.RemoveLink != "" {
		t.Fatalf("confirmation = called %q/%q requested %v prompt %q/%q", calledLink, calledKey, model.RemoveRequested, model.RemoveLink, model.RemovePrompt)
	}
	if !strings.Contains(model.RemoveNotice, "removed _succeeded/job-1") {
		t.Fatalf("notice = %q", model.RemoveNotice)
	}
}

// A closed non-delivery row in the closed group is removable from _closed.
func TestRemoveClosedRequiresConfirmation(t *testing.T) {
	model := jobModel()
	model.Rows[0].Verdict = "closed"
	model.Rows[0].WorkflowStatus = "terminal"
	model.Rows[0].Outcome = "not-reproducible"
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	calledLink, calledKey := "", ""
	model.Remove = func(link, key string) error {
		calledLink, calledKey = link, key
		return nil
	}
	model.key("remove")
	if model.RemovePrompt != "job-1" || model.RemoveLink != "_closed" {
		t.Fatalf("prompt = %q/%q, want _closed/job-1", model.RemoveLink, model.RemovePrompt)
	}
	if hint := model.hintBar(); !strings.Contains(hint, "remove _closed/job-1? y/n") {
		t.Fatalf("hint = %q, want the closed confirmation prompt", hint)
	}
	model.key("yes")
	if calledLink != "_closed" || calledKey != "job-1" || !model.RemoveRequested || model.RemovePrompt != "" || model.RemoveLink != "" {
		t.Fatalf("confirmation = called %q/%q requested %v prompt %q/%q", calledLink, calledKey, model.RemoveRequested, model.RemoveLink, model.RemovePrompt)
	}
	if !strings.Contains(model.RemoveNotice, "removed _closed/job-1") {
		t.Fatalf("notice = %q", model.RemoveNotice)
	}
}

// Queued and failed are Eland route statuses: they are not live instances and
// must not be counted as such, but they remain visible on the board.
func TestQueuedAndFailedAreCountedApartFromLive(t *testing.T) {
	model := jobModel()
	model.Rows = append(model.Rows,
		Row{Key: "queue-1", Verdict: "queued", Idle: "-", Step: "queued-1"},
		Row{Key: "queue-2", Verdict: "failed", Idle: "-", Step: "failed-1"})
	tally := model.tally()
	for _, want := range []string{"1 live", "1 queued", "1 failed"} {
		if !strings.Contains(tally, want) {
			t.Fatalf("tally = %q, want %q", tally, want)
		}
	}
	if verdictStyle("queued") != cyanStyle || verdictStyle("failed") != redStyle {
		t.Fatal("queue statuses do not carry their specified colours")
	}
	if letter, _ := workflowLetter(Row{Verdict: "queued"}); letter != "q" {
		t.Fatalf("queued letter = %q, want q", letter)
	}
	if letter, _ := workflowLetter(Row{Verdict: "failed"}); letter != "?" {
		t.Fatalf("failed letter = %q, want ?", letter)
	}
}

// A suspended route is halted in its current state, not live. It has its own
// status and is not counted as a live instance, whether it waits on a question
// or on a lease.
func TestSuspendedIsAHaltedStatusNotLive(t *testing.T) {
	model := jobModel()
	model.Rows = append(model.Rows,
		Row{Key: "suspended-1", Verdict: "suspended", Idle: "-", Step: "pull-request-1"})
	tally := model.tally()
	for _, want := range []string{"1 live", "1 suspended"} {
		if !strings.Contains(tally, want) {
			t.Fatalf("tally = %q, want %q", tally, want)
		}
	}
	if verdictStyle("suspended") != yellowStyle {
		t.Fatal("a suspended route must read as needing attention")
	}
	if letter, _ := workflowLetter(Row{Verdict: "suspended"}); letter != "s" {
		t.Fatalf("suspended letter = %q, want s", letter)
	}
	if letter, _ := workflowLetter(Row{Verdict: "closed"}); letter != "t" {
		t.Fatalf("closed letter = %q, want t", letter)
	}
	if workflowStyle("suspended", "") != yellowStyle ||
		workflowStyle("terminal", "delivered") != yellowStyle ||
		workflowStyle("terminal", "superseded") != yellowStyle ||
		workflowStyle("running", "") != greenStyle {
		t.Fatal("the workflow palette does not follow the execution status")
	}
}

// A suspended job says why it is suspended: the workflow record names the
// reason, the elapsed time and any lease or dependency wait.
func TestDescriptionExplainsWhyASuspendedJobIsHeld(t *testing.T) {
	model := jobModel()
	model.Records = Record{
		Whole:      []string{"verdict   suspended (verdict-stalled)", "leaf      proj/00/00/00/01/proj-00000001"},
		Suspension: "The route is suspended 28h 30m at pull-request (agent-delivery). Reason: lease. Pending lease: build:global.",
	}
	model.Focus = FocusDetails
	model.DetailCursor = 1
	got := model.Render(200, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if !strings.Contains(got, "Why this job is suspended") || !strings.Contains(got, "suspended 28h 30m") ||
		!strings.Contains(got, "Reason: lease") {
		t.Fatalf("suspension reason missing: %q", got)
	}
	if strings.Contains(got, "Why this job is blocked") {
		t.Fatalf("a suspended route was described with the retired blocked note: %q", got)
	}
}

// rowContaining returns the first rendered row containing text, or "".
func rowContaining(rows []string, text string) string {
	for _, row := range rows {
		if strings.Contains(row, text) {
			return row
		}
	}
	return ""
}

// The collection strip sits immediately above the history header, in the same
// record column, and its label is lowercase.
func TestCollectionStripSitsImmediatelyAboveHistory(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{
		"verdict   working (verdict-working)",
		LogStripMarker,
		"history   1 instance(s), newest first",
		"          planned-1  planner  inst-1  running",
	}}
	model.LogNames = []string{"@attempts", "@interventions", "@session"}
	model.LogName = "@attempts"
	model.Focus = FocusDetails
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	strip, history := -1, -1
	for index, row := range rows {
		if strings.Contains(row, "logs      [@attempts]") {
			strip = index
		}
		if strings.Contains(row, "history   1 instance(s), newest first") {
			history = index
		}
	}
	if strip < 0 || history < 0 {
		t.Fatalf("strip=%d history=%d rows=%q", strip, history, rows[8:12])
	}
	if strip+1 != history {
		t.Fatalf("strip row %d, history row %d; want the strip immediately above history", strip, history)
	}
	if strings.Contains(rows[strip], "LOGS") {
		t.Fatalf("strip = %q, want the lowercase label", rows[strip])
	}
}

// The history row no longer shows the instance id, so the row's position — not
// its step — selects the History entry. Two runs may legitimately repeat a step
// id, and each row must still select its own instance log.
func TestHistorySelectionUsesRowPositionNotStep(t *testing.T) {
	model := jobModel()
	model.Records = Record{
		History: []HistoryEntry{
			{Step: "planned-1", Agent: "planner", Instance: "new-inst"},
			{Step: "planned-1", Agent: "planner", Instance: "old-inst"},
		},
		Whole: []string{
			"history   2 instance(s), newest first",
			"          planned-1  planner  running",
			"          planned-1  planner  stopped shutdown",
		},
	}
	model.Focus = FocusDetails
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)

	model.DetailCursor = 1
	if got := model.selectedHistoryInstance(); got != "new-inst" {
		t.Fatalf("newest row selects %q, want new-inst", got)
	}
	model.DetailCursor = 2
	if got := model.selectedHistoryInstance(); got != "old-inst" {
		t.Fatalf("older row selects %q, want old-inst", got)
	}
}

// The questions tally is green only when nothing needs attention; an open
// question or escalation makes the whole tally yellow.
func TestQuestionTallyColours(t *testing.T) {
	model := testModel()
	model.Questions = nil
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[1], greenStyle) || !strings.Contains(rows[1], "0q") ||
		!strings.Contains(rows[1], "pending") || !strings.Contains(rows[1], "0 resolved") {
		t.Fatalf("zero tally = %q, want green pending/resolved counters", rows[1])
	}
	model.Questions = []Question{{Open: true, Answerable: false}}
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[1], yellowStyle) || !strings.Contains(rows[1], "1q") ||
		!strings.Contains(rows[1], "0e") {
		t.Fatalf("open question tally = %q, want yellow", rows[1])
	}
	model.Questions = []Question{{Status: "asked"}}
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[1], yellowStyle) || !strings.Contains(rows[1], "1q") {
		t.Fatalf("asked question tally = %q, want yellow", rows[1])
	}
	model.Questions = []Question{{Open: true, Answerable: true}}
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[1], yellowStyle) || !strings.Contains(rows[1], "1e") {
		t.Fatalf("escalation tally = %q, want yellow", rows[1])
	}
	model.Questions = []Question{{Kind: "decision", Status: "answered", Open: false}}
	rows = split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[1], greenStyle) || !strings.Contains(rows[1], "1 resolved") ||
		strings.Contains(rows[1], "1q") {
		t.Fatalf("resolved decision tally = %q, want green with resolved", rows[1])
	}
}

// Pending escalations and decisions require a human, so their number and label
// get white-on-red highlight; pending questions alone stay yellow.
func TestQuestionTallyHighlightsHumanCounters(t *testing.T) {
	model := testModel()
	model.Questions = []Question{{Open: true, Answerable: true}}
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[1], alertStyle+"1e"+resetStyle) {
		t.Fatalf("escalation tally = %q, want 1e highlighted", rows[1])
	}
	if strings.Contains(rows[1], alertStyle+"0d"+resetStyle) {
		t.Fatalf("escalation tally = %q, highlighted zero decisions", rows[1])
	}

	model.Questions = []Question{{Kind: "decision", Status: "OPEN", Open: true}}
	rows = split(model.Render(243, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[1], alertStyle+"1 decision pending"+resetStyle) {
		t.Fatalf("decision tally = %q, want the decision number and label highlighted", rows[1])
	}

	model.Questions = []Question{
		{Open: true, Answerable: true},
		{Kind: "decision", Status: "OPEN", Open: true},
	}
	rows = split(model.Render(243, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(rows[1], alertStyle+"1 escalation pending"+resetStyle) ||
		!strings.Contains(rows[1], alertStyle+"1 decision pending"+resetStyle) {
		t.Fatalf("both counters tally = %q, want escalation and decision highlighted", rows[1])
	}

	plain := split(model.Render(243, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if strings.Contains(plain[1], "\x1b[") {
		t.Fatalf("no-colour tally carries an escape: %q", plain[1])
	}
}

// A job row waiting on a human (a decision suspension or an escalation) is
// highlighted across the whole left-pane line with the tally's alert style; a
// plain question/arbiter wait is not.
func TestHumanWaitJobRowsHighlightTheWholeLine(t *testing.T) {
	model := jobModel()
	model.Rows = []Row{
		{Key: "job-sd", Verdict: "suspended", WorkflowStatus: "suspended", SuspensionReason: "decision",
			Workflow: "suspended 20m", Idle: "20m", Step: "disposition"},
		{Key: "job-sq", Verdict: "suspended", WorkflowStatus: "suspended", SuspensionReason: "question",
			Workflow: "suspended 5m", Idle: "5m", Step: "implemented-1",
			Escalation: &Escalation{Ticket: 10, CorrelationID: "q-1", Question: "Proceed?"}},
		{Key: "job-wait", Verdict: "suspended", WorkflowStatus: "suspended", SuspensionReason: "question",
			Workflow: "suspended 1m", Idle: "1m", Step: "planned-1"},
	}
	render := func() []string {
		return split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	}
	listPart := func(row string) string { return strings.SplitN(row, " | ", 2)[0] }
	rows := render()
	first, second, third := listPart(rows[9]), listPart(rows[10]), listPart(rows[11])
	if !strings.HasPrefix(first, alertCursorStyle) || strings.Contains(first, alertStyle) {
		t.Fatalf("selected decision row = %q, want the reversed alert cursor style", first)
	}
	if !strings.HasPrefix(second, alertStyle) || strings.Contains(second, alertCursorStyle) {
		t.Fatalf("unselected escalation row = %q, want the normal alert style", second)
	}
	if !strings.Contains(first, "sd") || !strings.Contains(second, "sq") {
		t.Fatalf("highlighted rows lost their ST codes: %q / %q", first, second)
	}
	if strings.Contains(third, alertStyle) || strings.Contains(third, alertCursorStyle) {
		t.Fatalf("arbiter-wait row = %q, must not require a human", third)
	}
	// Moving the cursor off the alert row restores its normal alert style and
	// reverses the row the cursor now sits on.
	model.key("down")
	rows = render()
	first, second = listPart(rows[9]), listPart(rows[10])
	if !strings.HasPrefix(first, alertStyle) || !strings.HasPrefix(second, alertCursorStyle) {
		t.Fatalf("after moving cursor: first=%q second=%q, want normal alert then reversed cursor alert", first, second)
	}
	model.Focus = FocusDetails
	rows = render()
	first = listPart(rows[9])
	if !strings.HasPrefix(first, alertStyle) || strings.Contains(first, alertCursorStyle) {
		t.Fatalf("unfocused selected alert row = %q, want the normal alert style", first)
	}
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if strings.Contains(listPart(plain[9]), "\x1b[") {
		t.Fatalf("no-colour human row carries an escape: %q", plain[9])
	}
}

// Moving the cursor out of the job list keeps the status and verdict colours on
// the unselected job lines.
func TestJobColoursStayWhenCursorLeavesPane(t *testing.T) {
	model := jobModel()
	model.Rows = append(model.Rows, Row{
		Key: "job-2", Verdict: "stalled", Idle: "20m0s", Step: "api-checked-2",
	})
	focused := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	model.Focus = FocusDetails
	unfocused := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	// Row index 9 is the selected job-1 (cursor/selection style); row 10 is
	// unselected job-2, whose verdict colour must survive focus leaving the pane.
	if !strings.Contains(unfocused[9], selectionStyle) {
		t.Fatalf("selected job line lost its unfocused selection mark: %q", unfocused[9])
	}
	if !strings.Contains(focused[10], verdictStyle("stalled")) ||
		!strings.Contains(unfocused[10], verdictStyle("stalled")) {
		t.Fatalf("job-2 lost its verdict colour with focus=%d: focused=%q unfocused=%q", model.Focus, focused[10], unfocused[10])
	}
}

// Every vertical pane divider in the header and body carries the same
// black-on-cyan style as the title bar when colour is enabled, and stays plain
// text without colour.
func TestPaneDividersUseTitleBarStyle(t *testing.T) {
	model := jobModel()
	model.Records = Record{Whole: []string{"state     executing"}}
	coloured := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	plain := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	styled := paneDivider(" | ", true)
	if styled != titleBarStyle+" | "+resetStyle {
		t.Fatalf("paneDivider = %q, want the title-bar style", styled)
	}
	// Rows 2-7 (header cells) plus rows 10-29 (one per body row) carry dividers;
	// the title bar row 9 is already one continuous title bar, and the tab row 8
	// has no divider.
	for _, index := range []int{1, 2, 3, 4, 5, 6, HeaderBandRows} {
		if !strings.Contains(coloured[index], styled) {
			t.Fatalf("row %d lacks styled dividers: %q", index+1, coloured[index])
		}
		if strings.Contains(plain[index], "\x1b[") {
			t.Fatalf("row %d carries colour with --no-color: %q", index+1, plain[index])
		}
	}
	for index := HeaderBandRows; index < len(coloured)-1; index++ {
		if !strings.Contains(coloured[index], styled) {
			t.Fatalf("body row %d lacks styled dividers: %q", index+1, coloured[index])
		}
	}
}

// The Workflows far-right pane leads the progress analysis with the selected
// issue's title in bold and its description when one is recorded. A row without
// metadata keeps the old layout.
func TestProgressAnalysisShowsIssueTitleAndDescription(t *testing.T) {
	model := testModel()
	model.Rows[0].Title = "A clear issue title"
	model.Rows[0].Description = "A description that should appear under the title."
	model.SetAnalysis("blesbok-00000002", []AnalysisLine{{Text: "analysis body"}})
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	right := func(row string) string {
		index := strings.LastIndex(row, " | ")
		if index < 0 {
			return ""
		}
		return row[index+3:]
	}
	titleRow := -1
	progressRow := -1
	var description strings.Builder
	for index, row := range rows[HeaderBandRows : len(rows)-1] {
		cell := right(row)
		if strings.Contains(cell, "A clear issue title") {
			titleRow = index
			if !strings.Contains(cell, boldStyle+"A clear issue title"+resetStyle) {
				t.Fatalf("title row = %q, want bold title", cell)
			}
		}
		if strings.Contains(cell, "PROGRESS ANALYSIS") {
			progressRow = index
			break
		}
		if titleRow >= 0 && index > titleRow {
			description.WriteString(cell)
		}
	}
	if titleRow < 0 || progressRow < 0 || titleRow >= progressRow {
		t.Fatalf("title row %d, progress row %d: title must appear above PROGRESS ANALYSIS", titleRow, progressRow)
	}
	for _, want := range []string{"description that should appear under", "the title."} {
		if !strings.Contains(description.String(), want) {
			t.Fatalf("description missing %q from far-right pane: %q", want, description.String())
		}
	}

	plain := testModel()
	plain.SetAnalysis("blesbok-00000002", []AnalysisLine{{Text: "analysis body"}})
	plainRows := split(plain.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	found := false
	for _, row := range plainRows[HeaderBandRows : len(plainRows)-1] {
		if strings.Contains(right(row), "PROGRESS ANALYSIS") {
			found = true
		}
	}
	if !found {
		t.Fatal("rows without title/description lost PROGRESS ANALYSIS")
	}
}

// The description excerpt stops at the first five lines or the first 256
// characters, whichever comes first, and marks truncation with an ellipsis.
func TestIssueDescriptionIsTrimmedToFiveLinesOr256Chars(t *testing.T) {
	short := "short description"
	if got := trimIssueDescription(short, 5, 256); got != short {
		t.Fatalf("short description = %q, want unchanged", got)
	}

	lines := "one\ntwo\nthree\nfour\nfive\nsix\nseven"
	if got := trimIssueDescription(lines, 5, 256); got != "one\ntwo\nthree\nfour\nfive…" {
		t.Fatalf("six-line description = %q", got)
	}

	exactFive := "one\ntwo\nthree\nfour\nfive\n"
	if got := trimIssueDescription(exactFive, 5, 256); got != "one\ntwo\nthree\nfour\nfive" {
		t.Fatalf("five-line description = %q, want no ellipsis", got)
	}

	long := strings.Repeat("x", 300)
	got := trimIssueDescription(long, 5, 256)
	if got != strings.Repeat("x", 256)+"…" {
		t.Fatalf("long description length = %d, want 256 characters plus ellipsis", len([]rune(got)))
	}

	multiLong := strings.Repeat("a", 260) + "\nsecond"
	got = trimIssueDescription(multiLong, 5, 256)
	if got != strings.Repeat("a", 256)+"…" {
		t.Fatalf("multi-line over 256 chars = %d runes, want 256 plus ellipsis", len([]rune(got)))
	}
}

func TestProgressAnalysisDescriptionExcerptRendersEllipsis(t *testing.T) {
	model := testModel()
	model.Rows[0].Title = "Title"
	model.Rows[0].Description = "line one\nline two\nline three\nline four\nline five\nline six must not appear"
	model.SetAnalysis("blesbok-00000002", []AnalysisLine{{Text: "analysis body"}})
	rows := split(model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	var right strings.Builder
	for _, row := range rows[HeaderBandRows : len(rows)-1] {
		index := strings.LastIndex(row, " | ")
		if index >= 0 {
			right.WriteString(row[index+3:])
			right.WriteByte('\n')
		}
	}
	got := right.String()
	if !strings.Contains(got, "line five…") {
		t.Fatalf("description excerpt lacks ellipsis: %q", got)
	}
	if strings.Contains(got, "line six") {
		t.Fatalf("description excerpt includes text after five lines: %q", got)
	}
}
