// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func controlModel(t *testing.T, state string, submit func(ControlRequest) (string, error)) *Model {
	t.Helper()
	if submit == nil {
		submit = func(ControlRequest) (string, error) { return "", nil }
	}
	model := jobModel()
	model.Rows[0].ControlState = state
	model.Rows[0].Instance = "inst-1"
	model.Control = submit
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	return model
}

// Pause is offered only on an open running row; resume only on an open paused
// row. Requested, resuming and closed rows offer neither.
func TestControlAvailabilityBySassabyState(t *testing.T) {
	for _, tc := range []struct {
		state  string
		pause  bool
		resume bool
	}{
		{"running", true, false},
		{"pause-effective", false, true},
		{"pause-requested", false, false},
		{"resume-requested", false, false},
		{"", false, false},
	} {
		model := controlModel(t, tc.state, nil)
		if got := model.CanPause(); got != tc.pause {
			t.Fatalf("state %q: CanPause = %t, want %t", tc.state, got, tc.pause)
		}
		if got := model.CanResume(); got != tc.resume {
			t.Fatalf("state %q: CanResume = %t, want %t", tc.state, got, tc.resume)
		}
		hint := model.hintBar()
		if strings.Contains(hint, "p)ause") != tc.pause {
			t.Fatalf("state %q: hint = %q, pause legend mismatch", tc.state, hint)
		}
		if strings.Contains(hint, "r)esume") != tc.resume {
			t.Fatalf("state %q: hint = %q, resume legend mismatch", tc.state, hint)
		}
		if !strings.Contains(hint, "R refresh") || strings.Contains(hint, "r refresh") {
			t.Fatalf("state %q: hint = %q, want uppercase R refresh only", tc.state, hint)
		}
	}

	model := controlModel(t, "pause-effective", nil)
	model.Focus = FocusLogs
	model.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if model.CanResume() || model.CanPause() {
		t.Fatal("a non-job pane offered pause or resume")
	}

	closed := controlModel(t, "pause-effective", nil)
	closed.Rows[0].WorkflowStatus = "terminal"
	closed.Rows[0].Outcome = "delivered"
	closed.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	if closed.CanResume() || closed.CanPause() {
		t.Fatal("a completed issue offered pause or resume")
	}
	if !closed.CanRemove() || !strings.Contains(closed.hintBar(), "r)emove") {
		t.Fatalf("closed row = remove %t hint %q, want remove available", closed.CanRemove(), closed.hintBar())
	}

	unwired := controlModel(t, "running", nil)
	unwired.Control = nil
	if unwired.CanPause() || unwired.CanResume() {
		t.Fatal("an unwired control callback offered pause or resume")
	}
}

// p captures the selected live target off the event loop; the callback runs
// only when the runner takes the request, and success requests a refresh.
func TestPauseCapturesSelectedTargetAndAppliesResult(t *testing.T) {
	var received []ControlRequest
	model := controlModel(t, "running", func(request ControlRequest) (string, error) {
		received = append(received, request)
		return "", nil
	})
	if !model.key("pause") {
		t.Fatal("pause ended the view")
	}
	if model.ControlNotice != "pausing…" {
		t.Fatalf("notice = %q", model.ControlNotice)
	}
	request := model.takePendingControl()
	if request == nil || request.Action != "pause" || request.LiveKey != "job-1" || request.Instance != "inst-1" {
		t.Fatalf("request = %+v", request)
	}
	if model.takePendingControl() != nil {
		t.Fatal("the same pause request was taken twice")
	}
	if len(received) != 0 {
		t.Fatalf("the TUI called Eland inline: %+v", received)
	}
	summary, err := model.Control(*request)
	model.applyControl(controlMsg{request: *request, summary: summary, err: err})
	if len(received) != 1 || received[0] != *request {
		t.Fatalf("received = %+v", received)
	}
	if model.ControlNotice != "paused job-1" || !model.ControlRequested {
		t.Fatalf("notice = %q requested = %t", model.ControlNotice, model.ControlRequested)
	}
}

func TestControlFailureReportsWithoutRequestingRefresh(t *testing.T) {
	model := controlModel(t, "pause-effective", func(ControlRequest) (string, error) {
		return "", errors.New("no running instance for live key \"job-1\"")
	})
	model.key("remove")
	request := model.takePendingControl()
	if request == nil || request.Action != "resume" {
		t.Fatalf("request = %+v, want resume", request)
	}
	if model.ControlNotice != "resuming…" {
		t.Fatalf("notice = %q", model.ControlNotice)
	}
	summary, err := model.Control(*request)
	model.applyControl(controlMsg{request: *request, summary: summary, err: err})
	if !strings.Contains(model.ControlNotice, "resume failed:") || !strings.Contains(model.ControlNotice, "no running instance") {
		t.Fatalf("notice = %q", model.ControlNotice)
	}
	if model.ControlRequested {
		t.Fatal("a failed resume requested a refresh")
	}
}

// r is resume on an open paused row and remove on a completed row; neither
// action triggers the other, and lowercase r no longer refreshes.
func TestResumeAndRemoveShareLowercaseRWithoutConflict(t *testing.T) {
	model := controlModel(t, "pause-effective", nil)
	if !model.key("remove") {
		t.Fatal("remove ended the view")
	}
	if model.RemovePrompt != "" {
		t.Fatal("a paused open row opened the remove prompt")
	}
	if request := model.takePendingControl(); request == nil || request.Action != "resume" || request.LiveKey != "job-1" {
		t.Fatalf("request = %+v, want resume", request)
	}

	completed := controlModel(t, "running", nil)
	completed.Rows[0].WorkflowStatus = "terminal"
	completed.Rows[0].Outcome = "delivered"
	completed.Render(160, 30, sampleStats(), &hostSampler{}, time.Now(), false)
	completed.key("remove")
	if completed.RemovePrompt != "job-1" || completed.RemoveLink != "_succeeded" {
		t.Fatalf("prompt = %q/%q, want _succeeded/job-1", completed.RemoveLink, completed.RemovePrompt)
	}
	if completed.takePendingControl() != nil {
		t.Fatal("remove also requested resume")
	}
}

func TestUnavailableControlKeysReportAndSendNothing(t *testing.T) {
	model := controlModel(t, "running", nil)
	model.key("remove")
	if model.takePendingControl() != nil || model.RemovePrompt != "" {
		t.Fatal("r on a running open row sent a request or opened remove")
	}
	if model.ControlNotice != "resume unavailable: control state is running" {
		t.Fatalf("notice = %q", model.ControlNotice)
	}

	for state, action := range map[string]string{
		"pause-effective":  "pause",
		"pause-requested":  "pause",
		"resume-requested": "resume",
		"":                 "pause",
	} {
		model = controlModel(t, state, nil)
		model.key(action)
		if model.takePendingControl() != nil {
			t.Fatalf("state %q: %s sent a request", state, action)
		}
		want := action + " unavailable: control state is " + state
		if state == "" {
			want = action + " unavailable: no @control state"
		}
		if model.ControlNotice != want {
			t.Fatalf("state %q: notice = %q, want %q", state, model.ControlNotice, want)
		}
	}

	other := controlModel(t, "running", nil)
	other.Focus = FocusLogs
	other.key("pause")
	if other.takePendingControl() != nil || other.ControlNotice != "" {
		t.Fatalf("a non-job pane acted: notice=%q", other.ControlNotice)
	}
}
