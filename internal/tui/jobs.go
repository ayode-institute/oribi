// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ayode-institute/oribi/internal/render"
)

// openJobs switches the body to the Jobs view.
func (m *Model) openJobs() {
	m.JobsOpen = true
	m.clampJobSelections()
	if m.Focus != FocusTabs {
		m.Focus = FocusJobList
	}
	m.ensureJobVisibility()
}

// closeJobs leaves the Jobs view and returns the cursor to the board when it
// was inside one of the Jobs panes.
func (m *Model) closeJobs() {
	m.JobsOpen = false
	if m.isJobPaneFocus() {
		m.Focus = FocusJobs
	}
}

func (m *Model) isJobPaneFocus() bool {
	return m.Focus == FocusJobList || m.Focus == FocusJobExecutions ||
		m.Focus == FocusJobStdout || m.Focus == FocusJobStderr
}

// jobFocusOrder is the Tab cycle in the Jobs view: tab layer, scheduled-jobs
// table, executions list, stdout log and stderr log.
func (m *Model) jobFocusOrder() []int {
	return []int{FocusTabs, FocusJobList, FocusJobExecutions, FocusJobStdout, FocusJobStderr}
}

func (m *Model) cycleJobFocus(delta int) {
	order := m.jobFocusOrder()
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
	m.setJobFocus(order[next])
}

func (m *Model) setJobFocus(focus int) {
	m.Focus = focus
	m.ensureJobVisibility()
}

// jobsKey handles keys while the Jobs view owns the body.
func (m *Model) jobsKey(pressed string) bool {
	switch pressed {
	case "quit":
		return false
	case "escape":
		m.closeJobs()
	case "tab":
		m.cycleJobFocus(1)
	case "back-tab":
		m.cycleJobFocus(-1)
	case "left":
		switch m.Focus {
		case FocusJobExecutions:
			m.setJobFocus(FocusJobList)
		case FocusJobStdout:
			m.setJobFocus(FocusJobExecutions)
		case FocusJobStderr:
			m.setJobFocus(FocusJobStdout)
		}
	case "right":
		switch m.Focus {
		case FocusJobList:
			m.setJobFocus(FocusJobExecutions)
		case FocusJobExecutions:
			m.setJobFocus(FocusJobStdout)
		case FocusJobStdout:
			m.setJobFocus(FocusJobStderr)
		}
	case "up":
		m.moveJobFocused(-1)
	case "down":
		m.moveJobFocused(1)
	case "page-up":
		m.moveJobFocusedPage(-1)
	case "page-down":
		m.moveJobFocusedPage(1)
	case "home":
		m.setJobFocusedEdge(false)
	case "end":
		m.setJobFocusedEdge(true)
	case "escalations":
		m.setActiveTab(1)
	}
	return true
}

func (m *Model) clampJobSelections() {
	if len(m.Jobs) == 0 {
		m.JobSelected = 0
	} else {
		if m.JobSelected < 0 {
			m.JobSelected = 0
		}
		if m.JobSelected >= len(m.Jobs) {
			m.JobSelected = len(m.Jobs) - 1
		}
	}
	executions := m.selectedJobExecutions()
	if len(executions) == 0 {
		m.JobExecutionSelected = 0
	} else {
		if m.JobExecutionSelected < 0 {
			m.JobExecutionSelected = 0
		}
		if m.JobExecutionSelected >= len(executions) {
			m.JobExecutionSelected = len(executions) - 1
		}
	}
}

func (m *Model) selectedJob() (render.ScheduledJob, bool) {
	if len(m.Jobs) == 0 {
		return render.ScheduledJob{}, false
	}
	index := m.JobSelected
	if index < 0 {
		index = 0
	}
	if index >= len(m.Jobs) {
		index = len(m.Jobs) - 1
	}
	return m.Jobs[index], true
}

func (m *Model) selectedJobExecutions() []render.JobExecution {
	job, ok := m.selectedJob()
	if !ok {
		return nil
	}
	out := make([]render.JobExecution, 0)
	for _, execution := range m.JobExecutions {
		if execution.JobID == job.ID {
			out = append(out, execution)
		}
	}
	return out
}

func (m *Model) selectedJobExecution() (render.JobExecution, bool) {
	executions := m.selectedJobExecutions()
	if len(executions) == 0 {
		return render.JobExecution{}, false
	}
	index := m.JobExecutionSelected
	if index < 0 {
		index = 0
	}
	if index >= len(executions) {
		index = len(executions) - 1
	}
	return executions[index], true
}

// selectedJobExecutionKey returns the selected job and execution identities and
// the cache key used to guard log reads against stale responses.
func (m *Model) selectedJobExecutionKey() (jobID, executionID, key string, ok bool) {
	job, jobOK := m.selectedJob()
	execution, executionOK := m.selectedJobExecution()
	if !jobOK || !executionOK {
		return "", "", "", false
	}
	return job.ID, execution.ID, job.ID + "\x00" + execution.ID, true
}

// applyJobs replaces the scheduled-jobs snapshot with one read's result. A
// failed read keeps the previous jobs and records the error.
func (m *Model) applyJobs(view render.ScheduledJobsView, failure string) {
	m.JobsPending = false
	if failure != "" {
		m.JobsErr = failure
		return
	}
	oldJobID, oldExecutionID := "", ""
	if job, ok := m.selectedJob(); ok {
		oldJobID = job.ID
	}
	if execution, ok := m.selectedJobExecution(); ok {
		oldExecutionID = execution.ID
	}
	m.Jobs = append([]render.ScheduledJob(nil), view.Jobs...)
	m.JobExecutions = append([]render.JobExecution(nil), view.Executions...)
	m.JobsErr = ""
	if oldJobID != "" {
		found := false
		for index, job := range m.Jobs {
			if job.ID == oldJobID {
				m.JobSelected = index
				found = true
				break
			}
		}
		if !found {
			m.JobSelected = 0
		}
	}
	m.clampJobSelections()
	if oldExecutionID != "" {
		executions := m.selectedJobExecutions()
		found := false
		for index, execution := range executions {
			if execution.ID == oldExecutionID {
				m.JobExecutionSelected = index
				found = true
				break
			}
		}
		if !found {
			m.JobExecutionSelected = 0
		}
	}
	m.ensureJobVisibility()
}

// applyJobLogs installs one execution's logs when they still match the current
// selection.
func (m *Model) applyJobLogs(logs render.JobExecutionLogs, jobID, executionID, failure string) {
	_, _, key, ok := m.selectedJobExecutionKey()
	if !ok || key != jobID+"\x00"+executionID {
		return
	}
	m.JobLogsPending = false
	m.JobLogsKey = key
	if failure != "" {
		m.JobLogsErr = failure
		return
	}
	m.JobLogsErr = ""
	m.JobLogs = logs
	m.JobStdoutOffset, m.JobStderrOffset = 0, 0
}

func (m *Model) ensureJobVisibility() {
	m.clampJobSelections()
	ensureSelectionVisible(m.JobSelected, &m.JobOffset, len(m.Jobs), m.jobListRows)
	executions := m.selectedJobExecutions()
	ensureSelectionVisible(m.JobExecutionSelected, &m.JobExecutionOffset, len(executions), m.jobExecutionRows)
	stdoutWidth := m.jobStdoutWidth
	if stdoutWidth < 1 {
		stdoutWidth = 80
	}
	stderrWidth := m.jobStderrWidth
	if stderrWidth < 1 {
		stderrWidth = 80
	}
	m.jobStdoutCount = len(m.jobLogLines("stdout", stdoutWidth))
	m.jobStderrCount = len(m.jobLogLines("stderr", stderrWidth))
	clampLeaseOffset(&m.JobStdoutOffset, m.jobStdoutCount, m.jobStdoutRows)
	clampLeaseOffset(&m.JobStderrOffset, m.jobStderrCount, m.jobStderrRows)
}

func (m *Model) moveJobFocused(delta int) {
	switch m.Focus {
	case FocusJobList:
		if len(m.Jobs) == 0 {
			return
		}
		previous := m.JobSelected
		m.JobSelected += delta
		m.clampJobSelections()
		if m.JobSelected != previous {
			m.JobExecutionSelected, m.JobExecutionOffset = 0, 0
			m.JobStdoutOffset, m.JobStderrOffset = 0, 0
			m.JobLogsKey = ""
		}
	case FocusJobExecutions:
		executions := m.selectedJobExecutions()
		if len(executions) == 0 {
			return
		}
		previous := m.JobExecutionSelected
		m.JobExecutionSelected += delta
		m.clampJobSelections()
		if m.JobExecutionSelected != previous {
			m.JobStdoutOffset, m.JobStderrOffset = 0, 0
			m.JobLogsKey = ""
		}
	case FocusJobStdout:
		m.JobStdoutOffset += delta
	case FocusJobStderr:
		m.JobStderrOffset += delta
	default:
		return
	}
	m.ensureJobVisibility()
}

func (m *Model) moveJobFocusedPage(delta int) {
	rows := m.jobListRows
	switch m.Focus {
	case FocusJobExecutions:
		rows = m.jobExecutionRows
	case FocusJobStdout:
		rows = m.jobStdoutRows
	case FocusJobStderr:
		rows = m.jobStderrRows
	}
	if rows < 1 {
		rows = 1
	}
	m.moveJobFocused(delta * rows)
}

func (m *Model) setJobFocusedEdge(last bool) {
	switch m.Focus {
	case FocusJobList:
		if len(m.Jobs) == 0 {
			return
		}
		if last {
			m.JobSelected = len(m.Jobs) - 1
		} else {
			m.JobSelected = 0
		}
		m.JobExecutionSelected, m.JobExecutionOffset = 0, 0
		m.JobStdoutOffset, m.JobStderrOffset = 0, 0
		m.JobLogsKey = ""
	case FocusJobExecutions:
		executions := m.selectedJobExecutions()
		if len(executions) == 0 {
			return
		}
		if last {
			m.JobExecutionSelected = len(executions) - 1
		} else {
			m.JobExecutionSelected = 0
		}
		m.JobStdoutOffset, m.JobStderrOffset = 0, 0
		m.JobLogsKey = ""
	case FocusJobStdout:
		if last {
			m.JobStdoutOffset = m.jobStdoutCount
		} else {
			m.JobStdoutOffset = 0
		}
	case FocusJobStderr:
		if last {
			m.JobStderrOffset = m.jobStderrCount
		} else {
			m.JobStderrOffset = 0
		}
	}
	m.ensureJobVisibility()
}

func jobName(job render.ScheduledJob) string {
	if name := strings.TrimSpace(job.Name); name != "" {
		return name
	}
	if executable := strings.TrimSpace(job.Executable); executable != "" {
		return filepath.Base(executable)
	}
	if id := strings.TrimSpace(job.ID); id != "" {
		return id
	}
	return "(unnamed)"
}

func formatJobTime(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "-"
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return raw
	}
	return parsed.UTC().Format("2006-01-02 15:04:05")
}

func jobMostRecentTime(job render.ScheduledJob) string {
	if job.MostRecentRun == nil {
		return "-"
	}
	if strings.TrimSpace(job.MostRecentRun.StartedAt) != "" {
		return formatJobTime(job.MostRecentRun.StartedAt)
	}
	return formatJobTime(job.MostRecentRun.CompletedAt)
}

func jobExecutionResult(execution render.JobExecution) string {
	if execution.ExitCode != nil {
		return fmt.Sprintf("exit %d", *execution.ExitCode)
	}
	if execution.Running {
		return "running"
	}
	if strings.TrimSpace(execution.Error) != "" {
		return "error"
	}
	return "-"
}

func jobMostRecentResult(job render.ScheduledJob) string {
	if job.MostRecentRun != nil {
		return jobExecutionResult(*job.MostRecentRun)
	}
	if job.MostRecentExitCode != nil {
		return fmt.Sprintf("exit %d", *job.MostRecentExitCode)
	}
	return "-"
}

func jobMostRecentExitCode(job render.ScheduledJob) *int {
	if job.MostRecentRun != nil {
		return job.MostRecentRun.ExitCode
	}
	return job.MostRecentExitCode
}

func jobExitTone(code *int) string {
	if code == nil {
		return ""
	}
	if *code == 0 {
		return greenStyle
	}
	return redStyle
}

// jobTableColumns lays out the scheduled-jobs table with the shared full
// timestamp format.
func jobTableColumns(width int) (name, cron, last, result, next int) {
	cron = 12
	result = 7
	const timeWidth = 19
	const gaps = 4
	fixed := cron + timeWidth*2 + result + gaps
	name = width - fixed
	if name < 8 {
		name = 8
	}
	return name, cron, timeWidth, result, timeWidth
}

func jobTableHeadings(width int) string {
	name, cron, last, result, next := jobTableColumns(width)
	return line("NAME", name) + " " + line("CRON", cron) + " " +
		line("LAST RUN", last) + " " + line("RESULT", result) + " " + line("NEXT RUN", next)
}

func jobTableRow(job render.ScheduledJob, width int) string {
	name, cron, last, result, next := jobTableColumns(width)
	return padEllipsisTail(jobName(job), name) + " " + line(job.Schedule, cron) + " " +
		line(jobMostRecentTime(job), last) + " " +
		line(jobMostRecentResult(job), result) + " " +
		line(formatJobTime(job.NextScheduledRun), next)
}

func jobExecutionRow(execution render.JobExecution, width int) string {
	const timeWidth = 19
	resultWidth := width - timeWidth - 1
	if resultWidth < 1 {
		resultWidth = 1
	}
	when := execution.StartedAt
	if strings.TrimSpace(when) == "" {
		when = execution.CompletedAt
	}
	return line(formatJobTime(when), timeWidth) + " " + line(jobExecutionResult(execution), resultWidth)
}

func jobLogDisplayLines(content string, width int) []string {
	if width < 1 {
		width = 1
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if strings.HasSuffix(content, "\n") {
		content = strings.TrimSuffix(content, "\n")
	}
	if content == "" {
		return nil
	}
	rawLines := strings.Split(content, "\n")
	out := make([]string, 0, len(rawLines))
	for _, raw := range rawLines {
		raw = clean(raw)
		if raw == "" {
			out = append(out, "")
			continue
		}
		for len(raw) > 0 {
			if displayWidth(raw) <= width {
				out = append(out, raw)
				break
			}
			used := 0
			cut := 0
			for index, r := range raw {
				runeWidth := displayWidth(string(r))
				if runeWidth < 1 {
					runeWidth = 1
				}
				if used+runeWidth > width {
					break
				}
				used += runeWidth
				cut = index + len(string(r))
			}
			if cut <= 0 {
				cut = 1
			}
			out = append(out, raw[:cut])
			raw = raw[cut:]
		}
	}
	return out
}

func jobPaneCell(text string, width int, selected, focused, colour bool) string {
	if width < 1 {
		return ""
	}
	rowText := line(text, width-2)
	if selected {
		row := "[" + rowText + "]"
		if focused {
			return style(row, selectStyle, colour)
		}
		return style(row, selectionStyle, colour)
	}
	return " " + rowText + " "
}

func (m *Model) jobLogLines(stream string, width int) []string {
	jobID, executionID, key, ok := m.selectedJobExecutionKey()
	if !ok {
		return []string{"no execution selected"}
	}
	_ = jobID
	_ = executionID
	if m.JobLogsPending {
		return []string{"reading logs…"}
	}
	if m.JobLogsErr != "" && m.JobLogsKey == key {
		return []string{"logs unavailable: " + m.JobLogsErr}
	}
	if m.JobLogsKey != key && m.JobLogs.ExecutionID != executionID {
		return []string{"reading logs…"}
	}
	content := m.JobLogs.Stdout
	if stream == "stderr" {
		content = m.JobLogs.Stderr
	}
	if stream == "stdout" && content == "" && m.JobLogs.Stderr == "" && m.JobLogs.Combined != "" {
		content = m.JobLogs.Combined
	}
	lines := jobLogDisplayLines(content, width)
	if len(lines) == 0 {
		if stream == "stderr" {
			return []string{"(no stderr)"}
		}
		return []string{"(no stdout)"}
	}
	return lines
}

func jobPaneDividerHeading(label string, width int) string {
	return leasePaneDividerHeading(label, width)
}

// jobPaneWidths splits the Jobs body into three equal pane widths around the
// two three-column pane dividers. Leftover columns from a width not divisible
// by three are distributed one each to the right and middle panes.
func jobPaneWidths(width int) (left, middle, right int) {
	usable := width - 6
	if usable < 6 {
		return width, 0, 0
	}
	base := usable / 3
	left, middle, right = base, base, base
	switch usable % 3 {
	case 1:
		right++
	case 2:
		middle++
		right++
	}
	return left, middle, right
}

// jobTitleBar renders the Jobs pane-row headings: scheduled-jobs columns,
// executions title and stdout title, aligned with the body panes.
func jobTitleBar(width int) []string {
	left, middle, right := jobPaneWidths(width)
	leftPaneWidth := maxInt(left-1, 1)
	middlePaneWidth := maxInt(middle-1, 1)
	jobRowWidth := maxInt(leftPaneWidth-2, 1)
	execRowWidth := maxInt(middlePaneWidth-2, 1)
	leftHeading := line(" "+jobTableHeadings(jobRowWidth)+" ", left)
	middleHeading := line(" "+line("EXECUTIONS", execRowWidth)+" ", middle)
	rightHeading := line("STDOUT", right)
	return []string{leftHeading, middleHeading, rightHeading}
}

// jobsBody renders the full-body Jobs view: scheduled jobs on the left, the
// selected job's executions in the middle, and stdout/stderr logs on the right.
func (m *Model) jobsBody(width, rows int, colour bool) []string {
	if rows < 1 {
		return nil
	}
	m.clampJobSelections()
	left, middle, right := jobPaneWidths(width)
	contentRows := rows
	rightTotal := rows
	topRightRows := rightTotal / 2
	if topRightRows < 1 {
		topRightRows = 1
	}
	bottomRightRows := rightTotal - topRightRows
	if bottomRightRows < 1 {
		bottomRightRows = 1
	}
	m.jobListRows = contentRows
	m.jobExecutionRows = contentRows
	m.jobStdoutRows = topRightRows
	m.jobStderrRows = bottomRightRows - 1
	if m.jobStderrRows < 1 {
		m.jobStderrRows = 1
	}

	leftPaneWidth := maxInt(left-1, 1)
	middlePaneWidth := maxInt(middle-1, 1)
	jobRowWidth := maxInt(leftPaneWidth-2, 1)
	execRowWidth := maxInt(middlePaneWidth-2, 1)
	lines := make([]string, 0, rows)

	// Left pane: scheduled jobs table.
	jobScrollbar := contentRows > 0 && len(m.Jobs) > contentRows
	jobBarStart, jobBarSize := 0, 0
	if jobScrollbar {
		jobBarStart, jobBarSize = scrollThumb(contentRows, len(m.Jobs), m.JobOffset)
	}
	// Middle pane: executions for the selected job.
	executions := m.selectedJobExecutions()
	execScrollbar := contentRows > 0 && len(executions) > contentRows
	execBarStart, execBarSize := 0, 0
	if execScrollbar {
		execBarStart, execBarSize = scrollThumb(contentRows, len(executions), m.JobExecutionOffset)
	}

	// Right pane log lines and scrollbars.
	jobID, executionID, logKey, haveExecution := m.selectedJobExecutionKey()
	_ = jobID
	_ = executionID
	_ = logKey
	_ = haveExecution
	stdoutWidth := maxInt(right-1, 1)
	stderrWidth := maxInt(right-1, 1)
	m.jobStdoutWidth, m.jobStderrWidth = stdoutWidth, stderrWidth
	stdoutLines := m.jobLogLines("stdout", stdoutWidth)
	stderrLines := m.jobLogLines("stderr", stderrWidth)
	m.jobStdoutCount = len(stdoutLines)
	m.jobStderrCount = len(stderrLines)
	clampLeaseOffset(&m.JobStdoutOffset, len(stdoutLines), m.jobStdoutRows)
	clampLeaseOffset(&m.JobStderrOffset, len(stderrLines), m.jobStderrRows)
	stdoutScrollbar := len(stdoutLines) > m.jobStdoutRows
	stderrScrollbar := len(stderrLines) > m.jobStderrRows
	stdoutBarStart, stdoutBarSize := 0, 0
	if stdoutScrollbar {
		stdoutBarStart, stdoutBarSize = scrollThumb(m.jobStdoutRows, len(stdoutLines), m.JobStdoutOffset)
	}
	stderrBarStart, stderrBarSize := 0, 0
	if stderrScrollbar {
		stderrBarStart, stderrBarSize = scrollThumb(m.jobStderrRows, len(stderrLines), m.JobStderrOffset)
	}

	for slot := 0; slot < contentRows; slot++ {
		// Left cell.
		var leftCell string
		if len(m.Jobs) == 0 {
			message := "no scheduled jobs"
			if m.JobsPending {
				message = "reading scheduled jobs…"
			} else if m.JobsErr != "" {
				message = "scheduled jobs unavailable: " + m.JobsErr
			}
			if slot == 0 {
				leftCell = line(message, leftPaneWidth)
			} else {
				leftCell = line("", leftPaneWidth)
			}
		} else {
			index := m.JobOffset + slot
			if index < len(m.Jobs) {
				text := jobTableRow(m.Jobs[index], jobRowWidth)
				selected := index == m.JobSelected
				focused := m.Focus == FocusJobList
				leftCell = jobPaneCell(text, leftPaneWidth, selected, focused, colour)
				if !selected {
					leftCell = style(leftCell, jobExitTone(jobMostRecentExitCode(m.Jobs[index])), colour)
				}
			} else {
				leftCell = line("", leftPaneWidth)
			}
		}
		if jobScrollbar {
			leftCell += scrollbarCell(slot, jobBarStart, jobBarSize)
		} else {
			leftCell += " "
		}

		// Middle cell.
		var middleCell string
		if len(m.Jobs) == 0 {
			middleCell = line("", middlePaneWidth)
		} else if len(executions) == 0 {
			if slot == 0 {
				middleCell = line("no executions", middlePaneWidth)
			} else {
				middleCell = line("", middlePaneWidth)
			}
		} else {
			index := m.JobExecutionOffset + slot
			if index < len(executions) {
				text := jobExecutionRow(executions[index], execRowWidth)
				selected := index == m.JobExecutionSelected
				focused := m.Focus == FocusJobExecutions
				middleCell = jobPaneCell(text, middlePaneWidth, selected, focused, colour)
				if !selected {
					middleCell = style(middleCell, jobExitTone(executions[index].ExitCode), colour)
				}
			} else {
				middleCell = line("", middlePaneWidth)
			}
		}
		if execScrollbar {
			middleCell += scrollbarCell(slot, execBarStart, execBarSize)
		} else {
			middleCell += " "
		}

		// Right cell: stdout upper, divider and stderr lower.
		var rightCell string
		switch {
		case slot < m.jobStdoutRows:
			lineText := ""
			if m.JobStdoutOffset+slot < len(stdoutLines) {
				lineText = stdoutLines[m.JobStdoutOffset+slot]
			}
			if stdoutScrollbar {
				rightCell = line(lineText, right-1) + scrollbarCell(slot, stdoutBarStart, stdoutBarSize)
			} else {
				rightCell = line(lineText, right-1) + " "
			}
		case slot == m.jobStdoutRows:
			rightCell = bar(jobPaneDividerHeading("STDERR", right), right, colour)
		default:
			stderrSlot := slot - m.jobStdoutRows - 1
			lineText := ""
			if m.JobStderrOffset+stderrSlot < len(stderrLines) {
				lineText = stderrLines[m.JobStderrOffset+stderrSlot]
			}
			if stderrScrollbar {
				rightCell = line(lineText, right-1) + scrollbarCell(stderrSlot, stderrBarStart, stderrBarSize)
			} else {
				rightCell = line(lineText, right-1) + " "
			}
		}
		lines = append(lines, leftCell+paneDivider(" | ", colour)+middleCell+paneDivider(" | ", colour)+rightCell)
	}
	for len(lines) < rows {
		lines = append(lines, line("", width))
	}
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return lines
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

// jobHintBar says what the Jobs view accepts.
func (m *Model) jobHintBar() string {
	pane, next := "jobs", "executions"
	switch m.Focus {
	case FocusJobExecutions:
		pane, next = "executions", "stdout"
	case FocusJobStdout:
		pane, next = "stdout", "stderr"
	case FocusJobStderr:
		pane, next = "stderr", "tabs"
	case FocusTabs:
		pane = "tabs"
	}
	status := fmt.Sprintf("jobs · %s · %d scheduled", pane, len(m.Jobs))
	if m.JobsPending {
		status += " · reading…"
	}
	if m.JobsErr != "" {
		status += " · refresh failed: " + m.JobsErr
	}
	return status + " | ↑/↓ · PgUp/Dn · Home/End · ←/→ pane · Tab→" + next + " · Esc close · R refresh · q quit"
}
