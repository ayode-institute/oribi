// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// modelDisplayLine is one rendered line of the Models view. A top line names
// the selectable model; the indented usage line belongs to it.
type modelDisplayLine struct {
	text  string
	entry int
	top   bool
}

// openModels switches the body to the Models view.
func (m *Model) openModels() {
	m.ModelsOpen = true
	m.clampModelSelection(len(m.orderedModels()))
	if m.Focus != FocusTabs {
		m.Focus = FocusModels
	}
	m.ensureModelVisible()
}

// closeModels leaves the Models view and returns the cursor to the board when
// it was inside the Models list.
func (m *Model) closeModels() {
	m.ModelsOpen = false
	if m.Focus == FocusModels {
		m.Focus = FocusJobs
	}
}

// applyModels replaces the models list with one read's result. A failed read
// keeps the previous rows and records the error.
func (m *Model) applyModels(rows []ModelUsage, failure string) {
	m.ModelsPending = false
	if failure != "" {
		m.ModelsErr = failure
		return
	}
	m.Models = append([]ModelUsage(nil), rows...)
	m.ModelsErr = ""
	m.clampModelSelection(len(m.orderedModels()))
	m.ensureModelVisible()
}

// orderedModels returns the model rows in alphabetical order by display model
// name, with deterministic ties.
func (m *Model) orderedModels() []ModelUsage {
	rows := append([]ModelUsage(nil), m.Models...)
	sort.SliceStable(rows, func(left, right int) bool {
		leftName, rightName := strings.ToLower(rows[left].Model), strings.ToLower(rows[right].Model)
		if leftName != rightName {
			return leftName < rightName
		}
		if rows[left].Creator != rows[right].Creator {
			return rows[left].Creator < rows[right].Creator
		}
		if rows[left].Provider != rows[right].Provider {
			return rows[left].Provider < rows[right].Provider
		}
		if rows[left].Effort != rows[right].Effort {
			return rows[left].Effort < rows[right].Effort
		}
		return rows[left].ModelID < rows[right].ModelID
	})
	return rows
}

func (m *Model) clampModelSelection(count int) {
	if count <= 0 {
		m.ModelSelected = 0
		return
	}
	if m.ModelSelected < 0 {
		m.ModelSelected = 0
	}
	if m.ModelSelected >= count {
		m.ModelSelected = count - 1
	}
}

func modelDisplayLines(rows []ModelUsage) []modelDisplayLine {
	lines := make([]modelDisplayLine, 0, len(rows)*2)
	for index, row := range rows {
		lines = append(lines, modelDisplayLine{text: modelIdentityLine(row), entry: index, top: true})
		lines = append(lines, modelDisplayLine{text: modelUsageLine(row), entry: index})
	}
	return lines
}

func ensureModelDisplayVisible(lines []modelDisplayLine, selected int, offset *int, rows int) {
	if rows < 1 {
		rows = 1
	}
	start, end := -1, -1
	for index, line := range lines {
		if line.entry != selected {
			continue
		}
		if start < 0 {
			start = index
		}
		end = index
	}
	if start < 0 {
		clampLeaseOffset(offset, len(lines), rows)
		return
	}
	if end-start+1 >= rows {
		*offset = start
	} else {
		if start < *offset {
			*offset = start
		}
		if end >= *offset+rows {
			*offset = end - rows + 1
		}
	}
	clampLeaseOffset(offset, len(lines), rows)
}

func (m *Model) ensureModelVisible() {
	rows := m.modelListRows
	if rows < 1 {
		rows = 1
	}
	ensureModelDisplayVisible(modelDisplayLines(m.orderedModels()), m.ModelSelected, &m.ModelOffset, rows)
}

// modelsKey handles keys while the Models view owns the body.
func (m *Model) modelsKey(pressed string) bool {
	switch pressed {
	case "quit":
		return false
	case "escape":
		m.closeModels()
	case "tab", "back-tab":
		m.Focus = FocusTabs
	case "up":
		m.moveModelSelection(-1)
	case "down":
		m.moveModelSelection(1)
	case "page-up":
		m.moveModelPage(-1)
	case "page-down":
		m.moveModelPage(1)
	case "home":
		m.setModelEdge(false)
	case "end":
		m.setModelEdge(true)
	case "escalations":
		m.setActiveTab(1)
	}
	return true
}

func (m *Model) moveModelSelection(delta int) {
	count := len(m.orderedModels())
	if count == 0 {
		return
	}
	m.ModelSelected += delta
	m.clampModelSelection(count)
	m.ensureModelVisible()
}

func (m *Model) moveModelPage(delta int) {
	rows := m.modelListRows / 2
	if rows < 1 {
		rows = 1
	}
	m.moveModelSelection(delta * rows)
}

func (m *Model) setModelEdge(last bool) {
	count := len(m.orderedModels())
	if count == 0 {
		return
	}
	if last {
		m.ModelSelected = count - 1
	} else {
		m.ModelSelected = 0
	}
	m.ensureModelVisible()
}

func (m *Model) modelHintBar() string {
	notice := ""
	if m.ModelsErr != "" {
		notice = " · " + m.ModelsErr
	}
	return "models | ↑/↓ · PgUp/Dn · Home/End · Tab→tabs · Esc close · R refresh · q quit" + notice
}

// modelColumnWidths returns the fixed column widths and the flexible model
// column for the Models identity line.
func modelColumnWidths(width int) (provider, creator, model, effort, cost, cachedCost int) {
	provider, creator, effort, cost, cachedCost = 10, 12, 7, 12, 13
	const gaps = 6
	// Leave two columns for the selection brackets so a selected identity row is
	// never truncated to make room for them.
	if width > 2 {
		width -= 2
	}
	model = width - (provider + creator + effort + cost + cost + cachedCost + gaps)
	if model < 16 {
		model = 16
	}
	return provider, creator, model, effort, cost, cachedCost
}

func modelIdentityColumns(width int, provider, creator, model, effort, inCost, outCost, cachedCost string) string {
	providerWidth, creatorWidth, modelWidth, effortWidth, costWidth, cachedWidth := modelColumnWidths(width)
	return line(provider, providerWidth) + " " +
		line(creator, creatorWidth) + " " +
		line(model, modelWidth) + " " +
		line(effort, effortWidth) + " " +
		line(inCost, costWidth) + " " +
		line(outCost, costWidth) + " " +
		line(cachedCost, cachedWidth)
}

func modelPerTokenCost(value *float64) string {
	if value == nil {
		return "-"
	}
	return "$" + strconv.FormatFloat(*value, 'f', -1, 64)
}

func modelIdentityLine(row ModelUsage) string {
	// The width is set by the final fit; modelIdentityColumns is called again in
	// modelsBody with the actual pane width.
	return modelIdentityColumns(160, row.Provider, row.Creator, row.Model, row.Effort,
		modelPerTokenCost(row.InputCostPerToken), modelPerTokenCost(row.OutputCostPerToken), modelPerTokenCost(row.CachedCostPerToken))
}

func modelIdentityLineAtWidth(row ModelUsage, width int) string {
	return modelIdentityColumns(width, row.Provider, row.Creator, row.Model, row.Effort,
		modelPerTokenCost(row.InputCostPerToken), modelPerTokenCost(row.OutputCostPerToken), modelPerTokenCost(row.CachedCostPerToken))
}

func modelTickCount(known bool, value int64) string {
	if !known {
		return "-"
	}
	return commas(value)
}

func modelUsageLine(row ModelUsage) string {
	known := row.UsageKnown
	cost := "-"
	if known && row.CostUSD != nil {
		cost = fmt.Sprintf("$%.4f", *row.CostUSD)
		if row.CostEstimated {
			cost += "*"
		}
	}
	parts := []string{
		"tokens in " + modelTickCount(known, row.InputTokens),
		"tokens out " + modelTickCount(known, row.OutputTokens),
		"tokens cached " + modelTickCount(known, row.CachedTokens),
		"reasoning " + modelTickCount(known, row.ReasoningTokens),
		"calls " + modelTickCount(known, row.ToolCalls),
		"total " + cost,
		"instances " + strconv.Itoa(row.Instances),
	}
	return "    " + strings.Join(parts, " · ")
}

// modelsBody renders the full-body Models view: one selectable entry per model,
// alphabetically, with its identity and per-token prices above its usage line.
func (m *Model) modelsBody(width, rows int, colour bool) []string {
	if rows < 1 {
		return nil
	}
	models := m.orderedModels()
	m.clampModelSelection(len(models))
	title := fmt.Sprintf("MODELS · %d in use", len(models))
	if m.ModelsPending {
		title += " · reading…"
	}
	if m.ModelsErr != "" {
		title += " · refresh failed: " + m.ModelsErr
	}
	lines := []string{bar(title, width, colour)}
	if rows < 2 {
		return lines
	}
	lines = append(lines, style(line(modelIdentityColumns(width, "PROVIDER", "CREATOR", "MODEL", "EFFORT", "IN $/TOK", "OUT $/TOK", "CACHED $/TOK"), width), boldStyle, colour))
	if rows < 3 {
		return lines
	}
	contentRows := rows - 2
	m.modelListRows = contentRows
	if len(models) == 0 {
		message := "no models currently in use"
		if m.ModelsPending {
			message = "reading models…"
		} else if m.ModelsErr != "" {
			message = "models unavailable: " + m.ModelsErr
		}
		lines = append(lines, line(message, width))
		for len(lines) < rows {
			lines = append(lines, line("", width))
		}
		if len(lines) > rows {
			lines = lines[:rows]
		}
		return lines
	}

	display := make([]modelDisplayLine, 0, len(models)*2)
	for index, model := range models {
		display = append(display,
			modelDisplayLine{text: modelIdentityLineAtWidth(model, width), entry: index, top: true},
			modelDisplayLine{text: modelUsageLine(model), entry: index})
	}
	ensureModelDisplayVisible(display, m.ModelSelected, &m.ModelOffset, contentRows)
	clampLeaseOffset(&m.ModelOffset, len(display), contentRows)
	scrollbar := len(display) > contentRows
	contentWidth := width
	barStart, barSize := 0, 0
	if scrollbar {
		contentWidth = width - 1
		barStart, barSize = scrollThumb(contentRows, len(display), m.ModelOffset)
	}
	for slot := 0; slot < contentRows; slot++ {
		at := m.ModelOffset + slot
		if at >= len(display) {
			row := line("", contentWidth)
			if scrollbar {
				row += scrollbarCell(slot, barStart, barSize)
			}
			lines = append(lines, row)
			continue
		}
		item := display[at]
		text := item.text
		if item.entry == m.ModelSelected {
			if item.top {
				text = bracketLine(text, contentWidth)
			} else {
				text = line(text, contentWidth)
			}
			if m.Focus == FocusModels {
				text = style(text, selectStyle, colour)
			} else {
				text = style(text, selectionStyle, colour)
			}
		} else {
			text = line(text, contentWidth)
		}
		if scrollbar {
			text += scrollbarCell(slot, barStart, barSize)
		}
		lines = append(lines, text)
	}
	for len(lines) < rows {
		lines = append(lines, line("", width))
	}
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return lines
}
