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

	"github.com/ayode-institute/oribi/internal/textwidth"
)

// openModels switches the body to the Agents view.
func (m *Model) openModels() {
	m.ModelsOpen = true
	m.clampModelSelection(len(m.orderedModels()))
	if m.Focus != FocusTabs {
		m.Focus = FocusModels
	}
	m.ensureModelVisible()
}

// closeModels leaves the Agents view and returns the cursor to the board when
// it was inside the Agents list.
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

func (m *Model) ensureModelVisible() {
	count := len(m.orderedModels())
	rows := m.modelListRows
	if rows < 1 {
		rows = 1
	}
	if count == 0 {
		m.ModelOffset = 0
		return
	}
	if m.ModelSelected < m.ModelOffset {
		m.ModelOffset = m.ModelSelected
	}
	if m.ModelSelected >= m.ModelOffset+rows {
		m.ModelOffset = m.ModelSelected - rows + 1
	}
	maxOffset := count - rows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.ModelOffset > maxOffset {
		m.ModelOffset = maxOffset
	}
	if m.ModelOffset < 0 {
		m.ModelOffset = 0
	}
	m.clampModelSelection(count)
}

// modelsKey handles keys while the Agents view owns the body.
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
	rows := m.modelListRows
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
	status := fmt.Sprintf("agents · %d in use", len(m.orderedModels()))
	if m.ModelsPending {
		status += " · reading…"
	}
	if m.ModelsErr != "" {
		status += " · refresh failed: " + m.ModelsErr
	}
	return status + " | ↑/↓ · PgUp/Dn · Home/End · Tab→tabs · Esc close · R refresh · q quit"
}

// modelColumnWidths returns the fixed column widths and the flexible model
// column for one Agents row.
func modelColumnWidths(width int) (provider, creator, model, effort, inCost, outCost, cachedCost, tokenIn, tokenOut, tokenCached, reasoning, calls, cost int) {
	provider, creator, effort = 10, 10, 7
	inCost, outCost, cachedCost = 12, 12, 13
	tokenIn, tokenOut, tokenCached, reasoning, calls, cost = 8, 8, 10, 8, 6, 9
	const gaps = 12
	// Leave two columns for the selection brackets so a selected row is never
	// truncated to make room for them.
	usable := width
	if usable > 2 {
		usable -= 2
	}
	fixed := provider + creator + effort + inCost + outCost + cachedCost +
		tokenIn + tokenOut + tokenCached + reasoning + calls + cost + gaps
	model = usable - fixed
	if model < 16 {
		model = 16
	}
	return provider, creator, model, effort, inCost, outCost, cachedCost,
		tokenIn, tokenOut, tokenCached, reasoning, calls, cost
}

func modelRightCell(value string, width int) string {
	return line(textwidth.PadLeft(value, width), width)
}

func modelColumns(width int, provider, creator, model, effort, inCost, outCost, cachedCost, tokenIn, tokenOut, tokenCached, reasoning, calls, cost string) string {
	providerWidth, creatorWidth, modelWidth, effortWidth, inCostWidth, outCostWidth, cachedCostWidth,
		tokenInWidth, tokenOutWidth, tokenCachedWidth, reasoningWidth, callsWidth, costWidth := modelColumnWidths(width)
	return line(provider, providerWidth) + " " +
		line(creator, creatorWidth) + " " +
		line(model, modelWidth) + " " +
		line(effort, effortWidth) + " " +
		modelRightCell(inCost, inCostWidth) + " " +
		modelRightCell(outCost, outCostWidth) + " " +
		modelRightCell(cachedCost, cachedCostWidth) + " " +
		modelRightCell(tokenIn, tokenInWidth) + " " +
		modelRightCell(tokenOut, tokenOutWidth) + " " +
		modelRightCell(tokenCached, tokenCachedWidth) + " " +
		modelRightCell(reasoning, reasoningWidth) + " " +
		modelRightCell(calls, callsWidth) + " " +
		modelRightCell(cost, costWidth)
}

// modelColumnHeadings renders the Agents column headings for the title bar.
func modelColumnHeadings(width int) string {
	return modelColumns(width,
		"PROVIDER", "CREATOR", "MODEL", "EFFORT",
		"IN $/TOK", "OUT $/TOK", "CACHED $/TOK",
		"TOK IN", "TOK OUT", "TOK CACHED", "REASON", "CALLS", "COST")
}

// modelTitleBar renders the title-bar headings aligned with the body rows: one
// reserved leading column holds the selection bracket, and the last column is
// reserved for the scrollbar, so selecting a row never shifts its columns.
func modelTitleBar(width int) string {
	columnWidth := width - 1
	if columnWidth < 1 {
		columnWidth = 1
	}
	return line(" "+modelColumnHeadings(columnWidth), width)
}

func modelPerTokenCost(value *float64) string {
	if value == nil {
		return "-"
	}
	return "$" + strconv.FormatFloat(*value, 'f', -1, 64)
}

func modelTokenCount(known bool, value int64) string {
	if !known {
		return "-"
	}
	return tokenCount(value)
}

func modelRowLine(row ModelUsage, width int) string {
	known := row.UsageKnown
	calls := "-"
	if known {
		calls = strconv.FormatInt(row.ToolCalls, 10)
	}
	cost := "-"
	if known && row.CostUSD != nil {
		cost = fmt.Sprintf("$%.2f", *row.CostUSD)
		if row.CostEstimated {
			cost += "*"
		}
	}
	model := row.Model
	if strings.TrimSpace(model) == "" {
		model = row.ModelID
	}
	return modelColumns(width,
		row.Provider, row.Creator, model, row.Effort,
		modelPerTokenCost(row.InputCostPerToken),
		modelPerTokenCost(row.OutputCostPerToken),
		modelPerTokenCost(row.CachedCostPerToken),
		modelTokenCount(known, row.InputTokens),
		modelTokenCount(known, row.OutputTokens),
		modelTokenCount(known, row.CachedTokens),
		modelTokenCount(known, row.ReasoningTokens),
		calls, cost)
}

// modelsBody renders the full-body Agents view: one selectable column row per
// model, alphabetically, with the column headings in the title bar above.
func (m *Model) modelsBody(width, rows int, colour bool) []string {
	if rows < 1 {
		return nil
	}
	models := m.orderedModels()
	m.clampModelSelection(len(models))
	m.modelListRows = rows
	if len(models) == 0 {
		message := "no agents currently in use"
		if m.ModelsPending {
			message = "reading models…"
		} else if m.ModelsErr != "" {
			message = "agents unavailable: " + m.ModelsErr
		}
		lines := []string{line(message, width)}
		for len(lines) < rows {
			lines = append(lines, line("", width))
		}
		return lines[:rows]
	}
	m.ensureModelVisible()
	scrollbar := len(models) > rows
	// One column is reserved at the right for the scrollbar (or a blank) and
	// two inside the content width for the selection brackets, so the brackets
	// occupy reserved cells and never shift a numeric column.
	contentWidth := width - 1
	barStart, barSize := 0, 0
	if scrollbar {
		barStart, barSize = scrollThumb(rows, len(models), m.ModelOffset)
	}
	lines := make([]string, 0, rows)
	for slot := 0; slot < rows; slot++ {
		index := m.ModelOffset + slot
		if index >= len(models) {
			row := line("", contentWidth)
			if scrollbar {
				row += scrollbarCell(slot, barStart, barSize)
			} else {
				row += " "
			}
			lines = append(lines, row)
			continue
		}
		rowText := modelRowLine(models[index], contentWidth)
		var text string
		if index == m.ModelSelected {
			text = "[" + rowText + "]"
			if m.Focus == FocusModels {
				text = style(text, selectStyle, colour)
			} else {
				text = style(text, selectionStyle, colour)
			}
		} else {
			text = " " + rowText + " "
		}
		if scrollbar {
			text += scrollbarCell(slot, barStart, barSize)
		} else {
			text += " "
		}
		lines = append(lines, text)
	}
	return lines
}
