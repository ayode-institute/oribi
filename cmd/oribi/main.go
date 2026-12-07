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
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ayode-institute/oribi/internal/address"
	"github.com/ayode-institute/oribi/internal/corpus"
	"github.com/ayode-institute/oribi/internal/decide"
	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/registry"
	"github.com/ayode-institute/oribi/internal/render"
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

Usage:
  oribi live    --root DIR [--json]                    what is running now
  oribi show    --root DIR --issue OWNER/REPO#N [--json]
                                                       one issue's leaf
  oribi check   --root DIR --issue OWNER/REPO#N        the liveness decision
  oribi agents  --root DIR [--agent NAME] [--json]     the instance index
  oribi runs    --root DIR [--run ID] [--json]         the run index
  oribi interventions --root DIR --issue OWNER/REPO#N [--limit N] [--json]
                                                       what was done to help
  oribi verify  --root DIR [--json]                    the writer invariants
  oribi corpus  build --out DIR                        the conformance tree
  oribi version

Exit codes:
  0  success, or verdict working        (verify: every invariant held)
  1  error, or verify found a failure   (verify: fail)
  2  usage error                        (verify: indeterminate; never a pass)
  3  verdict stalled
  4  verdict dead
  5  verdict unmeasured: no @liveness row, and the supervisor says the process is alive
`)
}

func stamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// rootFlag registers and returns the required root flag.
func rootFlag(flags *flag.FlagSet) *string {
	return flags.String("root", "", "registry root (required; absolute)")
}

// openRoot opens the parsed root, refusing an empty value with the reason that
// matters: the root is a launch parameter, not a default.
func openRoot(path string) (*registry.Root, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: --root is required; the registry root is a launch parameter", registry.ErrRoot)
	}
	return registry.Open(path)
}

func noArgs(flags *flag.FlagSet) error {
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return nil
}

// conclude reads one leaf's rows and applies the contract.
func conclude(leaf *registry.Leaf) (decide.Decision, error) {
	liveness, err := leaf.Liveness()
	if err != nil {
		return decide.Decision{}, err
	}
	supervision, err := leaf.Supervision()
	if err != nil {
		return decide.Decision{}, err
	}
	// Cheapest answer first. The intervention record is read only when it can
	// change the report: a working verdict never depends on it, so the fleet view
	// costs one read per live leaf rather than two. A stalled, dead or unmeasured
	// verdict cannot be stated honestly without it.
	decision, err := decide.Decide(liveness, supervision, decide.InterventionState{})
	if err != nil {
		return decision, err
	}
	if decision.Verdict == records.VerdictWorking {
		return decision, nil
	}
	newest, recorded, err := leaf.LastIntervention()
	if err != nil {
		return decide.Decision{}, err
	}
	return decide.Decide(liveness, supervision, decide.InterventionState{Recorded: recorded, Newest: newest})
}

func instanceOf(key string, decision decide.Decision) render.Instance {
	instance := render.Instance{
		Key: key, Verdict: string(decision.Verdict), Reason: string(decision.Reason), Refusal: decision.Refusal,
		InterventionVerdict: string(decision.InterventionVerdict),
		Subject:             string(decision.Subject),
		Intervention:        decision.Intervention,
	}
	if row := decision.Liveness; row != nil {
		instance.Issue = row.Issue.String()
		instance.Agent = row.Agent
		instance.Step = row.Step
		instance.Instance = row.Instance
		instance.State = string(row.State)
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
	return instance
}

func liveCommand(args []string) error {
	flags := flag.NewFlagSet("live", flag.ExitOnError)
	rootPath := rootFlag(flags)
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	root, err := openRoot(*rootPath)
	if err != nil {
		return err
	}
	links, err := root.LiveLinks()
	if err != nil {
		return err
	}
	document := render.Live{Root: root.Path(), ReadAt: stamp(), Links: len(links), Instances: []render.Instance{}}
	for _, link := range links {
		if link.Err != nil {
			// A dangling link is a link: it is reported, and its instance is
			// treated as ended rather than omitted.
			document.Instances = append(document.Instances, render.Instance{
				Key: link.Key, Verdict: string(records.VerdictDead), Reason: string(decide.ReasonNoLiveness), Error: link.Err.Error(),
			})
			continue
		}
		decision, err := conclude(link.Leaf)
		if err != nil {
			document.Instances = append(document.Instances, render.Instance{
				Key: link.Key, Verdict: string(records.VerdictDead), Reason: "unreadable-leaf", Error: err.Error(),
			})
			continue
		}
		document.Instances = append(document.Instances, instanceOf(link.Key, decision))
	}
	if *jsonFlag {
		return render.WriteJSON(os.Stdout, document)
	}
	render.WriteLive(os.Stdout, document)
	return nil
}

func showCommand(args []string) error {
	flags := flag.NewFlagSet("show", flag.ExitOnError)
	rootPath := rootFlag(flags)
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
	root, err := openRoot(*rootPath)
	if err != nil {
		return err
	}
	document := render.Show{Root: root.Path(), ReadAt: stamp(), Issue: issue.String()}
	leaf, found, err := root.Leaf(issue)
	if err != nil {
		return err
	}
	document.Found = found
	if found {
		document.Leaf = leaf.Rel
		document.Via = leaf.Via
		decision, err := conclude(leaf)
		if err != nil {
			return err
		}
		instance := instanceOf(leaf.Rel, decision)
		document.Decision = &instance
		if document.Session, err = leaf.Session(); err != nil {
			return err
		}
		if document.Tools, err = leaf.Tools(); err != nil {
			return err
		}
		if document.Summary, err = leaf.Summary(); err != nil {
			return err
		}
		if document.Supervision, err = leaf.Supervision(); err != nil {
			return err
		}
		document.Interventions, document.InterventionsRecorded, err = leaf.Interventions()
		if err != nil {
			return err
		}
		if document.Collections, err = leaf.Collections(); err != nil {
			return err
		}
		finish, err := leaf.LastProviderFinish()
		if err != nil {
			return err
		}
		if finish != nil {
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

func checkCommand(args []string) error {
	flags := flag.NewFlagSet("check", flag.ExitOnError)
	rootPath := rootFlag(flags)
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
	root, err := openRoot(*rootPath)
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
	root, err := openRoot(*rootPath)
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
	root, err := openRoot(*rootPath)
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
	root, err := openRoot(*rootPath)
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
	if *limit > 0 && len(rows) > *limit {
		rows = rows[len(rows)-*limit:]
	}
	document := render.Interventions{
		Root: root.Path(), ReadAt: stamp(), Issue: issue.String(), Leaf: leaf.Rel,
		Count: len(rows), Rows: rows, Recorded: recorded,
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
	jsonFlag := flags.Bool("json", false, "print a JSON document")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := noArgs(flags); err != nil {
		return err
	}
	root, err := openRoot(*rootPath)
	if err != nil {
		return err
	}
	report, err := verify.Run(root)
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
	fmt.Printf("wrote the conformance tree to %s\n", absolute)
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
