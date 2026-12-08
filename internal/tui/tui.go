// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

// Package tui renders the interactive view of a registry.
//
// The layout is the fleet board's, deliberately: a fixed eight-row header band
// that never scrolls and is never used for body rows, split at the pane divider.
// Rows 2-4 carry CPU, Memory and Swap on the left and the three filesystem
// gauges on the right; row 5 carries the process history beside the disk gauge;
// row 6 the load history beside a blank; row 7 the tree column headings beside
// SELECTED DETAILS; row 8 the verdict tally beside a blank. The last row is the
// control legend. Host metrics are host-local, so they stay live when the
// registry is stale or unreadable.
//
// The body is the live-instance list on the left and the selected instance's
// record on the right. Nothing here is decorated with data it did not read.
package tui

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	// MinimumWidth is the narrowest screen this view renders. At this width the
	// two panes are 70 columns each, and the 70-column pane floor is never
	// lowered.
	MinimumWidth = 143
	// MinimumHeight keeps enough body rows below the fixed header band.
	MinimumHeight = 14
	// WidthNotice is the exact message shown when the screen is too narrow.
	WidthNotice = "Unable to render with screen width < 143 characters"
	// HeaderBandRows is the fixed height of the header band: rows 1-8.
	HeaderBandRows = 8

	// WarnPercent and AlertPercent are the ONE definition of the shared
	// percentage-gauge thresholds: green below 80, yellow from 80 to below 90,
	// and red from 90.
	WarnPercent  = 80.0
	AlertPercent = 90.0

	verdictWidth = 11
	idleWidth    = 7
	stateWidth   = 11
	minTreeWidth = 70
)

const (
	resetStyle  = "\x1b[0m"
	greenStyle  = "\x1b[32m"
	yellowStyle = "\x1b[33m"
	redStyle    = "\x1b[31m"
	cyanStyle   = "\x1b[36m"
	boldStyle   = "\x1b[1m"
	selectStyle = "\x1b[7m"
	// titleBarStyle is black on cyan: the pane title bar is one bar with one
	// colour, not two cells that happen to be inverted.
	titleBarStyle = "\x1b[30;46m"
)

// unavailableText is the single placeholder for a gauge with no value. It is
// deliberately distinct from a zero reading.
const unavailableText = "Unavailable"

// noRowsText is what the log pane says when the chosen collection has no rows. It
// is not a placeholder for a read: a read leaves the previous rows alone.
const noRowsText = "(no rows)"

// Focus values name the pane holding the cursor.
const (
	FocusTree = iota
	FocusDetails
	FocusLogs
)

// SelectedLog is the collection the log pane is showing.
func (m *Model) SelectedLog() string { return m.LogName }

// logNameIndex is where the chosen log sits in the leaf's collections, or -1 when
// this leaf does not publish it.
func (m *Model) logNameIndex() int {
	for index, name := range m.LogNames {
		if name == m.LogName {
			return index
		}
	}
	return -1
}

// adoptLogNames records the collections the leaf publishes and keeps the chosen
// log when this leaf has it. It reports whether the log being shown changed, which
// is true only when the reader's choice was not available here.
func (m *Model) adoptLogNames(names []string) bool {
	m.LogNames = names
	if m.logNameIndex() >= 0 {
		return false
	}
	m.LogName = ""
	if len(names) > 0 {
		m.LogName = names[0]
	}
	return true
}

// moveLogChoice moves the chosen log along the leaf's collections.
//
// The choice is a name, not a position: it is the name that travels with the
// reader from job to job, and the position is only where that name happens to sit
// in this leaf's list.
func (m *Model) moveLogChoice(delta int) {
	if len(m.LogNames) == 0 {
		return
	}
	at := m.logNameIndex()
	if at < 0 {
		at = 0
	} else {
		at += delta
	}
	if at < 0 {
		at = 0
	}
	if at >= len(m.LogNames) {
		at = len(m.LogNames) - 1
	}
	m.LogName = m.LogNames[at]
	m.LogCursor, m.LogOffset = 0, 0
}

// Producer names one level of the job tree.
const (
	ProducerJob          = ""
	ProducerHartebeest   = "hartebeest"
	ProducerKlipspringer = "klipspringer"
	ProducerBlesbok      = "blesbok"
)

// Record is one job's records, one per producer, plus the whole of them.
type Record struct {
	Whole        []string
	Hartebeest   []string
	Klipspringer []string
	Blesbok      []string
	// Collections are the leaf's collections, which the log pane's selector lists.
	Collections []string
}

// Row is one live instance: the job line the tree is rooted at.
type Row struct {
	Key     string
	Issue   string
	Verdict string
	Idle    string
	State   string
	Agent   string
	Step    string
	// Children are the producers that recorded this job, outermost first:
	// Hartebeest, then Klipspringer, then Blesbok.
	Children []Node
}

// Node is one producer's contribution to a job.
//
// A node states what that producer recorded about the instance; Detail carries
// the lines a producer has that are too long for one, and Children are the
// producers below it. A node with neither is a leaf.
type Node struct {
	// ID is stable for the job and the producer, so a fold survives a refresh.
	ID string
	// Producer names the level this node is: "hartebeest", "klipspringer" or
	// "blesbok". Selecting the node selects that producer's record.
	Producer string
	// Label is the one line the tree shows for this producer.
	Label string
	// Children are the producers below it.
	Children []Node
}

// Model is the whole view state. It is a value the caller owns and the renderer
// reads; it holds no terminal handle and no clock.
type Model struct {
	// Root is the registry the rows were read from.
	Root string
	// ReadAt is when the rows were read. Zero means no read has completed.
	ReadAt time.Time
	// RecordAt is when the pane's records were read. The pane changes on its own
	// cycle — a record lands whenever it lands — so its change marks are recomputed
	// on this, not on ReadAt.
	RecordAt time.Time
	// Err is the last read failure. A failure marks the view stale; it never
	// empties it, because an unreadable registry is not an empty fleet.
	Err string
	// Rows are the live instances.
	Rows []Row
	// RecordPending reports that a read for the selected job is outstanding, so the
	// pane may be showing its previous answer.
	RecordPending bool
	// RecordKey names the job the pane's lines belong to, which may not be the
	// selected one while a read is outstanding.
	RecordKey string
	// Records are the selected job's records, one per producer. They are loaded for
	// the selection only, never for every row: the pane shows one job, and reading
	// every leaf to fill the rest is work no one sees.
	Records Record
	// Selected is the index of the highlighted row.
	Selected int
	// TreeOffset and DetailOffset are the scroll positions of the two panes.
	TreeOffset   int
	DetailOffset int
	// DetailCursor is the line of the details pane the cursor is on. Exactly one
	// pane shows a cursor, and it is the one with focus.
	DetailCursor int
	// paneRows is how many body rows the last frame had, so a cursor move can keep
	// itself visible without a render.
	paneRows int
	// Focus is the pane holding the cursor: the tree, the records, or the log.
	Focus int
	// LogNames are the collections the selected leaf has, which the records
	// pane's first row lists. LogName is the chosen one, held by name so moving
	// through the tree does not change which log is being read.
	LogNames []string
	LogName  string
	// Log is the chosen collection's rows, oldest first; the pane draws it newest
	// first. LogCursor is the line the cursor is on and LogOffset the first line
	// the pane shows, both counted back from the newest row, so selecting and
	// scrolling share one coordinate.
	Log        []string
	LogCursor  int
	LogOffset  int
	LogPending bool
	// logBody is how many log lines the last frame showed, so a cursor move can
	// keep itself visible without a render.
	logBody int
	// Closed holds the node ids the user has folded. Everything starts open, so
	// the tree answers the question it exists for before a key is pressed.
	Closed map[string]bool
	// entries is the flattened tree from the last frame, so a key acts on exactly
	// what is on screen.
	entries []entry
	// marks names the lines that changed at the last registry read, held until the
	// next one.
	marks changeMarks
}

// changeMarks is what moved at the last registry read.
//
// It is keyed by entity — a node's id, a detail line's label — not by screen row,
// because a scroll, a fold or a resize moves rows without changing anything, and a
// row-keyed diff would mark the whole pane every time the cursor moved.
type changeMarks struct {
	treeAt     time.Time
	detailAt   time.Time
	tree       map[string]bool
	detail     map[string]bool
	prevTree   map[string]string
	prevDetail map[string]string
}

// trackChanges recomputes the marks when a new read has landed and leaves them
// alone otherwise, so a mark persists until that line changes again rather than
// until the next keypress, scroll or fold.
//
// The tree and the pane change on different cycles — the registry on its refresh,
// the pane whenever its record lands — so each is tracked against its own read.
func (m *Model) trackChanges(wrapped []wrappedLine) {
	m.trackTree()
	m.trackDetail(wrapped)
}

// trackTree marks the tree lines that moved at the last registry read.
func (m *Model) trackTree() {
	if m.ReadAt.IsZero() {
		return
	}
	if !m.marks.treeAt.IsZero() && m.marks.treeAt.Equal(m.ReadAt) {
		return
	}
	tree := make(map[string]string, len(m.entries))
	for _, visible := range m.entries {
		tree[visible.id] = visible.content
	}
	if m.marks.treeAt.IsZero() {
		// The first read is not a change: marking it would bold the whole screen.
		m.marks.tree = nil
	} else {
		m.marks.tree = changedKeys(m.marks.prevTree, tree)
	}
	m.marks.prevTree, m.marks.treeAt = tree, m.ReadAt
}

// trackDetail marks the pane's sections that moved when its record last landed.
func (m *Model) trackDetail(wrapped []wrappedLine) {
	if m.RecordAt.IsZero() {
		return
	}
	if !m.marks.detailAt.IsZero() && m.marks.detailAt.Equal(m.RecordAt) {
		return
	}
	detail := map[string]string{}
	for _, row := range wrapped {
		if row.label != "" {
			detail[row.label] = row.text
		}
	}
	if m.marks.detailAt.IsZero() {
		m.marks.detail = nil
	} else {
		m.marks.detail = changedKeys(m.marks.prevDetail, detail)
	}
	m.marks.prevDetail, m.marks.detailAt = detail, m.RecordAt
}

// changedKeys returns the keys present in both snapshots whose value differs.
// A line that has appeared or disappeared is not marked: the reader is looking for
// what moved, not for what the last read did not have.
func changedKeys(before, now map[string]string) map[string]bool {
	changed := map[string]bool{}
	for key, value := range now {
		if previous, known := before[key]; known && previous != value {
			changed[key] = true
		}
	}
	return changed
}

// entry is one visible line of the tree.
type entry struct {
	// id is the node a fold acts on; a detail line folds its owning producer.
	id string
	// key is the live instance the line belongs to.
	key  string
	text string
	// content is the line without its fold marker, which is what a change is
	// measured against: folding a node must not read as the node changing.
	content string
	// job marks the root line, which is laid out in columns rather than indented.
	job   bool
	depth int
	// producer is the level this line belongs to; empty on the job line, which
	// shows the whole record.
	producer string
}

// markerWidth is the room a fold marker takes on every tree line, so the columns
// beneath a job line up with it.
const markerWidth = 2

// foldMarker is the open or closed marker, and treeBlankMarker holds its place on a
// line that cannot be folded.
const (
	foldOpen        = "▾ "
	foldClosed      = "▸ "
	treeBlankMarker = "  "
)

func foldMarker(open bool) string {
	if open {
		return foldOpen
	}
	return foldClosed
}

// nodeOpen reports whether a node is expanded.
func (m *Model) nodeOpen(id string) bool { return !m.Closed[id] }

// fold toggles one node.
func (m *Model) fold(id string) {
	if id == "" {
		return
	}
	if m.Closed == nil {
		m.Closed = map[string]bool{}
	}
	m.Closed[id] = !m.Closed[id]
}

// setOpen opens or closes one node.
func (m *Model) setOpen(id string, open bool) {
	if id == "" {
		return
	}
	if m.Closed == nil {
		m.Closed = map[string]bool{}
	}
	m.Closed[id] = !open
}

// flatten turns the tree into the visible lines, honouring every fold.
func (m *Model) flatten(left int) []entry {
	var out []entry
	for _, row := range m.Rows {
		marker := treeBlankMarker
		if len(row.Children) > 0 {
			marker = foldMarker(m.nodeOpen(row.Key))
		}
		content := columns(row, left-markerWidth)
		out = append(out, entry{id: row.Key, key: row.Key, text: marker + content, content: content, job: true})
		if !m.nodeOpen(row.Key) {
			continue
		}
		out = appendNodes(out, row.Children, 1, row.Key, m)
	}
	return out
}

func appendNodes(out []entry, nodes []Node, depth int, key string, m *Model) []entry {
	// A node sits one level below its owner: depth 1 is the first producer under the
	// job line, and its marker starts where the job's label does.
	indent := strings.Repeat("  ", depth)
	for _, node := range nodes {
		hasBody := len(node.Children) > 0
		open := m.nodeOpen(node.ID)
		marker := ""
		switch {
		case !hasBody:
			marker = treeBlankMarker
		default:
			marker = foldMarker(open)
		}
		out = append(out, entry{id: node.ID, key: key, depth: depth, producer: node.Producer,
			text: indent + marker + node.Label, content: node.Label})
		if !open {
			continue
		}
		out = appendNodes(out, node.Children, depth+1, key, m)
	}
	return out
}

// detailsHeading names what the pane is showing, so a reader knows which level
// the lines came from without looking back at the tree.
func (m *Model) detailsHeading() string {
	heading := "SELECTED DETAILS"
	switch m.selectedProducer() {
	case ProducerHartebeest:
		heading = "HARTEBEEST DETAILS"
	case ProducerKlipspringer:
		heading = "KLIPSPRINGER DETAILS"
	case ProducerBlesbok:
		heading = "BLESBOK DETAILS"
	}
	if m.RecordPending {
		// The lines below are the previous read. Say that, and say whose they are when
		// they are another job's: a record that is a second old is fine, one that is
		// silently attributed to the wrong job is not.
		if m.RecordKey != "" && m.RecordKey != m.SelectedKey() {
			heading += " · " + m.RecordKey + " · reading…"
		} else {
			heading += " · reading…"
		}
	}
	return heading
}

// paneLines is the record the details pane shows for the selected line.
//
// Selecting a producer shows that producer's record; selecting the job line shows
// all three, because the job is the whole of them.
func (m *Model) paneLines() []string {
	if len(m.Rows) == 0 {
		return nil
	}
	switch m.selectedProducer() {
	case ProducerHartebeest:
		return m.Records.Hartebeest
	case ProducerKlipspringer:
		return m.Records.Klipspringer
	case ProducerBlesbok:
		return m.Records.Blesbok
	}
	return m.Records.Whole
}

// selectedProducer names the level of the selected line, or "" for the job line.
func (m *Model) selectedProducer() string {
	if m.Selected < 0 || m.Selected >= len(m.entries) {
		return ProducerJob
	}
	return m.entries[m.Selected].producer
}

// focusName is the pane the cursor is in.
func (m *Model) focusName() string {
	switch m.Focus {
	case FocusDetails:
		return "details"
	case FocusLogs:
		return "logs"
	}
	return "tree"
}

// jq's palette, so a log line reads the way `jq -C` colours the same fields:
// keys bold blue, strings green, numbers and booleans in the terminal's default
// colour, and null bright black. The punctuation escapes jq uses around them are
// not needed here: the pane prints fields, not braces.
const (
	jqKey    = "\x1b[1;34m"
	jqString = "\x1b[0;32m"
	jqNull   = "\x1b[0;90m"
)

// logLine renders one log row in the log pane.
//
// The text is fitted first and coloured after, because line() sanitises control
// characters and would strip an escape sequence applied before it.
func logLine(text string, width int, colour bool) string {
	fitted := line(text, width)
	if !colour {
		return fitted
	}
	if strings.Contains(fitted, " unreadable: ") {
		// A message about a row, not the row: jq has no colour for this, and
		// green would read as a value that was recorded.
		return yellowStyle + fitted + resetStyle
	}
	return logColour(fitted)
}

// logColour styles a log line's fields: the collection and every name before an
// '=' are keys, and each value is coloured by its shape. The leading clock is
// left plain — it is the pane's own gutter, not a field of the row.
func logColour(text string) string {
	fields := strings.Split(text, " ")
	var out strings.Builder
	seen := 0
	for index, field := range fields {
		if index > 0 {
			out.WriteByte(' ')
		}
		if field == "" {
			continue
		}
		switch {
		case seen == 0 && isClock(field):
			out.WriteString(field)
		case seen == 0, seen == 1 && isClock(fields[0]):
			out.WriteString(jqKey + field + resetStyle)
		default:
			if name, value, named := strings.Cut(field, "="); named {
				out.WriteString(jqKey + name + "=" + resetStyle)
				out.WriteString(jqValue(value))
				break
			}
			out.WriteString(jqValue(field))
		}
		seen++
	}
	return out.String()
}

// jqValue colours a value the way jq colours the JSON it came from.
func jqValue(value string) string {
	switch {
	case value == "":
		return ""
	case value == "null" || value == "-":
		// The pane's own marker for an absent field stands where jq's null would.
		return jqNull + value + resetStyle
	case isNumber(value), value == "true", value == "false":
		// jq leaves numbers and booleans in the default colour.
		return value
	default:
		return jqString + value + resetStyle
	}
}

// isNumber reports whether a value is a bare integer.
func isNumber(value string) bool {
	if value == "" {
		return false
	}
	if value[0] == '-' {
		value = value[1:]
	}
	if value == "" {
		return false
	}
	for index := 0; index < len(value); index++ {
		if value[index] < '0' || value[index] > '9' {
			return false
		}
	}
	return true
}

// isClock reports whether a field is the pane's own "15:04:05" gutter.
func isClock(field string) bool {
	if len(field) != 8 || field[2] != ':' || field[5] != ':' {
		return false
	}
	for _, at := range []int{0, 1, 3, 4, 6, 7} {
		if field[at] < '0' || field[at] > '9' {
			return false
		}
	}
	return true
}

// inverse marks a line as the cursor, keeping the mark across the resets inside
// it: a coloured field ends with a reset, which would otherwise cancel the
// selection after the first word.
func inverse(text string, colour bool) string {
	if !colour {
		return text
	}
	return selectStyle + strings.ReplaceAll(text, resetStyle, resetStyle+selectStyle) + resetStyle
}

// bar renders a line as a pane title bar: black on cyan, the same band the column
// headings use, so a title reads as a title and not as coloured text.
func bar(text string, width int, colour bool) string {
	fitted := line(text, width)
	if !colour {
		return fitted
	}
	return titleBarStyle + fitted + resetStyle
}

// logStrip is the records pane's first row: the leaf's collections, with the one
// being shown marked. Moving the cursor along this row changes the log, so the log
// is chosen here rather than below, and does not follow the tree line.
func (m *Model) logStrip(width int, colour bool) string {
	const label = "LOGS "
	chosen := m.logNameIndex()
	entries := make([]string, len(m.LogNames))
	for index, name := range m.LogNames {
		if index == chosen {
			entries[index] = " [" + name + "] "
		} else {
			entries[index] = " " + name + " "
		}
	}
	// Window the strip so the chosen name stays on screen: a leaf with many
	// collections must not push the selection out of view, and the window must not
	// move while the cursor stays on one name.
	// The ellipsis that marks the hidden names costs two cells, and the chosen one
	// must fit after it, or windowing would hide the very entry it exists to show.
	const ellipsis = "… "
	first := 0
	if chosen >= 0 {
		for first < chosen && displayWidth(label)+displayWidth(ellipsis)+displayWidth(strings.Join(entries[first:chosen+1], "")) > width {
			first++
		}
	}
	var out strings.Builder
	used := displayWidth(label)
	out.WriteString(label)
	if len(entries) == 0 {
		// A leaf that publishes nothing still takes the cursor here: a pane with
		// focus must always show where the cursor is, or a reader cannot tell the
		// empty strip from an unfocused one.
		out.WriteString("(none)")
		used += displayWidth("(none)")
		if used < width {
			out.WriteString(strings.Repeat(" ", width-used))
		}
		if m.Focus == FocusDetails && m.DetailCursor == 0 {
			return style(out.String(), selectStyle, colour)
		}
		return out.String()
	}
	hidden := first > 0
	if hidden {
		out.WriteString(ellipsis)
		used += displayWidth(ellipsis)
	}
	for index := first; index < len(entries); index++ {
		text := entries[index]
		textWidth := displayWidth(text)
		if used+textWidth > width {
			break
		}
		// Inverse is the cursor, and only the focused pane shows one. The brackets
		// carry the selection when the cursor is elsewhere, and without colour.
		if index == chosen && m.Focus == FocusDetails && m.DetailCursor == 0 {
			out.WriteString(style(text, selectStyle, colour))
		} else {
			out.WriteString(text)
		}
		used += textWidth
	}
	if used < width {
		out.WriteString(strings.Repeat(" ", width-used))
	}
	return out.String()
}

// logHeading is the log pane's title bar: the pane and the collection it shows,
// drawn in the same band as every other pane heading.
func (m *Model) logHeading(width int) string {
	label := " LOGS · nothing published "
	if m.LogName != "" {
		label = " LOGS · " + m.LogName + " "
	}
	if m.LogPending && len(m.Log) == 0 {
		label += "reading… "
	}
	fill := width - displayWidth(label) - 2
	if fill < 0 {
		fill = 0
	}
	return "──" + label + strings.Repeat("─", fill)
}

// SelectedProducer names the level of the selected line, or "" for the job line.
func (m *Model) SelectedProducer() string { return m.selectedProducer() }

// moveDetailCursor moves the pane's cursor by delta and scrolls to keep it
// visible, so the highlight never leaves the screen while the pane has focus.
//
// The cursor runs over the pane's own first row — the log strip — as well as the
// record's lines: the strip is a list to be chosen from, so it takes the cursor
// like any other row.
func (m *Model) moveDetailCursor(delta int) {
	total := len(m.paneLines()) + 1
	m.DetailCursor += delta
	if m.DetailCursor < 0 {
		m.DetailCursor = 0
	}
	if m.DetailCursor >= total {
		m.DetailCursor = total - 1
	}
	line := m.DetailCursor - 1 // the record line the cursor is on; -1 is the strip
	rows := m.paneRows
	if rows <= 0 {
		rows = 1
	}
	if line < m.DetailOffset {
		m.DetailOffset = line
	}
	if m.DetailOffset < 0 {
		m.DetailOffset = 0
	}
	if line >= m.DetailOffset+rows {
		m.DetailOffset = line - rows + 1
	}
}

// setDetailCursor places the pane's cursor and scrolls to keep it visible.
func (m *Model) setDetailCursor(at int) { m.moveDetailCursor(at - m.DetailCursor) }

// moveLogCursor moves the log pane's line cursor and scrolls to keep it visible.
//
// The coordinate is counted back from the newest row, because that is how the
// pane draws: up moves toward the newest line, down toward the oldest.
func (m *Model) moveLogCursor(delta int) {
	if len(m.Log) == 0 {
		m.LogCursor, m.LogOffset = 0, 0
		return
	}
	m.LogCursor += delta
	if m.LogCursor < 0 {
		m.LogCursor = 0
	}
	if m.LogCursor >= len(m.Log) {
		m.LogCursor = len(m.Log) - 1
	}
	rows := m.logBody
	if rows <= 0 {
		rows = 1
	}
	if m.LogCursor < m.LogOffset {
		m.LogOffset = m.LogCursor
	}
	if m.LogCursor >= m.LogOffset+rows {
		m.LogOffset = m.LogCursor - rows + 1
	}
}

// setLogCursor places the log cursor and scrolls to keep it visible.
func (m *Model) setLogCursor(at int) { m.moveLogCursor(at - m.LogCursor) }

// SelectedID returns the node a fold would act on.
func (m *Model) SelectedID() string {
	if m.Selected < 0 || m.Selected >= len(m.entries) {
		return ""
	}
	return m.entries[m.Selected].id
}

func style(text, escape string, enabled bool) string {
	if !enabled || escape == "" {
		return text
	}
	return escape + text + resetStyle
}

// usageStyle colours a percentage. It is a visual usage cue, not an alert.
func usageStyle(v *float64) string {
	switch {
	case v == nil:
		return ""
	case *v >= AlertPercent:
		return redStyle
	case *v >= WarnPercent:
		return yellowStyle
	default:
		return greenStyle
	}
}

// verdictStyle colours a row by the verdict it reports. Only a working verdict
// is green; stalled is a measurement, not a fault, so it is yellow.
func verdictStyle(verdict string) string {
	switch verdict {
	case "working":
		return greenStyle
	case "stalled":
		return yellowStyle
	case "dead":
		return redStyle
	case "unmeasured":
		return cyanStyle
	default:
		return ""
	}
}

// headerRow joins one left and one right pane cell of the header band. Each cell
// is already exactly its pane width; colour is applied per cell so a gauge keeps
// its own usage colour independently of its neighbour.
func headerRow(left, right, leftStyle, rightStyle string, colour bool) string {
	return style(left, leftStyle, colour) + " | " + style(right, rightStyle, colour)
}

// titleBarRow renders one header row as a single continuous title bar: black
// text on a cyan background across both cells and the divider.
//
// One style covers the whole row, so the two halves cannot come out different
// colours. Focus is not marked on the bar — an attribute that changes the text
// colour would break the one thing the bar is for — and is reported by the
// control legend instead.
func titleBarRow(left, right string, colour bool) string {
	if !colour {
		return left + " | " + right
	}
	return titleBarStyle + left + " | " + right + resetStyle
}

// treeWidth splits the screen into the two panes.
func treeWidth(width int) int {
	left := (width - 3) / 2
	if left < minTreeWidth {
		left = minTreeWidth
	}
	return left
}

// titleText renders the view title, plus the style that marks stale data.
func (m *Model) titleText() (string, string) {
	state := "loading"
	if !m.ReadAt.IsZero() {
		state = "read " + m.ReadAt.UTC().Format("15:04:05 UTC")
	}
	if m.Err != "" {
		if !m.ReadAt.IsZero() {
			state = "STALE read " + m.ReadAt.UTC().Format("15:04:05 UTC") + "; refresh failed: " + clean(m.Err)
		} else {
			state = "registry unavailable: " + clean(m.Err)
		}
	}
	escape := boldStyle + cyanStyle
	if m.Err != "" {
		escape = boldStyle + yellowStyle
	}
	return "ORIBI · root: " + value(m.Root) + " · " + state, escape
}

// tally counts the verdicts, so the band states the shape of the fleet without
// the reader counting rows.
func (m *Model) tally() string {
	if len(m.Rows) == 0 {
		return "no live instances"
	}
	order := []string{"working", "stalled", "dead", "unmeasured"}
	counts := map[string]int{}
	for _, row := range m.Rows {
		counts[row.Verdict]++
	}
	parts := []string{fmt.Sprintf("%d live", len(m.Rows))}
	for _, verdict := range order {
		if counts[verdict] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[verdict], verdict))
		}
	}
	return strings.Join(parts, " · ")
}

// keyWidth is the room left for the instance key once the fixed columns are
// placed.
func keyWidth(left int) int {
	width := left - verdictWidth - idleWidth - stateWidth - 3
	if width < 8 {
		return 8
	}
	return width
}

// columnHeading is the tree's heading row, aligned with the body columns.
func columnHeading(left int) string {
	return line("VERDICT", verdictWidth) + " " + line("IDLE", idleWidth) + " " + line("STATE", stateWidth) + " " + line("KEY", keyWidth(left))
}

// columns renders one body row in the tree.
//
// An absent idle or state reads as a dash, exactly as the console view prints
// it, so the two views never describe the same instance differently.
func columns(row Row, left int) string {
	return line(orDash(row.Verdict), verdictWidth) + " " + line(orDash(row.Idle), idleWidth) + " " +
		line(orDash(row.State), stateWidth) + " " + line(row.Key, keyWidth(left))
}

// orDash renders an absent field as a dash.
func orDash(text string) string {
	if strings.TrimSpace(text) == "" {
		return "-"
	}
	return text
}

// headerBand renders exactly HeaderBandRows lines. Row 1 is the title. Rows 2-8
// are split at the pane divider.
func (m *Model) headerBand(width, left, right int, stats hostStats, sampler *hostSampler, now time.Time, colour bool) []string {
	title, titleStyle := m.titleText()
	cpu, swap := "", ""
	if stats.CPUWarming {
		cpu = "warming up"
	}
	if stats.SwapKnown && stats.SwapTotal == 0 {
		swap = "no swap configured"
	}
	// Each chart states its scale in its label, so a height can be read as a value.
	process := "Processes unavailable"
	if stats.Processes != nil {
		process = fmt.Sprintf("Processes %d/%d (5s)", *stats.Processes, int(processCeiling))
	}
	load := "Load unavailable"
	if stats.Load != nil {
		load = fmt.Sprintf("Load %.1f/%.1f/%.1f /%d (5s)", stats.Load[0], stats.Load[1], stats.Load[2], cpuCount())
	}
	disk := "Disk unavailable"
	if stats.Disk != nil {
		disk = fmt.Sprintf("Disk %.1f%% (5s)", math.Floor(*stats.Disk*10)/10)
	}
	// "Net", not "TCP": /proc/net/dev counts every byte on the interface, so the
	// band is a link total and naming a protocol would claim more than the source
	// says. The label carries its unit and the scale it is drawn against, like
	// every other chart.
	network := "Net KB/s unavailable"
	if kbs, ok := sampler.lastNetwork(); ok {
		network = fmt.Sprintf("Net %d/%d KB/s (10s)", int(kbs), networkCeilingKB)
	}
	// Row 7 is the panes' title bar: one continuous inverse bar across both
	// panes, with the focused pane's heading bold inside it. The bar is an SGR
	// attribute, so it is gated on colour exactly as the selection marker is.
	return []string{
		style(line(title, width), titleStyle, colour),
		headerRow(metric("CPU", stats.CPU, cpu, left), metric(filesystemLabels[0], stats.Filesystems[0], "", right), usageStyle(stats.CPU), usageStyle(stats.Filesystems[0]), colour),
		headerRow(metric("Memory", stats.Memory, "", left), metric(filesystemLabels[1], stats.Filesystems[1], "", right), usageStyle(stats.Memory), usageStyle(stats.Filesystems[1]), colour),
		headerRow(metric("Swap", stats.Swap, swap, left), metric(filesystemLabels[2], stats.Filesystems[2], "", right), usageStyle(stats.Swap), usageStyle(stats.Filesystems[2]), colour),
		headerRow(historyLine(process, sampler.processes, now, left, processCeiling, historyInterval), metric("Disk", stats.Disk, "", right), cyanStyle, usageStyle(stats.Disk), colour),
		headerRow(historyLine(load, sampler.loads, now, left, float64(cpuCount()), historyInterval), historyLine(disk, sampler.disks, now, right, 100, historyInterval), cyanStyle, cyanStyle, colour),
		// The machine-total byte band: full left half, its own ten-second cadence and
		// fixed scale, so a column's height is a rate.
		headerRow(historyLine(network, sampler.nets, now, left, networkCeilingKB, networkInterval), line(m.tally(), right), cyanStyle, cyanStyle, colour),
		titleBarRow(strings.Repeat(" ", markerWidth)+columnHeading(left-markerWidth), line(m.detailsHeading(), right), colour),
	}
}

// Frame renders one frame from a fresh host sample.
//
// It exists so a caller outside an interactive session — a review, a CI check —
// can see and diff the real layout rather than a hand-built approximation of it.
func (m *Model) Frame(width, height int, colour bool) string {
	sampler := &hostSampler{}
	now := time.Now()
	stats := sampler.sample()
	sampler.recordHistory(stats, now)
	return m.Render(width, height, stats, sampler, now, colour)
}

// Render draws the whole screen.
func (m *Model) Render(width, height int, stats hostStats, sampler *hostSampler, now time.Time, colour bool) string {
	if width < MinimumWidth {
		return line(WidthNotice, width)
	}
	if height < MinimumHeight {
		return line(fmt.Sprintf("oribi TUI requires at least %d rows (current %d)", MinimumHeight, height), width)
	}
	left := treeWidth(width)
	right := width - left - 3
	lines := m.headerBand(width, left, right, stats, sampler, now, colour)

	rows := height - HeaderBandRows - 1
	// The right side is split: the records on top, the log below it. The log gets a
	// third of the body, never fewer than its heading and one line, and leaves the
	// records enough for their own first row — the log strip — plus a line.
	logRows := rows / 3
	if logRows < 2 {
		logRows = 2
	}
	if logRows > rows-3 {
		logRows = rows - 3
	}
	if logRows < 0 {
		logRows = 0
	}
	detailRows := rows - logRows
	if logRows > 0 {
		detailRows--
	}
	if detailRows < 1 {
		detailRows = 1
	}
	m.entries = m.flatten(left)
	// The records pane's first row is the log strip, so its record lines have one
	// row fewer than the pane.
	m.paneRows = detailRows - 1
	if m.paneRows < 1 {
		m.paneRows = 1
	}
	m.reconcile(rows)

	details := wrapLabelled(m.paneLines(), right)
	m.trackChanges(details)
	maxDetail := len(details) - m.paneRows
	if maxDetail < 0 {
		maxDetail = 0
	}
	if m.DetailOffset > maxDetail {
		m.DetailOffset = maxDetail
	}

	// A log that shrank under the scroll position leaves the pane on the last row
	// rather than on blank space.
	if m.LogOffset >= len(m.Log) {
		m.LogOffset = len(m.Log) - 1
	}
	if m.LogOffset < 0 {
		m.LogOffset = 0
	}
	// The log's cursor lives in the same coordinate as its scroll, so the pane's
	// last frame states how many lines it may move within.
	m.logBody = logRows - 1
	if m.logBody < 1 {
		m.logBody = 1
	}
	if m.LogCursor >= len(m.Log) {
		m.LogCursor = len(m.Log) - 1
	}
	if m.LogCursor < 0 {
		m.LogCursor = 0
	}
	// The cursor runs over the strip as well as the record's lines.
	if m.DetailCursor > len(details) {
		m.DetailCursor = len(details)
	}
	if m.DetailCursor < 0 {
		m.DetailCursor = 0
	}
	for index := 0; index < rows; index++ {
		// The tree spans the whole left column, whatever the right side is doing:
		// the log pane's rows must not blank the tree beside them.
		position := m.TreeOffset + index
		tree := line("", left)
		if position < len(m.entries) {
			visible := m.entries[position]
			tree = line(visible.text, left)
			switch {
			// Exactly one pane shows the cursor: the one with focus.
			case position == m.Selected && m.Focus == FocusTree:
				tree = style(tree, selectStyle, colour)
			case visible.job && m.Focus == FocusTree:
				escape := verdictStyle(m.Rows[rowOf(m, visible.key)].Verdict)
				if m.marks.tree[visible.id] {
					escape = boldStyle + escape
				}
				tree = style(tree, escape, colour)
			case m.marks.tree[visible.id]:
				tree = style(tree, boldStyle, colour)
			}
		}

		var detail string
		switch {
		case logRows > 0 && index == detailRows:
			// The log pane's title bar, in the same black-on-cyan band as every
			// other pane heading.
			detail = bar(m.logHeading(right), right, colour)
		case logRows > 0 && index > detailRows:
			// Newest first, like a history: the newest row is the top of the log pane.
			logIndex := len(m.Log) - 1 - m.LogOffset - (index - detailRows - 1)
			text := ""
			if logIndex >= 0 && logIndex < len(m.Log) {
				text = m.Log[logIndex]
			} else if index == detailRows+1 && len(m.Log) == 0 && !m.LogPending && m.LogName != "" {
				text = noRowsText
			}
			if text == noRowsText {
				detail = line(text, right)
			} else {
				detail = logLine(text, right, colour)
				// Inverse is the cursor, and only the focused pane shows one.
				if len(m.Log) > 0 && m.Focus == FocusLogs &&
					m.LogOffset+(index-detailRows-1) == m.LogCursor {
					detail = inverse(detail, colour)
				}
			}
		case index == 0:
			// The records pane's first row is the log strip: the leaf's
			// collections, with the chosen one marked.
			detail = m.logStrip(right, colour)
		default:
			// Fit first, then style: line() sanitises control characters, which
			// would strip an escape sequence applied before it.
			detail = line("", right)
			at := m.DetailOffset + index - 1
			if at < len(details) {
				detail = line(details[at].text, right)
				switch {
				case m.Focus == FocusDetails && at == m.DetailCursor-1:
					detail = style(detail, selectStyle, colour)
				case m.marks.detail[details[at].label]:
					detail = style(detail, boldStyle, colour)
				}
			}
		}
		lines = append(lines, tree+" | "+detail)
	}

	lines = append(lines, line("·=no sample | ↑/↓ move · Space fold · ←/→ on LOGS picks the log · Tab/⇧Tab ("+m.focusName()+") · q quit", width))
	return strings.Join(lines, "\r\n")
}

// reconcile keeps the selection and the tree scroll inside the visible window.
func (m *Model) reconcile(rows int) {
	if len(m.entries) == 0 {
		m.Selected, m.TreeOffset = 0, 0
		return
	}
	if m.Selected >= len(m.entries) {
		m.Selected = len(m.entries) - 1
	}
	if m.Selected < 0 {
		m.Selected = 0
	}
	if m.Selected < m.TreeOffset {
		m.TreeOffset = m.Selected
	}
	if m.Selected >= m.TreeOffset+rows {
		m.TreeOffset = m.Selected - rows + 1
	}
	if m.TreeOffset < 0 {
		m.TreeOffset = 0
	}
}

// SelectedKey returns the live instance the selected line belongs to, or "".
func (m *Model) SelectedKey() string { return m.selectedKey() }

// selectedKey resolves the selection against the last frame's tree, falling back
// to the first row when there is no tree yet.
//
// The fallback matters on the first frame: the tree has not been flattened, so
// the record read for the selection has nowhere to attach without it.
func (m *Model) selectedKey() string {
	if m.Selected >= 0 && m.Selected < len(m.entries) {
		return m.entries[m.Selected].key
	}
	if len(m.Rows) > 0 {
		return m.Rows[0].Key
	}
	return ""
}

// rowOf returns the row for a key, or a zero row when it is not found.
func rowOf(m *Model, key string) int {
	for index := range m.Rows {
		if m.Rows[index].Key == key {
			return index
		}
	}
	return 0
}

// Metric renders one percentage gauge: an eight-column label, the truncated
// percentage, and a bar carrying the shared 80% and 90% marks.
func metric(label string, percentage *float64, note string, width int) string {
	prefix := line(label, 8) + "["
	inner := width - displayWidth(prefix) - 1
	if inner < 1 {
		return line(prefix, width)
	}
	if percentage == nil {
		if note == "" {
			note = unavailableText
		}
		return prefix + line(note, inner) + "]"
	}
	// Truncate the displayed tenth so 79.999% cannot display as green 80.0%, and
	// 89.999% cannot display as yellow 90.0%.
	valueText := fmt.Sprintf("%5.1f%% ", math.Floor(*percentage*10)/10)
	barWidth := inner - displayWidth(valueText)
	if barWidth < 0 {
		return prefix + line(valueText, inner) + "]"
	}
	filled := int(*percentage*float64(barWidth)/100 + 0.5)
	if filled < 0 {
		filled = 0
	}
	if filled > barWidth {
		filled = barWidth
	}
	cells := make([]rune, barWidth)
	for index := range cells {
		if index < filled {
			cells[index] = '█'
		} else {
			cells[index] = '░'
		}
	}
	for _, tick := range gaugeTicks(barWidth) {
		cells[tick] = '|'
	}
	return prefix + valueText + string(cells) + "]"
}

// tickPosition is one threshold's cell inside a bar of barWidth cells:
// clamp(round(percent*barWidth/100), 0, barWidth-1).
func tickPosition(percent float64, barWidth int) int {
	position := int(math.Round(percent * float64(barWidth) / 100))
	if position < 0 {
		position = 0
	}
	if position > barWidth-1 {
		position = barWidth - 1
	}
	return position
}

// gaugeTicks returns the 80% and 90% mark positions. The marks are omitted when
// the two thresholds cannot occupy distinct cells, so a narrow bar never
// pretends to show a scale it cannot draw.
func gaugeTicks(barWidth int) []int {
	if barWidth < 1 {
		return nil
	}
	warn := tickPosition(WarnPercent, barWidth)
	alert := tickPosition(AlertPercent, barWidth)
	if warn == alert {
		return nil
	}
	return []int{warn, alert}
}

// historyLine renders a labelled history graph.
//
// maximum is the chart's fixed scale, or zero for a window-relative one, and
// slot is the bucket the history was recorded in.
func historyLine(label string, history []historySample, now time.Time, width int, maximum float64, slot time.Duration) string {
	prefix := line(label, historyStart)
	inner := width - historyStart - 2
	if inner < 0 {
		return line(prefix, width)
	}
	return prefix + "[" + historyGraph(history, inner, now, maximum, slot) + "]"
}
