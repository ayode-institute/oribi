// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package render

// ScheduledJobsView is Eland's get_scheduled_jobs result: configured jobs and
// their newest executions.
type ScheduledJobsView struct {
	Enabled      bool           `json:"enabled"`
	ConfigPath   string         `json:"configPath,omitempty"`
	EventLogPath string         `json:"eventLogPath,omitempty"`
	ReadAt       string         `json:"readAt"`
	Job          string         `json:"job,omitempty"`
	Jobs         []ScheduledJob `json:"jobs"`
	Executions   []JobExecution `json:"executions"`
	Offset       int            `json:"offset"`
	Limit        int            `json:"limit"`
	Total        int            `json:"total"`
	HasMore      bool           `json:"hasMore"`
}

// ScheduledJob is one configured operator-scheduled job and its latest run
// summary.
type ScheduledJob struct {
	ID                 string        `json:"id"`
	Index              int           `json:"index"`
	Name               string        `json:"name"`
	Schedule           string        `json:"schedule"`
	Executable         string        `json:"executable"`
	Arguments          []string      `json:"arguments"`
	LogPath            string        `json:"logPath"`
	MostRecentRun      *JobExecution `json:"mostRecentRun,omitempty"`
	NextScheduledRun   string        `json:"nextScheduledRun,omitempty"`
	MostRecentExitCode *int          `json:"mostRecentExitCode,omitempty"`
}

// JobExecution is one scheduled job execution from Eland's lifecycle log.
type JobExecution struct {
	ID          string   `json:"id"`
	JobID       string   `json:"jobId,omitempty"`
	StartedAt   string   `json:"startedAt,omitempty"`
	CompletedAt string   `json:"completedAt,omitempty"`
	Running     bool     `json:"running"`
	ExitCode    *int     `json:"exitCode,omitempty"`
	Error       string   `json:"error,omitempty"`
	PID         int      `json:"pid,omitempty"`
	Schedule    string   `json:"schedule,omitempty"`
	Executable  string   `json:"executable,omitempty"`
	Arguments   []string `json:"arguments,omitempty"`
	LogPath     string   `json:"logPath,omitempty"`
	StdoutPath  string   `json:"stdoutPath,omitempty"`
	StderrPath  string   `json:"stderrPath,omitempty"`
}

// JobExecutionLogs is Eland's get_scheduled_job_logs result.
type JobExecutionLogs struct {
	JobID       string `json:"jobId"`
	JobIndex    int    `json:"jobIndex"`
	ExecutionID string `json:"executionId"`
	StartedAt   string `json:"startedAt,omitempty"`
	CompletedAt string `json:"completedAt,omitempty"`
	Running     bool   `json:"running"`
	ExitCode    *int   `json:"exitCode,omitempty"`
	Error       string `json:"error,omitempty"`
	LogPath     string `json:"logPath,omitempty"`
	StdoutPath  string `json:"stdoutPath,omitempty"`
	StderrPath  string `json:"stderrPath,omitempty"`
	Stdout      string `json:"stdout"`
	Stderr      string `json:"stderr"`
	Combined    string `json:"combined,omitempty"`
}
