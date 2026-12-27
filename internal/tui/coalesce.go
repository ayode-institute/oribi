// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"context"
	"sync"
	"time"
)

// coalesceResult is one completed read for a coalescer. Gen is the generation
// submit returned, so the event loop can drop a result whose request was
// superseded before the result was delivered.
type coalesceResult[T any] struct {
	id    string
	gen   uint64
	value T
}

type coalesceRequest[T any] struct {
	id  string
	gen uint64
	run func(context.Context) T
}

type coalesceDone[T any] struct {
	request *coalesceRequest[T]
	value   T
}

// coalescer runs at most one read at a time for one kind of selection data.
//
// A newer submission cancels the in-flight read and restarts the debounce
// timer, so moving the cursor across ten rows issues one read for the row the
// cursor settles on, not ten. submit never blocks the event loop: the worker
// owns the timer, the cancellation and the work goroutine, and returns results
// only for the latest generation.
type coalescer[T any] struct {
	debounce time.Duration
	results  chan coalesceResult[T]
	notify   chan struct{}
	done     chan coalesceDone[T]
	stop     chan struct{}
	once     sync.Once

	mu        sync.Mutex
	pending   *coalesceRequest[T]
	latestGen uint64
	nextGen   uint64
	cancelRun context.CancelFunc
}

func newCoalescer[T any](debounce time.Duration) *coalescer[T] {
	if debounce < 0 {
		debounce = 0
	}
	c := &coalescer[T]{
		debounce: debounce,
		results:  make(chan coalesceResult[T], 1),
		notify:   make(chan struct{}, 1),
		done:     make(chan coalesceDone[T], 4),
		stop:     make(chan struct{}),
	}
	go c.loop()
	return c
}

// submit replaces the pending read with id/run and returns its generation.
// The read starts after the debounce interval unless another submission
// supersedes it first.
func (c *coalescer[T]) submit(id string, run func(context.Context) T) uint64 {
	c.mu.Lock()
	c.nextGen++
	gen := c.nextGen
	c.latestGen = gen
	c.pending = &coalesceRequest[T]{id: id, gen: gen, run: run}
	c.mu.Unlock()
	select {
	case c.notify <- struct{}{}:
	default:
	}
	return gen
}

// cancel discards any pending or in-flight read without producing a result.
func (c *coalescer[T]) cancel() {
	c.mu.Lock()
	c.nextGen++
	c.latestGen = c.nextGen
	c.pending = nil
	if c.cancelRun != nil {
		c.cancelRun()
		c.cancelRun = nil
	}
	c.mu.Unlock()
	select {
	case c.notify <- struct{}{}:
	default:
	}
}

func (c *coalescer[T]) close() {
	c.once.Do(func() {
		close(c.stop)
		c.mu.Lock()
		if c.cancelRun != nil {
			c.cancelRun()
			c.cancelRun = nil
		}
		c.mu.Unlock()
	})
}

func (c *coalescer[T]) loop() {
	var timer *time.Timer
	var timerC <-chan time.Time
	for {
		select {
		case <-c.stop:
			if timer != nil {
				timer.Stop()
			}
			return
		case <-c.notify:
			c.mu.Lock()
			if c.cancelRun != nil {
				c.cancelRun()
				c.cancelRun = nil
			}
			if timer != nil {
				timer.Stop()
				timer = nil
			}
			timerC = nil
			if c.pending != nil {
				timer = time.NewTimer(c.debounce)
				timerC = timer.C
			}
			c.mu.Unlock()
		case <-timerC:
			timerC = nil
			c.mu.Lock()
			item := c.pending
			c.pending = nil
			if item != nil {
				ctx, cancel := context.WithCancel(context.Background())
				c.cancelRun = cancel
				go func(item *coalesceRequest[T], ctx context.Context) {
					value := item.run(ctx)
					if ctx.Err() != nil {
						cancel()
						return
					}
					select {
					case c.done <- coalesceDone[T]{request: item, value: value}:
					case <-ctx.Done():
					case <-c.stop:
					}
				}(item, ctx)
			}
			c.mu.Unlock()
		case finished := <-c.done:
			c.mu.Lock()
			valid := finished.request.gen == c.latestGen
			if valid && c.cancelRun != nil {
				c.cancelRun()
				c.cancelRun = nil
			}
			c.mu.Unlock()
			if !valid {
				continue
			}
			select {
			case c.results <- coalesceResult[T]{
				id:    finished.request.id,
				gen:   finished.request.gen,
				value: finished.value,
			}:
			case <-c.stop:
				return
			}
		}
	}
}
