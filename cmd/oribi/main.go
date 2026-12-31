// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

// Command oribi is the human interface to an Eland MCP server.
//
// Oribi reads no Sassaby registry or storage tree files: it binds to the Eland
// instance named by --eland at startup, fetches Eland's JSON schemas as the
// structured-content source of truth, and renders the fleet views Eland serves.
// When Eland is unavailable it shows a degraded state and retries on the next
// poll instead of presenting an empty fleet.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ayode-institute/oribi/internal/action"
	"github.com/ayode-institute/oribi/internal/answer"
	"github.com/ayode-institute/oribi/internal/assistant"
	"github.com/ayode-institute/oribi/internal/config"
	"github.com/ayode-institute/oribi/internal/control"
	"github.com/ayode-institute/oribi/internal/elandview"
	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/render"
	"github.com/ayode-institute/oribi/internal/tui"
)

var version = "devel"

const (
	exitOK            = 0
	exitError         = 1
	exitUsage         = 2
	exitStalled       = 3
	exitDead          = 4
	exitUnmeasured    = 5
	exitIndeterminate = 2
	defaultEland      = "http://127.0.0.1:18090/mcp"
)

func main() {
	if len(os.Args) < 2 {
		usage(os.Stderr)
		os.Exit(exitUsage)
	}
	if strings.HasPrefix(os.Args[1], "-") {
		os.Args = append([]string{os.Args[0], "live"}, os.Args[1:]...)
	}
	var err error
	switch os.Args[1] {
	case "live":
		err = liveCommand(os.Args[2:])
	case "show":
		err = showCommand(os.Args[2:])
	case "check":
		err = checkCommand(os.Args[2:])
	case "agents":
		err = agentsCommand(os.Args[2:])
	case "runs":
		err = runsCommand(os.Args[2:])
	case "interventions":
		err = interventionsCommand(os.Args[2:])
	case "questions":
		err = questionsCommand(os.Args[2:])
	case "answer":
		err = answerCommand(os.Args[2:])
	case "version":
		fmt.Printf("oribi %s\n", version)
	case "help", "-h", "--help":
		usage(os.Stdout)
	default:
		fmt.Fprintf(os.Stderr, "oribi: unknown command %q\n\n", os.Args[1])
		usage(os.Stderr)
		os.Exit(exitUsage)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "oribi: %v\n", err)
		os.Exit(exitError)
	}
}

func usage(w *os.File) {
	fmt.Fprint(w, `oribi — human interface to an Eland MCP server

Oribi binds to one Eland instance at startup with --eland. All registry,
storage-tree and verification data is owned by Eland; Oribi reads no Sassaby
files directly and verifies nothing locally (use "eland verify").

Usage:
  oribi live    --eland URL [--mode console|tui] [--json]
                                                       what is running now
                                                       tui: [--interval 5s] [--no-color] [--eland URL] [--config PATH]
  oribi show    --eland URL --issue OWNER/REPO#N [--json]
                                                       one issue's leaf view
  oribi check   --eland URL --issue OWNER/REPO#N      the liveness decision
  oribi agents  --eland URL [--agent NAME] [--json]   the instance index
  oribi runs    --eland URL [--run ID] [--json]       the run index
  oribi interventions --eland URL --issue OWNER/REPO#N [--limit N] [--json]
  oribi questions --eland URL [--json]                escalations, questions and responses
  oribi answer  --eland URL (--ticket N | --issue OWNER/REPO#N)
                [--decision answer|revise|repair|disposition]
                [--answer TEXT] [--outcome OUTCOME] [--authorized-by ACTOR]
                [--reason TEXT] [--decided-at RFC3339] [--json]
  oribi version

Exit codes:
  0  success, or verdict working
  1  error
  2  usage error
  3  verdict stalled
  4  verdict dead
  5  verdict unmeasured
`)
}

func stamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func elandFlag(flags *flag.FlagSet) *string {
	return flags.String("eland", defaultEland, "Eland MCP endpoint (loopback only)")
}

func noArgs(flags *flag.FlagSet) error {
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return nil
}

func openClient(endpoint string) (*elandview.Client, error) {
	client, err := elandview.New(endpoint)
	if err != nil {
		return nil, err
	}
	if err := client.EnsureSchemas(context.Background()); err != nil {
		return nil, fmt.Errorf("eland unavailable: %w", err)
	}
	return client, nil
}

// viewState is the last successful Eland fleet payload plus the row/issue
// lookup used by the TUI selection callbacks.
type viewState struct {
	mu        sync.RWMutex
	document  render.Live
	rows      []tui.Row
	questions []render.Question
	instances map[string]render.Instance
	lastRows  []tui.Row
	readAt    time.Time
}

func (s *viewState) update(payload elandview.LivePayload) {
	s.mu.Lock()
	defer s.mu.Unlock()
	attachLeases(&payload)
	attachDependencies(&payload)
	s.document = payload.Document
	s.rows = payload.Rows
	s.questions = payload.Questions
	s.lastRows = payload.Rows
	if parsed, err := time.Parse(time.RFC3339Nano, payload.Document.ReadAt); err == nil {
		s.readAt = parsed.UTC()
	}
	s.instances = map[string]render.Instance{}
	for _, instance := range payload.Document.Instances {
		s.instances[instance.Key] = instance
	}
}

// attachDependencies carries each live row's recorded external dependency wait
// from Eland's live-view document onto the row the TUI draws. The writer's
// workflow suspension is authoritative; a queue suspension is the fallback for
// a row that has not yet published a workflow snapshot.
func attachDependencies(payload *elandview.LivePayload) {
	dependencies := map[string]tui.DependencyWait{}
	for _, instance := range payload.Document.Instances {
		if dependency := instanceDependency(instance); dependency != nil {
			dependencies[instance.Key] = *dependency
		}
	}
	for index := range payload.Rows {
		if dependency, ok := dependencies[payload.Rows[index].Key]; ok {
			copy := dependency
			payload.Rows[index].Dependency = &copy
		} else {
			payload.Rows[index].Dependency = nil
		}
	}
}

func instanceDependency(instance render.Instance) *tui.DependencyWait {
	// Eland's canonical current workflow is the only authority for a dependency
	// wait. Queue and attempt records are already resolved into it; reading them
	// again here would recreate the precedence bug the canonical model removes.
	if instance.Workflow != nil && instance.Workflow.Suspension != nil &&
		instance.Workflow.Suspension.Reason == records.ReasonDependency &&
		instance.Workflow.Suspension.Dependency != nil {
		dependency := instance.Workflow.Suspension.Dependency
		return &tui.DependencyWait{DependsOn: dependency.DependsOn, WakeWhen: dependency.WakeWhen}
	}
	return nil
}

// attachLeases carries each live row's held and waiting lease keys from
// Eland's live-view document onto the row the TUI draws. Held keys come from a
// recorded held lease; waiting keys come from a recorded pending lease. Other
// states contribute nothing: a none state is not a lease held or waited on.
func attachLeases(payload *elandview.LivePayload) {
	held := map[string][]string{}
	heldAcquiredAt := map[string]string{}
	waiting := map[string][]string{}
	waitingSince := map[string]string{}
	ahead := map[string]int{}
	for _, instance := range payload.Document.Instances {
		if instance.Lease == nil {
			continue
		}
		switch instance.Lease.State {
		case records.LeaseHeld:
			keys := sortedLeaseKeys(instance.Lease.Keys)
			if len(keys) == 0 {
				if id := strings.TrimSpace(instance.Lease.LeaseID); id != "" {
					keys = []string{id}
				}
			}
			if len(keys) > 0 {
				held[instance.Key] = keys
				heldAcquiredAt[instance.Key] = strings.TrimSpace(instance.Lease.AcquiredAt)
			}
		case records.LeasePending:
			var raw []string
			if instance.Lease.Pending != nil {
				raw = append(raw, instance.Lease.Pending.Keys...)
				if len(raw) == 0 {
					for _, blocker := range instance.Lease.Pending.Blockers {
						raw = append(raw, blocker.Resource)
					}
				}
			}
			if keys := sortedLeaseKeys(raw); len(keys) > 0 {
				waiting[instance.Key] = keys
				waitingSince[instance.Key] = instanceWaitingSince(instance)
			}
			if recorded := instanceWaitersAhead(instance); recorded != nil {
				ahead[instance.Key] = *recorded
			}
		}
	}
	for index := range payload.Rows {
		key := payload.Rows[index].Key
		payload.Rows[index].HeldLeases = copyLeaseKeys(held[key])
		payload.Rows[index].HeldLeaseAcquiredAt = heldAcquiredAt[key]
		payload.Rows[index].WaitingLeases = copyLeaseKeys(waiting[key])
		payload.Rows[index].WaitingLeaseSince = waitingSince[key]
		if recorded, ok := ahead[key]; ok {
			value := recorded
			payload.Rows[index].WaitersAhead = &value
		} else {
			payload.Rows[index].WaitersAhead = nil
		}
	}
}

// instanceWaitingSince returns the writer-recorded instant the pending lease
// request began waiting. It reads the pending lease snapshot first, then the
// canonical workflow's lease suspension when the snapshot carried no instant.
func instanceWaitingSince(instance render.Instance) string {
	if instance.Lease != nil && instance.Lease.Pending != nil {
		if since := strings.TrimSpace(instance.Lease.Pending.Since); since != "" {
			return since
		}
	}
	if instance.Workflow != nil && instance.Workflow.Suspension != nil &&
		instance.Workflow.Suspension.Reason == records.ReasonLease {
		return strings.TrimSpace(instance.Workflow.Suspension.Since)
	}
	return ""
}

// instanceWaitersAhead returns the writer-recorded FIFO waiters-ahead count for
// the pending lease request. It reads the same fields Eland carries: the
// pending lease snapshot first, then the workflow's lease suspension. A pending
// request with no recorded queue ticket returns nil rather than inventing 0.
func instanceWaitersAhead(instance render.Instance) *int {
	if instance.Lease != nil && instance.Lease.Pending != nil {
		pending := instance.Lease.Pending
		hasQueue := pending.TicketID != "" || pending.Position > 0 || pending.WaitersAhead > 0 ||
			pending.TicketExpiresAt != "" || len(pending.Tickets) > 0
		if hasQueue {
			ahead := pending.WaitersAhead
			if pending.TicketID == "" && len(pending.Tickets) > 0 {
				ahead = pending.Tickets[0].WaitersAhead
			}
			return &ahead
		}
	}
	if instance.Workflow != nil && instance.Workflow.Suspension != nil && instance.Workflow.Suspension.Lease != nil {
		lease := instance.Workflow.Suspension.Lease
		hasQueue := lease.TicketID != "" || lease.Position > 0 || lease.WaitersAhead > 0 || lease.TicketExpiresAt != ""
		if hasQueue {
			ahead := lease.WaitersAhead
			return &ahead
		}
	}
	return nil
}

func sortedLeaseKeys(values []string) []string {
	seen := map[string]bool{}
	keys := make([]string, 0, len(values))
	for _, raw := range values {
		key := strings.TrimSpace(raw)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func copyLeaseKeys(keys []string) []string {
	if len(keys) == 0 {
		return nil
	}
	return append([]string(nil), keys...)
}

func (s *viewState) issue(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.instances[key].Issue
}

func (s *viewState) questionRows() []tui.Question {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]tui.Question(nil), s.questions...)
}

func (s *viewState) previousRows() []tui.Row {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]tui.Row(nil), s.lastRows...)
}

func (s *viewState) previousReadAt() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readAt
}

func liveCommand(args []string) error {
	flags := flag.NewFlagSet("live", flag.ExitOnError)
	endpoint := elandFlag(flags)
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	mode := flags.String("mode", "console", "output mode: console or tui")
	interval := flags.Duration("interval", 5*time.Second, "tui: Eland poll interval")
	noColour := flags.Bool("no-color", false, "tui: disable terminal colour")
	printFrame := flags.Bool("print-frame", false, "tui: print one frame at 160x30 and exit")
	configPath := flags.String("config", "", "tui: Oribi configuration file (default: $XDG_CONFIG_HOME/oribi/config.json)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	switch *mode {
	case "console", "tui":
	default:
		return fmt.Errorf("unknown --mode %q: use console or tui", *mode)
	}
	if *mode == "tui" {
		if *jsonFlag {
			return errors.New("--json is a console option")
		}
		client, err := elandview.New(*endpoint)
		if err != nil {
			return err
		}
		settings, err := config.Resolve(*configPath)
		if err != nil {
			return err
		}
		if *printFrame {
			return printOneFrame(client, *noColour, settings.Filesystems)
		}
		return runTUI(client, *interval, *noColour, settings.Filesystems)
	}
	client, err := openClient(*endpoint)
	if err != nil {
		return err
	}
	payload, err := client.Live(context.Background())
	if err != nil {
		return err
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, payload.Document)
	}
	render.WriteLive(os.Stdout, payload.Document)
	return nil
}

func attachCallbacks(client *elandview.Client, model *tui.Model, state *viewState) {
	model.Analyse = func(ctx context.Context, key string) []tui.AnalysisLine {
		lines, err := client.Analysis(ctx, key, state.issue(key))
		if err != nil {
			return []tui.AnalysisLine{{Text: "analysis unavailable (eland): " + err.Error(), Adverse: true}}
		}
		return lines
	}
	model.GraphFor = func(ctx context.Context, key string, width int, now time.Time) []tui.AnalysisLine {
		lines, err := client.Graph(ctx, key, state.issue(key), width)
		if err != nil {
			return []tui.AnalysisLine{{Text: "graph unavailable (eland): " + err.Error(), Adverse: true}}
		}
		return lines
	}
	model.MCPFor = func(ctx context.Context, key, step string) []string {
		servers, err := client.MCPServers(ctx, key, state.issue(key), step)
		if err != nil {
			return nil
		}
		return servers
	}
}

func printOneFrame(client *elandview.Client, noColour bool, filesystemPaths []string) error {
	state := &viewState{}
	model := &tui.Model{Root: client.Endpoint(), FilesystemPaths: filesystemPaths}
	attachCallbacks(client, model, state)
	if err := client.EnsureSchemas(context.Background()); err != nil {
		model.Err = "eland unavailable: " + err.Error()
	} else if payload, err := client.Live(context.Background()); err != nil {
		model.Err = "eland unavailable: " + err.Error()
	} else {
		state.update(payload)
		model.Rows, model.ReadAt = payload.Rows, state.previousReadAt()
		if model.ReadAt.IsZero() {
			model.ReadAt = time.Now().UTC()
		}
		model.Questions = payload.Questions
		if len(payload.Rows) > 0 {
			key := payload.Rows[0].Key
			analysis, analysisErr := client.Analysis(context.Background(), key, state.issue(key))
			if analysisErr != nil {
				analysis = []tui.AnalysisLine{{Text: "analysis unavailable (eland): " + analysisErr.Error(), Adverse: true}}
			}
			model.SetAnalysis(key, analysis)
			record, recordErr := client.Record(context.Background(), key, state.issue(key))
			if recordErr == nil {
				model.Records = record
				model.LogNames = record.Collections
				if len(model.LogNames) > 0 {
					model.LogName = model.LogNames[0]
					lines, logErr := client.Log(context.Background(), key, state.issue(key), model.LogName)
					if logErr == nil {
						model.Log = lines
					}
				}
			}
		}
	}
	fmt.Println(model.Frame(160, 30, !noColour))
	return nil
}

func runTUI(client *elandview.Client, interval time.Duration, noColour bool, filesystemPaths []string) error {
	ctx := context.Background()
	state := &viewState{}
	model := &tui.Model{Root: client.Endpoint(), FilesystemPaths: filesystemPaths}
	attachCallbacks(client, model, state)
	assistantClient, err := assistant.NewManager(client.Endpoint())
	if err != nil {
		return err
	}
	model.AssistantPort = assistantClient
	defer assistantClient.Close()
	answerClient, err := answer.New(client.Endpoint())
	if err != nil {
		return err
	}
	model.Answer = func(request tui.AnswerRequest) (string, error) {
		result, err := answerClient.Answer(ctx, answer.Request{
			Ticket: request.Ticket, Decision: "answer", Answer: request.Answer,
			CorrelationID: request.CorrelationID,
		})
		if err != nil {
			return "", err
		}
		return result.Summary, nil
	}
	actionClient, err := action.New(client.Endpoint())
	if err != nil {
		return err
	}
	actor := "human:" + os.Getenv("USER")
	if strings.TrimSpace(os.Getenv("USER")) == "" {
		actor = "human:operator"
	}
	model.Actor = actor
	model.Decide = func(request tui.DecisionRequest) (string, error) {
		result, err := actionClient.Decide(ctx, action.Request{
			Ticket: request.Ticket, Action: request.Action,
			AuthorizedBy: request.AuthorizedBy, Reason: request.Reason,
			Outcome: request.Outcome, Instructions: request.Instructions,
		})
		if err != nil {
			return "", err
		}
		return result.Summary, nil
	}
	controlClient, err := control.New(client.Endpoint())
	if err != nil {
		return err
	}
	model.Control = func(request tui.ControlRequest) (string, error) {
		target := control.Request{LiveKey: request.LiveKey, Instance: request.Instance}
		var result control.Result
		var err error
		if request.Action == "pause" {
			result, err = controlClient.Pause(ctx, target)
		} else {
			result, err = controlClient.Resume(ctx, target)
		}
		if err != nil {
			return "", err
		}
		return result.Summary, nil
	}
	model.Remove = func(link, key string) error {
		return client.RemoveTerminalLink(ctx, link, key)
	}
	refresh := func() ([]tui.Row, time.Time, string) {
		payload, err := client.Live(ctx)
		if err != nil {
			return state.previousRows(), state.previousReadAt(), "eland unavailable: " + err.Error()
		}
		state.update(payload)
		readAt := state.previousReadAt()
		if readAt.IsZero() {
			readAt = time.Now().UTC()
		}
		return payload.Rows, readAt, ""
	}
	details := func(ctx context.Context, key string) tui.Record {
		record, err := client.Record(ctx, key, state.issue(key))
		if err != nil {
			return tui.Record{Whole: []string{"record unavailable (eland): " + err.Error()}}
		}
		return record
	}
	logs := func(ctx context.Context, key, collection string) []string {
		lines, err := client.Log(ctx, key, state.issue(key), collection)
		if err != nil {
			return []string{"log unavailable (eland): " + err.Error()}
		}
		return lines
	}
	stats := func(ctx context.Context, key, instance string) tui.HistoryStat {
		stat, err := client.HistoryStat(ctx, key, state.issue(key), instance)
		if err != nil {
			return tui.HistoryStat{Err: err.Error()}
		}
		return stat
	}
	journal := func(ctx context.Context, key, instance, callID string) []string {
		lines, err := client.JournalEntry(ctx, key, state.issue(key), instance, callID)
		if err != nil {
			return []string{"journal unavailable (eland): " + err.Error()}
		}
		return lines
	}
	questions := func() []tui.Question { return state.questionRows() }
	questionHistory := func() []tui.Question {
		rows, err := client.QuestionHistory(ctx)
		if err != nil {
			return nil
		}
		return rows
	}
	models := func() ([]tui.ModelUsage, error) {
		return client.Models(ctx)
	}
	model.JobsFetch = func() (render.ScheduledJobsView, error) {
		view, err := client.ScheduledJobs(ctx, "", 200, 0)
		if err != nil {
			return view, err
		}
		all := view
		for view.HasMore && len(all.Executions) < 2000 {
			next, nextErr := client.ScheduledJobs(ctx, "", 200, view.Offset+view.Limit)
			if nextErr != nil {
				return all, nextErr
			}
			if len(next.Executions) == 0 {
				break
			}
			all.Executions = append(all.Executions, next.Executions...)
			all.Total, all.HasMore, all.Offset, all.Limit = next.Total, next.HasMore, next.Offset, next.Limit
			view = next
		}
		return all, nil
	}
	model.JobLogsFetch = func(ctx context.Context, jobID, executionID string) (render.JobExecutionLogs, error) {
		return client.ScheduledJobLogs(ctx, jobID, executionID)
	}
	model.QueuesFetch = func() (render.QueueListView, error) {
		return client.Queues(ctx)
	}
	model.QueueMessagesFetch = func(ctx context.Context, queueID string) (render.QueueMessagesView, error) {
		return client.QueueMessages(ctx, queueID)
	}
	model.SystemFetch = func() (render.ServerLimitsView, error) {
		return client.ServerLimits(ctx)
	}
	return tui.Run(model, refresh, details, logs, stats, journal, questions, questionHistory, models, interval, noColour)
}

func showCommand(args []string) error {
	flags := flag.NewFlagSet("show", flag.ExitOnError)
	endpoint := elandFlag(flags)
	issueText := flags.String("issue", "", "canonical owner/repo#number (required)")
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	if *issueText == "" {
		return errors.New("show requires --issue OWNER/REPO#NUMBER")
	}
	client, err := openClient(*endpoint)
	if err != nil {
		return err
	}
	document, err := client.Show(context.Background(), *issueText)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteShow(os.Stdout, document)
	return nil
}

func checkCommand(args []string) error {
	flags := flag.NewFlagSet("check", flag.ExitOnError)
	endpoint := elandFlag(flags)
	issueText := flags.String("issue", "", "canonical owner/repo#number (required)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	if *issueText == "" {
		return errors.New("check requires --issue OWNER/REPO#NUMBER")
	}
	client, err := openClient(*endpoint)
	if err != nil {
		return err
	}
	result, err := client.Check(context.Background(), *issueText)
	if err != nil {
		return err
	}
	if !result.Found {
		fmt.Printf("%s: no data for this issue\n", *issueText)
		os.Exit(exitDead)
	}
	fmt.Println(result.Summary)
	if result.Refusal != "" {
		fmt.Println(result.Refusal)
	}
	switch result.Verdict {
	case string(records.VerdictWorking):
		os.Exit(exitOK)
	case string(records.VerdictStalled):
		os.Exit(exitStalled)
	case string(records.VerdictDead):
		os.Exit(exitDead)
	case string(records.VerdictUnmeasured):
		os.Exit(exitUnmeasured)
	}
	return nil
}

func answerCommand(args []string) error {
	flags := flag.NewFlagSet("answer", flag.ExitOnError)
	endpoint := elandFlag(flags)
	ticket := flags.Uint64("ticket", 0, "suspended queue ticket (one of --ticket or --issue)")
	issueText := flags.String("issue", "", "canonical owner/repo#number (one of --ticket or --issue)")
	decision := flags.String("decision", "answer", "answer, revise, repair or disposition")
	answerText := flags.String("answer", "", "the answer for answer or revise; prompted when absent")
	outcome := flags.String("outcome", "", "non-delivery terminal outcome for disposition")
	authorizedBy := flags.String("authorized-by", "", "authorized actor for disposition: human:<identity> or policy:<name>")
	reason := flags.String("reason", "", "reason for repair or disposition; prompted when absent")
	decidedAt := flags.String("decided-at", "", "RFC3339 decision instant; defaults to now")
	correlationID := flags.String("correlation-id", "", "optional correlation confirmation; a mismatch is refused")
	jsonFlag := flags.Bool("json", false, "print Eland's structured ticket")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	if (*ticket == 0) == (*issueText == "") {
		return errors.New("answer requires exactly one of --ticket or --issue")
	}
	client, err := openClient(*endpoint)
	if err != nil {
		return err
	}
	contextInfo, err := client.AnswerContext(context.Background(), *ticket, *issueText)
	if err != nil {
		return err
	}
	entry := contextInfo.Entry
	escalation := contextInfo.Escalation
	if escalation == nil {
		return fmt.Errorf("ticket %d has no readable escalation record", entry.Ticket)
	}
	if supplied := strings.TrimSpace(*correlationID); supplied != "" && supplied != escalation.CorrelationID {
		return fmt.Errorf("correlationId %q does not match the escalation %q", supplied, escalation.CorrelationID)
	}
	*decision = strings.TrimSpace(*decision)
	switch *decision {
	case "answer", "revise", "repair", "disposition":
	default:
		return fmt.Errorf("decision %q must be answer, revise, repair or disposition", *decision)
	}
	if !*jsonFlag {
		writeEscalation(os.Stdout, entry, escalation, contextInfo.Reference)
	}
	if (*decision == "answer" || *decision == "revise") && strings.TrimSpace(*answerText) == "" {
		label := "Answer: "
		if *decision == "revise" {
			label = "Revision: "
		}
		value, promptErr := promptLine(label)
		if promptErr != nil {
			return promptErr
		}
		*answerText = value
	}
	if (*decision == "repair" || *decision == "disposition") && strings.TrimSpace(*reason) == "" {
		value, promptErr := promptLine("Reason: ")
		if promptErr != nil {
			return promptErr
		}
		*reason = value
	}
	if *decision == "disposition" {
		if strings.TrimSpace(*outcome) == "" {
			return errors.New("disposition requires --outcome with a non-delivery outcome")
		}
		if strings.TrimSpace(*authorizedBy) == "" {
			return errors.New("disposition requires --authorized-by human:<identity> or policy:<name>")
		}
	}
	answerClient, err := answer.New(*endpoint)
	if err != nil {
		return err
	}
	result, err := answerClient.Answer(context.Background(), answer.Request{
		Ticket: entry.Ticket, Decision: *decision, Answer: strings.TrimSpace(*answerText),
		Outcome: strings.TrimSpace(*outcome), AuthorizedBy: strings.TrimSpace(*authorizedBy),
		Reason: strings.TrimSpace(*reason), DecidedAt: strings.TrimSpace(*decidedAt),
		CorrelationID: escalation.CorrelationID,
	})
	if err != nil {
		return err
	}
	if *jsonFlag {
		fmt.Println(string(result.Structured))
		return nil
	}
	fmt.Println(result.Summary)
	return nil
}

func writeEscalation(w io.Writer, entry records.PendingLease, escalation *records.Escalation, reference string) {
	fmt.Fprintf(w, "ticket %d · %s", entry.Ticket, entry.Suspension.Reason)
	if entry.State != "" {
		fmt.Fprintf(w, " at %s (%s)", entry.State, entry.StateKind)
	}
	fmt.Fprintln(w)
	if entry.Issue != "" {
		fmt.Fprintf(w, "  issue       %s\n", entry.Issue)
	}
	if entry.Suspension.Finding != "" {
		fmt.Fprintf(w, "  finding     %s\n", entry.Suspension.Finding)
	}
	fmt.Fprintf(w, "  correlation %s\n", escalation.CorrelationID)
	if escalation.Owner != "" {
		fmt.Fprintf(w, "  owner       %s\n", escalation.Owner)
	}
	fmt.Fprintf(w, "  question    %s\n", escalation.Question)
	if escalation.Reason != "" {
		fmt.Fprintf(w, "  reason      %s\n", escalation.Reason)
	}
	if reference != "" {
		fmt.Fprintf(w, "  record      %s\n", reference)
	}
}

func promptLine(label string) (string, error) {
	fmt.Fprint(os.Stderr, label)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	value := strings.TrimSpace(line)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if value == "" {
		return "", errors.New("an empty response is not an answer")
	}
	return value, nil
}

func agentsCommand(args []string) error {
	flags := flag.NewFlagSet("agents", flag.ExitOnError)
	endpoint := elandFlag(flags)
	agent := flags.String("agent", "", "print only this agent's rows")
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	client, err := openClient(*endpoint)
	if err != nil {
		return err
	}
	document, err := client.Agents(context.Background())
	if err != nil {
		return err
	}
	if *agent != "" {
		filtered := document
		filtered.Rows = nil
		for _, row := range document.Rows {
			if len(row) > 0 && row[0] == *agent {
				filtered.Rows = append(filtered.Rows, row)
			}
		}
		document = filtered
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteIndex(os.Stdout, document, []string{"AGENT", "RUN", "STEP", "INSTANCE", "LEAF"})
	return nil
}

func runsCommand(args []string) error {
	flags := flag.NewFlagSet("runs", flag.ExitOnError)
	endpoint := elandFlag(flags)
	run := flags.String("run", "", "print only this run's row")
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	client, err := openClient(*endpoint)
	if err != nil {
		return err
	}
	document, err := client.Runs(context.Background())
	if err != nil {
		return err
	}
	if *run != "" {
		filtered := document
		filtered.Rows = nil
		for _, row := range document.Rows {
			if len(row) > 0 && row[0] == *run {
				filtered.Rows = append(filtered.Rows, row)
			}
		}
		document = filtered
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteIndex(os.Stdout, document, []string{"RUN", "HOST", "LEAVES", "PATHS"})
	return nil
}

func interventionsCommand(args []string) error {
	flags := flag.NewFlagSet("interventions", flag.ExitOnError)
	endpoint := elandFlag(flags)
	issueText := flags.String("issue", "", "canonical owner/repo#number (required)")
	limit := flags.Int("limit", 10, "print only the newest N attempts; 0 prints all")
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	if *issueText == "" {
		return errors.New("interventions requires --issue OWNER/REPO#NUMBER")
	}
	client, err := openClient(*endpoint)
	if err != nil {
		return err
	}
	document, err := client.Interventions(context.Background(), *issueText, *limit)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteInterventions(os.Stdout, document)
	return nil
}

func questionsCommand(args []string) error {
	flags := flag.NewFlagSet("questions", flag.ExitOnError)
	endpoint := elandFlag(flags)
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	client, err := openClient(*endpoint)
	if err != nil {
		return err
	}
	rows, err := client.Questions(context.Background())
	if err != nil {
		return err
	}
	document := questionsDocument(client.Endpoint(), stamp(), rows)
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteQuestions(os.Stdout, document)
	return nil
}

func questionsDocument(root, readAt string, rows []render.Question) render.Questions {
	document := render.Questions{Root: root, ReadAt: readAt, Count: len(rows), Rows: rows}
	for _, row := range rows {
		if row.Kind == "decision" {
			switch row.Status {
			case "OPEN":
				document.Decisions++
			case "resolved":
				document.Resolved++
			}
			continue
		}
		if row.Status == "OPEN" || row.Status == "waiting" {
			document.Open++
			if row.Answerable {
				document.Escalations++
			}
		}
		if row.Status == "resolved" {
			document.Answered++
			document.Resolved++
		}
	}
	return document
}
