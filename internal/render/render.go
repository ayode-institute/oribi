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
	"strings"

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
	// Intervention is the newest attempt, absent when nothing tried to help.
	Intervention *records.Intervention `json:"intervention,omitempty"`
}

// Live is the document `oribi live` prints.
type Live struct {
	Root      string     `json:"root"`
	ReadAt    string     `json:"readAt"`
	Links     int        `json:"links"`
	Instances []Instance `json:"instances"`
}

// Show is the document `oribi show` prints for one issue.
type Show struct {
	Root          string                 `json:"root"`
	ReadAt        string                 `json:"readAt"`
	Issue         string                 `json:"issue"`
	Leaf          string                 `json:"leaf"`
	Via           *records.Pointer       `json:"via,omitempty"`
	Found         bool                   `json:"found"`
	Decision      *Instance              `json:"decision,omitempty"`
	Session       *records.Session       `json:"session,omitempty"`
	Tools         *records.Tools         `json:"tools,omitempty"`
	Summary       *records.Summary       `json:"summary,omitempty"`
	Turn          *Turn                  `json:"turn,omitempty"`
	Interventions []records.Intervention `json:"interventions,omitempty"`
	Collections   []string               `json:"collections,omitempty"`
}

// Interventions is the document `oribi interventions` prints.
type Interventions struct {
	Root   string                 `json:"root"`
	ReadAt string                 `json:"readAt"`
	Issue  string                 `json:"issue"`
	Leaf   string                 `json:"leaf"`
	Count  int                    `json:"count"`
	Rows   []records.Intervention `json:"rows"`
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

// WriteJSON encodes a document.
func WriteJSON(w io.Writer, document any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(document)
}

// WriteLive prints the default fleet view: one line per live instance.
func WriteLive(w io.Writer, document Live) {
	fmt.Fprintf(w, "root %s at %s — %d live link(s)\n", document.Root, document.ReadAt, document.Links)
	if len(document.Instances) == 0 {
		fmt.Fprintln(w, "no live instances")
		return
	}
	fmt.Fprintf(w, "%-42s %-9s %-8s %-11s %s\n", "KEY", "VERDICT", "IDLE", "STATE", "AGENT/STEP")
	var refusals []string
	for _, instance := range document.Instances {
		if instance.Error != "" {
			fmt.Fprintf(w, "%-42s %-9s %-8s %-11s %s\n", instance.Key, "?", "-", "-", instance.Error)
			continue
		}
		fmt.Fprintf(w, "%-42s %-9s %-8s %-11s %s/%s\n",
			instance.Key, instance.Verdict, orDash(instance.Idle), orDash(instance.State),
			orDash(instance.Agent), orDash(instance.Step))
		if instance.Refusal != "" {
			refusals = append(refusals, instance.Key+": "+instance.Refusal)
		}
	}
	// A refusal is printed in full, never folded into the column.
	for _, refusal := range refusals {
		fmt.Fprintf(w, "\n%s\n", refusal)
	}
}

// WriteShow prints one issue's leaf.
func WriteShow(w io.Writer, document Show) {
	fmt.Fprintf(w, "issue %s\n", document.Issue)
	fmt.Fprintf(w, "root  %s at %s\n", document.Root, document.ReadAt)
	if !document.Found {
		fmt.Fprintf(w, "leaf  (no data for this issue)\n")
		return
	}
	fmt.Fprintf(w, "leaf  %s\n", document.Leaf)
	if document.Via != nil {
		fmt.Fprintf(w, "via   @pointer %s → %s (umbrella %s)\n", document.Via.Issue, document.Via.Leaf, document.Via.Umbrella)
	}
	if decision := document.Decision; decision != nil {
		fmt.Fprintf(w, "verdict %s (%s)\n", decision.Verdict, decision.Reason)
		if decision.Error != "" {
			fmt.Fprintf(w, "error   %s\n", decision.Error)
		}
		if decision.Refusal != "" {
			fmt.Fprintf(w, "        %s\n", decision.Refusal)
		}
	}
	if document.Session != nil {
		fmt.Fprintf(w, "session %s", document.Session.Kind)
		if len(document.Session.Covers) > 0 {
			fmt.Fprintf(w, " covers %s", strings.Join(document.Session.Covers, ", "))
		}
		fmt.Fprintln(w)
	}
	if document.Tools != nil {
		fmt.Fprintf(w, "tools  %s phase=%s inputCharsSoFar=%d\n",
			orDash(document.Tools.Tool), document.Tools.Phase, document.Tools.InputCharsSoFar)
	}
	if document.Turn != nil {
		fmt.Fprintf(w, "turn   %s — %s\n", document.Turn.Outcome, document.Turn.Basis)
	}
	if document.Summary != nil {
		fmt.Fprintf(w, "summary turns=%d modelCalls=%d toolCalls=%d longestTurnMs=%d longestGapMs=%d\n",
			document.Summary.Turns, document.Summary.ModelCalls, document.Summary.ToolCalls,
			document.Summary.LongestTurnMs, document.Summary.LongestGapMs)
	}
	if len(document.Interventions) > 0 {
		fmt.Fprintf(w, "tried  %d attempt(s):\n", len(document.Interventions))
		for _, attempt := range document.Interventions {
			fmt.Fprintf(w, "       %s  %-9s %-8s %-11s %s\n",
				decide.Clock(attempt.TS), attempt.Kind, attempt.Source, attempt.Outcome, orDash(attempt.Reason))
		}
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
	fmt.Fprintf(w, "root  %s at %s — %d attempt(s)\n", document.Root, document.ReadAt, document.Count)
	if len(document.Rows) == 0 {
		fmt.Fprintln(w, "nothing tried to help: no intervention was attempted, so any refusal is about the agent")
		return
	}
	fmt.Fprintf(w, "%-13s %-10s %-9s %-12s %s\n", "AT", "KIND", "SOURCE", "OUTCOME", "REASON")
	for _, attempt := range document.Rows {
		fmt.Fprintf(w, "%-13s %-10s %-9s %-12s %s\n",
			decide.Clock(attempt.TS), attempt.Kind, attempt.Source, attempt.Outcome, orDash(attempt.Reason))
	}
	// The newest row is the one the contract says a refusal must cite.
	newest := document.Rows[len(document.Rows)-1]
	fmt.Fprintf(w, "\nnewest: %s\n", decide.InterventionLine(&newest))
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
