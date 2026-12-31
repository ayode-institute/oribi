// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ayode-institute/oribi/internal/assistant"
	"github.com/ayode-institute/oribi/internal/render"
	"golang.org/x/term"
)

// ErrNotATerminal reports a view that was asked to draw without a terminal.
var ErrNotATerminal = errors.New("the interactive view requires a terminal on stdin and stdout")

// Refresh reads the registry and returns the rows, when they were read, and the
// failure that prevented it. A refresh never returns a partial row set silently:
// an error is reported alongside whatever could still be read.
type Refresh func() (rows []Row, readAt time.Time, failure string)

// Logs reads one collection of the selected instance.
//
// The collection is chosen in the records pane, not inferred from the selected
// line: a reader asking for @liveness is asking about that collection, and a merge
// of several would report an order no writer produced.
type Logs func(ctx context.Context, key, collection string) []string

// Stats reads one past instance's measured metrics for the selected history row.
type Stats func(ctx context.Context, key, instance string) HistoryStat

// Questions reads the escalations, questions and responses the live rows and
// their current runs record.
type Questions func() []Question

// QuestionHistory reads every escalation, question and response the storage
// tree records, including completed runs. It is the Escalations view's history
// pane; a nil callback leaves that pane empty.
type QuestionHistory func() []Question

// Models reads the models currently in use for the Agents view.
type Models func() ([]ModelUsage, error)

// Journal reads the raw journal entry for one tool call: the arguments the
// telemetry measured but does not carry.
type Journal func(ctx context.Context, key, instance, callID string) []string

// Details reads one instance's records for the pane.
//
// It is called for the SELECTION only — once when the view starts, and again
// whenever the selection moves. Filling it for every row would read every leaf
// for a list that shows one of them.
type Details func(ctx context.Context, key string) Record

// Run owns the terminal until the user quits or the input closes.
//
// The host is sampled every two seconds and its history every five, on the same
// boundaries the fleet board uses, so the two views describe the same host the
// same way.
func Run(model *Model, refresh Refresh, details Details, logs Logs, historyStats Stats, journal Journal, questions Questions, questionHistory QuestionHistory, models Models, interval time.Duration, noColour bool) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return ErrNotATerminal
	}
	previous, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return fmt.Errorf("enter terminal raw mode: %w", err)
	}
	defer func() { _ = term.Restore(int(os.Stdin.Fd()), previous) }()
	fmt.Print("\x1b[?1049h\x1b[?25l\x1b[?1007h")
	defer fmt.Print("\x1b[?1007l\x1b[?25h\x1b[?1049l")

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM, syscall.SIGWINCH)
	defer signal.Stop(interrupt)

	keys := make(chan string, 8)
	var textMode atomic.Bool
	go readKeysWithText(os.Stdin, keys, &textMode)

	if interval <= 0 {
		interval = defaultInterval
	}
	sampler := &hostSampler{filesystemPaths: model.FilesystemPaths}
	stats := sampler.sample()
	sampler.recordHistory(stats, time.Now())

	// Both reads run off the event loop. A registry read is I/O — on a mount, tens
	// to hundreds of milliseconds — and doing it inline made every arrow key wait
	// for it, which is exactly what navigation feels like when it is wrong.
	snapshots := make(chan snapshotMsg, 1)
	fetching, refreshAgain := false, false
	// Every read that follows the selection is cached, debounced and coalesced
	// by the loader, so a cursor move never waits for Eland and a burst of
	// moves asks only for the row the cursor settles on.
	loader := newSelectionLoader(model, details, logs, historyStats, journal)
	defer loader.close()
	answers := make(chan answerMsg, 1)
	decisions := make(chan decisionMsg, 1)
	controls := make(chan controlMsg, 1)
	historyReads := make(chan historyMsg, 1)
	historyFetching, historyAgain := false, false
	requestHistory := func() {
		if questionHistory == nil {
			return
		}
		if historyFetching {
			historyAgain = true
			return
		}
		historyFetching = true
		go func() {
			historyReads <- historyMsg{rows: questionHistory()}
		}()
	}
	modelReads := make(chan modelsMsg, 1)
	modelsFetching, modelsAgain := false, false
	requestModels := func() {
		if models == nil {
			return
		}
		if modelsFetching {
			modelsAgain = true
			return
		}
		modelsFetching = true
		model.ModelsPending = true
		go func() {
			rows, err := models()
			failure := ""
			if err != nil {
				failure = err.Error()
			}
			modelReads <- modelsMsg{rows: rows, failure: failure}
		}()
	}
	jobsReads := make(chan jobsMsg, 1)
	jobsFetching, jobsAgain := false, false
	requestJobs := func() {
		if model.JobsFetch == nil {
			return
		}
		if jobsFetching {
			jobsAgain = true
			return
		}
		jobsFetching = true
		model.JobsPending = true
		go func() {
			view, err := model.JobsFetch()
			failure := ""
			if err != nil {
				failure = err.Error()
			}
			jobsReads <- jobsMsg{view: view, failure: failure}
		}()
	}
	queueReads := make(chan queuesMsg, 1)
	queueFetching, queueAgain := false, false
	requestQueues := func() {
		if model.QueuesFetch == nil {
			return
		}
		if queueFetching {
			queueAgain = true
			return
		}
		queueFetching = true
		model.QueuesPending = true
		go func() {
			view, err := model.QueuesFetch()
			failure := ""
			if err != nil {
				failure = err.Error()
			}
			queueReads <- queuesMsg{view: view, failure: failure}
		}()
	}
	systemReads := make(chan systemMsg, 1)
	systemFetching, systemAgain := false, false
	requestSystem := func() {
		if model.SystemFetch == nil {
			return
		}
		if systemFetching {
			systemAgain = true
			return
		}
		systemFetching = true
		model.SystemPending = true
		go func() {
			view, err := model.SystemFetch()
			failure := ""
			if err != nil {
				failure = err.Error()
			}
			systemReads <- systemMsg{view: view, failure: failure}
		}()
	}
	queueMessageReads := make(chan queueMessagesMsg, 1)
	queueMessageFetching := false
	queueMessageAgain := false
	queueMessageInFlight := ""
	requestQueueMessages := func(force bool) {
		if !model.QueuesOpen || model.QueueMessagesFetch == nil {
			return
		}
		queueID := model.selectedQueueID()
		if queueID == "" {
			return
		}
		if !force && model.QueueMessagesKey == queueID && !model.QueueMessagesPending {
			return
		}
		if queueMessageFetching {
			if queueMessageInFlight != queueID {
				queueMessageAgain = true
				model.QueueMessagesPending = true
			}
			return
		}
		queueMessageFetching = true
		queueMessageInFlight = queueID
		model.QueueMessagesPending = true
		go func() {
			view, err := model.QueueMessagesFetch(context.Background(), queueID)
			failure := ""
			if err != nil {
				failure = err.Error()
			}
			queueMessageReads <- queueMessagesMsg{queueID: queueID, view: view, failure: failure}
		}()
	}
	jobLogReads := make(chan jobLogsMsg, 1)
	jobLogFetching, jobLogAgain := false, false
	jobLogInFlight := ""
	requestJobLogs := func(force bool) {
		if !model.JobsOpen || model.JobLogsFetch == nil {
			return
		}
		jobID, executionID, key, ok := model.selectedJobExecutionKey()
		if !ok {
			return
		}
		if !force && model.JobLogsKey == key && !model.JobLogsPending {
			return
		}
		if jobLogFetching {
			if jobLogInFlight != key {
				jobLogAgain = true
			}
			return
		}
		jobLogFetching = true
		jobLogInFlight = key
		model.JobLogsPending = true
		go func() {
			logs, err := model.JobLogsFetch(context.Background(), jobID, executionID)
			failure := ""
			if err != nil {
				failure = err.Error()
			}
			jobLogReads <- jobLogsMsg{jobID: jobID, executionID: executionID, key: key, logs: logs, failure: failure}
		}()
	}
	var assistantEvents <-chan assistant.Event
	if model.AssistantPort != nil {
		assistantEvents = model.AssistantPort.Events()
	}

	request := func() {
		if fetching {
			// A mutation such as removing a succeeded link arrives while a read is
			// in flight; that read may predate it. Re-read once it lands.
			refreshAgain = true
			return
		}
		fetching = true
		go func() {
			rows, readAt, failure := refresh()
			var prompts []Question
			if questions != nil {
				prompts = questions()
			}
			snapshots <- snapshotMsg{rows: rows, readAt: readAt, failure: failure, questions: prompts}
		}()
	}
	colour := !noColour && os.Getenv("NO_COLOR") == ""
	screen := &Screen{}
	refreshTicker := time.NewTicker(interval)
	defer refreshTicker.Stop()
	hostTicker := time.NewTicker(2 * time.Second)
	defer hostTicker.Stop()
	historyTicker := time.NewTicker(historyInterval)
	defer historyTicker.Stop()
	// The left WALL and the selected history wall count live seconds; redraw
	// once a second so they advance without waiting for a registry refresh.
	wallTicker := time.NewTicker(time.Second)
	defer wallTicker.Stop()
	// The CPU percentage is a delta between two readings, so a single sample on
	// the draw path can only ever say "warming up". One early second reading
	// makes the gauge live almost immediately, without delaying the first frame:
	// the frame is drawn before this fires.
	cpuPrime := time.After(cpuPrimeDelay)

	draw := func() {
		width, height, sizeErr := term.GetSize(int(os.Stdout.Fd()))
		if sizeErr != nil || width <= 0 || height <= 0 {
			return
		}
		fmt.Print(screen.Update(model.Render(width, height, stats, sampler, time.Now(), colour), width, height))
	}
	request()
	if model.QuestionsOpen {
		requestHistory()
	}
	if model.ModelsOpen {
		requestModels()
	}
	if model.JobsOpen {
		requestJobs()
		requestJobLogs(false)
	}
	if model.QueuesOpen {
		requestQueues()
		requestQueueMessages(false)
	}
	if model.SystemOpen {
		requestSystem()
	}
	loader.sync(selectionForces{})
	draw()

	for {
		forces := selectionForces{}
		select {
		case msg := <-snapshots:
			fetching = false
			model.Rows, model.ReadAt, model.Err = msg.rows, msg.readAt, msg.failure
			if msg.failure == "" {
				model.Questions = msg.questions
				model.clampQuestionCursor()
				model.ensureQuestionVisible()
			}
			// A running history block must learn when its instance stops, or its
			// wall would keep counting past the stop. Drop that one cached stat and
			// let the loader read it again; a read already in flight is not duplicated.
			if model.HistoryStat != nil && model.HistoryStat.Running && model.HistoryStatInstance != "" {
				loader.invalidateStat(model.SelectedKey(), model.HistoryStatInstance)
			}
			forces = snapshotForces()
			if refreshAgain {
				refreshAgain = false
				request()
			}
		case msg := <-historyReads:
			historyFetching = false
			model.adoptQuestionHistory(msg.rows)
			if historyAgain {
				historyAgain = false
				requestHistory()
			}
		case msg := <-modelReads:
			modelsFetching = false
			model.applyModels(msg.rows, msg.failure)
			if modelsAgain {
				modelsAgain = false
				requestModels()
			}
		case msg := <-jobsReads:
			jobsFetching = false
			model.applyJobs(msg.view, msg.failure)
			if jobsAgain {
				jobsAgain = false
				requestJobs()
			}
			requestJobLogs(false)
		case msg := <-jobLogReads:
			jobLogFetching = false
			model.applyJobLogs(msg.logs, msg.jobID, msg.executionID, msg.failure)
			if jobLogAgain {
				jobLogAgain = false
				requestJobLogs(true)
			} else {
				requestJobLogs(false)
			}
		case msg := <-queueReads:
			queueFetching = false
			model.applyQueues(msg.view, msg.failure)
			if queueAgain {
				queueAgain = false
				requestQueues()
			}
			requestQueueMessages(false)
		case msg := <-systemReads:
			systemFetching = false
			model.applySystem(msg.view, msg.failure)
			if systemAgain {
				systemAgain = false
				requestSystem()
			}
		case msg := <-queueMessageReads:
			queueMessageFetching = false
			model.applyQueueMessages(msg.view, msg.queueID, msg.failure)
			if queueMessageAgain {
				queueMessageAgain = false
				requestQueueMessages(true)
			} else {
				requestQueueMessages(false)
			}
		case res := <-loader.logFetch.results:
			loader.applyLog(res)
		case res := <-loader.journalFetch.results:
			loader.applyJournal(res)
		case res := <-loader.statFetch.results:
			loader.applyStat(res)
		case res := <-loader.recordFetch.results:
			loader.applyRecord(res)
		case res := <-loader.analysisFetch.results:
			loader.applyAnalysis(res)
		case res := <-loader.graphFetch.results:
			loader.applyGraph(res)
		case res := <-loader.mcpFetch.results:
			loader.applyMCP(res)
		case event := <-assistantEvents:
			model.applyAssistant(event)
			textMode.Store(model.AnswerPrompt != nil || model.decisionWantsText() || model.AssistantWantsText())
		case result := <-answers:
			model.applyAnswer(result)
			textMode.Store(model.AnswerPrompt != nil || model.decisionWantsText() || model.AssistantWantsText())
		case result := <-decisions:
			model.applyDecision(result)
			textMode.Store(model.AnswerPrompt != nil || model.decisionWantsText() || model.AssistantWantsText())
		case result := <-controls:
			model.applyControl(result)
		case <-refreshTicker.C:
			request()
			if model.ModelsOpen {
				requestModels()
			}
			if model.JobsOpen {
				requestJobs()
			}
			if model.QueuesOpen {
				requestQueues()
			}
			if model.SystemOpen {
				requestSystem()
			}
		case <-cpuPrime:
			stats = sampler.sample()
		case <-hostTicker.C:
			stats = sampler.sample()
		case <-historyTicker.C:
			stats = sampler.sample()
			sampler.recordHistory(stats, time.Now())
		case <-wallTicker.C:
			// A running visit's wall is in its history row, so the record is read
			// again while the selected job is live: one leaf a second, not the
			// fleet, and only the row the reader is looking at. The read is
			// debounced and cancelled if the cursor moves before it lands.
			if row, ok := model.selectedRow(); ok {
				if row.Verdict == "working" || row.Verdict == "stalled" {
					forces.record = true
				}
			}
		case key, ok := <-keys:
			if !ok {
				return fmt.Errorf("terminal input closed")
			}
			wasKey, wasLog := model.SelectedKey(), model.LogName
			wasQuestionsOpen := model.QuestionsOpen
			wasModelsOpen := model.ModelsOpen
			wasJobsOpen := model.JobsOpen
			wasQueuesOpen := model.QueuesOpen
			wasSystemOpen := model.SystemOpen
			if !model.key(key) {
				return nil
			}
			if model.QuestionsOpen && (!wasQuestionsOpen || key == "refresh") {
				requestHistory()
			}
			if model.ModelsOpen && (!wasModelsOpen || key == "refresh") {
				requestModels()
			}
			if model.JobsOpen && (!wasJobsOpen || key == "refresh") {
				if key == "refresh" {
					model.JobLogsKey = ""
				}
				requestJobs()
			}
			if model.JobsOpen {
				requestJobLogs(key == "refresh")
			}
			if model.QueuesOpen && (!wasQueuesOpen || key == "refresh") {
				if key == "refresh" {
					model.QueueMessagesKey = ""
				}
				requestQueues()
			}
			if model.QueuesOpen {
				requestQueueMessages(key == "refresh")
			}
			if model.SystemOpen && (!wasSystemOpen || key == "refresh") {
				requestSystem()
			}
			textMode.Store(model.AnswerPrompt != nil || model.decisionWantsText() || model.AssistantWantsText())
			if request := model.takePendingAnswer(); request != nil {
				go func(request AnswerRequest) {
					summary, err := model.Answer(request)
					answers <- answerMsg{request: request, summary: summary, err: err}
				}(*request)
			}
			if request := model.takePendingDecision(); request != nil {
				go func(request DecisionRequest) {
					summary, err := model.Decide(request)
					decisions <- decisionMsg{request: request, summary: summary, err: err}
				}(*request)
			}
			if request := model.takePendingControl(); request != nil {
				go func(request ControlRequest) {
					summary, err := model.Control(request)
					controls <- controlMsg{request: request, summary: summary, err: err}
				}(*request)
			}
			// A history row is also a log selection: moving the details cursor
			// onto one shows that instance's telemetry, not the leaf's newest.
			if model.adoptHistoryLog() {
				model.Log, model.LogCursor, model.LogOffset = nil, 0, 0
			}
			if model.RemoveRequested {
				model.RemoveRequested = false
				request()
			}
			switch {
			case key == "refresh" && model.RemovePrompt == "":
				request()
			case model.SelectedKey() != wasKey:
				// Another job is another set of rows, so the log cursor and scroll
				// start over rather than pointing into a list that is gone. The
				// metrics belong to the old job's instance and are cleared too.
				model.LogCursor, model.LogOffset = 0, 0
				model.HistoryStat, model.HistoryStatInstance, model.HistoryStatPending = nil, "", false
			case model.LogName != wasLog:
				// A different collection is a different log of the same instance.
				model.Log = nil
			}
		case received := <-interrupt:
			if received != syscall.SIGWINCH {
				return nil
			}
		}
		if model.AnswerRequested {
			model.AnswerRequested = false
			request()
			if model.QuestionsOpen {
				requestHistory()
			}
		}
		if model.DecisionRequested {
			model.DecisionRequested = false
			request()
			if model.QuestionsOpen {
				requestHistory()
			}
		}
		if model.ControlRequested {
			model.ControlRequested = false
			request()
		}
		loader.sync(forces)
		beforeRenderKey := model.SelectedKey()
		draw()
		// Render reconciles the selection against the rows it just built; a
		// refresh that added or removed a row can therefore change the selected
		// key without a key event. Ask for what that selection needs.
		if model.SelectedKey() != beforeRenderKey {
			loader.sync(selectionForces{})
			draw()
		}
	}
}

// snapshotMsg is one completed registry read.
type snapshotMsg struct {
	rows      []Row
	readAt    time.Time
	failure   string
	questions []Question
}

// historyMsg is one completed on-demand question-history read.
type historyMsg struct {
	rows []Question
}

// modelsMsg is one completed models-in-use read.
type modelsMsg struct {
	rows    []ModelUsage
	failure string
}

// jobsMsg is one completed scheduled-jobs read.
type jobsMsg struct {
	view    render.ScheduledJobsView
	failure string
}

// queuesMsg is one completed queue-list read.
type queuesMsg struct {
	view    render.QueueListView
	failure string
}

// systemMsg is one completed server-limits read.
type systemMsg struct {
	view    render.ServerLimitsView
	failure string
}

// queueMessagesMsg is one completed queue-message read.
type queueMessagesMsg struct {
	queueID string
	view    render.QueueMessagesView
	failure string
}

// jobLogsMsg is one completed execution-log read.
type jobLogsMsg struct {
	jobID       string
	executionID string
	key         string
	logs        render.JobExecutionLogs
	failure     string
}

// pendingRecord is what a pane shows before it has ever held a record. It is not a
// placeholder for a read: a read leaves the previous text alone.
func pendingRecord() Record {
	return Record{Whole: []string{"reading…"}}
}

// defaultInterval is the registry refresh interval when none is given.
const defaultInterval = 15 * time.Second

// cpuPrimeDelay is how long after the first frame the second CPU reading is
// taken, so the gauge stops reporting "warming up" without holding up the paint.
const cpuPrimeDelay = 200 * time.Millisecond

// key applies one keystroke and reports whether the loop should continue.
func (m *Model) key(pressed string) bool {
	if m.AnswerPrompt != nil {
		return m.answerKey(pressed)
	}
	if m.DecisionPrompt != nil {
		return m.decisionPromptKey(pressed)
	}
	if m.RemovePrompt != "" {
		switch pressed {
		case "quit":
			return false
		case "yes":
			key, link := m.RemovePrompt, m.RemoveLink
			m.RemovePrompt, m.RemoveLink = "", ""
			if m.Remove == nil {
				m.RemoveNotice = "remove unavailable"
				break
			}
			if err := m.Remove(link, key); err != nil {
				m.RemoveNotice = "remove failed: " + err.Error()
				break
			}
			m.RemoveNotice = "removed " + link + "/" + key
			m.RemoveRequested = true
		case "no":
			m.RemovePrompt, m.RemoveLink = "", ""
			m.RemoveNotice = "remove cancelled"
		}
		return true
	}
	if m.Assistant != nil {
		return m.assistantKey(pressed)
	}
	if m.DecisionActions != nil {
		return m.decisionActionsKey(pressed)
	}
	// Ctrl-W, Ctrl-E, Ctrl-L, Ctrl-D, Ctrl-J, Ctrl-Q, Ctrl-A and Ctrl-S switch the
	// top-level tabs from anywhere outside a modal editor, including from a body
	// pane or the tab layer itself.
	switch pressed {
	case "ctrl-w":
		if m.activeTabIndex() != 0 {
			m.setActiveTab(0)
		}
		return true
	case "ctrl-e":
		if m.activeTabIndex() != 1 {
			m.setActiveTab(1)
		}
		return true
	case "ctrl-l":
		if m.activeTabIndex() != 2 {
			m.setActiveTab(2)
		}
		return true
	case "ctrl-d":
		if m.activeTabIndex() != 3 {
			m.setActiveTab(3)
		}
		return true
	case "ctrl-j":
		if m.activeTabIndex() != 4 {
			m.setActiveTab(4)
		}
		return true
	case "ctrl-q":
		if m.activeTabIndex() != 5 {
			m.setActiveTab(5)
		}
		return true
	case "ctrl-a":
		if m.activeTabIndex() != 6 {
			m.setActiveTab(6)
		}
		return true
	case "ctrl-s":
		if m.activeTabIndex() != 7 {
			m.setActiveTab(7)
		}
		return true
	}
	if m.Focus == FocusTabs {
		switch pressed {
		case "left":
			m.selectTab(-1)
			return true
		case "right":
			m.selectTab(1)
			return true
		case "tab":
			switch {
			case m.QuestionsOpen:
				m.setQuestionFocus(FocusQuestionList)
			case m.LeasesOpen:
				m.setLeaseFocus(FocusLeaseList)
			case m.DependenciesOpen:
				m.setDependencyFocus(FocusDependencyList)
			case m.JobsOpen:
				m.setJobFocus(FocusJobList)
			case m.QueuesOpen:
				m.setQueueFocus(FocusQueueList)
			case m.ModelsOpen:
				m.setModelFocus(FocusModels)
			case m.SystemOpen:
				m.setFocus(FocusSystem)
			default:
				m.setFocus(FocusJobs)
			}
			return true
		case "back-tab":
			switch {
			case m.QuestionsOpen:
				m.setQuestionFocus(FocusQuestionDetail)
			case m.LeasesOpen:
				m.setLeaseFocus(FocusLeaseWait)
			case m.DependenciesOpen:
				m.setDependencyFocus(FocusDependencyIssues)
			case m.JobsOpen:
				m.setJobFocus(FocusJobStderr)
			case m.QueuesOpen:
				m.setQueueFocus(FocusQueueMessage)
			case m.ModelsOpen:
				m.setModelFocus(FocusModelAlternatives)
			case m.SystemOpen:
				m.setFocus(FocusSystem)
			default:
				m.setFocus(FocusSelection)
			}
			return true
		case "quit":
			return false
		case "escape":
			if m.QuestionsOpen || m.LeasesOpen || m.DependenciesOpen || m.JobsOpen || m.QueuesOpen || m.ModelsOpen || m.SystemOpen {
				m.setActiveTab(0)
			}
			return true
		case "escalations":
			if m.QuestionsOpen {
				m.setActiveTab(0)
			} else {
				m.setActiveTab(1)
			}
			return true
		}
		if m.QuestionsOpen || m.LeasesOpen || m.DependenciesOpen || m.JobsOpen || m.QueuesOpen || m.ModelsOpen || m.SystemOpen {
			return true
		}
	}
	if m.QuestionsOpen {
		return m.questionsKey(pressed)
	}
	if m.LeasesOpen {
		return m.leasesKey(pressed)
	}
	if m.DependenciesOpen {
		return m.dependenciesKey(pressed)
	}
	if m.JobsOpen {
		return m.jobsKey(pressed)
	}
	if m.QueuesOpen {
		return m.queuesKey(pressed)
	}
	if m.ModelsOpen {
		return m.modelsKey(pressed)
	}
	if m.SystemOpen {
		return m.systemKey(pressed)
	}
	if pressed == "escalations" {
		m.toggleQuestions()
		return true
	}
	if m.RemoveNotice != "" && pressed != "refresh" {
		m.RemoveNotice = ""
	}
	if m.AnswerNotice != "" && pressed != "refresh" {
		m.AnswerNotice = ""
	}
	if m.DecisionNotice != "" && pressed != "refresh" {
		m.DecisionNotice = ""
	}
	if m.ControlNotice != "" && pressed != "refresh" {
		m.ControlNotice = ""
	}
	before := m.selectionIdentity()
	// Follow's cancel rule is "moved off the line", not "is not on the line": a
	// cursor that was already away from the newest line has not moved off it, and
	// pressing f there must not cancel the mode the same keystroke just set.
	wasDetailNewest := m.Focus == FocusDetails && m.detailAtNewest()
	wasLogNewest := m.Focus == FocusLogs && m.logAtNewest()
	switch pressed {
	case "quit":
		return false
	case "refresh":
	case "remove", "resume":
		// Lowercase r is resume on an open paused row and remove on a completed
		// row; the two states are mutually exclusive.
		switch {
		case m.CanResume():
			m.prepareControl("resume")
		case pressed == "remove" && m.CanRemove():
			if row, ok := m.selectedRow(); ok {
				m.RemovePrompt = row.Key
				m.RemoveLink = row.CompletedLink()
			}
		case m.Focus == FocusJobs:
			if row, ok := m.selectedRow(); ok {
				m.ControlNotice = controlRefusal("resume", row)
			}
		}
	case "pause":
		m.prepareControl("pause")
	case "answer":
		if row, ok := m.selectedRow(); ok && m.CanAnswer() && row.Escalation != nil {
			m.AnswerPrompt = &AnswerPrompt{
				Ticket: row.Escalation.Ticket, CorrelationID: row.Escalation.CorrelationID,
				Question: row.Escalation.Question,
			}
		}
	case "text":
		if m.Focus == FocusJobs && m.Graphic {
			m.Graphic = false
			m.SelectionCursor, m.SelectionOffset = 0, 0
		}
	case "graphic":
		if m.Focus == FocusJobs && !m.Graphic {
			m.Graphic = true
			m.SelectionCursor, m.SelectionOffset = 0, 0
		}
	case "tab", "focus":
		m.setFocus((m.Focus + 1) % 5)
	case "back-tab":
		m.setFocus((m.Focus + 4) % 5)
	case "enter":
		if m.Focus == FocusJobs {
			m.openQuestionsForSelectedJob()
		}
	case "up":
		switch m.Focus {
		case FocusTabs:
		case FocusDetails:
			m.moveDetailCursor(-1)
		case FocusLogs:
			m.moveLogCursor(-1)
		case FocusSelection:
			m.moveSelection(-1)
		default:
			m.moveJobSelection(-1)
		}
	case "down":
		switch m.Focus {
		case FocusTabs:
		case FocusDetails:
			m.moveDetailCursor(1)
		case FocusLogs:
			m.moveLogCursor(1)
		case FocusSelection:
			m.moveSelection(1)
		default:
			m.moveJobSelection(1)
		}
	case "page-up":
		switch m.Focus {
		case FocusTabs:
		case FocusDetails:
			m.moveDetailPage(-1)
		case FocusLogs:
			m.moveLogCursor(-m.logBody)
		case FocusSelection:
			m.moveSelection(-m.selectionPage())
		default:
			m.moveJobSelection(-10)
		}
	case "page-down":
		switch m.Focus {
		case FocusTabs:
		case FocusDetails:
			m.moveDetailPage(1)
		case FocusLogs:
			m.moveLogCursor(m.logBody)
		case FocusSelection:
			m.moveSelection(m.selectionPage())
		default:
			m.moveJobSelection(10)
		}
	case "left", "right":
		delta := 1
		if pressed == "left" {
			delta = -1
		}
		switch {
		case m.Focus == FocusDetails && m.detailIsStrip():
			// The collection strip row is where the arrows run
			// along the collections, because that is the list to choose from.
			m.moveLogChoice(delta)
		case m.Focus == FocusDetails:
			// A history row that names MCP servers exposes them as nodes: the row
			// itself is the instance, and the arrows walk to each server, whose
			// detail the log pane then shows.
			m.moveHistoryMCP(delta)
		case m.Focus == FocusLogs:
			// The strip is what the log pane is showing, so the arrows run along
			// it here too: a reader who is reading logs should not have to leave
			// the pane to choose another one.
			m.moveLogChoice(delta)
		}
	case "follow":
		// Follow is the records and log panes' own mode, and it is offered only on
		// the newest line. The mode exists to keep the cursor where new lines
		// arrive; asked for anywhere else it could only do nothing or move a reader
		// who did not ask to move, and both read as a broken key. The legend names
		// it in the same place, so the key is never offered where it would not work.
		switch m.Focus {
		case FocusDetails:
			if m.detailAtNewest() {
				m.FollowDetails = !m.FollowDetails
			}
		case FocusLogs:
			if m.logOffersFollow() {
				m.FollowLogs = !m.FollowLogs
				if m.FollowLogs {
					// The newest row of a history log sits below its identity
					// banner, so asking from the banner has to take it; there is no
					// activity line at the cursor to stay on.
					m.moveLogCursor(m.logNewestCursor() - m.LogCursor)
				}
			}
		}
	case "home":
		switch m.Focus {
		case FocusTabs:
		case FocusDetails:
			// Home starts the record; the collection strip is reached by scrolling to it.
			m.setDetailCursor(0)
		case FocusLogs:
			m.setLogCursor(0)
		case FocusSelection:
			m.setSelectionCursor(0)
		default:
			m.setJobSelectionEdge(false)
		}
	case "end":
		switch m.Focus {
		case FocusTabs:
		case FocusDetails:
			m.setDetailCursor(m.detailLines - 1)
		case FocusLogs:
			m.setLogCursor(len(m.Log) - 1)
		case FocusSelection:
			m.setSelectionCursor(m.selectionLines - 1)
		default:
			m.setJobSelectionEdge(true)
		}
	}
	// Moving the cursor off the newest line cancels follow: the reader asked to
	// stay where they were, and a pane that dragged them forward afterwards would
	// undo the move they just made. Only a move that leaves the line cancels it —
	// a cursor that was already elsewhere has not moved off it. A key that cannot
	// move a line cursor leaves the mode alone, including the `f` that set it.
	if movesCursor(pressed) {
		if wasDetailNewest && m.FollowDetails && !m.detailAtNewest() {
			m.FollowDetails = false
		}
		if wasLogNewest && m.FollowLogs && !m.logAtNewest() {
			m.FollowLogs = false
		}
	}
	// A new centre selection is new detail text; start it at the top rather
	// than keeping a scroll position from a different line.
	if m.selectionIdentity() != before {
		m.SelectionCursor, m.SelectionOffset = 0, 0
	}
	return true
}

// answerKey edits and submits the one-line answer. The question and
// correlation were captured when the prompt opened; the answer cannot drift to
// another escalation while the operator types.
func (m *Model) answerKey(pressed string) bool {
	prompt := m.AnswerPrompt
	switch {
	case pressed == "quit":
		return false
	case pressed == "escape":
		m.AnswerPrompt = nil
		m.AnswerNotice = "answer cancelled"
	case pressed == "enter":
		answer := strings.TrimSpace(prompt.Text)
		if answer == "" {
			m.AnswerNotice = "answer is empty"
			return true
		}
		if m.Answer == nil {
			m.AnswerNotice = "answer unavailable"
			return true
		}
		m.AnswerPrompt = nil
		m.pendingAnswer = &AnswerRequest{
			Ticket: prompt.Ticket, CorrelationID: prompt.CorrelationID,
			Question: prompt.Question, Answer: answer,
		}
		m.AnswerNotice = "answering…"
	case pressed == "backspace":
		runes := []rune(prompt.Text)
		if len(runes) > 0 {
			prompt.Text = string(runes[:len(runes)-1])
		}
	case strings.HasPrefix(pressed, "text:"):
		prompt.Text += strings.TrimPrefix(pressed, "text:")
	}
	return true
}

// takePendingAnswer returns the request Enter captured and clears it, so the
// runner launches exactly one call. The board performs the call off the event
// loop; a slow Eland never blocks navigation or a redraw.
func (m *Model) takePendingAnswer() *AnswerRequest {
	request := m.pendingAnswer
	m.pendingAnswer = nil
	return request
}

// answerMsg is one completed answer call.
type answerMsg struct {
	request AnswerRequest
	summary string
	err     error
}

// applyAnswer paints the outcome. A refusal reopens the prompt with the text
// that was submitted, so the operator can correct it rather than retype it.
func (m *Model) applyAnswer(result answerMsg) {
	if result.err != nil {
		m.AnswerNotice = "answer failed: " + result.err.Error()
		m.AnswerPrompt = &AnswerPrompt{
			Ticket: result.request.Ticket, CorrelationID: result.request.CorrelationID,
			Question: result.request.Question, Text: result.request.Answer,
		}
		return
	}
	m.AnswerNotice = result.summary
	if m.AnswerNotice == "" {
		m.AnswerNotice = "answered ticket " + fmt.Sprint(result.request.Ticket)
	}
	m.AnswerRequested = true
}

// movesCursor reports whether a key can move the pane's line cursor.
func movesCursor(pressed string) bool {
	switch pressed {
	case "up", "down", "page-up", "page-down", "home", "end":
		return true
	}
	return false
}

// readKeys decodes the escape sequences this view understands. Anything else is
// ignored rather than guessed at.
func readKeys(input io.Reader, output chan<- string) {
	readKeysWithText(input, output, nil)
}

// readKeysWithText is readKeys with an optional text mode. While text mode is
// set every printable rune is delivered as text, so an answer can contain the
// letters that are otherwise bindings. Enter, Backspace, Escape and Ctrl+C keep
// their meaning.
func readKeysWithText(input io.Reader, output chan<- string, textMode *atomic.Bool) {
	defer close(output)
	reader := bufio.NewReader(input)
	state := 0
	text := func() bool { return textMode != nil && textMode.Load() }
	var pending rune
	hasPending := false
	var mouseSequence strings.Builder
	mouseBytes, mouseButton := 0, 0
	wheel := func(button int) {
		if button < 64 {
			return
		}
		switch (button - 64) & 3 {
		case 0:
			output <- "up"
		case 1:
			output <- "down"
		case 2:
			output <- "left"
		case 3:
			output <- "right"
		}
	}
	for {
		var character rune
		if hasPending {
			character, hasPending = pending, false
		} else {
			var err error
			character, _, err = reader.ReadRune()
			if err != nil {
				return
			}
		}
		switch state {
		case 1: // saw ESC
			if character == '[' {
				state = 2
			} else {
				state = 0
				output <- "escape"
				pending, hasPending = character, true
			}
			continue
		case 2: // saw ESC [
			state = 0
			switch character {
			case 'A':
				output <- "up"
			case 'B':
				output <- "down"
			case 'C':
				output <- "right"
			case 'D':
				output <- "left"
			case 'H':
				output <- "home"
			case 'F':
				output <- "end"
			case 'Z':
				output <- "back-tab"
			case '1':
				state = 5
			case '5':
				state = 3
			case '4':
				state = 6
			case '6':
				state = 4
			case '<':
				state = 7
				mouseSequence.Reset()
			case 'M':
				state = 8
				mouseBytes = 0
				mouseButton = 0
			}
			continue
		case 3, 4, 5, 6: // saw ESC [ 1 / 5 / 4 / 6
			if character == '~' {
				switch state {
				case 3:
					output <- "page-up"
				case 4:
					output <- "page-down"
				case 5:
					output <- "home"
				case 6:
					output <- "end"
				}
			}
			state = 0
			continue
		case 7: // saw ESC [ <, the SGR mouse button report
			if character == 'M' || character == 'm' {
				if parts := strings.Split(mouseSequence.String(), ";"); len(parts) >= 1 {
					if button, err := strconv.Atoi(parts[0]); err == nil {
						wheel(button)
					}
				}
				state = 0
			} else if character == ';' || (character >= '0' && character <= '9') {
				mouseSequence.WriteRune(character)
			} else {
				state = 0
			}
			continue
		case 8: // saw ESC [ M, the X10 mouse button report
			if mouseBytes == 0 {
				mouseButton = int(character) - 32
				if mouseButton >= 64 && mouseButton <= 67 {
					wheel(mouseButton)
				}
			}
			mouseBytes++
			if mouseBytes >= 3 {
				state = 0
			}
			continue
		}
		if text() {
			switch character {
			case 0x03: // Ctrl+C
				output <- "quit"
			case 0x1b:
				state = 1
			case '\r', '\n':
				output <- "enter"
			case 0x7f, 0x08:
				output <- "backspace"
			default:
				if character >= 0x20 {
					output <- "text:" + string(character)
				}
			}
			continue
		}
		switch character {
		case 0x1b:
			if reader.Buffered() == 0 {
				output <- "escape"
			} else {
				state = 1
			}
		case '\r':
			output <- "enter"
		case 0x0a: // Ctrl-J
			output <- "ctrl-j"
		case 0x11: // Ctrl-Q
			output <- "ctrl-q"
		case 'q', 'Q':
			output <- "quit"
		case 'k':
			output <- "up"
		case 'j':
			output <- "down"
		case 'r':
			output <- "remove"
		case 'p':
			output <- "pause"
		case 'R':
			output <- "refresh"
		case 'a':
			output <- "answer"
		case 'A':
			output <- "assistant"
		case 'o', 'O':
			output <- "actions"
		case 'e', 'E':
			output <- "escalations"
		case 't', 'T':
			output <- "text"
		case 'g', 'G':
			output <- "graphic"
		case 0x01: // Ctrl-A
			output <- "ctrl-a"
		case 0x13: // Ctrl-S
			output <- "ctrl-s"
		case 0x17: // Ctrl-W
			output <- "ctrl-w"
		case 0x05: // Ctrl-E
			output <- "ctrl-e"
		case 0x0c: // Ctrl-L
			output <- "ctrl-l"
		case 0x04: // Ctrl-D
			output <- "ctrl-d"
		case 'y', 'Y':
			output <- "yes"
		case 'n', 'N':
			output <- "no"
		case '\t':
			output <- "tab"
		case 'f', 'F':
			output <- "follow"
		}
	}
}
