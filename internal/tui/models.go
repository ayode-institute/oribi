// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"fmt"
	"math"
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
// it was inside one of the Agents panes.
func (m *Model) closeModels() {
	m.ModelsOpen = false
	if m.isModelPaneFocus() {
		m.Focus = FocusJobs
	}
}

func (m *Model) isModelPaneFocus() bool {
	return m.Focus == FocusModels || m.Focus == FocusModelIssues || m.Focus == FocusModelAlternatives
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

func (m *Model) selectedModel() (ModelUsage, bool) {
	rows := m.orderedModels()
	if len(rows) == 0 {
		return ModelUsage{}, false
	}
	index := m.ModelSelected
	if index < 0 {
		index = 0
	}
	if index >= len(rows) {
		index = len(rows) - 1
	}
	return rows[index], true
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

func ensureSelectionVisible(selected int, offset *int, count, rows int) {
	if rows < 1 {
		rows = 1
	}
	if count <= 0 {
		*offset = 0
		return
	}
	if selected < 0 {
		selected = 0
	}
	if selected >= count {
		selected = count - 1
	}
	if selected < *offset {
		*offset = selected
	}
	if selected >= *offset+rows {
		*offset = selected - rows + 1
	}
	maxOffset := count - rows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if *offset > maxOffset {
		*offset = maxOffset
	}
	if *offset < 0 {
		*offset = 0
	}
}

func (m *Model) ensureModelVisible() {
	ensureSelectionVisible(m.ModelSelected, &m.ModelOffset, len(m.orderedModels()), m.modelListRows)
}

func (m *Model) resetModelDetailSelection() {
	m.ModelIssueSelected, m.ModelIssueOffset = 0, 0
	m.ModelAlternativeSelected, m.ModelAlternativeOffset = 0, 0
}

func (m *Model) selectedModelIssues() []ModelIssue {
	row, ok := m.selectedModel()
	if !ok {
		return nil
	}
	return row.Issues
}

func (m *Model) selectedModelAlternatives() []ModelAlternative {
	row, ok := m.selectedModel()
	if !ok {
		return nil
	}
	return row.Alternatives
}

// modelFocusOrder is the Tab cycle in the Agents view: tab layer, top models
// table, middle issues pane and bottom alternatives pane.
func (m *Model) modelFocusOrder() []int {
	return []int{FocusTabs, FocusModels, FocusModelIssues, FocusModelAlternatives}
}

func (m *Model) cycleModelFocus(delta int) {
	order := m.modelFocusOrder()
	at := -1
	for index, focus := range order {
		if focus == m.Focus {
			at = index
			break
		}
	}
	if at < 0 {
		at = 1
		if delta < 0 {
			at = 0
		}
	}
	next := (at + delta) % len(order)
	if next < 0 {
		next += len(order)
	}
	m.setModelFocus(order[next])
}

func (m *Model) setModelFocus(focus int) {
	m.Focus = focus
	switch focus {
	case FocusModels:
		m.ensureModelVisible()
	case FocusModelIssues:
		m.clampModelIssueSelection()
		ensureSelectionVisible(m.ModelIssueSelected, &m.ModelIssueOffset, len(m.selectedModelIssues()), m.modelIssueRows)
	case FocusModelAlternatives:
		m.clampModelAlternativeSelection()
		ensureSelectionVisible(m.ModelAlternativeSelected, &m.ModelAlternativeOffset, len(m.selectedModelAlternatives()), m.modelAlternativeRows)
	}
}

// modelsKey handles keys while the Agents view owns the body.
func (m *Model) modelsKey(pressed string) bool {
	switch pressed {
	case "quit":
		return false
	case "escape":
		m.closeModels()
	case "tab":
		m.cycleModelFocus(1)
	case "back-tab":
		m.cycleModelFocus(-1)
	case "up":
		m.moveModelFocused(-1)
	case "down":
		m.moveModelFocused(1)
	case "page-up":
		m.moveModelFocusedPage(-1)
	case "page-down":
		m.moveModelFocusedPage(1)
	case "home":
		m.setModelFocusedEdge(false)
	case "end":
		m.setModelFocusedEdge(true)
	case "escalations":
		m.setActiveTab(1)
	}
	return true
}

func (m *Model) moveModelFocused(delta int) {
	switch m.Focus {
	case FocusModelIssues:
		m.moveModelIssueSelection(delta)
	case FocusModelAlternatives:
		m.moveModelAlternativeSelection(delta)
	default:
		m.moveModelSelection(delta)
	}
}

func (m *Model) moveModelFocusedPage(delta int) {
	switch m.Focus {
	case FocusModelIssues:
		m.moveModelIssuePage(delta)
	case FocusModelAlternatives:
		m.moveModelAlternativePage(delta)
	default:
		m.moveModelPage(delta)
	}
}

func (m *Model) setModelFocusedEdge(last bool) {
	switch m.Focus {
	case FocusModelIssues:
		m.setModelIssueEdge(last)
	case FocusModelAlternatives:
		m.setModelAlternativeEdge(last)
	default:
		m.setModelEdge(last)
	}
}

func (m *Model) moveModelSelection(delta int) {
	count := len(m.orderedModels())
	if count == 0 {
		return
	}
	previous := m.ModelSelected
	m.ModelSelected += delta
	m.clampModelSelection(count)
	if m.ModelSelected != previous {
		m.resetModelDetailSelection()
	}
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
	previous := m.ModelSelected
	if last {
		m.ModelSelected = count - 1
	} else {
		m.ModelSelected = 0
	}
	if m.ModelSelected != previous {
		m.resetModelDetailSelection()
	}
	m.ensureModelVisible()
}

func (m *Model) clampModelIssueSelection() {
	count := len(m.selectedModelIssues())
	if count <= 0 {
		m.ModelIssueSelected = 0
		return
	}
	if m.ModelIssueSelected < 0 {
		m.ModelIssueSelected = 0
	}
	if m.ModelIssueSelected >= count {
		m.ModelIssueSelected = count - 1
	}
}

func (m *Model) moveModelIssueSelection(delta int) {
	count := len(m.selectedModelIssues())
	if count == 0 {
		return
	}
	m.ModelIssueSelected += delta
	m.clampModelIssueSelection()
	ensureSelectionVisible(m.ModelIssueSelected, &m.ModelIssueOffset, count, m.modelIssueRows)
}

func (m *Model) moveModelIssuePage(delta int) {
	rows := m.modelIssueRows
	if rows < 1 {
		rows = 1
	}
	m.moveModelIssueSelection(delta * rows)
}

func (m *Model) setModelIssueEdge(last bool) {
	count := len(m.selectedModelIssues())
	if count == 0 {
		return
	}
	if last {
		m.ModelIssueSelected = count - 1
	} else {
		m.ModelIssueSelected = 0
	}
	ensureSelectionVisible(m.ModelIssueSelected, &m.ModelIssueOffset, count, m.modelIssueRows)
}

func (m *Model) clampModelAlternativeSelection() {
	count := len(m.selectedModelAlternatives())
	if count <= 0 {
		m.ModelAlternativeSelected = 0
		return
	}
	if m.ModelAlternativeSelected < 0 {
		m.ModelAlternativeSelected = 0
	}
	if m.ModelAlternativeSelected >= count {
		m.ModelAlternativeSelected = count - 1
	}
}

func (m *Model) moveModelAlternativeSelection(delta int) {
	count := len(m.selectedModelAlternatives())
	if count == 0 {
		return
	}
	m.ModelAlternativeSelected += delta
	m.clampModelAlternativeSelection()
	ensureSelectionVisible(m.ModelAlternativeSelected, &m.ModelAlternativeOffset, count, m.modelAlternativeRows)
}

func (m *Model) moveModelAlternativePage(delta int) {
	rows := m.modelAlternativeRows
	if rows < 1 {
		rows = 1
	}
	m.moveModelAlternativeSelection(delta * rows)
}

func (m *Model) setModelAlternativeEdge(last bool) {
	count := len(m.selectedModelAlternatives())
	if count == 0 {
		return
	}
	if last {
		m.ModelAlternativeSelected = count - 1
	} else {
		m.ModelAlternativeSelected = 0
	}
	ensureSelectionVisible(m.ModelAlternativeSelected, &m.ModelAlternativeOffset, count, m.modelAlternativeRows)
}

func (m *Model) modelHintBar() string {
	pane, next := "models", "issues"
	switch m.Focus {
	case FocusModelIssues:
		pane, next = "issues", "alternatives"
	case FocusModelAlternatives:
		pane, next = "alternatives", "tabs"
	case FocusTabs:
		pane = "tabs"
	}
	status := fmt.Sprintf("agents · %s · %d in use", pane, len(m.orderedModels()))
	if m.ModelsPending {
		status += " · reading…"
	}
	if m.ModelsErr != "" {
		status += " · refresh failed: " + m.ModelsErr
	}
	return status + " | ↑/↓ · PgUp/Dn · Home/End · Tab→" + next + " · Esc close · R refresh · q quit"
}

// modelColumnWidths returns the fixed column widths and the flexible model
// column for one Agents row. Per-token prices are displayed in micro-cents.
func modelColumnWidths(width int) (provider, creator, model, effort, inCost, outCost, cachedCost, reasoningCost, tokenIn, tokenOut, tokenCached, reasoning, calls, cost int) {
	provider, creator, effort = 10, 10, 7
	inCost, outCost, cachedCost, reasoningCost = 7, 7, 10, 10
	tokenIn, tokenOut, tokenCached, reasoning, calls, cost = 8, 8, 10, 10, 6, 9
	const gaps = 13
	// Leave two columns for the selection brackets so a selected row is never
	// truncated to make room for them.
	usable := width
	if usable > 2 {
		usable -= 2
	}
	fixed := provider + creator + effort + inCost + outCost + cachedCost + reasoningCost +
		tokenIn + tokenOut + tokenCached + reasoning + calls + cost + gaps
	model = usable - fixed
	if model < 16 {
		model = 16
	}
	return provider, creator, model, effort, inCost, outCost, cachedCost, reasoningCost,
		tokenIn, tokenOut, tokenCached, reasoning, calls, cost
}

func modelRightCell(value string, width int) string {
	return line(textwidth.PadLeft(value, width), width)
}

func modelColumns(width int, provider, creator, model, effort, inCost, outCost, cachedCost, reasoningCost, tokenIn, tokenOut, tokenCached, reasoning, calls, cost string) string {
	providerWidth, creatorWidth, modelWidth, effortWidth, inCostWidth, outCostWidth, cachedCostWidth, reasoningCostWidth,
		tokenInWidth, tokenOutWidth, tokenCachedWidth, reasoningWidth, callsWidth, costWidth := modelColumnWidths(width)
	return line(provider, providerWidth) + " " +
		line(creator, creatorWidth) + " " +
		line(model, modelWidth) + " " +
		line(effort, effortWidth) + " " +
		modelRightCell(inCost, inCostWidth) + " " +
		modelRightCell(outCost, outCostWidth) + " " +
		modelRightCell(cachedCost, cachedCostWidth) + " " +
		modelRightCell(reasoningCost, reasoningCostWidth) + " " +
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
		"IN µ¢", "OUT µ¢", "CACHED µ¢", "REASON µ¢",
		"TOK IN", "TOK OUT", "TOK CACHED", "TOK REASON", "CALLS", "COST")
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

// modelMicroCents formats a dollar-per-token price as micro-cents per token.
// One dollar is 100,000,000 micro-cents ($/token × 1e8).
func modelMicroCents(value *float64) string {
	if value == nil {
		return "-"
	}
	micro := math.Round(*value*1e11) / 1000
	return strconv.FormatFloat(micro, 'f', 2, 64)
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
		modelMicroCents(row.InputCostPerToken),
		modelMicroCents(row.OutputCostPerToken),
		modelMicroCents(row.CachedCostPerToken),
		modelMicroCents(row.ReasoningCostPerToken),
		modelTokenCount(known, row.InputTokens),
		modelTokenCount(known, row.OutputTokens),
		modelTokenCount(known, row.CachedTokens),
		modelTokenCount(known, row.ReasoningTokens),
		calls, cost)
}

func alternativeColumnWidths(width int) (provider, creator, model, effort, inCost, outCost, cachedCost, reasoningCost, selected, why int) {
	provider, creator, effort = 10, 10, 7
	inCost, outCost, cachedCost, reasoningCost = 7, 7, 10, 10
	selected, why = 8, 14
	const gaps = 9
	usable := width
	if usable > 2 {
		usable -= 2
	}
	fixed := provider + creator + effort + inCost + outCost + cachedCost + reasoningCost + selected + why + gaps
	model = usable - fixed
	if model < 12 {
		model = 12
	}
	return provider, creator, model, effort, inCost, outCost, cachedCost, reasoningCost, selected, why
}

func alternativeColumns(width int, provider, creator, model, effort, inCost, outCost, cachedCost, reasoningCost, selected, why string) string {
	providerWidth, creatorWidth, modelWidth, effortWidth, inCostWidth, outCostWidth, cachedCostWidth, reasoningCostWidth, selectedWidth, whyWidth := alternativeColumnWidths(width)
	return line(provider, providerWidth) + " " +
		line(creator, creatorWidth) + " " +
		line(model, modelWidth) + " " +
		line(effort, effortWidth) + " " +
		modelRightCell(inCost, inCostWidth) + " " +
		modelRightCell(outCost, outCostWidth) + " " +
		modelRightCell(cachedCost, cachedCostWidth) + " " +
		modelRightCell(reasoningCost, reasoningCostWidth) + " " +
		line(selected, selectedWidth) + " " +
		line(why, whyWidth)
}

func alternativeHeadings(width int) string {
	return alternativeColumns(width, "PROVIDER", "CREATOR", "MODEL", "EFFORT", "IN µ¢", "OUT µ¢", "CACHED µ¢", "REASON µ¢", "SELECTED", "WHY")
}

func alternativeRowLine(alternative ModelAlternative, width int) string {
	selected := "no"
	if alternative.Selected {
		selected = "yes"
	}
	model := alternative.Model
	if strings.TrimSpace(model) == "" {
		model = alternative.ModelID
	}
	return alternativeColumns(width,
		alternative.Provider, alternative.Creator, model, alternative.Effort,
		modelMicroCents(alternative.InputCostPerToken),
		modelMicroCents(alternative.OutputCostPerToken),
		modelMicroCents(alternative.CachedCostPerToken),
		modelMicroCents(alternative.ReasoningCostPerToken),
		selected, alternative.Reason)
}

// modelsBody renders the full-body Agents view split into three vertical
// panes: the existing models table, the selected agent's issues, and the
// alternatives considered for that agent.
func (m *Model) modelsBody(width, rows int, colour bool) []string {
	if rows < 1 {
		return nil
	}
	models := m.orderedModels()
	m.clampModelSelection(len(models))
	topRows := rows / 3
	middleRows := rows / 3
	if topRows < 1 {
		topRows = 1
	}
	if middleRows < 1 {
		middleRows = 1
	}
	bottomRows := rows - topRows - middleRows
	if bottomRows < 0 {
		bottomRows = 0
	}
	m.modelListRows = topRows
	m.modelIssueRows = middleRows - 1
	if m.modelIssueRows < 0 {
		m.modelIssueRows = 0
	}
	m.modelAlternativeRows = bottomRows - 2
	if m.modelAlternativeRows < 0 {
		m.modelAlternativeRows = 0
	}

	contentWidth := width - 1 // reserve the final cell for a scrollbar or blank
	lines := make([]string, 0, rows)

	// Top pane: the existing models table.
	if len(models) == 0 {
		message := "no agents currently in use"
		if m.ModelsPending {
			message = "reading models…"
		} else if m.ModelsErr != "" {
			message = "agents unavailable: " + m.ModelsErr
		}
		for slot := 0; slot < topRows; slot++ {
			text := line("", contentWidth)
			if slot == 0 {
				text = line(message, contentWidth)
			}
			lines = append(lines, text+" ")
		}
	} else {
		m.ensureModelVisible()
		scrollbar := len(models) > topRows
		barStart, barSize := 0, 0
		if scrollbar {
			barStart, barSize = scrollThumb(topRows, len(models), m.ModelOffset)
		}
		for slot := 0; slot < topRows; slot++ {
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
	}

	selected, hasSelected := m.selectedModel()
	selectedName := "no agent selected"
	if hasSelected {
		selectedName = selected.Provider + " · " + selected.Model + " · " + selected.Effort
	}

	// Middle pane: issues currently handled by the selected agent.
	issueHeading := fmt.Sprintf(" ISSUES · %s · %d ", selectedName, len(selected.Issues))
	lines = append(lines, bar(leasePaneDividerHeading(issueHeading, width), width, colour))
	middleContent := middleRows - 1
	if middleContent > 0 {
		issues := selected.Issues
		m.clampModelIssueSelection()
		scrollbar := len(issues) > middleContent
		barStart, barSize := 0, 0
		if scrollbar {
			ensureSelectionVisible(m.ModelIssueSelected, &m.ModelIssueOffset, len(issues), middleContent)
			barStart, barSize = scrollThumb(middleContent, len(issues), m.ModelIssueOffset)
		} else {
			m.ModelIssueOffset = 0
		}
		for slot := 0; slot < middleContent; slot++ {
			if len(issues) == 0 {
				text := "no issues currently handled by this agent"
				row := line("", contentWidth)
				if slot == 0 {
					row = line(text, contentWidth)
				}
				lines = append(lines, row+" ")
				continue
			}
			index := m.ModelIssueOffset + slot
			if index >= len(issues) {
				row := line("", contentWidth)
				if scrollbar {
					row += scrollbarCell(slot, barStart, barSize)
				} else {
					row += " "
				}
				lines = append(lines, row)
				continue
			}
			rowText := line(issues[index].Issue, contentWidth-2)
			var text string
			if index == m.ModelIssueSelected {
				text = "[" + rowText + "]"
				if m.Focus == FocusModelIssues {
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
	}

	// Bottom pane: alternatives considered for the selected agent.
	reason := "not recorded"
	if hasSelected && strings.TrimSpace(selected.SelectionReason) != "" {
		reason = selected.SelectionReason
	}
	alternativeHeading := fmt.Sprintf(" ALTERNATIVES · %s · selected by %s ", selectedName, reason)
	lines = append(lines, bar(leasePaneDividerHeading(alternativeHeading, width), width, colour))
	bottomContent := bottomRows - 1
	if bottomContent > 0 {
		alternatives := selected.Alternatives
		m.clampModelAlternativeSelection()
		headingSlot := 0
		if len(alternatives) > 0 {
			lines = append(lines, line(" "+alternativeHeadings(contentWidth)+" ", contentWidth)+" ")
			headingSlot = 1
		} else {
			message := "no alternative models recorded for this agent"
			lines = append(lines, line(message, contentWidth)+" ")
			headingSlot = 1
		}
		dataRows := bottomContent - headingSlot
		if dataRows > 0 && len(alternatives) > 0 {
			scrollbar := len(alternatives) > dataRows
			barStart, barSize := 0, 0
			if scrollbar {
				ensureSelectionVisible(m.ModelAlternativeSelected, &m.ModelAlternativeOffset, len(alternatives), dataRows)
				barStart, barSize = scrollThumb(dataRows, len(alternatives), m.ModelAlternativeOffset)
			} else {
				m.ModelAlternativeOffset = 0
			}
			for slot := 0; slot < dataRows; slot++ {
				index := m.ModelAlternativeOffset + slot
				if index >= len(alternatives) {
					row := line("", contentWidth)
					if scrollbar {
						row += scrollbarCell(slot, barStart, barSize)
					} else {
						row += " "
					}
					lines = append(lines, row)
					continue
				}
				rowText := alternativeRowLine(alternatives[index], contentWidth)
				var text string
				if index == m.ModelAlternativeSelected {
					text = "[" + rowText + "]"
					if m.Focus == FocusModelAlternatives {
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
		}
	}
	for len(lines) < rows {
		lines = append(lines, line("", width))
	}
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return lines
}
