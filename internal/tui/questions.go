// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"fmt"
	"strings"
	"time"
)

// openQuestions switches the body to the question list. It is a view, not a
// pane: the board's rows and records are left untouched and return on Escape.
func (m *Model) openQuestions() {
	m.QuestionsOpen = true
	m.QuestionNotice = ""
	m.clampQuestionCursor()
	m.ensureQuestionVisible()
}

// toggleQuestions opens or closes the question list.
func (m *Model) toggleQuestions() {
	if m.QuestionsOpen {
		m.QuestionsOpen = false
		return
	}
	m.openQuestions()
}

// questionsKey applies one keystroke while the question list is open. The list
// has its own cursor; Enter returns to the issue, and a opens the same answer
// prompt the board uses.
func (m *Model) questionsKey(pressed string) bool {
	switch pressed {
	case "quit":
		return false
	case "escape", "escalations":
		m.QuestionsOpen = false
	case "up":
		m.moveQuestion(-1)
	case "down":
		m.moveQuestion(1)
	case "page-up":
		m.moveQuestion(-m.questionListRows)
	case "page-down":
		m.moveQuestion(m.questionListRows)
	case "home":
		m.setQuestion(0)
	case "end":
		m.setQuestion(len(m.Questions) - 1)
	case "enter":
		question, ok := m.selectedQuestion()
		if !ok {
			return true
		}
		if index := m.rowIndexForQuestion(question); index >= 0 {
			m.Selected = index
			m.Focus = FocusJobs
			m.QuestionsOpen = false
		}
	case "answer":
		if question, ok := m.selectedQuestion(); ok && m.questionCanAnswer(question) {
			m.AnswerPrompt = &AnswerPrompt{
				Ticket: question.Ticket, CorrelationID: question.CorrelationID,
				Question: question.Question,
			}
			m.QuestionsOpen = false
		}
	case "assistant":
		if !m.startAssistant() {
			m.QuestionNotice = "assistant is available only for an open escalation"
		}
	}
	return true
}

// clampQuestionCursor keeps the question cursor inside the list.
func (m *Model) clampQuestionCursor() {
	if len(m.Questions) == 0 {
		m.QuestionSelected, m.QuestionOffset = 0, 0
		return
	}
	if m.QuestionSelected < 0 {
		m.QuestionSelected = 0
	}
	if m.QuestionSelected >= len(m.Questions) {
		m.QuestionSelected = len(m.Questions) - 1
	}
	if m.QuestionOffset < 0 {
		m.QuestionOffset = 0
	}
	if m.QuestionOffset >= len(m.Questions) {
		m.QuestionOffset = len(m.Questions) - 1
	}
}

// moveQuestion moves the question cursor and keeps it visible.
func (m *Model) moveQuestion(delta int) {
	if len(m.Questions) == 0 {
		return
	}
	m.QuestionSelected += delta
	m.clampQuestionCursor()
	m.ensureQuestionVisible()
}

// setQuestion puts the question cursor on one row.
func (m *Model) setQuestion(index int) {
	if len(m.Questions) == 0 {
		return
	}
	m.QuestionSelected = index
	m.clampQuestionCursor()
	m.ensureQuestionVisible()
}

// ensureQuestionVisible scrolls the list so the selected question is in its
// last frame's window.
func (m *Model) ensureQuestionVisible() {
	rows := m.questionListRows
	if rows < 1 {
		rows = 1
	}
	if m.QuestionSelected < m.QuestionOffset {
		m.QuestionOffset = m.QuestionSelected
	}
	if m.QuestionSelected >= m.QuestionOffset+rows {
		m.QuestionOffset = m.QuestionSelected - rows + 1
	}
	m.clampQuestionCursor()
}

// selectedQuestion is the question under the list cursor.
func (m *Model) selectedQuestion() (Question, bool) {
	if m.QuestionSelected < 0 || m.QuestionSelected >= len(m.Questions) {
		return Question{}, false
	}
	return m.Questions[m.QuestionSelected], true
}

// questionCanAnswer reports whether the selected question is an open human
// escalation the answer callback can resume.
func (m *Model) questionCanAnswer(question Question) bool {
	return m.Answer != nil && question.Answerable &&
		question.Ticket > 0 && question.CorrelationID != ""
}

// rowIndexForQuestion finds the board row a question belongs to. The run key is
// the first choice; the issue is the fallback for a synthetic queue row.
func (m *Model) rowIndexForQuestion(question Question) int {
	for index := range m.Rows {
		if question.Key != "" && m.Rows[index].Key == question.Key {
			return index
		}
	}
	for index := range m.Rows {
		if question.Issue != "" && m.Rows[index].Issue == question.Issue {
			return index
		}
	}
	return -1
}

// questionHintBar says what the question view accepts.
func (m *Model) questionHintBar() string {
	answer := ""
	if question, ok := m.selectedQuestion(); ok && m.questionCanAnswer(question) {
		answer = " · a)nswer"
		if m.AssistantPort != nil && question.LaunchFile != "" {
			answer += " · A)ssistant"
		}
	}
	notice := ""
	if m.QuestionNotice != "" {
		notice = " · " + m.QuestionNotice
	}
	if m.AnswerNotice != "" {
		notice = " · " + m.AnswerNotice
	}
	return "questions | ↑/↓ · PgUp/Dn page · Home/End · Enter open issue" + answer + " · Esc close · R refresh · q quit" + notice
}

// questionsBody renders the full-body question list. It returns exactly rows
// lines: a title, a column heading, the list window, a detail heading and the
// selected question's full text.
func (m *Model) questionsBody(width, rows int, now time.Time, colour bool) []string {
	if rows < 1 {
		return nil
	}
	open, answered := questionCounts(m.Questions)
	title := fmt.Sprintf("QUESTIONS · %d open · %d answered · %d recorded", open, answered, len(m.Questions))
	lines := []string{bar(title, width, colour)}
	if rows == 1 {
		return lines
	}

	listRows := len(m.Questions)
	if limit := rows / 2; listRows > limit {
		listRows = limit
	}
	if listRows > rows-4 {
		listRows = rows - 4
	}
	if listRows < 1 {
		listRows = 1
	}
	m.questionListRows = listRows
	m.ensureQuestionVisible()

	lines = append(lines, style(line(m.questionColumns(" ", "STATUS", "ISSUE", "TICKET", "STEP", "AGE", "OWNER", "QUESTION"), width), boldStyle, colour))
	if len(m.Questions) == 0 {
		// The title already says zero; this is the statement that the live rows
		// recorded no question, not an empty table.
		lines = append(lines, line("no questions recorded for the live rows", width))
		for len(lines) < 2+listRows {
			lines = append(lines, line("", width))
		}
	} else {
		for slot := 0; slot < listRows; slot++ {
			index := m.QuestionOffset + slot
			if index >= len(m.Questions) {
				lines = append(lines, line("", width))
				continue
			}
			question := m.Questions[index]
			marker := " "
			if index == m.QuestionSelected {
				marker = ">"
			}
			row := line(m.questionColumns(marker, questionStatus(question), question.Issue, questionTicket(question), questionStep(question), questionAge(question.At, now), question.Owner, questionSummary(question)), width)
			if index == m.QuestionSelected {
				row = style(row, selectStyle, colour)
			}
			lines = append(lines, row)
		}
	}

	lines = append(lines, bar("QUESTION DETAIL", width, colour))
	detailRows := rows - len(lines)
	detail := m.questionDetailLines(width-1, colour)
	if len(detail) == 0 {
		detail = []string{"no question selected"}
	}
	for index := 0; index < detailRows; index++ {
		if index < len(detail) {
			lines = append(lines, line(detail[index], width))
		} else {
			lines = append(lines, line("", width))
		}
	}
	// The list and detail rows can overrun on a very short screen; the frame's
	// height is a contract, so trim or pad to it.
	for len(lines) < rows {
		lines = append(lines, line("", width))
	}
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return lines
}

// questionColumns lays out the question list's fixed cells. The QUESTION cell
// takes the rest of the width; a narrow screen truncates it, never the identity.
func (m *Model) questionColumns(marker, status, issue, ticket, step, age, owner, question string) string {
	const statusWidth = 10
	const issueWidth = 38
	const ticketWidth = 6
	const stepWidth = 18
	const ageWidth = 8
	const ownerWidth = 14
	return strings.Join([]string{
		line(marker, 1),
		line(status, statusWidth),
		padEllipsisTail(clean(issue), issueWidth),
		fmt.Sprintf("%*s", ticketWidth, line(ticket, ticketWidth)),
		line(step, stepWidth),
		line(age, ageWidth),
		line(owner, ownerWidth),
		question,
	}, " ")
}

// questionAge is the list's age cell. It is display-only: the full recorded
// instant is in the detail block, and an absent or invalid instant is shown as
// recorded rather than converted into a guess.
func questionAge(value string, now time.Time) string {
	instant, ok := questionInstant(value)
	if !ok {
		return value
	}
	d := now.Sub(instant)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func questionInstant(value string) (time.Time, bool) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, false
	}
	instant, err := time.Parse(time.RFC3339, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, false
	}
	return instant, true
}

// questionStep is the step id when the run recorded one. The queue row can
// only name the workflow state, so the state is the fallback rather than a
// guessed step.
func questionStep(question Question) string {
	if strings.TrimSpace(question.Step) != "" {
		return question.Step
	}
	return question.State
}

func questionStatus(question Question) string {
	if question.Status == "" {
		return "recorded"
	}
	return question.Status
}

func questionTicket(question Question) string {
	if question.Ticket == 0 {
		return "-"
	}
	return fmt.Sprint(question.Ticket)
}

// questionSummary is the one-line list cell: the question when it was recorded,
// the decision when only a decision survives, and otherwise a statement that
// the row has no question text. It never invents a question.
func questionSummary(question Question) string {
	switch {
	case strings.TrimSpace(question.Question) != "":
		return strings.TrimSpace(question.Question)
	case question.Status == "arbiter":
		return "(arbiter decision in progress)"
	case strings.TrimSpace(question.Decision) != "":
		return question.Decision
	default:
		return "(no question text recorded)"
	}
}

// questionDetailLines states the selected question and its recorded response.
func (m *Model) questionDetailLines(width int, colour bool) []string {
	question, ok := m.selectedQuestion()
	if !ok {
		return nil
	}
	lines := []string{}
	add := func(label, text string) {
		if strings.TrimSpace(text) == "" {
			return
		}
		wrapped := wrapWords(text, width-10)
		if len(wrapped) == 0 {
			return
		}
		lines = append(lines, fmt.Sprintf("%-9s %s", label, wrapped[0]))
		for _, row := range wrapped[1:] {
			lines = append(lines, "          "+row)
		}
	}
	add("question", question.Question)
	add("at", question.At)
	add("finding", question.Finding)
	add("decision", question.Decision)
	add("reason", question.Reason)
	switch {
	case question.Answer != "":
		label := "answer"
		if question.Decision == "revise" {
			label = "revise"
		}
		add("response", label+": "+question.Answer)
	case question.Open || question.Status == "asked" || question.Status == "arbiter":
		add("response", "not recorded")
	case question.Decision == "repair" || question.Decision == "disposition":
		add("response", question.Decision+": "+question.Reason)
	}
	if len(question.Artifacts) > 0 {
		add("artifacts", strings.Join(question.Artifacts, ", "))
	}
	add("outcome", question.Outcome)
	add("authorized", question.AuthorizedBy)
	add("decided", question.DecidedAt)
	add("qRecord", question.QuestionRecord)
	add("escalation", question.DecisionRef)
	add("respRecord", question.ResponseRecord)
	add("decisionFile", question.DecisionFile)
	add("error", question.Error)
	if len(lines) == 0 {
		lines = append(lines, "no detail recorded for this question")
	}
	if colour {
		for index, row := range lines {
			if strings.HasPrefix(row, "response") {
				lines[index] = style(row, cyanStyle, colour)
			}
		}
	}
	return lines
}

// questionTally is the top-right status: open questions and the open
// escalations among them. Green means both are zero; yellow means either needs
// attention.
func (m *Model) questionTally() (string, string) {
	open, escalations := 0, 0
	for _, question := range m.Questions {
		if !questionOpen(question) {
			continue
		}
		open++
		if question.Answerable {
			escalations++
		}
	}
	text := fmt.Sprintf("%d %s   %d %s", open, plural(open, "question"), escalations, plural(escalations, "escalation"))
	if open > 0 || escalations > 0 {
		return text, yellowStyle
	}
	return text, greenStyle
}

func plural(count int, word string) string {
	if count == 1 {
		return word
	}
	return word + "s"
}

func questionCounts(questions []Question) (open, answered int) {
	for _, question := range questions {
		if questionOpen(question) {
			open++
		}
		if question.Status == "answered" {
			answered++
		}
	}
	return open, answered
}

// questionOpen reports a question that has not been answered: a suspended
// escalation, a plain question record with no response, or an arbiter decision
// still in progress.
func questionOpen(question Question) bool {
	return question.Open || question.Status == "asked" || question.Status == "arbiter"
}
