// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

// Package corpus_test is the contract's acceptance suite. It drives the same
// bytes a producer can build with `oribi corpus build` through the same reader
// the fleet uses, so a disagreement is a disagreement about the contract rather
// than about a fixture.
package corpus_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayode-institute/oribi/internal/address"
	"github.com/ayode-institute/oribi/internal/corpus"
	"github.com/ayode-institute/oribi/internal/decide"
	"github.com/ayode-institute/oribi/internal/records"
	"github.com/ayode-institute/oribi/internal/registry"
	"github.com/ayode-institute/oribi/internal/verify"
)

// build writes the corpus and opens it. The corpus is a storage v2 tree: the
// registry sits at <dir>/registry and the local state at <dir>/<project>/<issue>,
// so the opened root derives its storage root from its parent.
func build(t *testing.T) *registry.Root {
	t.Helper()
	dir := t.TempDir()
	if err := corpus.Write(dir); err != nil {
		t.Fatalf("corpus.Write: %v", err)
	}
	root, err := registry.Open(corpus.RegistryRoot(dir))
	if err != nil {
		t.Fatalf("registry.Open: %v", err)
	}
	return root
}

func issue(t *testing.T, number int64) address.Issue {
	t.Helper()
	parsed, err := address.Parse(fmt.Sprintf("ayode-institute/%s#%d", corpus.Project, number))
	if err != nil {
		t.Fatalf("address.Parse: %v", err)
	}
	return parsed
}

func conclude(t *testing.T, leaf *registry.Leaf) decide.Decision {
	t.Helper()
	current, err := leaf.Current()
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	newest, recorded, err := leaf.LastIntervention()
	if err != nil {
		t.Fatalf("LastIntervention: %v", err)
	}
	decision, err := decide.Decide(current.Liveness, current.Supervision, decide.InterventionState{Recorded: recorded, Newest: newest})
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	decision, err = decide.WithLease(decision, current.Lease)
	if err != nil {
		t.Fatalf("WithLease: %v", err)
	}
	return decision
}

// TestEveryScenarioConcludesAsTheContractSays is the acceptance table.
func TestEveryScenarioConcludesAsTheContractSays(t *testing.T) {
	root := build(t)
	for _, scenario := range corpus.Cases() {
		t.Run(scenario.Name, func(t *testing.T) {
			leaf, found, err := root.Leaf(issue(t, scenario.Issue))
			if err != nil {
				t.Fatalf("Leaf: %v", err)
			}
			if !found {
				t.Fatalf("issue #%d has no leaf", scenario.Issue)
			}

			if scenario.Expect != "" {
				decision := conclude(t, leaf)
				if string(decision.Verdict) != string(scenario.Expect) {
					t.Errorf("verdict = %s, want %s (%s)", decision.Verdict, scenario.Expect, decision.Refusal)
				}
				if scenario.Reason != "" && string(decision.Reason) != scenario.Reason {
					t.Errorf("reason = %s, want %s", decision.Reason, scenario.Reason)
				}
				if scenario.Subject != "" && string(decision.Subject) != scenario.Subject {
					t.Errorf("refusal subject = %s, want %s: %s", decision.Subject, scenario.Subject, decision.Refusal)
				}
				if scenario.RefusalQuotes != "" && !strings.Contains(decision.Refusal, scenario.RefusalQuotes) {
					t.Errorf("refusal %q must contain %q", decision.Refusal, scenario.RefusalQuotes)
				}
			}

			if scenario.Outcome != "" {
				finish, err := leaf.LastProviderFinish()
				if err != nil {
					t.Fatalf("LastProviderFinish: %v", err)
				}
				if finish == nil {
					t.Fatal("expected a finish row")
				}
				outcome, basis, err := records.ClassifyTurn(*finish)
				if err != nil {
					t.Fatalf("ClassifyTurn: %v", err)
				}
				if string(outcome) != scenario.Outcome {
					t.Errorf("outcome = %s, want %s (%s)", outcome, scenario.Outcome, basis)
				}
			}
		})
	}
}

// TestLeaseSnapshotsAreReadFromTheWriter pins the three writer-recorded lease
// states: pending with a key and holder, held with its keys and expiry, and
// pending with no key reported as a missing key rather than inferred.
func TestLeaseSnapshotsAreReadFromTheWriter(t *testing.T) {
	root := build(t)
	pendingLeaf, found, err := root.Leaf(issue(t, corpus.Issues.LeasePending))
	if err != nil || !found {
		t.Fatalf("pending leaf: %v found=%v", err, found)
	}
	current, err := pendingLeaf.Current()
	if err != nil {
		t.Fatal(err)
	}
	if current.Lease == nil || current.Lease.State != records.LeasePending {
		t.Fatalf("pending lease = %+v", current.Lease)
	}
	if current.Lease.Pending == nil || len(current.Lease.Pending.Keys) != 2 ||
		current.Lease.Pending.Keys[0] != "build:global" ||
		current.Lease.Pending.Keys[1] != "stack:development/example/blue" {
		t.Fatalf("pending detail = %+v", current.Lease.Pending)
	}
	if len(current.Lease.Pending.Blockers) != 2 ||
		current.Lease.Pending.Blockers[0].LeaseID != "lse_other" ||
		current.Lease.Pending.Blockers[1].LeaseID != "lse_stack" {
		t.Fatalf("blockers = %+v", current.Lease.Pending.Blockers)
	}
	decision := conclude(t, pendingLeaf)
	if decision.Verdict != records.VerdictLeasePending {
		t.Fatalf("verdict = %s, want lease-pending", decision.Verdict)
	}
	for _, want := range []string{"build:global", "stack:development/example/blue", "hartebeest", "lse_other", "lse_stack"} {
		if !strings.Contains(decision.Refusal, want) {
			t.Errorf("refusal %q must contain %q", decision.Refusal, want)
		}
	}

	heldLeaf, found, err := root.Leaf(issue(t, corpus.Issues.LeaseHeld))
	if err != nil || !found {
		t.Fatalf("held leaf: %v found=%v", err, found)
	}
	held, err := heldLeaf.Current()
	if err != nil {
		t.Fatal(err)
	}
	if held.Lease == nil || held.Lease.State != records.LeaseHeld || held.Lease.LeaseID != "lse_ours" {
		t.Fatalf("held lease = %+v", held.Lease)
	}
	if len(held.Lease.Keys) != 2 || held.Lease.ExpiresAt == "" {
		t.Fatalf("held detail = %+v", held.Lease)
	}
	if got := conclude(t, heldLeaf).Verdict; got != records.VerdictWorking {
		t.Fatalf("held route verdict = %s, want the liveness verdict unchanged", got)
	}

	noKeyLeaf, found, err := root.Leaf(issue(t, corpus.Issues.LeasePendingNoKey))
	if err != nil || !found {
		t.Fatalf("no-key leaf: %v found=%v", err, found)
	}
	noKey := conclude(t, noKeyLeaf)
	if noKey.Verdict != records.VerdictLeasePending {
		t.Fatalf("verdict = %s, want lease-pending", noKey.Verdict)
	}
	if !strings.Contains(noKey.Refusal, "no pending key") {
		t.Fatalf("refusal %q must report the missing key", noKey.Refusal)
	}

	// An empty hold is a recorded row, not an absent one.
	noneLeaf, found, err := root.Leaf(issue(t, corpus.Issues.NoLiveness))
	if err != nil || !found {
		t.Fatalf("no-liveness leaf: %v found=%v", err, found)
	}
	none, err := noneLeaf.Current()
	if err != nil {
		t.Fatal(err)
	}
	if none.Lease == nil || none.Lease.State != records.LeaseNone {
		t.Fatalf("empty hold = %+v, want the recorded none state", none.Lease)
	}
}

// TestRefusalThatMustNotHappen pins the measured regression: 5,579 characters of
// tool-call arguments written between 04:42:33 and 05:02:33 must not be refused.
func TestRefusalThatMustNotHappen(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.ToolArgsTurn))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	decision := conclude(t, leaf)
	if decision.Verdict != records.VerdictWorking {
		t.Fatalf("verdict = %s, want working", decision.Verdict)
	}
	if decision.Refusal != "" {
		t.Fatalf("no refusal may be produced: %q", decision.Refusal)
	}
	if got := decision.Liveness.SinceStart.ToolArgChars; got != 5579 {
		t.Fatalf("toolArgChars = %d, want 5579", got)
	}
}

// TestLastProviderRowIsNotAFinish pins the trap: mid-turn the newest `@provider`
// row is a delta, whose chars is an integer rather than a class triple.
func TestLastProviderRowIsNotAFinish(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.ToolArgsTurn))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	finish, err := leaf.LastProviderFinish()
	if err != nil {
		t.Fatal(err)
	}
	if finish != nil {
		t.Fatal("this leaf has only attempt and delta rows; a finish must not be reported")
	}
}

// TestCoveredIssueAnswersFromTheUmbrella is the cross-link: one hop, no index.
func TestCoveredIssueAnswersFromTheUmbrella(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.Covered))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	if leaf.Via == nil {
		t.Fatal("the covered issue must resolve through its @pointer")
	}
	if leaf.Via.Umbrella != fmt.Sprintf("ayode-institute/%s#%d", corpus.Project, corpus.Issues.Umbrella) {
		t.Fatalf("umbrella = %q", leaf.Via.Umbrella)
	}
	decision := conclude(t, leaf)
	if decision.Verdict != records.VerdictWorking {
		t.Fatalf("verdict = %s, want the umbrella's working verdict", decision.Verdict)
	}
	// The umbrella's own @session row names both covered issues, so the relation
	// reads from either end.
	session, err := leaf.Session()
	if err != nil {
		t.Fatal(err)
	}
	if session == nil || len(session.Covers) != 2 {
		t.Fatalf("umbrella @session must list the covered issues, got %+v", session)
	}
}

// TestPointerToPointerIsRefused pins that a chain is a defect, not a walk.
func TestPointerToPointerIsRefused(t *testing.T) {
	root := build(t)
	if _, _, err := root.Leaf(issue(t, corpus.Issues.PointerChainHead)); !errors.Is(err, registry.ErrPointerChain) {
		t.Fatalf("error = %v, want ErrPointerChain", err)
	}
}

// TestLiveIsTheEnumeration pins that `_live` answers "what is running now"
// without the index and without the path function.
func TestLiveIsTheEnumeration(t *testing.T) {
	root := build(t)
	links, err := root.LiveLinks()
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 17 {
		t.Fatalf("got %d links, want 17", len(links))
	}
	for _, link := range links {
		if link.Err != nil {
			t.Errorf("%s: %v", link.Key, link.Err)
			continue
		}
		if !strings.HasPrefix(link.Target, "../") {
			t.Errorf("%s target %q must be relative so the mount survives a remount", link.Key, link.Target)
		}
	}
}

// TestStaleClaimSurvives pins the killed-instance case: the link survives, the
// target reads dead, and the reader reports the link rather than repairing it.
func TestStaleClaimSurvives(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.StaleLiveClaim))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	session, err := leaf.Session()
	if err != nil {
		t.Fatal(err)
	}
	if session != nil && session.Kind == records.SessionStop {
		t.Fatal("the fixture must not record a stop: a killed instance writes none")
	}
	if decision := conclude(t, leaf); decision.Verdict != records.VerdictDead {
		t.Fatalf("verdict = %s, want dead", decision.Verdict)
	}
}

// TestFailedInterventionIsQuoted is the contract's own scenario: a nudge
// attempted against an instance that had already exited leaves a row, and the
// step's later refusal names that row instead of reporting idleness alone.
func TestFailedInterventionIsQuoted(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.NudgeRefused))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	interventions, recorded, err := leaf.Interventions()
	if err != nil {
		t.Fatal(err)
	}
	if !recorded {
		t.Fatal("the fixture must record its interventions collection")
	}
	if len(interventions) != 2 {
		t.Fatalf("got %d row(s), want the nudge and the start-issued action", len(interventions))
	}
	nudge := interventions[0]
	if nudge.Label() != "nudge" || nudge.Outcome != string(records.OutcomeRefused) {
		t.Fatalf("first row = %+v, want the refused nudge", nudge)
	}

	decision := conclude(t, leaf)
	if decision.Subject != decide.SubjectAttempt {
		t.Fatalf("subject = %s, want attempt", decision.Subject)
	}
	if decision.InterventionVerdict != decide.InterventionFailed {
		t.Fatalf("intervention verdict = %s", decision.InterventionVerdict)
	}
	if strings.Contains(decision.Refusal, "the refusal is about the agent") {
		t.Fatalf("a failed nudge must not be reported as the agent's fault: %q", decision.Refusal)
	}
	if !strings.Contains(decision.Refusal, nudge.Reason) {
		t.Fatalf("refusal must quote %q: %q", nudge.Reason, decision.Refusal)
	}
	// The newer start-issued action is not a help attempt: the refusal still
	// cites the nudge.
	newest, recorded, err := leaf.LastIntervention()
	if err != nil || !recorded {
		t.Fatalf("LastIntervention: %v recorded=%v", err, recorded)
	}
	if newest == nil || newest.Label() != "nudge" || newest.Reason != "no live instance" {
		t.Fatalf("newest help row = %+v, want the refused nudge", newest)
	}
}

// TestDeliveredInterventionStillStalls pins that an intervention is a fact about
// the run, never about the work: landing one does not renew the window.
func TestDeliveredInterventionStillStalls(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.NudgeDelivered))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	decision := conclude(t, leaf)
	if decision.Verdict != records.VerdictStalled {
		t.Fatalf("verdict = %s, want stalled", decision.Verdict)
	}
	if decision.Subject != decide.SubjectAgent {
		t.Fatalf("subject = %s, want agent", decision.Subject)
	}
	// The newer stop-issued action is lifecycle, not help: the delivered nudge is
	// still the newest help row.
	newest, recorded, err := leaf.LastIntervention()
	if err != nil || !recorded {
		t.Fatalf("LastIntervention: %v recorded=%v", err, recorded)
	}
	if newest == nil || newest.Label() != "nudge" || !newest.Delivered() {
		t.Fatalf("newest help row = %+v, want the delivered nudge", newest)
	}
}

// TestGatewayShapeIsReadAsRecorded pins the divergences the gateway's own writer
// introduced, each of which a stricter reader reported wrongly: a missing
// timestamp read from `at`, counters taken from the nested spelling, `covers`
// naming collections rather than issues, an issue recorded as a number, and a
// terminal whose kind IS the provider's finish reason.
func TestGatewayShapeIsReadAsRecorded(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.BlesbokShape))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	decision := conclude(t, leaf)
	if decision.Verdict != records.VerdictStalled {
		t.Fatalf("verdict = %s, want stalled", decision.Verdict)
	}

	// The instant came from `at`, not `ts`.
	if decision.Liveness.Timestamp() == "" {
		t.Fatal("a row dated with `at` must still be dated")
	}
	// The gateway records no lastProgressAt, so the refusal states the idleness
	// and omits the instant rather than printing a blank one.
	if !strings.Contains(decision.Refusal, "idle 20m0s") {
		t.Errorf("refusal must state the idleness: %q", decision.Refusal)
	}
	if strings.Contains(decision.Refusal, "since \n") {
		t.Errorf("refusal must not cite a blank instant: %q", decision.Refusal)
	}

	// The counters came from the nested spelling and the top-level turn count.
	progress := decision.Liveness.Progress()
	if progress.ProgressSeq != 412 {
		t.Errorf("progressSeq = %d, want the nested value 412", progress.ProgressSeq)
	}
	if progress.Turns != 6 {
		t.Errorf("turns = %d, want completedTurns 6", progress.Turns)
	}
	if !strings.Contains(decision.Refusal, "turns 6") {
		t.Errorf("refusal must carry the turn count: %q", decision.Refusal)
	}

	// `covers` is the gateway's collection list, not an umbrella relation.
	session, err := leaf.Session()
	if err != nil {
		t.Fatal(err)
	}
	if got := session.CoveredIssues(); len(got) != 0 {
		t.Errorf("collection names reported as covered issues: %v", got)
	}
	if got := session.CoveredCollections(); len(got) != 4 {
		t.Errorf("covered collections = %v, want the four the gateway names", got)
	}
	if session.Issue.String() != "ayode-institute/blesbok#16" {
		t.Errorf("issue = %q, want the canonical reference the writer records", session.Issue.String())
	}

	// A terminal whose kind is the provider's finish reason classifies.
	finish, err := leaf.LastProviderFinish()
	if err != nil {
		t.Fatal(err)
	}
	if finish == nil {
		t.Fatal("expected a finish row")
	}
	outcome, _, err := records.ClassifyTurn(*finish)
	if err != nil {
		t.Fatal(err)
	}
	if outcome != records.OutcomeFinalAnswer {
		t.Fatalf("outcome = %s, want final-answer for terminal{kind:stop}", outcome)
	}

	// The summary carries the contract's totals.
	summary, err := leaf.Summary()
	if err != nil {
		t.Fatal(err)
	}
	if summary.Turns != 2 || summary.ModelCalls != 3 || summary.ToolCalls != 4 || summary.LongestTurnMs != 210000 {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.Tokens.Counts["prompt"] != 97107 {
		t.Fatalf("summary tokens = %+v", summary.Tokens)
	}

	// @tools is published now, with the phase and the in-flight input count.
	tools, err := leaf.Tools()
	if err != nil {
		t.Fatal(err)
	}
	if tools == nil || tools.Phase != records.ToolInput || tools.InputCharsSoFar != 2216 || tools.CallID != "call_7f1f" {
		t.Fatalf("tools = %+v", tools)
	}
}

// TestSupervisorOnlyIsUnmeasured pins the false death: a live process with no
// liveness row is unmeasured, not dead.
func TestSupervisorOnlyIsUnmeasured(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.SupervisorOnly))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	decision := conclude(t, leaf)
	if decision.Verdict != records.VerdictUnmeasured {
		t.Fatalf("verdict = %s, want unmeasured", decision.Verdict)
	}
	if !strings.Contains(decision.Refusal, "not dead") {
		t.Fatalf("the statement must say the instance is not dead: %q", decision.Refusal)
	}
	if decision.Supervision == nil || decision.Supervision.RSSBytes == 0 {
		t.Fatal("the supervisor's counters must be carried, not discarded")
	}
}

// TestLegacyShapeStillReads pins that rows already on disk stay readable after
// the writers converged: the old timestamp spelling, the bare issue number, and
// `covers` carrying collection names.
func TestLegacyShapeStillReads(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.LegacyShape))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	decision := conclude(t, leaf)
	if decision.Verdict != records.VerdictStalled {
		t.Fatalf("verdict = %s, want stalled", decision.Verdict)
	}
	if got := decision.Liveness.Progress().Turns; got != 6 {
		t.Fatalf("turns = %d, want completedTurns 6", got)
	}
	if !strings.Contains(decision.Refusal, "turns 6") {
		t.Fatalf("refusal must carry the turn count: %q", decision.Refusal)
	}
	session, err := leaf.Session()
	if err != nil {
		t.Fatal(err)
	}
	if got := session.CoveredCollections(); len(got) != 4 {
		t.Fatalf("legacy covers = %v", got)
	}
	if got := session.CoveredIssues(); len(got) != 0 {
		t.Fatalf("legacy collection names reported as issues: %v", got)
	}
}

// TestStoppedLeafRecordsItsEnding pins that the stop row's facts survive, and
// that a tree kill recorded as a count reads.
func TestStoppedLeafRecordsItsEnding(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.StoppedLeaf))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	session, err := leaf.Session()
	if err != nil {
		t.Fatal(err)
	}
	if session.Kind != records.SessionStop {
		t.Fatalf("the newest @session row must be the stop, got %s", session.Kind)
	}
	if session.Reason != "shutdown" || session.ExitCode != 0 || session.WallMs != 1800000 {
		t.Fatalf("stop row = %+v", session)
	}
	if killed, isCount := session.TreeKilled.Count(); !isCount || killed != 2 {
		t.Fatalf("treeKilled = %q", session.TreeKilled.String())
	}
}

// TestIndexAnswersBothDirections pins the two index views.
func TestIndexAnswersBothDirections(t *testing.T) {
	root := build(t)
	agents, err := root.Agents()
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 27 {
		t.Fatalf("got %d agent rows, want 27", len(agents))
	}
	runs, err := root.Runs()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || len(runs[0].Leaves) != 27 {
		t.Fatalf("runs = %+v", runs)
	}
}

// TestVerifyIsNotVacuous pins that the invariant report actually inspects the
// tree: a clean corpus passes, and a planted defect fails.
func TestVerifyIsNotVacuous(t *testing.T) {
	root := build(t)
	report, err := verify.Run(root)
	if err != nil {
		t.Fatal(err)
	}
	if worst, _ := report.Worst(); worst == verify.Fail {
		for _, finding := range report.Findings {
			if finding.Status == verify.Fail {
				t.Errorf("clean corpus failed %s on %s: %s", finding.Invariant, finding.Leaf, finding.Detail)
			}
		}
		t.Fatal("a clean corpus must not report a failure")
	}
	if report.Leaves != 27 {
		t.Fatalf("inspected %d leaves, want 27", report.Leaves)
	}

	// Plant the retired format's shape inside a leaf: a chunk directory where a
	// collection file belongs.
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.Healthy))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	chunk := filepath.Join(leaf.Path, "registry-v2", "s00000000000000000001")
	if err := os.MkdirAll(chunk, 0o755); err != nil {
		t.Fatal(err)
	}
	again, err := verify.Run(root)
	if err != nil {
		t.Fatal(err)
	}
	worst, _ := again.Worst()
	if worst != verify.Fail {
		t.Fatalf("a planted chunk directory must fail verification, worst = %s", worst)
	}
}

// TestVerifyCatchesAReasonlessRefusal pins invariant 10 on the verification
// path: an attempt that did not land and does not say why is a finding, not a
// row to skip.
func TestVerifyCatchesAReasonlessRefusal(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.NudgeRefused))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	path := filepath.Join(leaf.Path, "@interventions")
	existing, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := string(existing)
	trailer := body[strings.LastIndex(body[:len(body)-1], "\n")+1:]
	data := body[:len(body)-len(trailer)]
	reasonless := `{"v":1,"srcSeq":2,"ts":"2026-12-06T02:20:00Z","issue":"ayode-institute/blesbok#14",` +
		`"run":"r","host":"h","step":"s","instance":"i","agent":"a","kind":"steer",` +
		`"source":"operator","outcome":"undelivered"}`
	if err := os.WriteFile(path, []byte(data+reasonless+"\n"+trailer), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := verify.Run(root)
	if err != nil {
		t.Fatal(err)
	}
	if worst, _ := report.Worst(); worst != verify.Fail {
		t.Fatalf("worst = %s, want fail", worst)
	}
	for _, finding := range report.Findings {
		if finding.Invariant == verify.InvInterventions && finding.Status == verify.Fail && !finding.Advisory {
			return
		}
	}
	t.Fatal("a refusal carrying no reason must be reported against its leaf")
}

// TestUnknownVerdictIsNotCoerced pins that a contract change is refused rather
// than rendered as one of the three known verdicts.
func TestUnknownVerdictIsNotCoerced(t *testing.T) {
	if _, err := decide.Decide(&records.Liveness{Verdict: "paused"}, nil, decide.InterventionState{}); err == nil {
		t.Fatal("an unrecognized verdict must be refused")
	}
}

// TestRouteHistoryIsAppendOnly pins the v2 route record: the newest row is the
// current route state and result, the sequence increases, and each visit starts
// where the previous ended.
func TestRouteHistoryIsAppendOnly(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.RouteHistory))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	states, total, err := leaf.RouteStates(10)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(states) != 3 {
		t.Fatalf("history = %d of %d, want 3", len(states), total)
	}
	last, err := leaf.LastRouteState()
	if err != nil || last == nil {
		t.Fatalf("LastRouteState: %v %+v", err, last)
	}
	if last.Seq != 3 || !last.Terminal || last.To != "done" {
		t.Fatalf("current route = %+v, want seq 3 terminal at done", last)
	}
	// The log strip's list is the leaf's collections plus the local snapshots.
	collections, err := leaf.Collections()
	if err != nil {
		t.Fatal(err)
	}
	if !contains(collections, "@state") || !contains(collections, "@session") || !contains(collections, "@interventions") {
		t.Fatalf("collections = %v, want @state, @session and @interventions", collections)
	}
	local := leaf.LocalLogNames()
	if len(local) != 2 {
		t.Fatalf("LocalLogNames = %v, want the two snapshots", local)
	}
	// Newest first, and each row starts at its predecessor's ending.
	for index := 0; index < len(states)-1; index++ {
		if states[index].From != states[index+1].To {
			t.Fatalf("route discontinuity: %s starts at %q but %s ended at %q",
				states[index].From, states[index].From, states[index+1].To, states[index+1].To)
		}
	}
}

// TestNewLeafReadsLocalState pins that live/show/check take the current state
// from the local snapshots rather than from legacy collections.
func TestNewLeafReadsLocalState(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.RouteHistory))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	current, err := leaf.Current()
	if err != nil {
		t.Fatal(err)
	}
	if current.LivenessSource != registry.SourceLocal || current.SupervisionSource != registry.SourceLocal {
		t.Fatalf("sources = %q/%q, want local/local", current.LivenessSource, current.SupervisionSource)
	}
	if current.StateDir == "" {
		t.Fatal("the leaf must resolve its state directory")
	}
	if decision := conclude(t, leaf); decision.Verdict != records.VerdictWorking {
		t.Fatalf("verdict = %s", decision.Verdict)
	}
}

// TestMissingLocalStateAndNoLegacyIsUnmeasured pins the false death that the v2
// rule removes: silence is not a verdict.
func TestMissingLocalStateAndNoLegacyIsUnmeasured(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.NoLiveness))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	current, err := leaf.Current()
	if err != nil {
		t.Fatal(err)
	}
	if current.Liveness != nil || current.Supervision != nil {
		t.Fatalf("fixture must have neither record: %+v", current)
	}
	decision := conclude(t, leaf)
	if decision.Verdict != records.VerdictUnmeasured {
		t.Fatalf("verdict = %s, want unmeasured", decision.Verdict)
	}
	if decision.Reason != decide.ReasonNoLiveness {
		t.Fatalf("reason = %s", decision.Reason)
	}
}

// TestVerifyAcceptsLegacyLeaves pins the compatibility half: a tree where the
// old leaves still carry @liveness/@supervision must not fail verification, and
// forcing legacy mode must not either.
func TestVerifyAcceptsLegacyLeaves(t *testing.T) {
	root := build(t)
	report, err := verify.Run(root)
	if err != nil {
		t.Fatal(err)
	}
	if worst, _ := report.Worst(); worst == verify.Fail {
		t.Fatal("legacy leaves must not fail the v2 contract")
	}
	legacy, err := verify.RunWith(root, verify.Options{Legacy: true})
	if err != nil {
		t.Fatal(err)
	}
	if worst, _ := legacy.Worst(); worst == verify.Fail {
		t.Fatal("legacy mode must not fail a tree written under the legacy contract")
	}
}

// TestVerifyCatchesStateDiscontinuity pins that from-to continuity is measured
// within a run. A new run may start anywhere, but a row in the same run must
// start where the previous visit in that run ended.
func TestVerifyCatchesStateDiscontinuity(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.SilentTurn))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	appendRows(t, filepath.Join(leaf.Path, "@state"),
		`{"v":1,"seq":2,"ts":"2026-12-08T00:00:00Z","issue":"ayode-institute/blesbok#3","run":"`+corpus.RunID+`","host":"h","step":"s","agent":"a","instance":"i","from":"somewhere-else","to":"step-4","outcome":"completed","terminal":false}`)

	report, err := verify.Run(root)
	if err != nil {
		t.Fatal(err)
	}
	if worst, _ := report.Worst(); worst != verify.Fail {
		t.Fatalf("worst = %s, want fail", worst)
	}
	for _, finding := range report.Findings {
		if finding.Invariant == verify.InvStateSequence && finding.Status == verify.Fail {
			if !strings.Contains(finding.Detail, "starts at") || !strings.Contains(finding.Detail, "run") {
				t.Fatalf("finding must name the run and the discontinuity: %s", finding.Detail)
			}
			return
		}
	}
	t.Fatal("the @state discontinuity must be reported")
}

// TestVerifyCatchesASequenceRegression pins the global sequence rule: a row may
// not reuse or fall behind the leaf's seq, even in another run.
func TestVerifyCatchesASequenceRegression(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.NudgeDelivered))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	appendRows(t, filepath.Join(leaf.Path, "@state"),
		`{"v":1,"seq":1,"ts":"2026-12-08T00:00:00Z","issue":"ayode-institute/blesbok#13","run":"`+corpus.RunID+`","host":"h","step":"s","agent":"a","instance":"i","from":"step-13","to":"step-14","outcome":"completed","terminal":false}`)

	report, err := verify.Run(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range report.Findings {
		if finding.Invariant == verify.InvStateSequence && finding.Status == verify.Fail {
			if !strings.Contains(finding.Detail, "did not increase") {
				t.Fatalf("finding must name the sequence regression: %s", finding.Detail)
			}
			return
		}
	}
	t.Fatalf("a repeated seq must fail, findings = %+v", report.Findings)
}

// TestVerifyCatchesARowAfterATerminal pins the terminal rule per run: a row for
// the same run after its terminal row is a defect, while a later run is valid.
func TestVerifyCatchesARowAfterATerminal(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.RouteHistory))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	appendRows(t, filepath.Join(leaf.Path, "@state"),
		`{"v":1,"seq":4,"ts":"2026-12-08T00:00:00Z","issue":"ayode-institute/blesbok#20","run":"`+corpus.RunID+`","host":"h","step":"s","agent":"a","instance":"i","from":"done","to":"done","outcome":"stopped","reason":"late stop","terminal":false}`)

	report, err := verify.Run(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range report.Findings {
		if finding.Invariant == verify.InvStateTerminal && finding.Status == verify.Fail {
			if !strings.Contains(finding.Detail, "terminal row") {
				t.Fatalf("finding must name the terminal row: %s", finding.Detail)
			}
			return
		}
	}
	t.Fatalf("a row after a terminal row must fail, worst = %v", report.Findings)
}

// TestVerifyAcceptsARerunAfterTerminal pins the history model: @state is per
// issue, so a second run may start at a new state after the first run's terminal
// row, with a higher global seq.
func TestVerifyAcceptsARerunAfterTerminal(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.RerunHistory))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	states, total, err := leaf.RouteStates(10)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(states) != 3 {
		t.Fatalf("history = %d of %d, want 3", len(states), total)
	}
	if states[0].Run != corpus.RerunSecondRun || states[0].From != "triaged" {
		t.Fatalf("newest run = %+v, want the second run starting at triaged", states[0])
	}
	if !states[1].Terminal || states[1].Run != corpus.RerunFirstRun {
		t.Fatalf("first run's ending = %+v, want the terminal row", states[1])
	}

	report, err := verify.Run(root)
	if err != nil {
		t.Fatal(err)
	}
	if worst, _ := report.Worst(); worst == verify.Fail {
		t.Fatalf("a rerun after a terminal row must pass, worst = %s", worst)
	}
	var sequencePass, terminalPass bool
	for _, finding := range report.Findings {
		if finding.Leaf != leaf.Rel {
			continue
		}
		switch finding.Invariant {
		case verify.InvStateSequence:
			sequencePass = finding.Status == verify.Pass
		case verify.InvStateTerminal:
			terminalPass = finding.Status == verify.Pass
		}
	}
	if !sequencePass || !terminalPass {
		t.Fatalf("rerun leaf must pass both state invariants: sequence=%t terminal=%t", sequencePass, terminalPass)
	}
}

// TestVerifyCatchesTelemetryOnANewLeaf pins that the removed collections are a
// failure on a v2 leaf and only an advisory on a legacy one.
func TestVerifyCatchesTelemetryOnANewLeaf(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.RouteHistory))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	writeCollection(t, filepath.Join(leaf.Path, "@liveness"),
		`{"v":1,"ts":"2026-12-08T00:00:00Z","issue":"ayode-institute/blesbok#20","run":"r","host":"h","step":"s","agent":"a","instance":"i","state":"thinking","verdict":"working","idleMs":1}`)

	report, err := verify.Run(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range report.Findings {
		if finding.Invariant == verify.InvNoTelemetry && finding.Status == verify.Fail && finding.Leaf == leaf.Rel {
			return
		}
	}
	t.Fatalf("a new leaf carrying @liveness must fail, findings = %+v", report.Findings)
}

// appendRows adds rows to an existing collection, keeping its trailer. The
// trailer is opaque to the reader, which is why the old one can stand.
func appendRows(t *testing.T, path string, rows ...string) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.TrimRight(string(body), "\n")
	cut := strings.LastIndex(text, "\n")
	if cut < 0 {
		t.Fatalf("%s has no data and trailer", path)
	}
	data, trailer := text[:cut+1], text[cut+1:]
	if err := os.WriteFile(path, []byte(data+strings.Join(rows, "\n")+"\n"+trailer+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeCollection writes a collection with a metadata-shaped trailer.
func writeCollection(t *testing.T, path string, rows ...string) {
	t.Helper()
	body := strings.Join(rows, "\n") + "\n"
	trailer := `{"_metadata":{"fileVersion":"0000000000000000000000000000000000000000000000000000000000000000"}}` + "\n"
	if err := os.WriteFile(path, []byte(body+trailer), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestVerifyCatchesMissingStorageRefs pins that a new leaf's ready rows must
// publish the storage paths the reader needs.
func TestVerifyCatchesMissingStorageRefs(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.RouteHistory))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	writeCollection(t, filepath.Join(leaf.Path, "@session"),
		`{"v":1,"ts":"2026-12-08T00:00:00Z","issue":"ayode-institute/blesbok#20","run":"r","host":"h","step":"s","agent":"a","instance":"i","kind":"ready"}`)

	report, err := verify.Run(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range report.Findings {
		if finding.Invariant == verify.InvStorageRefs && finding.Status == verify.Fail && finding.Leaf == leaf.Rel {
			return
		}
	}
	t.Fatalf("a new leaf ready row without storage must fail, findings = %+v", report.Findings)
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// TestElandWakeRefusedIsAHelpAttempt pins the union's decision rule: Eland's
// wake-refused is a failed help attempt even when a newer lifecycle action
// follows it, and the refusal quotes the wake's reason.
func TestElandWakeRefusedIsAHelpAttempt(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.ActionHelp))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	rows, recorded, err := leaf.Interventions()
	if err != nil || !recorded {
		t.Fatalf("Interventions: %v recorded=%v", err, recorded)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want the two lifecycle actions and the wake", len(rows))
	}
	newest, recorded, err := leaf.LastIntervention()
	if err != nil || !recorded {
		t.Fatalf("LastIntervention: %v recorded=%v", err, recorded)
	}
	if newest == nil || newest.Label() != "wake-refused" || !newest.Failed() {
		t.Fatalf("newest help row = %+v, want wake-refused", newest)
	}
	decision := conclude(t, leaf)
	if decision.Subject != decide.SubjectAttempt {
		t.Fatalf("subject = %s, want attempt", decision.Subject)
	}
	if decision.InterventionVerdict != decide.InterventionFailed {
		t.Fatalf("intervention verdict = %s", decision.InterventionVerdict)
	}
	if !strings.Contains(decision.Refusal, "no wake target") {
		t.Fatalf("refusal must quote the wake reason: %q", decision.Refusal)
	}
}

// TestLifecycleActionsAreNotHelp pins the other half: action rows are displayed,
// but a collection holding only start/stop/adopt says nothing tried to help.
func TestLifecycleActionsAreNotHelp(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.ActionOnly))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	rows, recorded, err := leaf.Interventions()
	if err != nil || !recorded {
		t.Fatalf("Interventions: %v recorded=%v", err, recorded)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want three lifecycle actions", len(rows))
	}
	newest, recorded, err := leaf.LastIntervention()
	if err != nil || !recorded || newest != nil {
		t.Fatalf("LastIntervention = %+v recorded=%v, want no help row in an existing collection", newest, recorded)
	}
	decision := conclude(t, leaf)
	if decision.Subject != decide.SubjectAgent {
		t.Fatalf("subject = %s, want agent", decision.Subject)
	}
	if decision.InterventionVerdict != decide.InterventionAbsent {
		t.Fatalf("intervention verdict = %s, want absent", decision.InterventionVerdict)
	}
	if !strings.Contains(decision.Refusal, "no intervention was attempted") {
		t.Fatalf("refusal must say nothing was attempted: %q", decision.Refusal)
	}
}

// TestInterventionLogDisplaysBothVocabularies pins that show's collection read
// returns every row, in order, across both spellings.
func TestInterventionLogDisplaysBothVocabularies(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.RouteHistory))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	rows, recorded, err := leaf.Interventions()
	if err != nil || !recorded {
		t.Fatalf("Interventions: %v recorded=%v", err, recorded)
	}
	want := []string{"start-issued", "nudge", "wake-issued", "adopted"}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(rows), len(want))
	}
	for index, label := range want {
		if rows[index].Label() != label {
			t.Errorf("row %d label = %q, want %q", index, rows[index].Label(), label)
		}
	}
}

// TestLocalTelemetryKeepsTurnDetail pins the storage v2 telemetry read: the
// provider finish, summary and last tool come from the run's telemetry
// directory, while the legacy collections are absent.
func TestLocalTelemetryKeepsTurnDetail(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.RouteHistory))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	// This fixture has no legacy telemetry collections.
	if finish, err := leaf.LastProviderFinish(); err != nil || finish != nil {
		t.Fatalf("legacy LastProviderFinish = %+v err=%v, want none", finish, err)
	}
	telemetry, err := leaf.CurrentTelemetry()
	if err != nil {
		t.Fatal(err)
	}
	if telemetry.Dir == "" || !strings.Contains(telemetry.Dir, filepath.Join("logs", corpus.RunID, "telemetry")) {
		t.Fatalf("telemetry dir = %q", telemetry.Dir)
	}
	if telemetry.Provider == nil || telemetry.ProviderSource != registry.SourceLocal {
		t.Fatalf("provider = %+v source = %q", telemetry.Provider, telemetry.ProviderSource)
	}
	outcome, _, err := records.ClassifyTurn(*telemetry.Provider)
	if err != nil || outcome != records.OutcomeFinalAnswer {
		t.Fatalf("turn = %s err=%v, want final-answer", outcome, err)
	}
	if telemetry.Summary == nil || telemetry.SummarySource != registry.SourceLocal || telemetry.Summary.Turns != 2 {
		t.Fatalf("summary = %+v source = %q", telemetry.Summary, telemetry.SummarySource)
	}
	if telemetry.Tools == nil || telemetry.ToolsSource != registry.SourceLocal || telemetry.Tools.Tool != "read" {
		t.Fatalf("tools = %+v source = %q", telemetry.Tools, telemetry.ToolsSource)
	}
}

// TestTelemetryFallsBackToLegacy pins the old leaves: with no local telemetry
// directory the legacy @provider/@summary/@tools collections still fill the
// record.
func TestTelemetryFallsBackToLegacy(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.BlesbokShape))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	telemetry, err := leaf.CurrentTelemetry()
	if err != nil {
		t.Fatal(err)
	}
	if telemetry.Dir != "" {
		t.Fatalf("telemetry dir = %q, want none for a legacy leaf", telemetry.Dir)
	}
	if telemetry.Provider == nil || telemetry.ProviderSource != registry.SourceLegacy {
		t.Fatalf("provider = %+v source = %q", telemetry.Provider, telemetry.ProviderSource)
	}
	if telemetry.Summary == nil || telemetry.SummarySource != registry.SourceLegacy {
		t.Fatalf("summary = %+v source = %q", telemetry.Summary, telemetry.SummarySource)
	}
	if telemetry.Tools == nil || telemetry.ToolsSource != registry.SourceLegacy {
		t.Fatalf("tools = %+v source = %q", telemetry.Tools, telemetry.ToolsSource)
	}
}

// TestCurrentAttemptIsSeparateFromTheLastStep pins Eland's projection in the
// corpus: the leaf still carries the stopped route it finished, and the newest
// @attempts row is the ticket that runs now.
func TestCurrentAttemptIsSeparateFromTheLastStep(t *testing.T) {
	root := build(t)
	leaf, found, err := root.Leaf(issue(t, corpus.Issues.CurrentAttempt))
	if err != nil || !found {
		t.Fatalf("Leaf: %v found=%v", err, found)
	}
	attempt, err := leaf.CurrentAttempt()
	if err != nil {
		t.Fatal(err)
	}
	if attempt == nil {
		t.Fatal("the corpus leaf has no current-attempt row")
	}
	if attempt.Ticket != 78 || attempt.Kind != "author" || attempt.State != records.PendingLeaseActive ||
		attempt.Phase != "running" {
		t.Fatalf("attempt = %+v", attempt)
	}
	route, err := leaf.LastRouteState()
	if err != nil {
		t.Fatal(err)
	}
	if route == nil || route.Outcome != records.RouteStopped || route.Reason == "" {
		t.Fatalf("route = %+v, want the last completed step", route)
	}
}
