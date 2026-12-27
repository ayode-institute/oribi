// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"context"
	"sync"
	"testing"
	"time"
)

// Rapid submissions restart the debounce timer: the coalescer runs only the
// latest submission and produces one result for it.
func TestCoalescerDebouncesToLatestSubmission(t *testing.T) {
	c := newCoalescer[string](50 * time.Millisecond)
	defer c.close()
	var mu sync.Mutex
	var ran []string
	for _, id := range []string{"a", "b", "c"} {
		id := id
		c.submit(id, func(context.Context) string {
			mu.Lock()
			ran = append(ran, id)
			mu.Unlock()
			return id
		})
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case res := <-c.results:
		if res.id != "c" || res.value != "c" {
			t.Fatalf("result = %q/%q, want the latest submission c", res.id, res.value)
		}
	case <-time.After(time.Second):
		t.Fatal("the coalescer did not produce a result")
	}
	select {
	case res := <-c.results:
		t.Fatalf("an extra result arrived for %q", res.id)
	case <-time.After(80 * time.Millisecond):
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ran) != 1 || ran[0] != "c" {
		t.Fatalf("runs = %v, want only the latest submission", ran)
	}
}

// A newer submission cancels the in-flight read and only its result is emitted.
func TestCoalescerCancelsSupersededRead(t *testing.T) {
	c := newCoalescer[string](5 * time.Millisecond)
	defer c.close()
	started := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)
	c.submit("a", func(ctx context.Context) string {
		started <- struct{}{}
		<-ctx.Done()
		canceled <- struct{}{}
		return "a"
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("the first read did not start")
	}
	gen := c.submit("b", func(context.Context) string { return "b" })
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("superseding the read did not cancel its context")
	}
	select {
	case res := <-c.results:
		if res.id != "b" || res.value != "b" || res.gen != gen {
			t.Fatalf("result = %+v, want the superseding request %q (gen %d)", res, "b", gen)
		}
	case <-time.After(time.Second):
		t.Fatal("the superseding read produced no result")
	}
	select {
	case res := <-c.results:
		t.Fatalf("the canceled read still produced a result: %+v", res)
	case <-time.After(60 * time.Millisecond):
	}
}
