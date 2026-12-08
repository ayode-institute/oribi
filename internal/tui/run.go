// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/term"
)

// ErrNotATerminal reports a view that was asked to draw without a terminal.
var ErrNotATerminal = errors.New("the interactive view requires a terminal on stdin and stdout")

// Refresh reads the registry and returns the rows, when they were read, and the
// failure that prevented it. A refresh never returns a partial row set silently:
// an error is reported alongside whatever could still be read.
type Refresh func() (rows []Row, readAt time.Time, failure string)

// Record is what the selected instance contributes to the tree.
type Record struct {
	// Details is the innermost producer's record.
	Details []string
	// History is every instance that has worked the issue, newest first.
	History []string
}

// Details reads one instance's records for the tree.
//
// It is called for the SELECTION only — once when the view starts, and again
// whenever the selection moves. Filling it for every row would read every leaf
// for a tree that shows one of them.
type Details func(key string) Record

// Run owns the terminal until the user quits or the input closes.
//
// The host is sampled every two seconds and its history every five, on the same
// boundaries the fleet board uses, so the two views describe the same host the
// same way.
func Run(model *Model, refresh Refresh, details Details, interval time.Duration, noColour bool) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return ErrNotATerminal
	}
	previous, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return fmt.Errorf("enter terminal raw mode: %w", err)
	}
	defer func() { _ = term.Restore(int(os.Stdin.Fd()), previous) }()
	fmt.Print("\x1b[?1049h\x1b[?25l")
	defer fmt.Print("\x1b[?25h\x1b[?1049l")

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM, syscall.SIGWINCH)
	defer signal.Stop(interrupt)

	keys := make(chan string, 8)
	go readKeys(os.Stdin, keys)

	if interval <= 0 {
		interval = defaultInterval
	}
	sampler := &hostSampler{}
	stats := sampler.sample()
	sampler.recordHistory(stats, time.Now())
	apply := func() {
		rows, readAt, failure := refresh()
		model.Rows, model.ReadAt, model.Err = rows, readAt, failure
		reloadDetails(model, details)
	}
	apply()

	colour := !noColour && os.Getenv("NO_COLOR") == ""
	screen := &Screen{}
	refreshTicker := time.NewTicker(interval)
	defer refreshTicker.Stop()
	hostTicker := time.NewTicker(2 * time.Second)
	defer hostTicker.Stop()
	historyTicker := time.NewTicker(historyInterval)
	defer historyTicker.Stop()
	// The CPU percentage is a delta between two readings, so a single sample on
	// the draw path can only ever say "warming up". One early second reading
	// makes the gauge live almost immediately, without delaying the first frame:
	// the frame is drawn before this fires.
	cpuPrime := time.After(cpuPrimeDelay)

	draw := func() {
		width, height, sizeErr := term.GetSize(int(os.Stdout.Fd()))
		if sizeErr != nil || width <= 0 || height <= 0 {
			return
		}
		fmt.Print(screen.Update(model.Render(width, height, stats, sampler, time.Now(), colour), width, height))
	}
	draw()

	for {
		select {
		case <-refreshTicker.C:
			apply()
		case <-cpuPrime:
			stats = sampler.sample()
		case <-hostTicker.C:
			stats = sampler.sample()
		case <-historyTicker.C:
			stats = sampler.sample()
			sampler.recordHistory(stats, time.Now())
		case key, ok := <-keys:
			if !ok {
				return fmt.Errorf("terminal input closed")
			}
			was := model.SelectedKey()
			if !model.key(key) {
				return nil
			}
			switch {
			case key == "refresh":
				apply()
			case model.SelectedKey() != was:
				reloadDetails(model, details)
			}
		case received := <-interrupt:
			if received != syscall.SIGWINCH {
				return nil
			}
		}
		draw()
	}
}

// defaultInterval is the registry refresh interval when none is given.
const defaultInterval = 15 * time.Second

// cpuPrimeDelay is how long after the first frame the second CPU reading is
// taken, so the gauge stops reporting "warming up" without holding up the paint.
const cpuPrimeDelay = 200 * time.Millisecond

// reloadDetails loads the selected instance's record, and clears the pane when
// nothing is selected.
func reloadDetails(model *Model, details Details) {
	model.Details, model.History = nil, nil
	model.DetailOffset = 0
	if details == nil {
		return
	}
	if key := model.SelectedKey(); key != "" {
		record := details(key)
		model.Details, model.History = record.Details, record.History
	}
}

// key applies one keystroke and reports whether the loop should continue.
func (m *Model) key(pressed string) bool {
	switch pressed {
	case "quit":
		return false
	case "refresh":
	case "up":
		if m.DetailFocus {
			if m.DetailOffset > 0 {
				m.DetailOffset--
			}
		} else if m.Selected > 0 {
			m.Selected--
		}
	case "down":
		if m.DetailFocus {
			m.DetailOffset++
		} else if m.Selected < len(m.entries)-1 {
			m.Selected++
		}
	case "page-up":
		if m.DetailFocus {
			m.DetailOffset -= 10
			if m.DetailOffset < 0 {
				m.DetailOffset = 0
			}
		} else if m.Selected -= 10; m.Selected < 0 {
			m.Selected = 0
		}
	case "page-down":
		if m.DetailFocus {
			m.DetailOffset += 10
		} else if m.Selected += 10; m.Selected >= len(m.entries) {
			m.Selected = len(m.entries) - 1
			if m.Selected < 0 {
				m.Selected = 0
			}
		}
	case "tab":
		m.fold(m.SelectedID())
	case "left":
		m.setOpen(m.SelectedID(), false)
	case "right":
		m.setOpen(m.SelectedID(), true)
	case "focus":
		m.DetailFocus = !m.DetailFocus
	case "home":
		if m.DetailFocus {
			m.DetailOffset = 0
		} else {
			m.Selected = 0
		}
	case "end":
		if m.DetailFocus {
			m.DetailOffset = len(m.Details)
		} else {
			m.Selected = len(m.entries) - 1
		}
	}
	return true
}

// readKeys decodes the escape sequences this view understands. Anything else is
// ignored rather than guessed at.
func readKeys(input *os.File, output chan<- string) {
	defer close(output)
	buffer := make([]byte, 1)
	state := 0
	for {
		if _, err := input.Read(buffer); err != nil {
			return
		}
		b := buffer[0]
		switch state {
		case 1: // saw ESC
			if b == '[' {
				state = 2
			} else {
				state = 0
			}
			continue
		case 2: // saw ESC [
			state = 0
			switch b {
			case 'A':
				output <- "up"
			case 'B':
				output <- "down"
			case 'C':
				output <- "right"
			case 'D':
				output <- "left"
			case '5':
				state = 3
			case '6':
				state = 4
			}
			continue
		case 3, 4: // saw ESC [ 5 / 6
			if b == '~' {
				if state == 3 {
					output <- "page-up"
				} else {
					output <- "page-down"
				}
			}
			state = 0
			continue
		}
		switch b {
		case 0x1b:
			state = 1
		case 'q', 'Q':
			output <- "quit"
		case 'k':
			output <- "up"
		case 'j':
			output <- "down"
		case 'r', 'R':
			output <- "refresh"
		case '\t':
			output <- "tab"
		}
	}
}
