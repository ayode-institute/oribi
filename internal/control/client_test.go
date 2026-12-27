// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package control

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPauseCallsPauseInstancesByLiveKey(t *testing.T) {
	var received struct {
		Name      string
		Arguments map[string]any
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		var rpc struct {
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if err := json.Unmarshal(body, &rpc); err != nil {
			t.Errorf("request: %v", err)
			return
		}
		received.Name = rpc.Params.Name
		received.Arguments = rpc.Params.Arguments
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"paused project-00000001"}],"structuredContent":{"results":[{"outcome":"paused"}]}}}`))
	}))
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Pause(context.Background(), Request{LiveKey: "project-00000001", Instance: "instance-1"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "paused project-00000001" || !strings.Contains(string(result.Structured), `"paused"`) {
		t.Fatalf("result = %+v", result)
	}
	if received.Name != "pause_instances" {
		t.Fatalf("tool = %q, want pause_instances", received.Name)
	}
	keys, _ := received.Arguments["live_keys"].([]any)
	if len(keys) != 1 || keys[0] != "project-00000001" {
		t.Fatalf("arguments = %+v", received.Arguments)
	}
	if _, present := received.Arguments["instances"]; present {
		t.Fatalf("instance fallback was sent beside the live key: %+v", received.Arguments)
	}
}

func TestResumeFallsBackToInstanceAndSurfacesRefusal(t *testing.T) {
	var receivedName string
	var receivedArguments map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		var rpc struct {
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if err := json.Unmarshal(body, &rpc); err != nil {
			t.Errorf("request: %v", err)
			return
		}
		receivedName, receivedArguments = rpc.Params.Name, rpc.Params.Arguments
		_, _ = writer.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"no running instance for instance \"instance-1\""}],"isError":true}}`))
	}))
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Resume(context.Background(), Request{Instance: "instance-1"}); err == nil ||
		!strings.Contains(err.Error(), "no running instance") {
		t.Fatalf("Resume = %v, want the Eland refusal", err)
	}
	if receivedName != "resume_instances" {
		t.Fatalf("tool = %q, want resume_instances", receivedName)
	}
	instances, _ := receivedArguments["instances"].([]any)
	if len(instances) != 1 || instances[0] != "instance-1" {
		t.Fatalf("arguments = %+v", receivedArguments)
	}
}

func TestControlRequiresATarget(t *testing.T) {
	client, err := New("http://127.0.0.1:18090")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Pause(context.Background(), Request{}); err == nil ||
		!strings.Contains(err.Error(), "live key or an instance id") {
		t.Fatalf("Pause = %v, want a missing-target refusal", err)
	}
}
