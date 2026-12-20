// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// All rights reserved.
//
// This software is confidential and proprietary information of ĀYŌDÈ.
// It is intended solely for internal use by authorized personnel within ĀYŌDÈ.
// Any unauthorized use, distribution, or reproduction of this software is strictly prohibited.
//
// https://ayode.institute

package main

import (
	"errors"
	"testing"
	"time"

	"github.com/ayode-institute/oribi/internal/registry"
	"github.com/ayode-institute/oribi/internal/render"
)

// errUnreadable stands in for a registry read that told us nothing.
var errUnreadable = errors.New("registry unreadable")

// liveStateWith builds a read of the fleet: `live` jobs admitted by the live
// index, then `finished` jobs the suspended and succeeded indexes list.
func liveStateWith(live []render.Instance, finished ...render.Instance) liveState {
	state := liveState{
		document: render.Live{Instances: append(append([]render.Instance{}, live...), finished...), Links: len(live)},
		leaves:   map[string]*registry.Leaf{},
	}
	state.instances = map[string]render.Instance{}
	for _, instance := range state.document.Instances {
		state.instances[instance.Key] = instance
	}
	return state
}

func rowKeys(state liveState) []string {
	keys := make([]string, 0, len(state.document.Instances))
	for _, instance := range state.document.Instances {
		keys = append(keys, instance.Key)
	}
	return keys
}

// TestTransitioningKeepsAJobAcrossAStepBoundary is the reason this exists: the
// run writer clears the live link when a step's agent answers, so the next read
// finds the job in no index at all. The board must show it, not drop it.
func TestTransitioningKeepsAJobAcrossAStepBoundary(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 30, 0, 0, time.UTC)
	memory := newTransitions(transitionWindow)
	live := render.Instance{Key: "job-1", Verdict: "working", State: "tool_input", Step: "feature-reviewed-2"}

	withLeaf := liveStateWith([]render.Instance{live})
	withLeaf.leaves["job-1"] = &registry.Leaf{Path: "/fleet/job-1", Rel: "job-1"}
	first := memory.apply(withLeaf, now)
	if got := rowKeys(first); len(got) != 1 || got[0] != "job-1" {
		t.Fatalf("rows = %v, want the live job", got)
	}

	// The step answers: the live link is gone, and nothing has replaced it yet.
	gap := memory.apply(liveStateWith(nil), now.Add(5*time.Second))
	if got := rowKeys(gap); len(got) != 1 || got[0] != "job-1" {
		t.Fatalf("rows during the gap = %v, want the job kept", got)
	}
	kept := gap.document.Instances[0]
	if kept.State != transitioningState {
		t.Fatalf("state during the gap = %q, want %q", kept.State, transitioningState)
	}
	if kept.Verdict != live.Verdict {
		t.Fatalf("verdict during the gap = %q, want the last observed %q", kept.Verdict, live.Verdict)
	}
	if gap.leaves["job-1"] == nil {
		t.Fatal("the leaf was dropped during the gap, so the record and log panes would go blank")
	}
	if _, ok := gap.instances["job-1"]; !ok {
		t.Fatal("the instance was dropped during the gap, so the analysis pane would have nothing to read")
	}

	// The next step launches: the live row returns and the transition row goes.
	next := render.Instance{Key: "job-1", Verdict: "working", State: "thinking", Step: "pull-request-3"}
	back := memory.apply(liveStateWith([]render.Instance{next}), now.Add(15*time.Second))
	if got := rowKeys(back); len(got) != 1 || got[0] != "job-1" {
		t.Fatalf("rows after the next step launched = %v, want exactly one", got)
	}
	if back.document.Instances[0].State != "thinking" {
		t.Fatalf("state after relaunch = %q, want the new step's own state", back.document.Instances[0].State)
	}
}

// TestTransitioningExpires proves the window is bounded: a job that never comes
// back must leave the board rather than stay forever.
func TestTransitioningExpires(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 30, 0, 0, time.UTC)
	memory := newTransitions(transitionWindow)
	live := render.Instance{Key: "job-1", Verdict: "working", State: "tool_input"}
	memory.apply(liveStateWith([]render.Instance{live}), now)

	inside := memory.apply(liveStateWith(nil), now.Add(transitionWindow-time.Second))
	if got := rowKeys(inside); len(got) != 1 {
		t.Fatalf("rows inside the window = %v, want the job kept", got)
	}
	outside := memory.apply(liveStateWith(nil), now.Add(transitionWindow+time.Second))
	if got := rowKeys(outside); len(got) != 0 {
		t.Fatalf("rows outside the window = %v, want none", got)
	}
}

// TestTransitioningDoesNotShadowAFinishedJob keeps the board honest: a job the
// board lists as suspended or finished keeps that row, and gets no second one.
func TestTransitioningDoesNotShadowAFinishedJob(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 30, 0, 0, time.UTC)
	memory := newTransitions(transitionWindow)
	live := render.Instance{Key: "job-1", Verdict: "working", State: "tool_input"}
	memory.apply(liveStateWith([]render.Instance{live}), now)

	suspended := render.Instance{Key: "job-1", Verdict: "suspended", State: "feature-reviewed"}
	state := memory.apply(liveStateWith(nil, suspended), now.Add(5*time.Second))
	if got := rowKeys(state); len(got) != 1 || got[0] != "job-1" {
		t.Fatalf("rows = %v, want exactly the suspended row", got)
	}
	if state.document.Instances[0].Verdict != "suspended" {
		t.Fatalf("verdict = %q, want the board's own suspended row", state.document.Instances[0].Verdict)
	}
	if _, kept := memory.last["job-1"]; kept {
		t.Fatal("a finished job stayed in the memory, so it could return as transitioning")
	}
}

// TestTransitioningLeavesAnUnreadableRegistryAlone: a failed read says nothing
// about who is live, so it must neither invent rows nor age the memory out.
func TestTransitioningLeavesAnUnreadableRegistryAlone(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 30, 0, 0, time.UTC)
	memory := newTransitions(transitionWindow)
	live := render.Instance{Key: "job-1", Verdict: "working", State: "tool_input"}
	memory.apply(liveStateWith([]render.Instance{live}), now)

	failing := liveState{err: errUnreadable}
	got := memory.apply(failing, now.Add(time.Hour))
	if len(got.document.Instances) != 0 {
		t.Fatalf("an unreadable read produced %d rows, want none", len(got.document.Instances))
	}
	if _, kept := memory.last["job-1"]; !kept {
		t.Fatal("an unreadable read aged the memory out")
	}
}
