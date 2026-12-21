// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

// Package render turns conclusions into output.
//
// Every document carries the root it was read from and the instant it was read
// at, so a report can never be mistaken for a statement about another tree or
// another moment. Nothing is truncated silently: a document that omits rows says
// so, and the omission is a field the caller can test.
package render

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/ayode-institute/oribi/internal/decide"
	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/verify"
)

// Instance is one live instance's conclusion.
type Instance struct {
	Key          string              `json:"key"`
	Issue        string              `json:"issue,omitempty"`
	Agent        string              `json:"agent,omitempty"`
	Step         string              `json:"step,omitempty"`
	Instance     string              `json:"instance,omitempty"`
	State        string              `json:"state,omitempty"`
	Verdict      string              `json:"verdict"`
	Reason       string              `json:"reason"`
	Idle         string              `json:"idle,omitempty"`
	LastProgress string              `json:"lastProgressAt,omitempty"`
	ProgressSeq  uint64              `json:"progressSeq,omitempty"`
	SinceStart   *records.SinceStart `json:"sinceStart,omitempty"`
	Refusal      string              `json:"refusal,omitempty"`
	Error        string              `json:"error,omitempty"`
	// InterventionVerdict says whether an attempt reached the session: absent,
	// delivered or failed.
	InterventionVerdict string `json:"interventionVerdict,omitempty"`
	// Subject says what a stalled refusal is about: the agent or the attempt.
	Subject string `json:"subject,omitempty"`
	// Intervention is the newest help attempt, absent when nothing tried to help.
	Intervention *records.InterventionLog `json:"intervention,omitempty"`
	// LogFailures is how many writes this instance could not keep. A non-zero
	// value means the record itself is incomplete, so a reader must say so.
	LogFailures int64 `json:"logFailures,omitempty"`
	// Model is the model identity the writer recorded, as provenance.
	Model string `json:"model,omitempty"`
	// Message is the message shape the writer recorded, not a measurement.
	Message string `json:"message,omitempty"`
	// SessionID is the OpenCode session the instance is speaking to, when the
	// writer recorded one.
	SessionID string `json:"sessionId,omitempty"`
	// Process is the supervisor's view of the instance, when one published it.
	// It is the only record a wedged agent cannot write for itself.
	Process *Process `json:"process,omitempty"`
	// Lease is the writer's route-level lease snapshot, when one was recorded.
	// It is absent when the writer recorded nothing, which is not "no lease held".
	Lease *records.Lease `json:"lease,omitempty"`
	// LeaseError is a snapshot that exists but cannot be read. The liveness
	// verdict is unaffected; the lease question is reported as refused.
	LeaseError string `json:"leaseError,omitempty"`
	// Queue is Eland's newest pending-launch row for the issue, when one was
	// recorded. It is scheduling evidence, not a liveness verdict.
	Queue *records.PendingLease `json:"pendingLease,omitempty"`
	// Attempt is Eland's newest current-attempt projection for the issue. It is
	// the ticket that is queued or running now, which the leaf's `@state` is not.
	Attempt *records.Attempt `json:"attempt,omitempty"`
	// AttemptError is a projection row that exists but cannot be read.
	AttemptError string `json:"attemptError,omitempty"`
	// Workflow is the writer-read canonical workflow state, separate from the
	// liveness verdict.
	Workflow *records.Workflow `json:"workflow,omitempty"`
	// WorkflowSource names which writer record supplied it: snapshot, lease,
	// route, queue, attempt or completed. The newest writer record wins.
	WorkflowSource string `json:"workflowSource,omitempty"`
	// WorkflowError is a workflow snapshot that exists but cannot be read.
	WorkflowError string `json:"workflowError,omitempty"`
}

// Process is what the process table says about one instance.
type Process struct {
	PID          int    `json:"pid"`
	Alive        bool   `json:"alive"`
	RSSBytes     int64  `json:"rssBytes,omitempty"`
	CPUTicks     int64  `json:"cpuTicks,omitempty"`
	OpenFiles    int    `json:"openFiles,omitempty"`
	JournalSeq   int64  `json:"lastJournalSeq,omitempty"`
	JournalAgeMs int64  `json:"lastJournalAgeMs,omitempty"`
	Agent        string `json:"agent,omitempty"`
	Step         string `json:"step,omitempty"`
	Instance     string `json:"instance,omitempty"`
	Issue        string `json:"issue,omitempty"`
	// Run is the supervisor's run key: <host>/<date>/<time>-<pid>-<role>, which
	// names Klipspringer's own run directory. It is not Hartebeest's route id.
	Run              string `json:"run,omitempty"`
	SupervisingAgent string `json:"supervisingAgent,omitempty"`
}

// SuspendedVerdict is the board status of a route that left the live set without
// finishing: it stopped, or reached the machine's negative terminal. It is a
// status about the route, not a liveness verdict from a writer's row: the route
// is parked, waiting for the operator, rather than running.
const SuspendedVerdict = "suspended"

// SucceededVerdict is the board status of a route that reached a terminal it did
// not fail into. Like SuspendedVerdict it is the finished index's status, not a
// liveness verdict; the terminal state itself is in the row's state field.
const SucceededVerdict = "succeeded"

// QueuedVerdict is Eland's pending-launch status for a run or route that has not
// started yet. Like SuspendedVerdict it is a route status, not a liveness verdict.
const QueuedVerdict = "queued"

// FailedVerdict is Eland's terminal launch failure. It is distinct from the
// liveness verdict "dead": the queue could not start the route.
const FailedVerdict = "failed"

// BlockedVerdict is a parked route whose writer recorded a lease wait. The
// distinction matters to an operator: the route could not proceed for lack of a
// lease, rather than stopping for some other reason.
const BlockedVerdict = "blocked"

// DisplayVerdict renders a verdict or route status for a human reader. The JSON
// vocabulary stays the writer's (`lease-pending`); only the display carries the
// space the prose states.
func DisplayVerdict(verdict string) string {
	if verdict == string(records.VerdictLeasePending) {
		return "lease pending"
	}
	return verdict
}

// Live is the document `oribi live` prints.
type Live struct {
	Root      string     `json:"root"`
	ReadAt    string     `json:"readAt"`
	Links     int        `json:"links"`
	Succeeded int        `json:"succeeded"`
	Suspended int        `json:"suspended"`
	Blocked   int        `json:"blocked"`
	Waiting   int        `json:"waiting"`
	Attention int        `json:"attention"`
	Abandoned int        `json:"abandoned"`
	Instances []Instance `json:"instances"`
	// QueueError reports an unreadable _index/@pendingLeases collection. The
	// live rows still stand; the queue question is refused, not omitted.
	QueueError string `json:"queueError,omitempty"`
}

// Show is the document `oribi show` prints for one issue.
type Show struct {
	Root          string                    `json:"root"`
	ReadAt        string                    `json:"readAt"`
	Issue         string                    `json:"issue"`
	Leaf          string                    `json:"leaf"`
	Via           *records.Pointer          `json:"via,omitempty"`
	Found         bool                      `json:"found"`
	Decision      *Instance                 `json:"decision,omitempty"`
	Session       *records.Session          `json:"session,omitempty"`
	Tools         *records.Tools            `json:"tools,omitempty"`
	Summary       *records.Summary          `json:"summary,omitempty"`
	Turn          *Turn                     `json:"turn,omitempty"`
	Supervision   *records.Supervision      `json:"supervision,omitempty"`
	Interventions []records.InterventionLog `json:"interventions,omitempty"`
	// InterventionsRecorded distinguishes an empty collection from an absent one.
	InterventionsRecorded bool     `json:"interventionsRecorded"`
	Collections           []string `json:"collections,omitempty"`

	// State is the `@state` route history, newest first, bounded to the report's
	// limit. StateTotal is the whole collection's count, so a bounded report can
	// say what it left out.
	State      []records.RouteState `json:"state,omitempty"`
	StateTotal int                  `json:"stateTotal,omitempty"`
	// Route is the newest `@state` row: the current route state and result.
	Route *records.RouteState `json:"route,omitempty"`
	// StateDir is the local state directory the reader resolved, whether or not
	// the local snapshots exist.
	StateDir string `json:"stateDir,omitempty"`
	// TelemetryDir is the local telemetry directory the reader resolved, when
	// one exists. Provider/summary/tool detail below may come from it.
	TelemetryDir string `json:"telemetryDir,omitempty"`
	// Queue is Eland's newest pending-launch row for this issue, when one was
	// recorded.
	Queue *records.PendingLease `json:"pendingLease,omitempty"`
	// QueueError is an unreadable _index/@pendingLeases collection.
	QueueError string `json:"queueError,omitempty"`
	// Attempt is Eland's newest current-attempt projection for this issue.
	Attempt *records.Attempt `json:"attempt,omitempty"`
	// AttemptError is a projection row that exists but cannot be read.
	AttemptError string `json:"attemptError,omitempty"`
	// Workflow is the writer-read canonical workflow state for this issue.
	Workflow *records.Workflow `json:"workflow,omitempty"`
	// WorkflowSource names which writer record supplied it: snapshot, lease or
	// attempt.
	WorkflowSource string `json:"workflowSource,omitempty"`
	// WorkflowError is a workflow snapshot that exists but cannot be read.
	WorkflowError string `json:"workflowError,omitempty"`
	// LivenessSource and SupervisionSource say whether each current record came
	// from the local file or from the legacy collection.
	LivenessSource    string `json:"livenessSource,omitempty"`
	SupervisionSource string `json:"supervisionSource,omitempty"`
}

// Interventions is the document `oribi interventions` prints.
type Interventions struct {
	Root     string                    `json:"root"`
	ReadAt   string                    `json:"readAt"`
	Issue    string                    `json:"issue"`
	Leaf     string                    `json:"leaf"`
	Count    int                       `json:"count"`
	Recorded bool                      `json:"recorded"`
	Rows     []records.InterventionLog `json:"rows"`
	// Newest is the newest help row over the whole collection, even when Rows is
	// bounded for display. It is the row a refusal cites.
	Newest *records.InterventionLog `json:"newest,omitempty"`
}

// Turn is the classification of a leaf's last provider finish.
type Turn struct {
	Outcome string `json:"outcome"`
	Basis   string `json:"basis"`
	Request string `json:"reqId,omitempty"`
}

// Row is one index row, printed verbatim because the index is the launcher's
// statement and not the reader's conclusion.
type Row struct {
	Values []string `json:"values"`
}

// Index is the document `oribi agents` and `oribi runs` print.
type Index struct {
	Root   string     `json:"root"`
	ReadAt string     `json:"readAt"`
	Name   string     `json:"index"`
	Rows   [][]string `json:"rows"`
}

// Verify is the document `oribi verify` prints.
type Verify struct {
	Root       string           `json:"root"`
	ReadAt     string           `json:"readAt"`
	Leaves     int              `json:"leaves"`
	Worst      string           `json:"worst"`
	AnyFinding bool             `json:"anyFinding"`
	Findings   []verify.Finding `json:"findings"`
}

// DisplayWorkflow renders the canonical workflow state for a reader. The
// persisted vocabulary keeps hyphens; the display states the phrase.
func DisplayWorkflow(state string) string {
	switch state {
	case string(records.WorkflowWaitingForLease):
		return "waiting for lease"
	case string(records.WorkflowWaitingForDependency):
		return "waiting for dependency"
	case string(records.WorkflowNeedsHuman):
		return "needs human"
	}
	if state == "" {
		return "not recorded"
	}
	return state
}

// WorkflowLines renders the writer's canonical workflow record. A missing field
// is stated as not recorded, never inferred from liveness or Kudu.
func WorkflowLines(workflow *records.Workflow) []string {
	if workflow == nil {
		return []string{"workflow   not recorded"}
	}
	head := "workflow   " + DisplayWorkflow(string(workflow.State))
	if workflow.State == records.WorkflowWaitingForDependency {
		head = "workflow   parked on " + workflowValue(workflow.DependsOn, "not recorded")
	}
	if workflow.LegacyState != "" {
		head += " (legacy " + workflow.LegacyState + ")"
	}
	lines := []string{head}
	if workflow.Phase != "" {
		lines = append(lines, "           phase "+workflow.Phase)
	}
	if workflow.Gate != "" || workflow.GateResult != "" {
		gate := workflowValue(workflow.Gate, "not recorded")
		result := workflowValue(workflow.GateResult, "not recorded")
		lines = append(lines, "           gate "+gate+" ("+result+")")
	}
	if workflow.State == records.WorkflowFailed {
		lines = append(lines, "           last error "+workflowValue(workflow.LastError, "not recorded"))
	} else if workflow.LastError != "" {
		lines = append(lines, "           last error "+workflow.LastError)
	}
	if workflow.State == records.WorkflowWaitingForLease {
		keys := "not recorded"
		if len(workflow.PendingLease) > 0 {
			keys = strings.Join(workflow.PendingLease, ", ")
		}
		lines = append(lines, "           pending lease "+keys)
		lines = append(lines, "           held by "+workflowValue(workflow.HeldBy, "not recorded"))
		lines = append(lines, "           expires "+workflowValue(workflow.ExpiresAt, "not recorded"))
		lines = append(lines, fmt.Sprintf("           retry count %d", workflow.RetryCount))
	}
	if workflow.State == records.WorkflowWaitingForDependency {
		lines = append(lines, "           wake when "+workflowValue(workflow.WakeWhen, "not recorded"))
		lines = append(lines, "           parked at "+workflowValue(workflow.ParkedAt, "not recorded"))
	}
	if workflow.State == records.WorkflowNeedsHuman {
		lines = append(lines, "           question "+workflowValue(workflow.Question, "not recorded"))
		lines = append(lines, "           finding "+workflowValue(workflow.Finding, "not recorded"))
	}
	if workflow.State == records.WorkflowAbandoned {
		lines = append(lines, "           abandoned by "+workflowValue(workflow.AbandonedBy, "not recorded"))
		lines = append(lines, "           reason "+workflowValue(workflow.AbandonReason, "not recorded"))
		lines = append(lines, "           decided at "+workflowValue(workflow.DecidedAt, "not recorded"))
	}
	if workflow.AuthorityError != "" {
		lines = append(lines, "           authority "+workflow.AuthorityError)
	}
	return lines
}

// WorkflowState names the writer's canonical state, or "" when it recorded none.
func WorkflowState(instance Instance) string {
	if instance.Workflow == nil {
		return ""
	}
	return string(instance.Workflow.State)
}

// AttemptSummary is the one-line current-attempt statement, cited to Eland's
// `@attempts` projection. It names the ticket a reader should show, separately
// from the leaf's last completed step.
func AttemptSummary(attempt *records.Attempt) string {
	if attempt == nil {
		return ""
	}
	parts := []string{
		fmt.Sprintf("current attempt ticket %d", attempt.Ticket),
		attempt.Kind, string(attempt.State),
	}
	if attempt.Phase != "" {
		parts = append(parts, "phase "+attempt.Phase)
	}
	parts = append(parts, "requested "+attempt.RequestedAt)
	if attempt.TS != "" && attempt.TS != attempt.RequestedAt {
		parts = append(parts, "updated "+attempt.TS)
	}
	return strings.Join(parts, " · ")
}

// WorkflowSummary is the one-line workflow statement used by the console view.
func WorkflowSummary(workflow *records.Workflow) string {
	if workflow == nil {
		return "workflow not recorded"
	}
	parts := []string{DisplayWorkflow(string(workflow.State))}
	if workflow.LegacyState != "" {
		parts = append(parts, "legacy "+workflow.LegacyState)
	}
	if workflow.State == records.WorkflowWaitingForLease {
		if len(workflow.PendingLease) > 0 {
			parts = append(parts, "pending "+strings.Join(workflow.PendingLease, ", "))
		}
		if workflow.HeldBy != "" {
			parts = append(parts, "held by "+workflow.HeldBy)
		}
		if workflow.ExpiresAt != "" {
			parts = append(parts, "expires "+workflow.ExpiresAt)
		}
	}
	if workflow.State == records.WorkflowWaitingForDependency {
		parts = append(parts, "parked on "+workflowValue(workflow.DependsOn, "not recorded"))
		parts = append(parts, "wake when "+workflowValue(workflow.WakeWhen, "not recorded"))
	}
	if workflow.GateResult != "" {
		parts = append(parts, "gate "+strings.TrimSpace(workflow.Gate+" "+workflow.GateResult))
	}
	if workflow.LastError != "" {
		parts = append(parts, "last error "+workflow.LastError)
	}
	if workflow.State == records.WorkflowNeedsHuman && workflow.Question != "" {
		parts = append(parts, "question "+workflow.Question)
	}
	if workflow.State == records.WorkflowAbandoned {
		if workflow.AbandonedBy != "" {
			parts = append(parts, "by "+workflow.AbandonedBy)
		}
		if workflow.AbandonReason != "" {
			parts = append(parts, "reason "+workflow.AbandonReason)
		}
	}
	if workflow.AuthorityError != "" {
		parts = append(parts, "authority "+workflow.AuthorityError)
	}
	return strings.Join(parts, " · ")
}

func workflowValue(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// QueueSummary is the one-line queue statement used by the console view.
func QueueSummary(entry *records.PendingLease) string {
	if entry == nil {
		return "queue not recorded"
	}
	parts := []string{fmt.Sprintf("ticket %d %s", entry.Ticket, entry.State)}
	if entry.DependsOn != "" {
		parts = append(parts, "parked on "+entry.DependsOn)
	}
	if entry.WakeWhen != "" {
		parts = append(parts, "wake when "+entry.WakeWhen)
	}
	if len(entry.RequiredResources) > 0 {
		parts = append(parts, "resources "+strings.Join(entry.RequiredResources, ", "))
	}
	if len(entry.Blockers) > 0 {
		parts = append(parts, "blocked by "+strings.Join(entry.Blockers, ", "))
	}
	if entry.Attempts > 0 {
		parts = append(parts, fmt.Sprintf("attempts %d", entry.Attempts))
	}
	return strings.Join(parts, " · ")
}

// QueueLines renders Eland's newest pending-launch row in the reader's terms.
// It states the recorded ticket and state, then the resources and blockers the
// row names; it never computes a queue position the writer did not record.
func QueueLines(entry *records.PendingLease) []string {
	if entry == nil {
		return []string{"queue   not recorded"}
	}
	line := fmt.Sprintf("queue   ticket %d %s", entry.Ticket, entry.State)
	if entry.Position > 0 {
		line += fmt.Sprintf(" position %d", entry.Position)
	}
	lines := []string{line}
	if entry.Issue != "" {
		lines = append(lines, "        issue "+entry.Issue)
	}
	if entry.DependsOn != "" {
		lines = append(lines, "        parked on "+entry.DependsOn)
	}
	if entry.WakeWhen != "" {
		lines = append(lines, "        wake when "+entry.WakeWhen)
	}
	if entry.ParkedAt != "" {
		lines = append(lines, "        parked at "+entry.ParkedAt)
	}
	if len(entry.RequiredResources) > 0 {
		lines = append(lines, "        resources "+strings.Join(entry.RequiredResources, ", "))
	}
	if len(entry.Blockers) > 0 {
		lines = append(lines, "        blocked by "+strings.Join(entry.Blockers, ", "))
	}
	if entry.Attempts > 0 {
		lines = append(lines, fmt.Sprintf("        attempts %d", entry.Attempts))
	}
	if entry.LastError != "" {
		lines = append(lines, "        error "+entry.LastError)
	}
	return lines
}

// LeaseLines renders the writer's lease snapshot in the reader's terms. A
// pending state names its keys and blockers; a held state names its id, keys and
// expiry; a none state says no lease is held. The reader adds no value the row
// did not carry.
func LeaseLines(lease *records.Lease) []string {
	if lease == nil {
		return []string{"lease   not recorded"}
	}
	switch lease.State {
	case records.LeaseNone:
		return []string{"lease   no lease held"}
	case records.LeaseHeld:
		line := "lease   held"
		if lease.LeaseID != "" {
			line += " id=" + lease.LeaseID
		}
		if len(lease.Keys) > 0 {
			line += " keys=" + strings.Join(lease.Keys, ",")
		}
		if lease.AcquiredAt != "" {
			line += " acquired=" + lease.AcquiredAt
		}
		if lease.ExpiresAt != "" {
			line += " expires=" + lease.ExpiresAt
		}
		return []string{line}
	case records.LeasePending:
		text := strings.Split(decide.LeasePendingText(lease), "\n")
		lines := []string{"lease   " + text[0]}
		for _, line := range text[1:] {
			lines = append(lines, "        "+line)
		}
		return lines
	default:
		return []string{"lease   refused: state " + string(lease.State) + " is not recognized"}
	}
}

// WriteJSON encodes a document.
func WriteJSON(w io.Writer, document any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(document)
}

// WriteLive prints the default fleet view: one line per live instance.
func WriteLive(w io.Writer, document Live) {
	fmt.Fprintf(w, "root %s at %s — %d live link(s), %d succeeded, %d suspended, %d blocked", document.Root, document.ReadAt, document.Links, document.Succeeded, document.Suspended, document.Blocked)
	if document.Waiting > 0 {
		fmt.Fprintf(w, ", %d waiting", document.Waiting)
	}
	if document.Attention > 0 {
		fmt.Fprintf(w, ", %d attention", document.Attention)
	}
	if document.Abandoned > 0 {
		fmt.Fprintf(w, ", %d abandoned", document.Abandoned)
	}
	fmt.Fprintln(w)
	if len(document.Instances) == 0 {
		fmt.Fprintln(w, "no live or finished instances")
		return
	}
	fmt.Fprintf(w, "%-42s %-20s %-13s %-8s %-11s %s\n", "KEY", "WORKFLOW", "VERDICT", "IDLE", "STATE", "AGENT/STEP")
	var refusals []string
	for _, instance := range document.Instances {
		if instance.Error != "" {
			fmt.Fprintf(w, "%-42s %-9s %-8s %-11s %s\n", instance.Key, "?", "-", "-", instance.Error)
			continue
		}
		fmt.Fprintf(w, "%-42s %-20s %-13s %-8s %-11s %s/%s\n",
			instance.Key, DisplayWorkflow(WorkflowState(instance)), DisplayVerdict(instance.Verdict),
			orDash(instance.Idle), orDash(instance.State), orDash(instance.Agent), orDash(instance.Step))
		if instance.Refusal != "" {
			refusals = append(refusals, instance.Key+": "+instance.Refusal)
		}
	}
	// A refusal is printed in full, never folded into the column.
	for _, refusal := range refusals {
		fmt.Fprintf(w, "\n%s\n", refusal)
	}
	// A lease row that exists but cannot be read is its own refusal. It does not
	// change the instance's verdict: the liveness row is still the writer's answer.
	for _, instance := range document.Instances {
		if instance.LeaseError != "" {
			fmt.Fprintf(w, "\n%s: lease refused: %s\n", instance.Key, instance.LeaseError)
		}
		if instance.Queue != nil {
			fmt.Fprintf(w, "\n%s: %s\n", instance.Key, QueueSummary(instance.Queue))
		}
		if instance.AttemptError != "" {
			fmt.Fprintf(w, "\n%s: attempt refused: %s\n", instance.Key, instance.AttemptError)
		} else if instance.Attempt != nil {
			fmt.Fprintf(w, "\n%s: %s\n", instance.Key, AttemptSummary(instance.Attempt))
		}
		if instance.WorkflowError != "" {
			fmt.Fprintf(w, "\n%s: workflow refused: %s\n", instance.Key, instance.WorkflowError)
		}
		if instance.Workflow != nil {
			fmt.Fprintf(w, "\n%s: %s\n", instance.Key, WorkflowSummary(instance.Workflow))
		}
	}
	if document.QueueError != "" {
		fmt.Fprintf(w, "\n_pendingLeases: unreadable: %s\n", document.QueueError)
	}
	// An instance that could not keep its own writes is reported separately: its
	// record is incomplete, so every verdict about it is provisional.
	var lost []string
	for _, instance := range document.Instances {
		if instance.LogFailures > 0 {
			lost = append(lost, fmt.Sprintf("%s could not write %d record(s)", instance.Key, instance.LogFailures))
		}
	}
	for _, line := range lost {
		fmt.Fprintf(w, "\nwarning: %s\n", line)
	}
}

// WriteShow prints one issue's leaf.
func WriteShow(w io.Writer, document Show) {
	fmt.Fprintf(w, "issue %s\n", document.Issue)
	fmt.Fprintf(w, "root  %s at %s\n", document.Root, document.ReadAt)
	if document.Queue != nil {
		for _, line := range QueueLines(document.Queue) {
			fmt.Fprintln(w, line)
		}
	}
	if document.QueueError != "" {
		fmt.Fprintf(w, "queue   refused: %s\n", document.QueueError)
	}
	if document.AttemptError != "" {
		fmt.Fprintf(w, "attempt refused: %s\n", document.AttemptError)
	}
	if document.Attempt != nil {
		fmt.Fprintln(w, AttemptSummary(document.Attempt))
		if document.Attempt.AuthorityError != "" {
			fmt.Fprintf(w, "attempt authority: %s\n", document.Attempt.AuthorityError)
		}
	}
	if document.WorkflowError != "" {
		fmt.Fprintf(w, "workflow refused: %s\n", document.WorkflowError)
	}
	for _, line := range WorkflowLines(document.Workflow) {
		fmt.Fprintln(w, line)
	}
	if !document.Found {
		fmt.Fprintf(w, "leaf  (no data for this issue)\n")
		return
	}
	fmt.Fprintf(w, "leaf  %s\n", document.Leaf)
	if document.Via != nil {
		fmt.Fprintf(w, "via   @pointer %s → %s (umbrella %s)\n", document.Via.Issue, document.Via.Leaf, document.Via.Umbrella)
	}
	if decision := document.Decision; decision != nil {
		fmt.Fprintf(w, "verdict %s (%s)\n", DisplayVerdict(string(decision.Verdict)), decision.Reason)
		if decision.Error != "" {
			fmt.Fprintf(w, "error   %s\n", decision.Error)
		}
		if decision.Refusal != "" {
			fmt.Fprintf(w, "        %s\n", decision.Refusal)
		}
		if decision.Lease != nil {
			for _, line := range LeaseLines(decision.Lease) {
				fmt.Fprintln(w, line)
			}
		}
		if decision.LeaseError != "" {
			fmt.Fprintf(w, "        lease refused: %s\n", decision.LeaseError)
		}
	}
	if document.StateDir != "" {
		fmt.Fprintf(w, "local  stateDir=%s liveness=%s supervision=%s\n",
			document.StateDir, orDash(document.LivenessSource), orDash(document.SupervisionSource))
	}
	if document.TelemetryDir != "" {
		fmt.Fprintf(w, "telemetry %s\n", document.TelemetryDir)
	}
	if route := document.Route; route != nil {
		text := fmt.Sprintf("route  run=%s %s → %s (%s) seq=%d",
			orDash(route.Run), orDash(route.From), orDash(route.To), orDash(string(route.Outcome)), route.Seq)
		if route.Decision != "" {
			text += " decision=" + route.Decision
		}
		if route.Reason != "" {
			text += " reason=" + route.Reason
		}
		if route.Terminal {
			text += " terminal"
		}
		fmt.Fprintln(w, text)
	}
	if len(document.State) > 0 {
		fmt.Fprintf(w, "state  %d route transition(s), newest first\n", document.StateTotal)
		for _, row := range document.State {
			line := fmt.Sprintf("       run=%s seq=%d %s %s → %s outcome=%s",
				orDash(row.Run), row.Seq, decide.Clock(row.Timestamp()), orDash(row.From), orDash(row.To), orDash(string(row.Outcome)))
			if row.Decision != "" {
				line += " decision=" + row.Decision
			}
			if row.Reason != "" {
				line += " reason=" + row.Reason
			}
			if row.DurationMs > 0 {
				line += fmt.Sprintf(" durationMs=%d", row.DurationMs)
			}
			if row.Terminal {
				line += " terminal"
			}
			fmt.Fprintln(w, line)
		}
		if document.StateTotal > len(document.State) {
			fmt.Fprintf(w, "       … %d older\n", document.StateTotal-len(document.State))
		}
	}
	if document.Session != nil {
		session := document.Session
		fmt.Fprintf(w, "session %s", session.Kind)
		if issues := session.CoveredIssues(); len(issues) > 0 {
			fmt.Fprintf(w, " covers %s", strings.Join(issues, ", "))
		}
		if collections := session.CoveredCollections(); len(collections) > 0 {
			fmt.Fprintf(w, " (records %s)", strings.Join(collections, ", "))
		}
		if session.LiveKey != "" {
			fmt.Fprintf(w, " liveKey=%s", session.LiveKey)
		}
		if session.PID != 0 {
			fmt.Fprintf(w, " pid=%d", session.PID)
		}
		fmt.Fprintln(w)
		if session.Storage != nil {
			fmt.Fprintf(w, "       storage root=%s stateDir=%s\n",
				orDash(session.Storage.Root), orDash(session.Storage.StateDir))
		}
		if session.Kind == records.SessionStop {
			// How the instance ended, which the stop row records and a reader that
			// reads only kind would discard.
			fmt.Fprintf(w, "       ended %s exit=%d wall=%s treeKilled=%s logFailures=%d\n",
				orDash(session.Reason), session.ExitCode,
				(time.Duration(session.WallMs) * time.Millisecond).Truncate(time.Second),
				orDash(session.TreeKilled.String()), session.LogFailures)
		}
		if session.InstructionDigest != "" || len(session.EnvNames) > 0 {
			fmt.Fprintf(w, "       instructions=%s envNames=%s\n",
				orDash(short(session.InstructionDigest)), orDash(strings.Join(session.EnvNames, ",")))
		}
		if session.Step != "" || session.Instance != "" {
			// The leaf's liveness row may carry no attribution; the ready row does,
			// and it is where the step and instance are recorded.
			fmt.Fprintf(w, "       step=%s instance=%s run=%s\n",
				orDash(session.Step), orDash(session.Instance), orDash(session.Run))
		}
	}
	if decision := document.Decision; decision != nil {
		if decision.Model != "" {
			fmt.Fprintf(w, "model  %s\n", decision.Model)
		}
		if progress := decision.SinceStart; progress != nil {
			fmt.Fprintf(w, "progress reasoning=%d content=%d toolArgs=%d endedToolCalls=%d turns=%d frames=%d seq=%d\n",
				progress.ReasoningChars, progress.ContentChars, progress.ToolArgChars,
				progress.EndedToolCalls, progress.Turns, progress.Frames, decision.ProgressSeq)
		}
		if decision.Message != "" {
			fmt.Fprintf(w, "message %s\n", decision.Message)
		}
	}
	if document.Tools != nil {
		tools := document.Tools
		fmt.Fprintf(w, "tools  %s phase=%s callId=%s inputCharsSoFar=%d",
			orDash(tools.Tool), tools.Phase, orDash(tools.CallID), tools.InputCharsSoFar)
		if tools.Source != "" {
			fmt.Fprintf(w, " source=%s", tools.Source)
		}
		fmt.Fprintln(w)
		if tools.Status != "" || tools.DurationMs != 0 || tools.OutputBytes != 0 || tools.ExitText() != "" {
			fmt.Fprintf(w, "       status=%s durationMs=%d outputBytes=%d exit=%s truncated=%s\n",
				orDash(tools.Status), tools.DurationMs, tools.OutputBytes,
				orDash(tools.ExitText()), boolText(tools.Truncated))
		}
	}
	if document.Turn != nil {
		fmt.Fprintf(w, "turn   %s — %s\n", document.Turn.Outcome, document.Turn.Basis)
	}
	if document.Summary != nil {
		summary := document.Summary
		var parts []string
		if summary.Turn != 0 {
			parts = append(parts, fmt.Sprintf("turn=%d", summary.Turn))
		}
		if summary.Turns != 0 {
			parts = append(parts, fmt.Sprintf("turns=%d", summary.Turns))
		}
		if summary.ModelCalls != 0 {
			parts = append(parts, fmt.Sprintf("modelCalls=%d", summary.ModelCalls))
		}
		if summary.ToolCalls != 0 {
			parts = append(parts, fmt.Sprintf("toolCalls=%d", summary.ToolCalls))
		}
		if summary.LongestTurnMs != 0 {
			parts = append(parts, fmt.Sprintf("longestTurnMs=%d", summary.LongestTurnMs))
		}
		if summary.LongestGapMs != 0 {
			parts = append(parts, fmt.Sprintf("longestGapMs=%d", summary.LongestGapMs))
		}
		if summary.ReqID != "" {
			parts = append(parts, "reqId="+summary.ReqID)
		}
		chars := summary.Chars
		if chars != (records.Counts{}) {
			parts = append(parts, fmt.Sprintf("chars{reasoning %d, content %d, toolArgs %d}",
				chars.Reasoning, chars.Content, chars.ToolArgs))
		}
		if summary.Verdict != "" {
			parts = append(parts, "verdict="+string(summary.Verdict))
		}
		// Only what the writer recorded is printed: a field it did not write is
		// absent, not zero.
		fmt.Fprintf(w, "summary %s\n", strings.Join(parts, " "))
		if counts := summary.Tokens.Counts; len(counts) > 0 {
			fmt.Fprintf(w, "        tokens %s\n", pairs(counts))
		} else if summary.Tokens.Marker != "" {
			fmt.Fprintf(w, "        tokens %s\n", summary.Tokens.Marker)
		}
	}
	if liveness := document.Decision; liveness != nil && liveness.LogFailures > 0 {
		fmt.Fprintf(w, "lost   logFailures=%d — registrations this instance could not write\n", liveness.LogFailures)
	}
	if supervision := document.Supervision; supervision != nil {
		fmt.Fprintf(w, "process pid=%d alive=%t rss=%s cpu=%s openFiles=%d\n",
			supervision.PID, supervision.Alive != nil && *supervision.Alive,
			records.Mebibytes(supervision.RSSBytes), records.CPUTime(supervision.CPUTicks), supervision.OpenFiles)
		fmt.Fprintf(w, "        journal seq=%d age=%s\n",
			supervision.LastJournalSeq, (time.Duration(supervision.LastJournalAgeMs) * time.Millisecond).Truncate(time.Second))
		if supervision.Issue != "" || supervision.Run != "" {
			fmt.Fprintf(w, "        observes issue=%s run=%s step=%s instance=%s\n",
				orDash(supervision.Issue), orDash(supervision.Run),
				orDash(supervision.Step), orDash(supervision.Instance))
		}
	}
	switch {
	case len(document.Interventions) > 0:
		fmt.Fprintf(w, "tried  %d row(s):\n", len(document.Interventions))
		for _, attempt := range document.Interventions {
			fmt.Fprintf(w, "       %s  %-12s %-8s %-11s %s\n",
				decide.Clock(attempt.TS), attempt.Label(), attempt.Source, attempt.OutcomeText(), orDash(attempt.Reason))
		}
	case document.InterventionsRecorded:
		fmt.Fprintln(w, "tried  nothing — the collection exists and holds no attempt")
	default:
		fmt.Fprintln(w, "tried  not recorded — this leaf has no @interventions collection")
	}
}

// WriteInterventions prints every attempt to correct a step.
//
// A failure is printed in full, because a failed intervention is the explanation
// for a stall that persisted and is indistinguishable from no attempt at all
// unless the reason is shown.
func WriteInterventions(w io.Writer, document Interventions) {
	fmt.Fprintf(w, "issue %s\n", document.Issue)
	fmt.Fprintf(w, "leaf  %s\n", document.Leaf)
	fmt.Fprintf(w, "root  %s at %s — %d row(s)\n", document.Root, document.ReadAt, document.Count)
	if len(document.Rows) == 0 {
		if !document.Recorded {
			fmt.Fprintln(w, "not recorded: this leaf has no @interventions collection, so nothing here says whether anything tried to help")
			return
		}
		fmt.Fprintln(w, "nothing tried to help: the collection exists and holds no attempt, so any refusal is about the agent")
		return
	}
	fmt.Fprintf(w, "%-13s %-14s %-9s %-12s %s\n", "AT", "KIND/ACTION", "SOURCE", "OUTCOME", "REASON")
	for _, attempt := range document.Rows {
		fmt.Fprintf(w, "%-13s %-14s %-9s %-12s %s\n",
			decide.Clock(attempt.TS), attempt.Label(), attempt.Source, attempt.OutcomeText(), orDash(attempt.Reason))
	}
	// The newest HELP row is the one the contract says a refusal must cite.
	// Lifecycle action rows may be newer, and a bounded list may omit an older
	// help row, so the document carries the answer computed over the whole
	// collection.
	newest := document.Newest
	if newest == nil {
		newest = records.NewestHelp(document.Rows)
	}
	if newest == nil {
		fmt.Fprintln(w, "\nnewest: no help attempt — the recorded rows are lifecycle actions, not nudges or wakes")
		return
	}
	fmt.Fprintf(w, "\nnewest: %s\n", decide.InterventionLine(decide.InterventionState{Recorded: true, Newest: newest}))
}

// WriteIndex prints an index table.
func WriteIndex(w io.Writer, document Index, headers []string) {
	fmt.Fprintf(w, "%s — %d row(s) at %s\n", document.Name, len(document.Rows), document.ReadAt)
	if len(document.Rows) == 0 {
		fmt.Fprintln(w, "(no rows)")
		return
	}
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	for _, row := range document.Rows {
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
}

// WriteVerify prints the invariant report.
//
// Findings that decided the result and findings that could not be checked are
// printed in separate sections, because an invariant nobody could establish is
// information, not a pass and not a failure.
func WriteVerify(w io.Writer, document Verify) {
	fmt.Fprintf(w, "root %s at %s — %d leaf(leaves), worst %s\n",
		document.Root, document.ReadAt, document.Leaves, document.Worst)

	var decided, advisories []verify.Finding
	for _, finding := range document.Findings {
		if finding.Advisory {
			advisories = append(advisories, finding)
			continue
		}
		decided = append(decided, finding)
	}
	var fails, indeterminate int
	for _, finding := range decided {
		switch finding.Status {
		case verify.Fail:
			fails++
		case verify.Indeterminate:
			indeterminate++
		}
	}
	fmt.Fprintf(w, "%d checked: %d fail, %d indeterminate, %d pass\n\n",
		len(decided), fails, indeterminate, len(decided)-fails-indeterminate)
	for _, finding := range decided {
		leaf := finding.Leaf
		if leaf == "" {
			leaf = "(root)"
		}
		fmt.Fprintf(w, "%-11s %-28s %-42s %s\n", finding.Status, finding.Invariant, leaf, finding.Detail)
	}
	if len(advisories) > 0 {
		fmt.Fprintf(w, "\n%d not checkable by a reader (never counted as a pass):\n", len(advisories))
		for _, finding := range advisories {
			fmt.Fprintf(w, "%-11s %-28s %s\n", "advisory", finding.Invariant, finding.Detail)
		}
	}
}

// VerdictSummary renders a decision in one line, for `oribi check`.
func VerdictSummary(decision decide.Decision) string {
	return fmt.Sprintf("%s (%s)", decision.Verdict, decision.Reason)
}

func orDash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

// short trims a digest to its first twelve characters, enough to recognise.
func short(value string) string {
	if len(value) <= 12 {
		return value
	}
	return value[:12] + "…"
}

// boolText renders a nullable boolean, saying so when it was not recorded.
func boolText(value *bool) string {
	if value == nil {
		return "-"
	}
	if *value {
		return "true"
	}
	return "false"
}

// pairs renders a small string→number map in a stable order.
func pairs(values map[string]int64) string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, fmt.Sprintf("%s=%d", name, values[name]))
	}
	return strings.Join(parts, " ")
}
