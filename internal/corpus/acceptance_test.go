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

// build writes the corpus and opens it.
func build(t *testing.T) *registry.Root {
	t.Helper()
	dir := t.TempDir()
	if err := corpus.Write(dir); err != nil {
		t.Fatalf("corpus.Write: %v", err)
	}
	root, err := registry.Open(dir)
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
	liveness, err := leaf.Liveness()
	if err != nil {
		t.Fatalf("Liveness: %v", err)
	}
	supervision, err := leaf.Supervision()
	if err != nil {
		t.Fatalf("Supervision: %v", err)
	}
	intervention, err := leaf.LastIntervention()
	if err != nil {
		t.Fatalf("LastIntervention: %v", err)
	}
	decision, err := decide.Decide(liveness, supervision, intervention)
	if err != nil {
		t.Fatalf("Decide: %v", err)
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
	if len(links) != 10 {
		t.Fatalf("got %d links, want 10", len(links))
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
	interventions, err := leaf.Interventions()
	if err != nil {
		t.Fatal(err)
	}
	if len(interventions) != 1 {
		t.Fatalf("got %d attempt(s), want 1", len(interventions))
	}
	if interventions[0].Outcome != records.OutcomeRefused {
		t.Fatalf("outcome = %s, want refused", interventions[0].Outcome)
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
	if !strings.Contains(decision.Refusal, interventions[0].Reason) {
		t.Fatalf("refusal must quote %q: %q", interventions[0].Reason, decision.Refusal)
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
}

// TestIndexAnswersBothDirections pins the two index views.
func TestIndexAnswersBothDirections(t *testing.T) {
	root := build(t)
	agents, err := root.Agents()
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 15 {
		t.Fatalf("got %d agent rows, want 15", len(agents))
	}
	runs, err := root.Runs()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || len(runs[0].Leaves) != 15 {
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
	if report.Leaves != 15 {
		t.Fatalf("inspected %d leaves, want 15", report.Leaves)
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
	if _, err := decide.Decide(&records.Liveness{Verdict: "paused"}, nil, nil); err == nil {
		t.Fatal("an unrecognized verdict must be refused")
	}
}
