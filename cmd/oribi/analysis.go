// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ayode-institute/oribi/internal/registry"
)

// analysisLimit bounds how much of the step list the analysis reports. A run of
// forty steps is a loop, and the loop is stated separately; the tail is what
// tells the reader where it currently is.
const analysisLimit = 5

const (
	// blockedReasonLimit keeps a block's prose readable in a narrow pane. The
	// full verdict is always on disk; this is a summary, not the record.
	blockedReasonLimit = 240
	stepReasonLimit    = 160
)

// journalRow is one line of a run's journal: the step that started, finished or
// stopped, and the router's decision.
type journalRow struct {
	At      string `json:"at"`
	StepID  string `json:"stepId"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
}

// reviewRecord is the part of a review verdict the analysis reads: what it
// decided and which findings it recorded.
type reviewRecord struct {
	Step     string `json:"step"`
	Verdict  string `json:"verdict"`
	Summary  string `json:"summary"`
	Findings []struct {
		ID string `json:"id"`
	} `json:"findings"`
	// Blockers is where a blocked verdict states why. Summary is the review's
	// narrative and can read like an approval, so it is only a fallback.
	Blockers []struct {
		ID       string `json:"id"`
		Class    string `json:"class"`
		Failure  string `json:"failure"`
		Evidence string `json:"evidence"`
	} `json:"blockers"`
}

// analyseIssue states an issue's progress as facts read from its run record:
// the steps it completed, the verdicts it produced, the findings that stayed
// open, and whether an id repeats. A summary read from the record can be
// trusted where a narrative cannot, so nothing here is inferred.
func analyseIssue(leaf *registry.Leaf, key, issue string) []string {
	if leaf == nil {
		return nil
	}
	issueDir, ok := leaf.DerivedIssueDir()
	if !ok {
		return nil
	}
	lines := analyseRun(issueDir, issue)
	if measured, err := leaf.UsageStat(); err == nil {
		cost := "-"
		if measured.CostUSD != nil {
			cost = fmt.Sprintf("$%.2f", *measured.CostUSD)
			if measured.CostEstimated {
				cost += "*"
			}
		}
		lines = append(lines, "", "USAGE",
			fmt.Sprintf("  %s tokens · %s calls", compactTokens(measured.InputTokens+measured.OutputTokens), thousands(measured.ToolCalls)),
			fmt.Sprintf("  %d agents · %s", measured.Agents, cost))
	}
	return lines
}

// analyseRun reads one issue's run record and states what it shows. It takes
// the issue directory rather than a leaf so the reading can be exercised
// against a fixture.
func analyseRun(issueDir, issue string) []string {
	runDir := newestRunDir(issueDir)
	if runDir == "" {
		return []string{valueOr(issue), "", "no run record", "  " + issueDir}
	}
	rows := readJournal(filepath.Join(runDir, "journal.jsonl"))
	reviews := readReviews(runDir)

	lines := []string{valueOr(issue), "run       " + filepath.Base(runDir)}
	if start, end, ok := journalSpan(rows); ok {
		lines = append(lines, fmt.Sprintf("elapsed   %s · %d completed · %d stopped",
			shortDuration(end.Sub(start)), countOutcome(rows, "completed"), countOutcome(rows, "stopped")))
	}

	// NOW ties the record to the live state: a job can read "working" while its
	// latest review blocked, because the block is why the route went where it is.
	lines = append(lines, "", "NOW")
	if step := currentStep(rows); step != "" {
		lines = append(lines, "  "+step)
	}
	if last := lastRouted(rows); last != "" {
		lines = append(lines, "  routed by "+last)
	} else {
		lines = append(lines, "  no conditional routing recorded")
	}

	// Sections rather than one column of key-value pairs: the pane is narrow, and
	// a heading lets a long value wrap under itself instead of under its label.
	lines = append(lines, "", "PLAN")
	if plan := planOutcome(reviews); plan != "" {
		lines = append(lines, "  "+plan)
	} else {
		lines = append(lines, "  no plan review recorded")
	}

	lines = append(lines, "", "PHASES")
	if phases := phaseCounts(rows); phases != "" {
		lines = append(lines, "  "+phases)
	} else {
		lines = append(lines, "  no step completed")
	}

	if blocked := blockedSections(reviews); len(blocked) > 0 {
		lines = append(lines, "", "BLOCKED REVIEWS")
		lines = append(lines, blocked...)
	}

	if loops := loopSections(reviews); len(loops) > 0 {
		lines = append(lines, "", "LOOP")
		lines = append(lines, loops...)
	}

	lines = append(lines, "", "STEPS", "  time      step                     outcome")
	for _, row := range tailSteps(rows, analysisLimit) {
		clock := row.At
		if len(clock) >= 19 {
			clock = clock[11:19]
		}
		lines = append(lines, fmt.Sprintf("  %s  %-24s %s", clock, row.StepID, row.Outcome))
		if row.Reason != "" {
			lines = append(lines, "    "+trim(row.Reason, stepReasonLimit))
		}
	}
	return lines
}

// newestRunDir picks the run the leaf is currently working in: the most
// recently written journal under the issue's logs.
func newestRunDir(issueDir string) string {
	entries, err := os.ReadDir(filepath.Join(issueDir, "logs"))
	if err != nil {
		return ""
	}
	type candidate struct {
		path string
		at   time.Time
	}
	var runs []candidate
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(issueDir, "logs", entry.Name())
		info, err := os.Stat(filepath.Join(path, "journal.jsonl"))
		if err != nil {
			continue
		}
		runs = append(runs, candidate{path, info.ModTime()})
	}
	if len(runs) == 0 {
		return ""
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].at.After(runs[j].at) })
	return runs[0].path
}

func readJournal(path string) []journalRow {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var rows []journalRow
	for _, line := range strings.Split(string(body), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var row journalRow
		if json.Unmarshal([]byte(line), &row) == nil {
			rows = append(rows, row)
		}
	}
	return rows
}

// readReviews collects every review verdict the run produced, in the order the
// steps recorded them.
func readReviews(runDir string) []reviewRecord {
	paths, err := filepath.Glob(filepath.Join(runDir, "steps", "*", "*review*verdict*"))
	if err != nil {
		return nil
	}
	sort.Strings(paths)
	var reviews []reviewRecord
	for _, path := range paths {
		// A review writes a draft beside its verdict; counting both would make
		// every finding look repeated and report a loop that never happened.
		if strings.Contains(filepath.Base(path), ".draft") {
			continue
		}
		body, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var record reviewRecord
		if json.Unmarshal(body, &record) != nil {
			continue
		}
		if record.Step == "" {
			record.Step = filepath.Base(filepath.Dir(path))
		}
		reviews = append(reviews, record)
	}
	return reviews
}

func journalSpan(rows []journalRow) (time.Time, time.Time, bool) {
	var start, end time.Time
	for _, row := range rows {
		at, err := time.Parse(time.RFC3339Nano, row.At)
		if err != nil {
			continue
		}
		if start.IsZero() {
			start = at
		}
		end = at
	}
	return start, end, !start.IsZero()
}

func countOutcome(rows []journalRow, outcome string) int {
	count := 0
	for _, row := range rows {
		if row.Outcome == outcome {
			count++
		}
	}
	return count
}

// phaseCounts names how many times each state ran, which is how a loop shows
// itself: implemented×4 is not a step count, it is a cycle count.
func phaseCounts(rows []journalRow) string {
	order := []string{}
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, row := range rows {
		if row.Outcome != "completed" || row.StepID == "" {
			continue
		}
		phase := row.StepID
		if dash := strings.LastIndexByte(phase, '-'); dash > 0 {
			phase = phase[:dash]
		}
		if !seen[phase] {
			seen[phase] = true
			order = append(order, phase)
		}
		counts[phase]++
	}
	parts := make([]string, 0, len(order))
	for _, phase := range order {
		parts = append(parts, fmt.Sprintf("%s×%d", phase, counts[phase]))
	}
	return strings.Join(parts, " · ")
}

// planOutcome states the plan's outcome and how many revisions it took to get
// there, which is the difference between a plan that was right and a plan that
// was repaired into place.
func planOutcome(reviews []reviewRecord) string {
	revisions := 0
	last := ""
	for _, review := range reviews {
		if !strings.Contains(review.Step, "plan-reviewed") {
			continue
		}
		switch review.Verdict {
		case "request_changes":
			revisions++
			last = "rejected after " + plural(revisions, "review")
		default:
			last = fmt.Sprintf("%s at %s", verdictWord(review.Verdict), review.Step)
			if revisions > 0 {
				last += fmt.Sprintf(" after %s", plural(revisions, "revision"))
			}
		}
	}
	return last
}

// blockedSections name each blocked verdict and why it blocked. A verdict's
// summary is its narrative and can read like an approval, so the reason comes
// from its blockers; the summary is only a fallback for an older verdict.
func blockedSections(reviews []reviewRecord) []string {
	var lines []string
	blocked := 0
	shown := 0
	for _, review := range reviews {
		if review.Verdict != "blocked" {
			continue
		}
		blocked++
		if blocked > 2 {
			continue
		}
		shown++
		heading := "  " + review.Step
		if len(review.Blockers) > 0 {
			heading += " · " + plural(len(review.Blockers), "blocker")
		}
		lines = append(lines, heading)
		for _, blocker := range review.Blockers {
			lines = append(lines, "    "+trim(blockerLine(blocker.ID, blocker.Failure), blockedReasonLimit))
		}
		if len(review.Blockers) == 0 {
			lines = append(lines, "    "+trim(review.Summary, blockedReasonLimit))
		}
	}
	if blocked > shown {
		lines = append(lines, fmt.Sprintf("  (+%d more blocked verdicts)", blocked-shown))
	}
	return lines
}

// blockerLine names the blocker and states its failure: an id alone says a
// review objected, not to what.
func blockerLine(id, failure string) string {
	failure = strings.TrimSpace(failure)
	switch {
	case id != "" && failure != "":
		return id + ": " + failure
	case id != "":
		return id
	}
	return failure
}

func countBlocked(reviews []reviewRecord) int {
	count := 0
	for _, review := range reviews {
		if review.Verdict == "blocked" {
			count++
		}
	}
	return count
}

// loopSections name a finding id recorded by more than one review. That is the
// deterministic signature of a cycle: the same defect coming back. The reviews
// that recorded it are listed under the id.
func loopSections(reviews []reviewRecord) []string {
	order := []string{}
	steps := map[string][]string{}
	for _, review := range reviews {
		for _, finding := range review.Findings {
			if finding.ID == "" {
				continue
			}
			if _, ok := steps[finding.ID]; !ok {
				order = append(order, finding.ID)
			}
			steps[finding.ID] = append(steps[finding.ID], review.Step)
		}
	}
	var lines []string
	for _, id := range order {
		if len(steps[id]) < 2 {
			continue
		}
		lines = append(lines, fmt.Sprintf("  %s · %s", id, plural(len(steps[id]), "review")),
			"    "+strings.Join(steps[id], ", "))
	}
	return lines
}

// currentStep is the step the record names last, which is the one the run is in
// or has just finished.
func currentStep(rows []journalRow) string {
	for index := len(rows) - 1; index >= 0; index-- {
		if rows[index].StepID != "" {
			return rows[index].StepID
		}
	}
	return ""
}

// lastRouted states the last decision the router recorded. "unconditional" is
// the absence of a condition, not a decision, so it is passed over for the last
// entry that actually names one.
func lastRouted(rows []journalRow) string {
	for index := len(rows) - 1; index >= 0; index-- {
		reason := rows[index].Reason
		if rows[index].Outcome != "routed" || reason == "" || reason == "unconditional" {
			continue
		}
		return trim(reason, 120)
	}
	return ""
}

func tailSteps(rows []journalRow, limit int) []journalRow {
	var steps []journalRow
	for _, row := range rows {
		if row.StepID == "" || row.Outcome == "" || row.Outcome == "progress" || row.Outcome == "steer" {
			continue
		}
		steps = append(steps, row)
	}
	if len(steps) > limit {
		steps = steps[len(steps)-limit:]
	}
	return steps
}

func shortDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

func compactTokens(tokens int64) string {
	switch {
	case tokens >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(tokens)/1_000_000)
	case tokens >= 1_000:
		return fmt.Sprintf("%.1fK", float64(tokens)/1_000)
	}
	return fmt.Sprintf("%d", tokens)
}

func plural(count int, word string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, word)
	}
	return fmt.Sprintf("%d %ss", count, word)
}

// trim cuts text at a word boundary, so a summary never ends mid-word.
func trim(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	cut := string(runes[:limit])
	if at := strings.LastIndexByte(cut, ' '); at > limit/2 {
		cut = cut[:at]
	}
	return strings.TrimRight(cut, " ,.;:—-") + "…"
}

// verdictWord states a schema verdict as prose.
func verdictWord(verdict string) string {
	switch verdict {
	case "approve":
		return "approved"
	case "request_changes":
		return "rejected"
	}
	return verdict
}

// thousands groups a count for reading: 4577 is a number, 4,577 is a quantity.
func thousands(value int) string {
	digits := fmt.Sprintf("%d", value)
	var out strings.Builder
	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(digit)
	}
	return out.String()
}
