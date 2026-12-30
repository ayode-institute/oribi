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

	"github.com/ayode-institute/oribi/internal/render"
)

func jobTestInt(value int) *int { return &value }

func jobTestModel() *Model {
	model := testModel()
	model.Jobs = []render.ScheduledJob{
		{
			ID: "job-a", Index: 0, Name: "backup job", Schedule: "*/5 * * * *", Executable: "/usr/local/bin/backup.sh",
			MostRecentRun: &render.JobExecution{
				ID: "exec-a2", JobID: "job-a", StartedAt: "2027-01-01T10:05:00.000000Z", Running: true,
			},
			NextScheduledRun:   "2027-01-01T10:10:00.000000Z",
			MostRecentExitCode: jobTestInt(0),
		},
		{
			ID: "job-b", Index: 1, Name: "cleanup job", Schedule: "0 3 * * *", Executable: "/usr/local/bin/cleanup.sh",
			MostRecentRun: &render.JobExecution{
				ID: "exec-b1", JobID: "job-b", StartedAt: "2027-01-01T03:00:00.000000Z",
				CompletedAt: "2027-01-01T03:00:02.000000Z", ExitCode: jobTestInt(3),
			},
			NextScheduledRun:   "2027-01-02T03:00:00.000000Z",
			MostRecentExitCode: jobTestInt(3),
		},
	}
	model.JobExecutions = []render.JobExecution{
		{ID: "exec-a2", JobID: "job-a", StartedAt: "2027-01-01T10:05:00.000000Z", Running: true},
		{ID: "exec-b1", JobID: "job-b", StartedAt: "2027-01-01T03:00:00.000000Z",
			CompletedAt: "2027-01-01T03:00:02.000000Z", ExitCode: jobTestInt(3)},
		{ID: "exec-a1", JobID: "job-a", StartedAt: "2027-01-01T10:00:00.000000Z",
			CompletedAt: "2027-01-01T10:00:01.000000Z", ExitCode: jobTestInt(0)},
	}
	model.JobLogs = render.JobExecutionLogs{
		JobID: "job-a", ExecutionID: "exec-a2",
		Stdout: "stdout first\nstdout second\n",
		Stderr: "stderr first\n",
	}
	model.JobLogsKey = "job-a\x00exec-a2"
	return model
}

func jobBodyPanes(t *testing.T, model *Model, colour bool) (left, middle, right []string) {
	t.Helper()
	rows := split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), colour))
	for _, row := range rows[HeaderBandRows : len(rows)-1] {
		var cells []string
		if colour {
			cells = splitPaneCells(row, 3)
		} else {
			cells = strings.SplitN(row, " | ", 3)
		}
		if len(cells) != 3 {
			t.Fatalf("jobs body row lacks three panes: %q", row)
		}
		left = append(left, strings.TrimRight(cells[0], " "))
		middle = append(middle, strings.TrimRight(cells[1], " "))
		right = append(right, strings.TrimRight(cells[2], " "))
	}
	return left, middle, right
}

func TestJobsViewCtrlJOpensThreePanes(t *testing.T) {
	model := jobTestModel()
	model.key("ctrl-j")
	if !model.JobsOpen || model.Focus != FocusJobList {
		t.Fatalf("ctrl-j: JobsOpen=%t focus=%d", model.JobsOpen, model.Focus)
	}
	if model.activeTabIndex() != 4 {
		t.Fatalf("active tab = %d, want Jobs", model.activeTabIndex())
	}
	coloured := split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	if !strings.Contains(coloured[HeaderBandRows-2], "\x1b[4mJ\x1b[24mobs") {
		t.Fatalf("tab row = %q, want underlined Jobs accelerator", coloured[HeaderBandRows-2])
	}
	plain := split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	heading := plain[HeaderBandRows-1]
	for _, want := range []string{"NAME", "CRON", "LAST RUN", "RESULT", "NEXT RUN", "EXECUTIONS", "STDOUT"} {
		if !strings.Contains(heading, want) {
			t.Fatalf("pane row headings = %q, missing %q", heading, want)
		}
	}
	if got := displayWidth(heading); got != 240 {
		t.Fatalf("heading width = %d, want 240", got)
	}
	if strings.Contains(plain[HeaderBandRows], "NAME") || strings.Contains(plain[HeaderBandRows], "EXECUTIONS") {
		t.Fatalf("column headings leaked below the pane row: %q", plain[HeaderBandRows])
	}
	left, middle, right := jobBodyPanes(t, model, false)
	for _, want := range []string{"backup job", "*/5 * * * *", "2027-01-01 10:05:00", "running", "2027-01-01 10:10:00"} {
		if !strings.Contains(left[0], want) {
			t.Fatalf("job row 0 = %q, missing %q", left[0], want)
		}
	}
	if !strings.Contains(left[1], "cleanup job") || !strings.Contains(left[1], "exit 3") {
		t.Fatalf("job row 1 = %q", left[1])
	}
	if !strings.Contains(middle[0], "2027-01-01 10:05:00") || !strings.Contains(middle[0], "running") {
		t.Fatalf("execution row 0 = %q, want full timestamp", middle[0])
	}
	if !strings.Contains(middle[1], "2027-01-01 10:00:00") || !strings.Contains(middle[1], "exit 0") {
		t.Fatalf("execution row 1 = %q, want full timestamp", middle[1])
	}
	if !strings.Contains(right[0], "stdout first") {
		t.Fatalf("stdout top row = %q", right[0])
	}
	joinedRight := strings.Join(right, "\n")
	if !strings.Contains(joinedRight, "STDERR") || !strings.Contains(joinedRight, "stderr first") {
		t.Fatalf("stderr pane missing:\n%s", joinedRight)
	}
	if strings.Index(joinedRight, "stdout first") > strings.Index(joinedRight, "STDERR") {
		t.Fatalf("stdout is not above stderr:\n%s", joinedRight)
	}
	if strings.Index(joinedRight, "STDERR") > strings.Index(joinedRight, "stderr first") {
		t.Fatalf("stderr content is not below the STDERR divider:\n%s", joinedRight)
	}
}

func TestJobsViewNavigationSelectsExecutionsAndLogs(t *testing.T) {
	model := jobTestModel()
	model.key("ctrl-j")
	// Move from job A to job B: middle pane must show only job B's execution.
	model.key("down")
	if model.JobSelected != 1 {
		t.Fatalf("job selection = %d, want 1", model.JobSelected)
	}
	left, middle, right := jobBodyPanes(t, model, false)
	if !strings.Contains(left[0], "[cleanup job") {
		t.Fatalf("selected job row = %q", left[0])
	}
	if !strings.Contains(middle[0], "2027-01-01 03:00:00") || strings.Contains(strings.Join(middle, " "), "10:05:00") {
		t.Fatalf("middle pane did not follow job selection: %q", middle)
	}
	if strings.Contains(strings.Join(right, " "), "stdout first") {
		t.Fatalf("right pane kept logs from the previous job: %q", right)
	}
	// Load job B logs and verify they appear.
	model.applyJobLogs(render.JobExecutionLogs{
		JobID: "job-b", ExecutionID: "exec-b1", Stdout: "cleanup out\n", Stderr: "cleanup err\n",
	}, "job-b", "exec-b1", "")
	_, _, right = jobBodyPanes(t, model, false)
	joined := strings.Join(right, "\n")
	if !strings.Contains(joined, "cleanup out") || !strings.Contains(joined, "cleanup err") {
		t.Fatalf("job B logs missing:\n%s", joined)
	}
	// Focus cycles through the four panes and back to tabs.
	model.key("tab")
	if model.Focus != FocusJobExecutions {
		t.Fatalf("tab focus = %d, want executions", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusJobStdout {
		t.Fatalf("tab focus = %d, want stdout", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusJobStderr {
		t.Fatalf("tab focus = %d, want stderr", model.Focus)
	}
	model.key("tab")
	if model.Focus != FocusTabs {
		t.Fatalf("tab focus = %d, want tabs", model.Focus)
	}
	model.key("back-tab")
	if model.Focus != FocusJobStderr {
		t.Fatalf("back-tab focus = %d, want stderr", model.Focus)
	}
	model.key("escape")
	if model.JobsOpen || model.Focus != FocusJobs {
		t.Fatalf("escape: JobsOpen=%t focus=%d", model.JobsOpen, model.Focus)
	}
}

func TestJobsViewExecutionSelectionAndLogScrolling(t *testing.T) {
	model := jobTestModel()
	model.JobLogs.Stdout = "line 0\nline 1\nline 2\nline 3\nline 4\nline 5\nline 6\nline 7\nline 8\nline 9\n"
	model.JobLogs.Stderr = "err 0\nerr 1\nerr 2\nerr 3\nerr 4\nerr 5\nerr 6\nerr 7\nerr 8\nerr 9\nerr 10\nerr 11\n"
	model.key("ctrl-j")
	model.key("tab")
	model.key("tab")
	if model.Focus != FocusJobStdout {
		t.Fatalf("focus = %d, want stdout", model.Focus)
	}
	model.key("end")
	if model.JobStdoutOffset == 0 {
		t.Fatal("End did not scroll stdout")
	}
	_, _, right := jobBodyPanes(t, model, false)
	if !strings.Contains(strings.Join(right, "\n"), "line 9") {
		t.Fatalf("scrolled stdout does not show last line:\n%s", strings.Join(right, "\n"))
	}
	model.key("home")
	if model.JobStdoutOffset != 0 {
		t.Fatalf("Home offset = %d, want 0", model.JobStdoutOffset)
	}
	model.key("tab")
	model.key("end")
	if model.JobStderrOffset == 0 {
		t.Fatal("End did not scroll stderr")
	}
}

func TestJobsViewEmptyAndErrorStates(t *testing.T) {
	model := testModel()
	model.key("ctrl-j")
	plain := split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	joined := strings.Join(plain[HeaderBandRows:], "\n")
	if !strings.Contains(joined, "no scheduled jobs") || !strings.Contains(joined, "no execution selected") {
		t.Fatalf("empty jobs view:\n%s", joined)
	}
	model.applyJobs(render.ScheduledJobsView{}, "eland unavailable")
	if model.JobsErr != "eland unavailable" || !strings.Contains(model.hintBar(), "refresh failed: eland unavailable") {
		t.Fatalf("jobs error = %q hint=%q", model.JobsErr, model.hintBar())
	}
}

func TestJobsViewColoursRowsByExitCode(t *testing.T) {
	model := testModel()
	model.Jobs = []render.ScheduledJob{
		{ID: "job-ok", Index: 0, Name: "ok job", Schedule: "* * * * *", Executable: "/bin/ok",
			MostRecentRun:    &render.JobExecution{ID: "e-ok", JobID: "job-ok", StartedAt: "2027-01-01T10:00:00.000000Z", ExitCode: jobTestInt(0)},
			NextScheduledRun: "2027-01-01T10:01:00.000000Z"},
		{ID: "job-bad", Index: 1, Name: "bad job", Schedule: "* * * * *", Executable: "/bin/bad",
			MostRecentRun:    &render.JobExecution{ID: "e-bad", JobID: "job-bad", StartedAt: "2027-01-01T09:59:00.000000Z", ExitCode: jobTestInt(2)},
			NextScheduledRun: "2027-01-01T10:01:00.000000Z"},
	}
	model.JobExecutions = []render.JobExecution{
		{ID: "e-ok", JobID: "job-ok", StartedAt: "2027-01-01T10:00:00.000000Z", ExitCode: jobTestInt(0)},
		{ID: "e-ok-fail", JobID: "job-ok", StartedAt: "2027-01-01T09:50:00.000000Z", ExitCode: jobTestInt(1)},
		{ID: "e-bad", JobID: "job-bad", StartedAt: "2027-01-01T09:59:00.000000Z", ExitCode: jobTestInt(2)},
	}
	model.key("ctrl-j")
	coloured := split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	// Job rows: selected job-ok uses cursor style, unselected job-bad is red.
	leftCell0 := strings.SplitN(coloured[HeaderBandRows], " | ", 3)[0]
	leftCell1 := strings.SplitN(coloured[HeaderBandRows+1], " | ", 3)[0]
	if !strings.Contains(leftCell0, selectStyle) {
		t.Fatalf("selected successful job row = %q, want cursor style", leftCell0)
	}
	if !strings.Contains(leftCell1, redStyle) {
		t.Fatalf("failed job row = %q, want red", leftCell1)
	}
	// Move to the failed job: successful job row becomes green.
	model.key("down")
	coloured = split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	leftCell0 = strings.SplitN(coloured[HeaderBandRows], " | ", 3)[0]
	if !strings.Contains(leftCell0, greenStyle) {
		t.Fatalf("successful job row = %q, want green", leftCell0)
	}
	// Move to the executions pane and select the failed execution; the
	// successful execution row is green and the failed unselected row is red.
	model.key("up")
	model.key("tab")
	coloured = split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	mid0 := strings.SplitN(coloured[HeaderBandRows], " | ", 3)[1]
	mid1 := strings.SplitN(coloured[HeaderBandRows+1], " | ", 3)[1]
	if !strings.Contains(mid0, selectStyle) {
		t.Fatalf("selected successful execution = %q, want cursor style", mid0)
	}
	if !strings.Contains(mid1, redStyle) {
		t.Fatalf("failed execution row = %q, want red", mid1)
	}
	model.key("down")
	coloured = split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), true))
	mid0 = strings.SplitN(coloured[HeaderBandRows], " | ", 3)[1]
	mid1 = strings.SplitN(coloured[HeaderBandRows+1], " | ", 3)[1]
	if !strings.Contains(mid0, greenStyle) {
		t.Fatalf("successful execution row = %q, want green", mid0)
	}
	if !strings.Contains(mid1, selectStyle) {
		t.Fatalf("selected failed execution = %q, want cursor style", mid1)
	}
	// Plain output carries no colour escapes.
	plain := split(model.Render(240, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	for _, row := range plain {
		if strings.Contains(row, "\x1b[") {
			t.Fatalf("plain Jobs frame carries an escape: %q", row)
		}
	}
}

func TestJobsViewUsesConfiguredNameInsteadOfExecutable(t *testing.T) {
	model := testModel()
	model.Jobs = []render.ScheduledJob{
		{ID: "job-1", Name: "api-check refill identity pool", Schedule: "*/10 * * * *",
			Executable: "/home/operator/.local/lib/eland/jobs/api-check/abc/api-check"},
		{ID: "job-2", Schedule: "* * * * *", Executable: "/usr/local/bin/fallback.sh"},
	}
	model.key("ctrl-j")
	plain := split(model.Render(360, 30, sampleStats(), &hostSampler{}, time.Now(), false))
	if !strings.Contains(plain[HeaderBandRows], "api-check refill identity pool") {
		t.Fatalf("job row = %q, want configured name", plain[HeaderBandRows])
	}
	if strings.Contains(plain[HeaderBandRows], "api-check/abc") {
		t.Fatalf("job row = %q, leaked executable path", plain[HeaderBandRows])
	}
	if !strings.Contains(plain[HeaderBandRows+1], "fallback.sh") {
		t.Fatalf("nameless job row = %q, want executable basename fallback", plain[HeaderBandRows+1])
	}
}

func TestJobsViewPanesAreEvenHorizontalThirds(t *testing.T) {
	for _, width := range []int{143, 160, 240} {
		left, middle, right := jobPaneWidths(width)
		maximum, minimum := maxInt(left, maxInt(middle, right)), minInt(left, minInt(middle, right))
		if maximum-minimum > 1 {
			t.Fatalf("width %d: panes = %d/%d/%d, want even thirds", width, left, middle, right)
		}
		model := jobTestModel()
		model.key("ctrl-j")
		rows := split(model.Render(width, 30, sampleStats(), &hostSampler{}, time.Now(), false))
		for index, row := range rows {
			if got := displayWidth(row); got != width {
				t.Fatalf("width %d row %d = %d columns, want %d: %q", width, index, got, width, row)
			}
		}
		headingCells := strings.SplitN(rows[HeaderBandRows-1], " | ", 3)
		if len(headingCells) != 3 || displayWidth(headingCells[0]) != left ||
			displayWidth(headingCells[1]) != middle || displayWidth(headingCells[2]) != right {
			t.Fatalf("width %d heading pane widths = %v, want %d/%d/%d", width, headingCells, left, middle, right)
		}
		bodyCells := strings.SplitN(rows[HeaderBandRows], " | ", 3)
		if len(bodyCells) != 3 || displayWidth(bodyCells[0]) != left ||
			displayWidth(bodyCells[1]) != middle || displayWidth(bodyCells[2]) != right {
			t.Fatalf("width %d body pane widths = %v, want %d/%d/%d", width, bodyCells, left, middle, right)
		}
	}
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}
