// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

// Command oribi reads a registry and reports what it says.
//
// It writes nothing, derives nothing and repairs nothing. The root is a launch
// parameter with no default, because a reader that chooses its own root answers
// questions about a tree nobody asked about.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ayode-institute/oribi/internal/address"
	"github.com/ayode-institute/oribi/internal/corpus"
	"github.com/ayode-institute/oribi/internal/decide"
	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/registry"
	"github.com/ayode-institute/oribi/internal/render"
	"github.com/ayode-institute/oribi/internal/roles"
	"github.com/ayode-institute/oribi/internal/tui"
	"github.com/ayode-institute/oribi/internal/verify"
)

// version is stamped at build time by the installer.
var version = "devel"

// Exit codes. A stalled or dead instance is a result rather than a failure, so
// each has its own code instead of being folded into exit 1.
const (
	exitOK            = 0
	exitError         = 1
	exitUsage         = 2
	exitStalled       = 3
	exitDead          = 4
	exitUnmeasured    = 5
	exitIndeterminate = 2
)

func main() {
	if len(os.Args) < 2 {
		usage(os.Stderr)
		os.Exit(exitUsage)
	}
	// A leading flag names a live-view option, so `oribi --mode=tui --root DIR`
	// and `oribi live --mode=tui --root DIR` are the same command. One spelling is
	// not privileged over the other; both resolve to `live`.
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
	case "verify":
		err = verifyCommand(os.Args[2:])
	case "corpus":
		err = corpusCommand(os.Args[2:])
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
	fmt.Fprint(w, `oribi — read a registry and report what it says

The root is required and is supplied at launch. There is no default, no
discovery and no legacy tree: a retired publication format is refused by name.

Two output modes for the live view:
  --mode=console  one table, one line per live instance, and the refusal text in
                  full (the default)
  --mode=tui      the interactive board: a fixed header band of host metrics and
                  filesystem usage, the live instances below it, and the selected
                  instance's record beside them. Keys: up/down (or k/j), Tab,
                  Page Up/Down, r refresh, q quit.

A leading flag names a live option, so "oribi --mode=tui --root DIR" and
"oribi live --mode=tui --root DIR" are the same command.

Usage:
  oribi live    --root DIR [--storage-root DIR] [--mode console|tui] [--json]
                                                       what is running now
                                                       tui: [--interval 15s] [--no-color]
  oribi show    --root DIR [--storage-root DIR] --issue OWNER/REPO#N [--json]
                                                       one issue's leaf
  oribi check   --root DIR [--storage-root DIR] --issue OWNER/REPO#N
                                                       the liveness decision
  oribi agents  --root DIR [--agent NAME] [--json]     the instance index
  oribi runs    --root DIR [--run ID] [--json]         the run index
  oribi interventions --root DIR --issue OWNER/REPO#N [--limit N] [--json]
                                                       what was done to help
  oribi verify  --root DIR [--storage-root DIR] [--legacy] [--json]
                                                       the writer invariants
  oribi corpus  build --out DIR                        the conformance tree
  oribi version

Storage root:
  --storage-root names the tree holding <project>/<issue>/state/liveness.json
  and supervision.json. It defaults to the parent of a registry root named
  "registry", as in <storage-root>/registry.

Exit codes:
  0  success, or verdict working        (verify: every invariant held)
  1  error, or verify found a failure   (verify: fail)
  2  usage error                        (verify: indeterminate; never a pass)
  3  verdict stalled
  4  verdict dead
  5  verdict unmeasured: neither a local snapshot nor a legacy row measured the instance
`)
}

func stamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// rootFlag registers and returns the required root flag.
func rootFlag(flags *flag.FlagSet) *string {
	return flags.String("root", "", "registry root (required; absolute)")
}

// storageRootFlag registers the storage root. It is optional: when absent the
// registry root's parent is used if the registry is `<storage-root>/registry`.
func storageRootFlag(flags *flag.FlagSet) *string {
	return flags.String("storage-root", "", "storage root holding <project>/<issue>/state (absolute; default: the parent of a registry root named registry)")
}

// openRoot opens the parsed root, refusing an empty value with the reason that
// matters: the root is a launch parameter, not a default.
func openRoot(path, storageRoot string) (*registry.Root, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: --root is required; the registry root is a launch parameter", registry.ErrRoot)
	}
	root, err := registry.Open(path)
	if err != nil {
		return nil, err
	}
	if err := root.SetStorageRoot(storageRoot); err != nil {
		return nil, err
	}
	return root, nil
}

func noArgs(flags *flag.FlagSet) error {
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return nil
}

// conclude reads one leaf's current records and applies the contract.
func conclude(leaf *registry.Leaf) (decide.Decision, error) {
	decision, _, err := concludeLeaf(leaf)
	return decision, err
}

// concludeLeaf is conclude plus the current-record provenance, which `show`
// reports so a reader can tell a local snapshot from a legacy row.
func concludeLeaf(leaf *registry.Leaf) (decide.Decision, registry.Current, error) {
	current, err := leaf.Current()
	if err != nil {
		return decide.Decision{}, current, err
	}
	// Cheapest answer first. The intervention record is read only when it can
	// change the report: a working verdict never depends on it, so the fleet view
	// costs one read per live leaf rather than two. A stalled, dead or unmeasured
	// verdict cannot be stated honestly without it.
	decision, err := decide.Decide(current.Liveness, current.Supervision, decide.InterventionState{})
	if err != nil {
		return decision, current, err
	}
	decision, err = decide.WithLease(decision, current.Lease)
	if err != nil {
		return decide.Decision{}, current, err
	}
	decision.LeaseError = current.LeaseError
	decision.Workflow = current.Workflow
	if decision.Workflow == nil {
		decision.Workflow = records.WorkflowFromLease(current.Lease)
	}
	decision.WorkflowError = current.WorkflowError
	if decision.Verdict == records.VerdictWorking || decision.Verdict == records.VerdictLeasePending {
		// A pending lease is the writer's route status: the intervention record
		// cannot change it, and reading it would be a second opinion.
		return decision, current, nil
	}
	newest, recorded, err := leaf.LastIntervention()
	if err != nil {
		return decide.Decision{}, current, err
	}
	decision, err = decide.Decide(current.Liveness, current.Supervision, decide.InterventionState{Recorded: recorded, Newest: newest})
	if err != nil {
		return decision, current, err
	}
	decision, err = decide.WithLease(decision, current.Lease)
	if err != nil {
		return decide.Decision{}, current, err
	}
	decision.LeaseError = current.LeaseError
	decision.Workflow = current.Workflow
	if decision.Workflow == nil {
		decision.Workflow = records.WorkflowFromLease(current.Lease)
	}
	decision.WorkflowError = current.WorkflowError
	return decision, current, nil
}

func instanceOf(key string, decision decide.Decision) render.Instance {
	instance := render.Instance{
		Key: key, Verdict: string(decision.Verdict), Reason: string(decision.Reason), Refusal: decision.Refusal,
		InterventionVerdict: string(decision.InterventionVerdict),
		Subject:             string(decision.Subject),
		Intervention:        decision.Intervention,
		Lease:               decision.Lease,
		LeaseError:          decision.LeaseError,
		Workflow:            decision.Workflow,
		WorkflowError:       decision.WorkflowError,
	}
	if decision.Workflow != nil {
		if decision.Workflow.LegacyState == "lease-pending" {
			instance.WorkflowSource = "lease"
		} else {
			instance.WorkflowSource = "snapshot"
		}
	}
	if row := decision.Liveness; row != nil {
		instance.Issue = row.Issue.String()
		instance.Agent = row.Agent
		instance.Step = row.Step
		instance.Instance = row.Instance
		instance.State = string(row.State)
		instance.SessionID = row.SessionID
		instance.Idle = decide.Idleness(row.IdleMs)
		instance.LastProgress = row.LastProgressAt
		since := row.Progress()
		instance.ProgressSeq = since.ProgressSeq
		instance.SinceStart = &since
		instance.LogFailures = row.LogFailures
		if row.Model.Model != "" {
			instance.Model = row.Model.Provider + "/" + row.Model.Model
			if row.Model.Effort != "" {
				instance.Model += " effort=" + row.Model.Effort
			}
		}
		instance.Message = row.Message.String()
	}
	if supervision := decision.Supervision; supervision != nil {
		instance.Process = processOf(supervision)
	}
	return instance
}

// processOf renders the supervisor's row as the process table the pane shows.
// It is shared with the finished indexes, whose rows have no live liveness but
// still carry the last supervision the leaf recorded.
func processOf(supervision *records.Supervision) *render.Process {
	if supervision == nil {
		return nil
	}
	process := &render.Process{
		PID: supervision.PID, RSSBytes: supervision.RSSBytes, CPUTicks: supervision.CPUTicks,
		OpenFiles: supervision.OpenFiles, JournalSeq: supervision.LastJournalSeq,
		JournalAgeMs: supervision.LastJournalAgeMs, Agent: supervision.Agent,
		Step: supervision.Step, Instance: supervision.Instance, Issue: supervision.Issue,
		Run: supervision.Run,
	}
	if supervision.Alive != nil {
		process.Alive = *supervision.Alive
	}
	return process
}

func scanLive(root *registry.Root) (render.Live, map[string]*registry.Leaf, error) {
	links, err := root.LiveLinks()
	if err != nil {
		return render.Live{}, nil, err
	}
	waiting, err := root.WaitingLinks()
	if err != nil {
		return render.Live{}, nil, err
	}
	attention, err := root.AttentionLinks()
	if err != nil {
		return render.Live{}, nil, err
	}
	abandoned, err := root.AbandonedLinks()
	if err != nil {
		return render.Live{}, nil, err
	}
	suspended, err := root.SuspendedLinks()
	if err != nil {
		return render.Live{}, nil, err
	}
	succeeded, err := root.SucceededLinks()
	if err != nil {
		return render.Live{}, nil, err
	}
	document := render.Live{
		Root: root.Path(), ReadAt: stamp(), Links: len(links), Instances: []render.Instance{},
	}
	pendingLeases, queueErr := root.PendingLeases()
	if queueErr != nil {
		document.QueueError = queueErr.Error()
		document.Instances = append(document.Instances, render.Instance{
			Key: "_pendingLeases", Verdict: string(records.VerdictUnmeasured),
			Reason: "queue-unreadable", Error: queueErr.Error(),
		})
	}
	queueByIssue := map[string]records.PendingLease{}
	for _, entry := range pendingLeases {
		if !entry.State.Active() || strings.TrimSpace(entry.Issue) == "" {
			continue
		}
		if _, exists := queueByIssue[entry.Issue]; !exists {
			queueByIssue[entry.Issue] = entry
		}
	}
	leaves := make(map[string]*registry.Leaf, len(links)+len(waiting)+len(attention)+len(abandoned)+len(suspended)+len(succeeded))
	for _, link := range links {
		if link.Err != nil {
			// A dangling link is a link: it is reported, and its instance is
			// treated as ended rather than omitted.
			document.Instances = append(document.Instances, render.Instance{
				Key: link.Key, Verdict: string(records.VerdictDead), Reason: "dangling-live-link", Error: link.Err.Error(),
			})
			continue
		}
		leaves[link.Key] = link.Leaf
		decision, err := conclude(link.Leaf)
		if err != nil {
			document.Instances = append(document.Instances, render.Instance{
				Key: link.Key, Verdict: string(records.VerdictDead), Reason: "unreadable-leaf", Error: err.Error(),
			})
			continue
		}
		document.Instances = append(document.Instances, instanceOf(link.Key, decision))
	}
	// The canonical buckets are writer-maintained indexes. They are enumerated
	// exactly like _suspended; a leaf's own workflow snapshot outranks the bucket
	// default, and the bucket only fills a state the writer did not record.
	for _, bucket := range []struct {
		links []registry.Live
		state records.WorkflowState
		count *int
	}{
		{waiting, records.WorkflowWaitingForLease, &document.Waiting},
		{attention, records.WorkflowNeedsHuman, &document.Attention},
		{abandoned, records.WorkflowAbandoned, &document.Abandoned},
	} {
		for _, link := range bucket.links {
			if _, seen := leaves[link.Key]; seen || link.Err != nil || link.Leaf == nil {
				continue
			}
			row, err := link.Leaf.LastRouteState()
			if err != nil {
				continue
			}
			document.Instances = append(document.Instances, bucketInstance(link.Key, row, link.Leaf, bucket.state))
			*bucket.count++
			leaves[link.Key] = link.Leaf
		}
	}
	// The finished indexes are enumeration only: the leaf's newest route row
	// decides, and a new run or resume clears the mark. A live claim always wins;
	// attention wins over a duplicated success mark.
	for _, link := range suspended {
		if _, seen := leaves[link.Key]; seen || link.Err != nil || link.Leaf == nil {
			continue
		}
		row, err := link.Leaf.LastRouteState()
		if err != nil {
			continue
		}
		instance, parked := suspendedInstance(link.Key, row, link.Leaf)
		if !parked {
			continue
		}
		document.Instances = append(document.Instances, instance)
		if instance.Verdict == render.BlockedVerdict {
			document.Blocked++
		} else {
			document.Suspended++
		}
		leaves[link.Key] = link.Leaf
	}
	for _, link := range succeeded {
		if _, seen := leaves[link.Key]; seen || link.Err != nil || link.Leaf == nil {
			continue
		}
		row, err := link.Leaf.LastRouteState()
		if err != nil {
			continue
		}
		instance, done := succeededInstance(link.Key, row, link.Leaf)
		if !done {
			continue
		}
		document.Instances = append(document.Instances, instance)
		document.Succeeded++
		leaves[link.Key] = link.Leaf
	}
	// Attach the queue's newest row to the live or finished issue it describes.
	matched := map[string]bool{}
	for index := range document.Instances {
		instance := &document.Instances[index]
		if instance.Issue == "" {
			continue
		}
		if entry, ok := queueByIssue[instance.Issue]; ok {
			copy := entry
			instance.Queue = &copy
			matched[instance.Issue] = true
			if instance.WorkflowSource != "snapshot" {
				instance.Workflow = workflowFromPendingLease(entry)
				instance.WorkflowSource = "queue"
			}
		}
	}
	// A queued issue with no live or finished row still belongs on the board: it
	// is waiting for a resource, not absent. The synthetic row cites Eland's row
	// and carries no liveness claim.
	for _, entry := range pendingLeases {
		if matched[entry.Issue] || strings.TrimSpace(entry.Issue) == "" {
			continue
		}
		if !entry.State.Active() {
			continue
		}
		key := fmt.Sprintf("queue-%d", entry.Ticket)
		if parsed, err := address.Parse(entry.Issue); err == nil {
			if leaf, found, err := root.Leaf(parsed); err == nil && found {
				key = filepath.Base(leaf.Path)
				leaves[key] = leaf
			}
		}
		copy := entry
		document.Instances = append(document.Instances, render.Instance{
			Key: key, Issue: entry.Issue, Verdict: string(records.VerdictUnmeasured),
			State: string(entry.State), Idle: "-",
			Reason:         fmt.Sprintf("queue ticket %d · %s", entry.Ticket, entry.State),
			Queue:          &copy,
			Workflow:       workflowFromPendingLease(entry),
			WorkflowSource: "queue",
		})
		// A queued issue owns exactly one synthetic row.
		matched[entry.Issue] = true
	}
	attachCurrentAttempts(document.Instances, leaves)
	return document, leaves, nil
}

// attachCurrentAttempts resolves Eland's current-attempt projection against each
// instance's workflow record. Both are writer records; the newest one wins, so a
// stale `@state` or `state/workflow.json` from the previous attempt cannot mask a
// ticket admitted after it. The leaf's `@state` is still shown as the last
// completed step in its own fields.
func attachCurrentAttempts(instances []render.Instance, leaves map[string]*registry.Leaf) {
	for index := range instances {
		instance := &instances[index]
		if instance.Issue == "" {
			continue
		}
		leaf := leaves[instance.Key]
		if leaf == nil {
			continue
		}
		workflow, source, attempt, err := resolveCurrentAttempt(leaf, instance.Issue, instance.Workflow)
		instance.Attempt = attempt
		if err != nil {
			instance.AttemptError = err.Error()
			continue
		}
		if source != "" {
			instance.Workflow = workflow
			instance.WorkflowSource = source
		}
	}
}

// resolveCurrentAttempt reads one leaf's projection and decides whether it
// outranks the workflow record already held. A projection with an unparseable or
// absent timestamp is the current attempt by definition; a leaf record with no
// timestamp loses to it. The returned source is empty when the existing record
// stays.
func resolveCurrentAttempt(leaf *registry.Leaf, issue string, workflow *records.Workflow) (*records.Workflow, string, *records.Attempt, error) {
	attempt, err := leaf.CurrentAttempt()
	if err != nil {
		return workflow, "", nil, err
	}
	if attempt == nil {
		return workflow, "", nil, nil
	}
	if attempt.Issue != "" && attempt.Issue != issue {
		return workflow, "", attempt, fmt.Errorf(
			"attempt row names issue %s, but the leaf serves %s", attempt.Issue, issue)
	}
	if !attemptOutranksWorkflow(workflow, *attempt) {
		return workflow, "", attempt, nil
	}
	return workflowFromAttempt(*attempt), "attempt", attempt, nil
}

// attemptOutranksWorkflow compares two writer records. A missing timestamp is
// not a later one: the projection is the current attempt, so it wins the doubt.
func attemptOutranksWorkflow(workflow *records.Workflow, attempt records.Attempt) bool {
	if workflow == nil || strings.TrimSpace(workflow.TS) == "" {
		return true
	}
	attemptAt, attemptErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(attempt.TS))
	workflowAt, workflowErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(workflow.TS))
	if attemptErr != nil || workflowErr != nil {
		return true
	}
	return !workflowAt.After(attemptAt)
}

// workflowFromAttempt renders the projection as the workflow record the rest of
// the reader already understands. The ticket stays on Instance.Attempt.
func workflowFromAttempt(attempt records.Attempt) *records.Workflow {
	return &records.Workflow{
		V: 1, TS: attempt.TS, Issue: attempt.Issue,
		State: records.WorkflowState(attempt.State), Phase: attempt.Phase,
	}
}

// bucketInstance renders a leaf from a canonical writer bucket. The leaf's own
// workflow snapshot wins; the bucket only supplies a default when the writer
// recorded no canonical state.
func bucketInstance(key string, row *records.RouteState, leaf *registry.Leaf, state records.WorkflowState) render.Instance {
	instance := finishedInstance(key, row, render.SuspendedVerdict, leaf)
	if instance.Workflow != nil {
		return instance
	}
	workflow := &records.Workflow{State: state}
	if state == records.WorkflowNeedsHuman {
		workflow.Question = "The route is parked for a decision: continue, revise, or abandon."
		workflow.Finding = row.Reason
	}
	if state == records.WorkflowAbandoned {
		workflow.AuthorityError = "abandoned without an authorized actor; the writer recorded no abandonedBy"
	}
	instance.Workflow = workflow
	instance.WorkflowSource = "bucket"
	return instance
}

// suspendedInstance renders a route that left the live set into the attention
// bucket: a stop, or the machine's negative terminal. A non-terminal completion
// means the run resumed, so the index entry is stale.
func suspendedInstance(key string, row *records.RouteState, leaf *registry.Leaf) (render.Instance, bool) {
	if row == nil || (row.Outcome != records.RouteStopped && !row.Terminal) {
		return render.Instance{}, false
	}
	instance := finishedInstance(key, row, render.SuspendedVerdict, leaf)
	if instance.Workflow == nil {
		instance.Workflow = workflowFromRouteState(row)
		if instance.Workflow != nil {
			instance.WorkflowSource = "route"
		}
	}
	return instance, true
}

// workflowFromPendingLease maps Eland's canonical queue row to the same
// writer-read workflow record. The queue row is a writer record; it is not
// inferred from the leaf or from Kudu.
func workflowFromPendingLease(entry records.PendingLease) *records.Workflow {
	state := records.WorkflowState(entry.State)
	if !state.Known() {
		return nil
	}
	return &records.Workflow{
		V: 1, TS: entry.UpdatedAt, Issue: entry.Issue,
		State: state, LegacyState: entry.LegacyState, Phase: entry.Phase,
		Gate: entry.Gate, GateResult: entry.GateResult, LastError: entry.LastError,
		RetryCount: entry.RetryCount, PendingLease: entry.PendingLease,
		HeldBy: entry.HeldBy, ExpiresAt: entry.ExpiresAt,
		DependsOn: entry.DependsOn, WakeWhen: entry.WakeWhen, ParkedAt: entry.ParkedAt,
		Question: entry.Question, Finding: entry.Finding,
		AbandonedBy: entry.AbandonedBy, AbandonReason: entry.AbandonReason,
		DecidedAt: entry.DecidedAt, AuthorityError: entry.AuthorityError,
	}
}

// leaseBlocked reports whether the writer recorded that this parked route is
// waiting for a lease. It reads the stopped row's reason and the current lease
// snapshot; it does not infer from idleness or process state. A terminal row is
// a finished route, not a blocked one.
func leaseBlocked(row *records.RouteState, leaf *registry.Leaf) bool {
	if row == nil || row.Terminal || row.Outcome != records.RouteStopped {
		return false
	}
	if leaseBlockReason(row.Reason) {
		return true
	}
	if leaf == nil {
		return false
	}
	current, err := leaf.Current()
	if err != nil || current.Lease == nil || current.Lease.State != records.LeasePending {
		return false
	}
	return leaseMatchesRow(row, current.Lease)
}

// leaseMatchesRow reports whether the pending snapshot belongs to the stopped
// step. A pending snapshot from an earlier step is not evidence about this stop.
func leaseMatchesRow(row *records.RouteState, lease *records.Lease) bool {
	if lease.Run != "" && row.Run != "" && lease.Run != row.Run {
		return false
	}
	if lease.Step != "" && row.From != "" && lease.Step != row.From {
		return false
	}
	if lease.Instance != "" && row.Instance != "" && lease.Instance != row.Instance {
		return false
	}
	return true
}

// leaseBlockReason recognizes the reasons Hartebeest writes when an acquisition
// is denied or a pending wait expires. A reason that merely mentions Kudu is
// not a lease wait: it must say the route was waiting on a held resource.
func leaseBlockReason(reason string) bool {
	reason = strings.ToLower(strings.TrimSpace(reason))
	if !strings.HasPrefix(reason, "lease") {
		return false
	}
	return strings.Contains(reason, "held") || strings.Contains(reason, "pending")
}

// succeededInstance renders a route that reached a terminal into the completed
// bucket. A non-terminal newest row means the run resumed; the entry is stale.
func succeededInstance(key string, row *records.RouteState, leaf *registry.Leaf) (render.Instance, bool) {
	if row == nil || !row.Terminal {
		return render.Instance{}, false
	}
	instance := finishedInstance(key, row, render.SucceededVerdict, leaf)
	if instance.Workflow == nil {
		instance.Workflow = &records.Workflow{State: records.WorkflowCompleted}
		instance.WorkflowSource = "completed"
	} else if instance.WorkflowSource == "" {
		instance.WorkflowSource = "snapshot"
	}
	return instance, true
}

// finishedInstance is the board row for a route that left the live set. The
// state is the row's `to`: the parked state for a stop, the terminal for a
// completion. The leaf still holds the last supervision the writer recorded, so
// the process table stays part of the record; it is not a live-only measurement.
func finishedInstance(key string, row *records.RouteState, verdict string, leaf *registry.Leaf) render.Instance {
	instance := render.Instance{
		Key: key, Issue: string(row.Issue), Verdict: verdict,
		Reason: row.Reason, State: row.To, Agent: row.Agent, Step: row.Step,
		Instance: row.Instance, Idle: "-", LastProgress: row.Timestamp(),
	}
	if leaf != nil {
		if current, err := leaf.Current(); err == nil {
			if current.Supervision != nil {
				instance.Process = processOf(current.Supervision)
			}
			instance.Lease = current.Lease
			instance.LeaseError = current.LeaseError
			instance.Workflow = current.Workflow
			if instance.Workflow != nil {
				instance.WorkflowSource = "snapshot"
			} else if instance.Workflow = records.WorkflowFromLease(current.Lease); instance.Workflow != nil {
				instance.WorkflowSource = "lease"
			}
			instance.WorkflowError = current.WorkflowError
		}
	}
	return instance
}

func liveCommand(args []string) error {
	flags := flag.NewFlagSet("live", flag.ExitOnError)
	rootPath := rootFlag(flags)
	storageRoot := storageRootFlag(flags)
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	mode := flags.String("mode", "console", "output mode: console or tui")
	interval := flags.Duration("interval", 15*time.Second, "tui: registry refresh interval")
	noColour := flags.Bool("no-color", false, "tui: disable terminal colour")
	printFrame := flags.Bool("print-frame", false, "tui: print one frame at 160x30 and exit (for review and CI)")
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
	root, err := openRoot(*rootPath, *storageRoot)
	if err != nil {
		return err
	}
	if *mode == "tui" {
		if *jsonFlag {
			return errors.New("--json is a console option")
		}
		if *printFrame {
			return printOneFrame(root, *noColour)
		}
		return runTUI(root, *interval, *noColour)
	}
	store := transitionStorePath(root)
	memory := loadTransitions(store, transitionWindow, time.Now().UTC())
	state := memory.apply(readLive(root), time.Now().UTC())
	if state.err != nil {
		return state.err
	}
	memory.save(store)
	document := state.document
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteLive(os.Stdout, document)
	return nil
}

// printOneFrame renders a single frame outside a terminal, so the layout can be
// reviewed and diffed without an interactive session.
func printOneFrame(root *registry.Root, noColour bool) error {
	model := &tui.Model{Root: root.Path()}
	state := readLive(root)
	model.Analyse = func(key string) []tui.AnalysisLine {
		instance, _ := state.instances[key]
		return analyseIssue(state.leaves[key], key, instance.Issue, instance)
	}
	model.MCPFor = func(key, step string) []string {
		return declaredForLeaf(state.leaves[key], step)
	}
	model.Rows, model.ReadAt = state.rowsOf(), time.Now().UTC()
	if state.err != nil {
		model.Err = state.err.Error()
	} else if len(model.Rows) > 0 {
		model.Records = state.recordsOf(model.Rows[0].Key)
		model.LogNames = model.Records.Collections
		if len(model.LogNames) > 0 {
			model.LogName = model.LogNames[0]
			model.Log = state.logsOf(model.Rows[0].Key, model.LogName)
		}
	}
	fmt.Println(model.Frame(160, 30, !noColour))
	return nil
}

// runTUI hands the live view to the terminal, refreshing it on the interval.
func runTUI(root *registry.Root, interval time.Duration, noColour bool) error {
	current := liveState{}
	model := &tui.Model{Root: root.Path()}
	model.Analyse = func(key string) []tui.AnalysisLine {
		instance, _ := current.instances[key]
		return analyseIssue(current.leaves[key], key, instance.Issue, instance)
	}
	model.MCPFor = func(key, step string) []string {
		return declaredForLeaf(current.leaves[key], step)
	}
	store := transitionStorePath(root)
	transitions := loadTransitions(store, transitionWindow, time.Now().UTC())
	// A removed succeeded link is an acknowledgement, not a disappearing live
	// step: drop the transition memory too so the row does not come back as
	// "transitioning" for the rest of the window.
	model.Remove = func(key string) error {
		if err := root.RemoveSucceeded(key); err != nil {
			return err
		}
		delete(transitions.last, key)
		transitions.save(store)
		return nil
	}
	refresh := func() ([]tui.Row, time.Time, string) {
		current = transitions.apply(readLive(root), time.Now().UTC())
		transitions.save(store)
		readAt := time.Now().UTC()
		if current.err != nil {
			// The previous rows are kept: an unreadable registry is not an empty
			// fleet, and the title marks the view stale.
			return nil, readAt, current.err.Error()
		}
		return current.rowsOf(), readAt, ""
	}
	return tui.Run(model, refresh, recordsFunc(&current), logsFunc(&current), statsFunc(&current), journalFunc(&current), interval, noColour)
}

// liveState is one read of the live view: the concluded rows, and the leaves and
// instances they came from, so the selected row's record can be read without
// reading every leaf.
type liveState struct {
	document  render.Live
	leaves    map[string]*registry.Leaf
	instances map[string]render.Instance
	err       error
}

// readLive reads every live link and concludes about it.
//
// It reads only what the board shows: the liveness row, the supervisor row, and —
// for a leaf whose verdict is not working — the intervention collection. A leaf
// whose verdict is working never pays for the rest.
func readLive(root *registry.Root) liveState {
	document, leaves, err := scanLive(root)
	state := liveState{document: document, leaves: leaves, err: err, instances: map[string]render.Instance{}}
	for _, instance := range document.Instances {
		state.instances[instance.Key] = instance
	}
	return state
}

// processIssue is the issue the run's process row recorded, when the live row
// does not name one itself.
func processIssue(instance render.Instance) string {
	if instance.Process == nil {
		return ""
	}
	return instance.Process.Issue
}

// stepOf is the step the job's newest instance served: the liveness row's step,
// or the supervisor's when the liveness row recorded none. It is the same first
// field the record's history row shows.
func stepOf(instance render.Instance) string {
	if instance.Step != "" {
		return instance.Step
	}
	if instance.Process != nil {
		return instance.Process.Step
	}
	return ""
}

// rowsOf renders the job rows.
//
// Each row carries the use its own log measured, so the board answers what an
// instance has spent without opening its record. The read is the same one the
// history block uses; a row whose leaf or journal cannot be read shows dashes,
// never zeros, because an unreadable log is not an idle one.
func workflowText(instance render.Instance) string {
	if instance.Workflow == nil {
		return "not recorded"
	}
	return render.DisplayWorkflow(string(instance.Workflow.State))
}

func (s liveState) rowsOf() []tui.Row {
	rows := make([]tui.Row, 0, len(s.document.Instances))
	for _, instance := range s.document.Instances {
		row := tui.Row{
			Key: instance.Key, Verdict: instance.Verdict,
			Workflow: workflowText(instance),
			Idle:     instance.Idle, Step: stepOf(instance),
			Instance: instance.Instance,
		}
		if leaf := s.leaves[instance.Key]; leaf != nil {
			if measured, err := leaf.UsageStat(); err == nil {
				running := measured.Running && (instance.Verdict == "working" || instance.Verdict == "stalled")
				row.Usage = &tui.JobUsage{
					TotalTokens:   measured.InputTokens + measured.OutputTokens,
					ToolCalls:     measured.ToolCalls,
					Agents:        measured.Agents,
					Wall:          measured.Wall,
					WallAt:        measured.WallAt,
					Running:       running,
					CostUSD:       measured.CostUSD,
					CostEstimated: measured.CostEstimated,
				}
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// logsFunc binds the log reader to the state a refresh replaces, for the same
// reason recordsFunc exists: a method value would capture a copy.
func logsFunc(current *liveState) tui.Logs {
	return func(key, collection string) []string { return current.logsOf(key, collection) }
}

// statsFunc binds the per-instance metric read to the state a refresh replaces.
func statsFunc(current *liveState) tui.Stats {
	return func(key, instance string) tui.HistoryStat {
		leaf := current.leaves[key]
		if leaf == nil {
			return tui.HistoryStat{Err: "the leaf is no longer selected"}
		}
		stat, err := leaf.HistoryStat(instance)
		if err != nil {
			return tui.HistoryStat{Err: err.Error()}
		}
		return tui.HistoryStat{
			Start: stat.Start, End: stat.End, Running: stat.Running, Wall: stat.Wall,
			CostUSD: stat.CostUSD, CostEstimated: stat.CostEstimated,
			InputTokens: stat.InputTokens, CachedTokens: stat.CachedTokens,
			OutputTokens: stat.OutputTokens, ReasoningTokens: stat.ReasoningTokens,
			ToolCalls: stat.ToolCalls,
		}
	}
}

// journalFunc binds the raw journal reader to the state a refresh replaces.
func journalFunc(current *liveState) tui.Journal {
	return func(key, instance, callID string) []string {
		return current.journalOf(key, instance, callID)
	}
}

// recordsFunc binds the record reader to the state a refresh replaces.
//
// A method value will not do: x.M evaluates and saves its receiver, so
// `current.recordsOf` bound before the first read would answer from the zero state
// for the life of the view and the pane would stay empty. A closure reads the
// variable at call time.
func recordsFunc(current *liveState) tui.Details {
	return func(key string) tui.Record { return current.recordsOf(key) }
}

// logLimit bounds how many rows of each collection the log pane reads.
const logLimit = 40

// journalOf reads the journal entry for one tool call of the selected job.
func (s liveState) journalOf(key, instance, callID string) []string {
	leaf := s.leaves[key]
	if leaf == nil {
		return nil
	}
	lines, err := leaf.JournalEntry(instance, callID)
	if err != nil {
		return []string{"journal unreadable: " + err.Error()}
	}
	return lines
}

// logsOf reads one collection of the selected job.
func (s liveState) logsOf(key, collection string) []string {
	leaf := s.leaves[key]
	if leaf == nil {
		return nil
	}
	// An MCP node names a server of one history instance, not a collection: the
	// pane states what the step launched and what the process is doing now.
	if strings.HasPrefix(collection, "mcp/") {
		return s.mcpDetail(leaf, collection)
	}
	lines, err := leaf.Log(collection, logLimit)
	if err != nil {
		return []string{"log unreadable: " + err.Error()}
	}
	return lines
}

// mcpDetail states one MCP server of a history instance: what the step declared
// and launched, and the statistics that show whether the process is doing
// anything now. The node is built by name, so the pane can reach a server of a
// step that is no longer running without reading its journal.
func (s liveState) mcpDetail(leaf *registry.Leaf, name string) []string {
	parts := strings.SplitN(strings.TrimPrefix(name, "mcp/"), "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return []string{"mcp unreadable: " + name + " names no instance and server"}
	}
	instance, server := parts[0], parts[1]
	spans, _, err := leaf.Sessions(0)
	if err != nil {
		return []string{"mcp unreadable: " + err.Error()}
	}
	var span *registry.SessionSpan
	for index := range spans {
		if spans[index].Instance == instance {
			span = &spans[index]
			break
		}
	}
	if span == nil {
		return []string{"mcp unreadable: " + instance + " is not a history instance"}
	}
	if span.Storage == nil || span.Storage.RunDir == "" {
		return []string{"mcp unreadable: the history row records no run directory"}
	}
	runDir := span.Storage.RunDir
	declared, known := declaredServers(runDir, span.Step)
	launched := launchedServers(runDir, span.Step)[server]
	lines := []string{
		"mcp       " + server,
		"step      " + valueOr(span.Step),
		"instance  " + instance,
	}
	mentioned := false
	for _, candidate := range declared {
		if candidate == server {
			mentioned = true
		}
	}
	switch {
	case mentioned:
		lines = append(lines, "declared  yes — the route names it for "+stateOf(span.Step))
	case known:
		lines = append(lines, "declared  no — the route names "+valueOr(strings.Join(declared, ", ")))
	default:
		lines = append(lines, "declared  unknown — the route was not read")
	}
	if launched == nil {
		lines = append(lines, "launched  no — the step recorded no process")
		return lines
	}
	lines = append(lines, "launched  yes")
	if launched.Commit != "" {
		lines = append(lines, "commit    "+launched.Commit)
	}
	lines = append(lines, fmt.Sprintf("pid       %d", launched.PID))
	stats, alive := processUsage(launched.PID)
	if !alive {
		lines = append(lines, "process   gone — the process is no longer running")
	} else {
		lines = append(lines, "process   "+serverStatsText(launched.PID, stats))
	}
	// The server's own output is captured while it runs: that is the log this
	// node exists to show, and the summary above is only its cover.
	output := serverOutput(runDir, span.Step, instance, server, serverOutputLines)
	if len(output) == 0 {
		return append(lines, "", "output    (nothing captured)")
	}
	lines = append(lines, "", "── output ──")
	return append(lines, output...)
}

// recordsOf renders the selected job's whole record: the producers' records in
// the pane's order, gateway status first. Only the selected row is ever asked
// for.
func (s liveState) recordsOf(key string) tui.Record {
	if key == "" {
		return tui.Record{}
	}
	instance, known := s.instances[key]
	if !known {
		return tui.Record{}
	}
	leaf := s.leaves[key]
	if leaf == nil {
		// The leaf is absent, but the row still carries what its own instance
		// recorded: the issue it serves, its session identity, and the gateway's
		// status. A read that failed is reported first, with its reason.
		whole := gatewayRecord(instance)
		whole = append(whole, hartebeestRecord(nil, instance)...)
		whole = append(whole, klipspringerRecord(nil, instance)...)
		if instance.Error != "" {
			whole = append([]string{"unreadable: " + instance.Error}, whole...)
		}
		return tui.Record{Whole: whole, Workflow: render.WorkflowLines(instance.Workflow)}
	}
	hartebeest := hartebeestRecord(leaf, instance)
	klipspringer := klipspringerRecord(leaf, instance)
	blesbok := blesbokRecord(leaf, instance)
	collections, _ := leaf.Collections()
	// The local snapshots live outside the registry but are part of the leaf's
	// current record, so the log strip exposes them beside the collections when
	// the storage root resolves.
	collections = append(collections, leaf.LocalLogNames()...)
	// Every past instance carries its own log. They are not strip entries: the
	// history row selects its instance's log, and the pane's title names it.
	historyLogs := []string{}
	if spans, _, err := leaf.Sessions(0); err == nil {
		for _, span := range spans {
			if span.Instance == "" {
				continue
			}
			// The archivist writes a report, not a tool log: its history line
			// selects that instance's archive record, the step evidence the
			// leaf's @state row names.
			if span.Agent == "archivist" {
				historyLogs = append(historyLogs, "history/"+span.Instance+".md")
				continue
			}
			if span.Storage != nil {
				historyLogs = append(historyLogs, "history/"+span.Instance+".log")
			}
		}
	}
	// The whole record leads with the gateway's verdict and state, then the route
	// and session identity, and ends with the instance history that Klipspringer
	// carries. A complete history can be long; the status the operator acts on
	// must not be pushed off the pane by it.
	whole := make([]string, 0, len(blesbok)+len(hartebeest)+len(klipspringer))
	workflow := render.WorkflowLines(instance.Workflow)
	if instance.WorkflowError != "" {
		workflow = append(workflow, "workflow   refused: "+instance.WorkflowError)
	}
	whole = append(whole, blesbok...)
	whole = append(whole, hartebeest...)
	whole = append(whole, klipspringer...)
	suspension, blocked := "", ""
	switch instance.Verdict {
	case render.SuspendedVerdict:
		suspension = suspensionExplanation(leaf, instance)
	case render.BlockedVerdict:
		blocked = blockedExplanation(instance)
	}
	return tui.Record{Whole: whole, Collections: collections, HistoryLogs: historyLogs,
		RoleDescriptions: roleDescriptions(leaf), Suspension: suspension, Blocked: blocked,
		Workflow: workflow}
}

// blockedExplanation states why a parked route is waiting on a lease. The
// reason already names the held resource, so it is quoted rather than
// paraphrased; the acknowledgement is the same as any parked route's.
func blockedExplanation(instance render.Instance) string {
	if strings.TrimSpace(instance.Reason) == "" {
		return ""
	}
	note := fmt.Sprintf("The route stopped at %s (%s) waiting for a lease: %s.",
		valueOr(instance.Step), valueOr(instance.Agent), instance.Reason)
	note += " A new run, or removing the _suspended link, acknowledges it."
	return note
}

// suspensionExplanation states why a parked route left the live set: the run,
// the step and agent that recorded the stop, how long the visit ran, and the
// reason. An abandoned terminal records only "state is terminal"; the stop that
// led into it carries the actual cause, so it is named too, and the archivist's
// evidence is cited when the row names one.
func suspensionExplanation(leaf *registry.Leaf, instance render.Instance) string {
	if leaf == nil {
		return ""
	}
	states, total, err := leaf.RouteStates(20)
	if err != nil || total == 0 || len(states) == 0 {
		// A legacy leaf has no route history; the instance still carries the
		// verdict's reason, so say that rather than nothing.
		if strings.TrimSpace(instance.Reason) == "" {
			return ""
		}
		return fmt.Sprintf("The route stopped at %s (%s): %s.",
			valueOr(instance.Step), valueOr(instance.Agent), instance.Reason)
	}
	row := states[0]
	if row.Run == "" || row.Step == "" {
		// The newest row is not the route row this instance was parked on; the
		// instance's own fields still state the recorded reason.
		return fmt.Sprintf("The route stopped at %s (%s): %s.",
			valueOr(instance.Step), valueOr(instance.Agent), valueOr(instance.Reason))
	}
	var last *records.RouteState
	// The negative terminal is the route state "abandoned"; its own row completes
	// with "state is terminal", so the stop that led into it carries the cause.
	if row.Terminal && row.To == "abandoned" {
		for index := 1; index < len(states); index++ {
			if states[index].Run != row.Run {
				break
			}
			if outcome := states[index].Outcome; outcome == records.RouteStopped || outcome == records.RouteFailed {
				last = &states[index]
				break
			}
		}
	}
	var note strings.Builder
	switch {
	case last != nil:
		fmt.Fprintf(&note, "Run %s reached the negative terminal %s at %s (%s) after %s. The last visit stopped at %s (%s) after %s: %s.",
			row.Run, row.To, row.Step, valueOr(row.Agent), durationText(row.DurationMs),
			last.Step, valueOr(last.Agent), durationText(last.DurationMs), last.Reason)
	case row.Terminal:
		fmt.Fprintf(&note, "Run %s reached the terminal %s at %s (%s) after %s: %s.",
			row.Run, row.To, row.Step, valueOr(row.Agent), durationText(row.DurationMs), valueOr(row.Reason))
	default:
		fmt.Fprintf(&note, "Run %s stopped at %s (%s) after %s: %s.",
			row.Run, row.Step, valueOr(row.Agent), durationText(row.DurationMs), valueOr(row.Reason))
	}
	if len(row.Evidence) > 0 {
		fmt.Fprintf(&note, " Archive: %s.", row.Evidence[0])
	}
	note.WriteString(" A new run, or removing the _suspended link, acknowledges it.")
	return note.String()
}

// durationText renders a route visit's duration for prose. A row that recorded
// none says so rather than showing a zero that reads as instant.
func durationText(milliseconds int64) string {
	if milliseconds <= 0 {
		return "an unrecorded time"
	}
	return (time.Duration(milliseconds) * time.Millisecond).Truncate(time.Second).String()
}

// roleDescriptions reads the purpose the run's agents configuration records for
// each role.
//
// The run's session names the run directory it wrote, and the planning receipt
// beside it names the configuration the run was planned with. That is the
// configuration whose roles the record names; a leaf that recorded no run, or a
// configuration that cannot be read, carries no purposes rather than invented
// ones. The registry itself does not carry a role's purpose, so this is the one
// reference the description column reads from outside the leaf.
func roleDescriptions(leaf *registry.Leaf) map[string]string {
	if leaf == nil {
		return nil
	}
	session, err := leaf.ReadySession()
	if err != nil || session == nil || session.Storage == nil {
		return nil
	}
	runDir := session.Storage.RunDir
	if runDir == "" {
		runDir = session.Storage.LogDir
	}
	if runDir == "" {
		return nil
	}
	var receipt struct {
		ConfigPath string `json:"configPath"`
	}
	raw, err := os.ReadFile(filepath.Join(runDir, "planning.json"))
	if err != nil || json.Unmarshal(raw, &receipt) != nil || strings.TrimSpace(receipt.ConfigPath) == "" {
		return nil
	}
	purposes, err := roles.Read(receipt.ConfigPath)
	if err != nil {
		return nil
	}
	return purposes
}

// hartebeestRecord is the job as the leaf addresses it, plus the current route
// state when Hartebeest published one.
func hartebeestRecord(leaf *registry.Leaf, instance render.Instance) []string {
	issue := instance.Issue
	if issue == "" {
		issue = processIssue(instance)
	}
	lines := []string{"issue     " + valueOr(issue)}
	if leaf != nil {
		lines = append(lines, "leaf      "+leaf.Rel)
	}
	if leaf != nil {
		if route, err := leaf.LastRouteState(); err != nil {
			lines = append(lines, "route     unreadable: "+err.Error())
		} else if route != nil {
			lines = append(lines, fmt.Sprintf("route     run=%s %s → %s · %s · seq=%d",
				valueOr(route.Run), valueOr(route.From), valueOr(route.To), valueOr(string(route.Outcome)), route.Seq))
			if route.Decision != "" || route.Reason != "" {
				lines = append(lines, "result    "+valueOr(route.Decision)+" "+valueOr(route.Reason))
			}
			if route.Terminal {
				lines = append(lines, "terminal  true")
			}
		}
	}
	if instance.LeaseError != "" {
		lines = append(lines, "lease     refused: "+instance.LeaseError)
	} else if instance.Lease != nil {
		for _, line := range render.LeaseLines(instance.Lease) {
			lines = append(lines, strings.Replace(line, "lease   ", "lease     ", 1))
		}
	}
	if instance.Queue != nil {
		lines = append(lines, fmt.Sprintf("queue     ticket %d %s", instance.Queue.Ticket, instance.Queue.State))
		if len(instance.Queue.Blockers) > 0 {
			lines = append(lines, "          blocked by "+strings.Join(instance.Queue.Blockers, ", "))
		}
	}
	if instance.AttemptError != "" {
		lines = append(lines, "attempt   refused: "+instance.AttemptError)
	} else if instance.Attempt != nil {
		lines = append(lines, "attempt   "+render.AttemptSummary(instance.Attempt))
	}
	if line := convergenceLine(leaf); line != "" {
		lines = append(lines, line)
	}
	return lines
}

// convergenceLine counts the feature-review rounds in the current run. Two
// rounds are already worth seeing: the work has been reviewed twice, whether
// the second review accepted it or the convergence route took it to disposition.
// The latest decision is included so the reader knows what the second review
// decided.
func convergenceLine(leaf *registry.Leaf) string {
	if leaf == nil {
		return ""
	}
	states, total, err := leaf.RouteStates(50)
	if err != nil || total == 0 {
		return ""
	}
	run := states[0].Run
	rounds := 0
	latest := ""
	for _, row := range states {
		if row.Run != run {
			break
		}
		if row.From == "feature-reviewed" {
			rounds++
			if latest == "" {
				latest = row.Decision
			}
		}
	}
	if rounds < 2 || latest == "approve" {
		return ""
	}
	line := fmt.Sprintf("cycle     %d review rounds", rounds)
	if latest != "" {
		line += " · latest " + latest
	}
	return line
}

// klipspringerRecord is the session: the role it served, the process table, and
// every instance that has worked this issue.
func klipspringerRecord(leaf *registry.Leaf, instance render.Instance) []string {
	agent := instance.Agent
	process := instance.Process
	if process != nil && agent == "" {
		agent = process.Agent
	}
	step := stepOf(instance)
	lines := []string{
		"role      " + valueOr(agent),
		"step      " + valueOr(step),
	}
	if process == nil {
		// The process table is an optional record; the history below is not. A
		// finished route's last supervision is usually present, but a legacy leaf
		// may have none, and the history must still be readable.
		lines = append(lines, "process   (no @supervision row)")
	} else {
		if process.Instance != "" {
			lines = append(lines, "instance  "+process.Instance)
		}
		lines = append(lines, fmt.Sprintf("pid       %d alive=%t rss=%s cpu=%s openFiles=%d",
			process.PID, process.Alive, records.Mebibytes(process.RSSBytes), records.CPUTime(process.CPUTicks), process.OpenFiles))
		lines = append(lines, fmt.Sprintf("journal   seq=%d age=%s",
			process.JournalSeq, (time.Duration(process.JournalAgeMs)*time.Millisecond).Truncate(time.Second)))
		if instance.SessionID != "" {
			// The runtime Klipspringer launched, named by the session the gateway is
			// speaking to. The registry carries the session, not the runtime version.
			lines = append(lines, "opencode  "+instance.SessionID)
		}
		if process.Run != "" {
			// The supervisor's run key names Klipspringer's raw evidence directory, not
			// an address in this registry: leaves are issue-addressed and runs are not.
			lines = append(lines, "evidence  "+process.Run)
		}
	}
	if leaf != nil {
		spans, total, err := leaf.Sessions(0)
		switch {
		case err != nil:
			lines = append(lines, "history   unreadable: "+err.Error())
		case total > 0:
			lines = append(lines, historyLines(spans, total, instance, spanServers(leaf, spans))...)
		}
	}
	return lines
}

// historyLines formats every instance that has worked the issue, newest first,
// in aligned columns: step, agent, instance, then the outcome. The section is one
// record and the reader compares rows, so each field starts at the same column on
// every row and the whole history is present — the pane scrolls, it does not
// truncate.
// historySpan is one aligned history row before the wall column is measured.
type historySpan struct {
	step, agent, instance string
	// status is the outcome without the wall: running, no stop row, or
	// stopped <reason>[ exit=N].
	status string
	// wallMs is the recorded wall time, or zero when the span has none.
	wallMs int64
}

func historyLines(spans []registry.SessionSpan, total int, current render.Instance, servers map[string][]string) []string {
	rows := make([]historySpan, 0, len(spans))
	stepWidth, agentWidth, instanceWidth := 0, 0, 0
	prefixWidth, hourWidth := 0, 0
	now := time.Now()
	for _, span := range spans {
		row := spanFields(span, current, now)
		rows = append(rows, row)
		stepWidth = max(stepWidth, len(row.step))
		agentWidth = max(agentWidth, len(row.agent))
		instanceWidth = max(instanceWidth, len(row.instance))
		if row.wallMs <= 0 {
			continue
		}
		prefixWidth = max(prefixWidth, len(row.status))
		if hours := row.wallMs / 3600000; hours > 0 {
			hourWidth = max(hourWidth, digits(hours))
		}
	}
	lines := []string{fmt.Sprintf("history   %d instance(s), newest first", total)}
	for _, row := range rows {
		status := row.status
		if row.wallMs > 0 {
			// The wall starts at the same column on every stopped row, and the
			// minutes and seconds fields are fixed width, so the unit letters line
			// up down the history.
			status += strings.Repeat(" ", prefixWidth-len(row.status)) + " wall=" + formatWall(row.wallMs, hourWidth)
		}
		// The servers a step names are part of what the row is: a reader looking
		// for the step that ran the tool reads them here, and the arrows reach
		// each one as a node of its own.
		trail := ""
		if named := servers[row.instance]; len(named) > 0 {
			// Two cells around every name: the node mark spends one on each side
			// of the chosen name, and the row keeps its width and its gaps.
			trail = "  mcp  " + strings.Join(named, "  ")
		}
		lines = append(lines, "          "+
			padRight(row.step, stepWidth)+"  "+
			padRight(row.agent, agentWidth)+"  "+
			padRight(row.instance, instanceWidth)+"  "+
			status+trail)
	}
	return lines
}

// serverOutputLines bounds how much of a server's captured output the node
// shows. The whole capture can be hundreds of thousands of lines; the pane is a
// reader, not an archive.
const serverOutputLines = 40

// serverOutput reads the newest captured lines the step's launcher recorded for
// one server. Klipspringer captures every process of the step — the gateway, the
// runtime and each MCP server — as process.output rows in its own journal, and
// the server's own name selects it. Only the tail of each segment is read: a
// suite can print tens of thousands of lines, and the pane asks for a screenful.
func serverOutput(runDir, step, instance, server string, limit int) []string {
	if runDir == "" || step == "" || instance == "" || server == "" || limit <= 0 {
		return nil
	}
	pattern := filepath.Join(runDir, "steps", step, "klipspringer", "raw", "*", "*", instance, "journal", "*.jsonl")
	segments, err := filepath.Glob(pattern)
	if err != nil || len(segments) == 0 {
		return nil
	}
	sort.Strings(segments)
	var found []string
	for index := len(segments) - 1; index >= 0 && len(found) < limit; index-- {
		found = append(found, tailProcessOutput(segments[index], server, limit-len(found))...)
	}
	// The segments were walked newest first, and so were the lines within each:
	// the pane reads a log newest first, like every other record here.
	return found
}

// tailProcessOutput reads the last lines of one journal segment that the named
// process wrote. It seeks into the tail rather than parsing the file: the
// capture of a running step is large and only its end is on screen.
func tailProcessOutput(path, server string, limit int) []string {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil
	}
	const window = 256 << 10
	offset := info.Size() - window
	if offset < 0 {
		offset = 0
	}
	if _, err = file.Seek(offset, 0); err != nil {
		return nil
	}
	body, err := io.ReadAll(file)
	if err != nil {
		return nil
	}
	lines := strings.Split(string(body), "\n")
	// A tail that starts mid-record begins with a partial line: it is dropped
	// unless the window reached the file's start.
	if offset > 0 && len(lines) > 0 {
		lines = lines[1:]
	}
	var found []string
	for index := len(lines) - 1; index >= 0 && len(found) < limit; index-- {
		raw := strings.TrimSpace(lines[index])
		if raw == "" {
			continue
		}
		var row struct {
			Kind      string `json:"kind"`
			Timestamp string `json:"timestamp"`
			Data      struct {
				Name    string `json:"name"`
				Channel string `json:"channel"`
				Text    string `json:"text"`
			} `json:"data"`
		}
		if json.Unmarshal([]byte(raw), &row) != nil || row.Kind != "process.output" || row.Data.Name != server {
			continue
		}
		text := strings.TrimRight(row.Data.Text, "\n")
		if text == "" {
			continue
		}
		found = append(found, fmt.Sprintf("%s %-6s %s", clockOf(row.Timestamp), row.Data.Channel, text))
	}
	return found
}

// spanServers reads the MCP servers each instance named: the route's declaration
// for its step, then any server it launched that the route does not name. The
// question is what the step was meant to have and what it actually started, and a
// step that names none is absent from the map.
func spanServers(leaf *registry.Leaf, spans []registry.SessionSpan) map[string][]string {
	if leaf == nil {
		return nil
	}
	servers := make(map[string][]string, len(spans))
	for _, span := range spans {
		if span.Instance == "" || span.Step == "" || span.Storage == nil || span.Storage.RunDir == "" {
			continue
		}
		// The span's Run is Klipspringer's evidence key, not the run directory:
		// the storage row names the run the step directory sits in.
		runDir := span.Storage.RunDir
		declared, _ := declaredServers(runDir, span.Step)
		names := append([]string(nil), declared...)
		seen := map[string]bool{}
		for _, name := range names {
			seen[name] = true
		}
		for name := range launchedServers(runDir, span.Step) {
			if !seen[name] {
				names = append(names, name)
				seen[name] = true
			}
		}
		if len(names) > 0 {
			sort.Strings(names[1:])
			servers[span.Instance] = names
		}
	}
	return servers
}

// spanFields splits one instance span into the columns the history aligns.
func spanFields(span registry.SessionSpan, current render.Instance, now time.Time) historySpan {
	row := historySpan{step: span.Step, agent: valueOr(span.Agent), instance: span.Instance}
	if row.step == "" {
		row.step = "-"
	}
	// The current instance is only "running" while its route is live. A finished
	// route's last instance completed without a stop row, and labelling it running
	// would contradict the status above it.
	finished := current.Verdict == render.SuspendedVerdict ||
		current.Verdict == render.BlockedVerdict || current.Verdict == render.SucceededVerdict
	switch {
	case span.Instance != "" && span.Instance == current.Instance && !finished && !span.Stopped:
		row.status = "running"
		// A running visit has a wall too: it starts when the instance did and
		// ticks while the row is on screen, in the same column as a stopped
		// visit's. The reader compares a live visit with the ones before it.
		if started, err := time.Parse(time.RFC3339Nano, span.StartedAt); err == nil {
			row.wallMs = now.Sub(started).Milliseconds()
		}
	case span.Instance != "" && span.Instance == current.Instance && finished && !span.Stopped:
		row.status = "last instance"
	case !span.Stopped:
		// No stop row and not the current instance: the process left without
		// recording an ending, which is what a kill looks like.
		row.status = "no stop row"
	default:
		row.status = "stopped " + valueOr(span.StopReason)
		if span.ExitCode != 0 {
			row.status += fmt.Sprintf(" exit=%d", span.ExitCode)
		}
		row.wallMs = span.WallMs
	}
	return row
}

// formatWall renders a wall time in fixed columns. Minutes and seconds are two
// cells wide, so the `m` and `s` units sit at the same column on every row. An
// hours field is reserved only when the record has an hour-long span; the rows
// below an hour pad it with a zero so the units still line up.
func formatWall(wallMs int64, hourWidth int) string {
	total := wallMs / 1000
	hours := total / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60
	if hourWidth > 0 {
		return fmt.Sprintf("%*dh%2dm%2ds", hourWidth, hours, minutes, seconds)
	}
	return fmt.Sprintf("%2dm%2ds", minutes, seconds)
}

// digits counts the decimal digits of a non-negative number.
func digits(value int64) int {
	count := 1
	for value >= 10 {
		value /= 10
		count++
	}
	return count
}

// padRight pads an ASCII identifier to width so the next column starts at the
// same place on every row.
func padRight(text string, width int) string {
	if len(text) >= width {
		return text
	}
	return text + strings.Repeat(" ", width-len(text))
}

// gatewayRecord is what the gateway itself reported: its verdict, its state and
// idleness, and the model work in flight. It reads only the instance, so it is
// also the record of a row whose leaf is absent.
func gatewayRecord(instance render.Instance) []string {
	lines := []string{"verdict   " + instance.Verdict + " (" + instance.Reason + ")"}
	if instance.State != "" || instance.Idle != "" {
		lines = append(lines, "state     "+valueOr(instance.State)+" · idle "+valueOr(instance.Idle))
	}
	if instance.Refusal != "" {
		lines = append(lines, "refusal   "+instance.Refusal)
	}
	if instance.Model != "" {
		lines = append(lines, "model     "+instance.Model)
	}
	if progress := instance.SinceStart; progress != nil {
		lines = append(lines, fmt.Sprintf(
			"progress  reasoning=%d content=%d toolArgs=%d endedToolCalls=%d turns=%d frames=%d seq=%d",
			progress.ReasoningChars, progress.ContentChars, progress.ToolArgChars,
			progress.EndedToolCalls, progress.Turns, progress.Frames, instance.ProgressSeq))
	}
	if instance.Message != "" {
		lines = append(lines, "message   "+instance.Message)
	}
	return lines
}

// blesbokRecord is the gateway: what it was doing, on which model, and how its
// last turn ended.
func blesbokRecord(leaf *registry.Leaf, instance render.Instance) []string {
	lines := gatewayRecord(instance)
	if session, err := leaf.Session(); err == nil && session != nil {
		detail := "session   " + string(session.Kind)
		if collections := session.CoveredCollections(); len(collections) > 0 {
			detail += " records " + strings.Join(collections, ",")
		}
		if issues := session.CoveredIssues(); len(issues) > 0 {
			detail += " covers " + strings.Join(issues, ",")
		}
		if session.LiveKey != "" {
			detail += " liveKey=" + session.LiveKey
		}
		lines = append(lines, detail)
		if session.Kind == records.SessionStop {
			lines = append(lines, fmt.Sprintf("ended     %s exit=%d wallMs=%d treeKilled=%s logFailures=%d",
				valueOr(session.Reason), session.ExitCode, session.WallMs,
				valueOr(session.TreeKilled.String()), session.LogFailures))
		}
	}
	telemetry, telemetryErr := leaf.CurrentTelemetry()
	if telemetryErr == nil && telemetry.Tools != nil {
		tools := telemetry.Tools
		detail := fmt.Sprintf("tools     %s phase=%s callId=%s inputCharsSoFar=%d",
			valueOr(tools.Tool), tools.Phase, valueOr(tools.CallID), tools.InputCharsSoFar)
		if tools.Source != "" {
			detail += " source=" + tools.Source
		}
		lines = append(lines, detail)
	}
	// The servers the step launched are the other half of a tool call: a call in
	// flight is working if the process behind it is, and lost if it is not.
	if issueDir, ok := leaf.DerivedIssueDir(); ok && instance.Step != "" {
		if runDir := newestRunDir(issueDir); runDir != "" {
			for _, line := range serverLines(runDir, instance.Step) {
				lines = append(lines, line.Text)
			}
		}
	}
	if telemetryErr == nil && telemetry.Provider != nil {
		if outcome, basis, err := records.ClassifyTurn(*telemetry.Provider); err == nil {
			lines = append(lines, "turn      "+string(outcome)+" — "+basis)
		}
	}
	if telemetryErr == nil && telemetry.Summary != nil {
		summary := telemetry.Summary
		lines = append(lines, fmt.Sprintf("summary   turns=%d modelCalls=%d toolCalls=%d longestTurnMs=%d longestGapMs=%d",
			summary.Turns, summary.ModelCalls, summary.ToolCalls, summary.LongestTurnMs, summary.LongestGapMs))
	}
	if telemetryErr != nil {
		lines = append(lines, "telemetry unreadable: "+telemetryErr.Error())
	}
	newest, recorded, err := leaf.LastIntervention()
	switch {
	case err != nil:
		lines = append(lines, "tried     unreadable: "+err.Error())
	case newest == nil && !recorded:
		lines = append(lines, "tried     not recorded — the leaf has no @interventions collection")
	case newest == nil:
		lines = append(lines, "tried     nothing — the collection exists and holds no help attempt")
	default:
		lines = append(lines, "tried     "+newest.Label()+" ("+valueOr(newest.Source)+") "+valueOr(newest.OutcomeText())+" "+valueOr(newest.Reason))
	}
	if instance.LogFailures > 0 {
		lines = append(lines, fmt.Sprintf("lost      logFailures=%d — the record itself is incomplete", instance.LogFailures))
	}
	// The leaf's collections are not repeated here: the log strip above the record
	// is that list, and it is the one a reader can act on. Printing them again also
	// reused the "leaf" label for something that is not the leaf's address.
	return lines
}

// valueOr renders a field, or a dash when it is absent.
func valueOr(text string) string {
	if strings.TrimSpace(text) == "" {
		return "-"
	}
	return text
}

func showCommand(args []string) error {
	flags := flag.NewFlagSet("show", flag.ExitOnError)
	rootPath := rootFlag(flags)
	storageRoot := storageRootFlag(flags)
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
	issue, err := address.Parse(*issueText)
	if err != nil {
		return err
	}
	root, err := openRoot(*rootPath, *storageRoot)
	if err != nil {
		return err
	}
	document := render.Show{Root: root.Path(), ReadAt: stamp(), Issue: issue.String()}
	if pending, queueErr := root.PendingLeases(); queueErr != nil {
		document.QueueError = queueErr.Error()
	} else {
		for index := range pending {
			if pending[index].Issue == issue.String() && pending[index].State.Active() {
				entry := pending[index]
				document.Queue = &entry
				break
			}
		}
	}
	leaf, found, err := root.Leaf(issue)
	if err != nil {
		return err
	}
	document.Found = found
	if found {
		document.Leaf = leaf.Rel
		document.Via = leaf.Via
		decision, current, err := concludeLeaf(leaf)
		if err != nil {
			return err
		}
		instance := instanceOf(leaf.Rel, decision)
		document.Decision = &instance
		document.Workflow = current.Workflow
		document.WorkflowSource = "snapshot"
		if document.Workflow == nil {
			document.Workflow = records.WorkflowFromLease(current.Lease)
			document.WorkflowSource = ""
			if document.Workflow != nil {
				document.WorkflowSource = "lease"
			}
		}
		workflow, source, attempt, attemptErr := resolveCurrentAttempt(leaf, issue.String(), document.Workflow)
		document.Attempt = attempt
		if attemptErr != nil {
			document.AttemptError = attemptErr.Error()
		}
		if source != "" {
			document.Workflow = workflow
			document.WorkflowSource = source
			instance.Workflow = workflow
			instance.WorkflowSource = source
		}
		document.WorkflowError = current.WorkflowError
		document.StateDir = current.StateDir
		document.LivenessSource = string(current.LivenessSource)
		document.SupervisionSource = string(current.SupervisionSource)
		document.State, document.StateTotal, err = leaf.RouteStates(showStateLimit)
		if err != nil {
			return err
		}
		if len(document.State) > 0 {
			document.Route = &document.State[0]
			if document.Workflow == nil {
				document.Workflow = workflowFromRouteState(document.Route)
			}
		}
		if document.Session, err = leaf.Session(); err != nil {
			return err
		}
		telemetry, err := leaf.CurrentTelemetry()
		if err != nil {
			return err
		}
		document.TelemetryDir = telemetry.Dir
		document.Tools, document.Summary = telemetry.Tools, telemetry.Summary
		document.Supervision = current.Supervision
		document.Interventions, document.InterventionsRecorded, err = leaf.Interventions()
		if err != nil {
			return err
		}
		if document.Collections, err = leaf.Collections(); err != nil {
			return err
		}
		if finish := telemetry.Provider; finish != nil {
			outcome, basis, err := records.ClassifyTurn(*finish)
			if err != nil {
				return err
			}
			document.Turn = &render.Turn{Outcome: string(outcome), Basis: basis, Request: finish.ReqID}
		}
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteShow(os.Stdout, document)
	return nil
}

// showStateLimit bounds how many route transitions `show` prints. The whole
// history is counted, so a bounded report can say what it left out.
const showStateLimit = 50

func checkCommand(args []string) error {
	flags := flag.NewFlagSet("check", flag.ExitOnError)
	rootPath := rootFlag(flags)
	storageRoot := storageRootFlag(flags)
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
	issue, err := address.Parse(*issueText)
	if err != nil {
		return err
	}
	root, err := openRoot(*rootPath, *storageRoot)
	if err != nil {
		return err
	}
	leaf, found, err := root.Leaf(issue)
	if err != nil {
		return err
	}
	if !found {
		fmt.Printf("%s: no data for this issue\n", issue)
		os.Exit(exitDead)
	}
	decision, err := conclude(leaf)
	if err != nil {
		return err
	}
	fmt.Println(render.VerdictSummary(decision))
	if decision.Refusal != "" {
		fmt.Println(decision.Refusal)
	}
	switch decision.Verdict {
	case records.VerdictWorking:
		os.Exit(exitOK)
	case records.VerdictStalled:
		os.Exit(exitStalled)
	case records.VerdictDead:
		os.Exit(exitDead)
	case records.VerdictUnmeasured:
		os.Exit(exitUnmeasured)
	}
	return nil
}

func agentsCommand(args []string) error {
	flags := flag.NewFlagSet("agents", flag.ExitOnError)
	rootPath := rootFlag(flags)
	agent := flags.String("agent", "", "print only this agent's rows")
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	root, err := openRoot(*rootPath, "")
	if err != nil {
		return err
	}
	rows, err := root.Agents()
	if err != nil {
		return err
	}
	document := render.Index{Root: root.Path(), ReadAt: stamp(), Name: "_index/@agents"}
	for _, row := range rows {
		name := row.Agent
		if name == "" {
			name = row.Role
		}
		if *agent != "" && name != *agent {
			continue
		}
		document.Rows = append(document.Rows, []string{name, row.Run, row.Step, row.Instance, row.Leaf})
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteIndex(os.Stdout, document, []string{"AGENT", "RUN", "STEP", "INSTANCE", "LEAF"})
	return nil
}

func runsCommand(args []string) error {
	flags := flag.NewFlagSet("runs", flag.ExitOnError)
	rootPath := rootFlag(flags)
	run := flags.String("run", "", "print only this run's row")
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	root, err := openRoot(*rootPath, "")
	if err != nil {
		return err
	}
	rows, err := root.Runs()
	if err != nil {
		return err
	}
	document := render.Index{Root: root.Path(), ReadAt: stamp(), Name: "_index/@runs"}
	for _, row := range rows {
		if *run != "" && row.Run != *run {
			continue
		}
		document.Rows = append(document.Rows, []string{row.Run, row.Host, fmt.Sprint(len(row.Leaves)), join(row.Leaves)})
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteIndex(os.Stdout, document, []string{"RUN", "HOST", "LEAVES", "PATHS"})
	return nil
}

// interventionsCommand answers "what was done to help", including the attempts
// that never arrived.
func interventionsCommand(args []string) error {
	flags := flag.NewFlagSet("interventions", flag.ExitOnError)
	rootPath := rootFlag(flags)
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
	issue, err := address.Parse(*issueText)
	if err != nil {
		return err
	}
	root, err := openRoot(*rootPath, "")
	if err != nil {
		return err
	}
	leaf, found, err := root.Leaf(issue)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%s: no data for this issue", issue)
	}
	rows, recorded, err := leaf.Interventions()
	if err != nil {
		return err
	}
	newest := records.NewestHelp(rows)
	if *limit > 0 && len(rows) > *limit {
		rows = rows[len(rows)-*limit:]
	}
	document := render.Interventions{
		Root: root.Path(), ReadAt: stamp(), Issue: issue.String(), Leaf: leaf.Rel,
		Count: len(rows), Rows: rows, Recorded: recorded, Newest: newest,
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteInterventions(os.Stdout, document)
	return nil
}

func verifyCommand(args []string) error {
	flags := flag.NewFlagSet("verify", flag.ExitOnError)
	rootPath := rootFlag(flags)
	storageRoot := storageRootFlag(flags)
	legacy := flags.Bool("legacy", false, "read every leaf under the legacy contract (@liveness/@supervision)")
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	root, err := openRoot(*rootPath, *storageRoot)
	if err != nil {
		return err
	}
	report, err := verify.RunWith(root, verify.Options{Legacy: *legacy})
	if err != nil {
		return err
	}
	worst, any := report.Worst()
	document := render.Verify{
		Root: report.Root, ReadAt: stamp(), Leaves: report.Leaves,
		Worst: string(worst), AnyFinding: any, Findings: report.Findings,
	}
	if *jsonFlag {
		if err := render.WriteJSON(os.Stdout, document); err != nil {
			return err
		}
	} else {
		render.WriteVerify(os.Stdout, document)
	}
	switch worst {
	case verify.Fail:
		os.Exit(exitError)
	case verify.Indeterminate:
		os.Exit(exitIndeterminate)
	}
	return nil
}

func corpusCommand(args []string) error {
	if len(args) == 0 || args[0] != "build" {
		return errors.New("usage: oribi corpus build --out DIR")
	}
	flags := flag.NewFlagSet("corpus build", flag.ExitOnError)
	out := flags.String("out", "", "directory to write the corpus into (required)")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("corpus build requires --out DIR")
	}
	absolute, err := filepath.Abs(*out)
	if err != nil {
		return err
	}
	if err := corpus.Write(absolute); err != nil {
		return err
	}
	fmt.Printf("wrote the conformance storage tree to %s\n", absolute)
	fmt.Printf("  registry root %s (the local state lives beside it)\n", corpus.RegistryRoot(absolute))
	for _, scenario := range corpus.Cases() {
		expect := string(scenario.Expect)
		if expect == "" {
			expect = "turn:" + scenario.Outcome
		}
		fmt.Printf("  %-28s issue #%-3d expect %s\n", scenario.Name, scenario.Issue, expect)
	}
	return nil
}

func join(values []string) string {
	if len(values) == 0 {
		return "-"
	}
	out := values[0]
	for _, value := range values[1:] {
		out += " " + value
	}
	return out
}

// workflowFromRouteState maps a legacy stopped or terminal route row to the
// canonical workflow vocabulary. It reads only what the writer recorded: a stop
// reason, a terminal, or an authorization gap. It never inspects a process or
// Kudu.
func workflowFromRouteState(row *records.RouteState) *records.Workflow {
	if row == nil {
		return nil
	}
	stamp := func(workflow *records.Workflow) *records.Workflow {
		workflow.TS = row.Timestamp()
		return workflow
	}
	if row.Terminal {
		if row.To == "abandoned" {
			return stamp(&records.Workflow{
				State:          records.WorkflowAbandoned,
				AuthorityError: "abandoned without an authorized actor; the writer recorded no abandonedBy",
			})
		}
		return stamp(&records.Workflow{State: records.WorkflowCompleted})
	}
	if row.Outcome != records.RouteStopped {
		return nil
	}
	reason := row.Reason
	lower := strings.ToLower(reason)
	switch {
	case strings.Contains(lower, "lease pending deadline expired"):
		return stamp(&records.Workflow{State: records.WorkflowFailed, LastError: reason})
	case strings.Contains(lower, "lease: acquire"), strings.Contains(lower, "lease pending"),
		strings.Contains(lower, "resources are held"):
		return stamp(&records.Workflow{
			State: records.WorkflowWaitingForLease, LegacyState: "blocked",
			PendingLease: leaseKeysFromReason(reason), LastError: reason,
		})
	default:
		return stamp(&records.Workflow{
			State:    records.WorkflowNeedsHuman,
			Question: "The route stopped; decide whether to continue, revise the plan, or abandon.",
			Finding:  reason,
		})
	}
}

func leaseKeysFromReason(reason string) []string {
	open := strings.Index(reason, "[")
	close := strings.Index(reason, "]")
	if open < 0 || close <= open {
		return nil
	}
	fields := strings.Fields(strings.ReplaceAll(reason[open+1:close], ",", " "))
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if field != "" {
			out = append(out, field)
		}
	}
	return out
}
