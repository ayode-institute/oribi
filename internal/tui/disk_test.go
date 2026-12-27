// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func writeDiskStat(t *testing.T, root, device string, ticks, weighted uint64) {
	t.Helper()
	dir := filepath.Join(root, "block", device)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	line := "0 0 0 0 0 0 0 0 0 " + fmtUint(ticks) + " " + fmtUint(weighted) + " 0 0 0 0 0 0\n"
	if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fmtUint(value uint64) string {
	return strconv.FormatUint(value, 10)
}

// The disk graph measures average I/O queue depth from weighted busy time.
// Unweighted busy time can sit at 100% while one request is outstanding, so the
// queue depth is what stays informative.
func TestDiskQueueDepthIsWeightedBusyOverElapsed(t *testing.T) {
	root := t.TempDir()
	at := time.Unix(1000, 0)
	writeDiskStat(t, root, "sda", 1000, 2000)
	sampler := &diskSampler{devices: []string{"sda"}, discovered: true, discoveredAt: at}
	host := &hostSampler{sysRoot: root}

	if value, _ := sampler.measure(host, at); value != nil {
		t.Fatalf("first reading = %v, want unavailable baseline", *value)
	}

	at = at.Add(2 * time.Second)
	// Busy time advanced a full 2000ms (100% busy), while weighted busy time
	// advanced 3600ms: 1.8 requests in flight on average.
	writeDiskStat(t, root, "sda", 3000, 5600)
	value, _ := sampler.measure(host, at)
	if value == nil || math.Abs(*value-1.8) > 1e-9 {
		t.Fatalf("queue depth = %v, want 1.8", value)
	}
}

func TestDiskQueueDepthTakesTheBusiestWholeDisk(t *testing.T) {
	root := t.TempDir()
	at := time.Unix(1000, 0)
	writeDiskStat(t, root, "sda", 1000, 1000)
	writeDiskStat(t, root, "sdb", 1000, 1000)
	sampler := &diskSampler{devices: []string{"sda", "sdb"}, discovered: true, discoveredAt: at}
	host := &hostSampler{sysRoot: root}
	sampler.measure(host, at)

	at = at.Add(time.Second)
	writeDiskStat(t, root, "sda", 2000, 2000) // 1.0 in flight
	writeDiskStat(t, root, "sdb", 2000, 3500) // 2.5 in flight
	value, _ := sampler.measure(host, at)
	if value == nil || math.Abs(*value-2.5) > 1e-9 {
		t.Fatalf("queue depth = %v, want the busiest disk's 2.5", value)
	}
}

func TestDiskQueueDepthDiscardsCounterRollback(t *testing.T) {
	root := t.TempDir()
	at := time.Unix(1000, 0)
	writeDiskStat(t, root, "sda", 1000, 1000)
	sampler := &diskSampler{devices: []string{"sda"}, discovered: true, discoveredAt: at}
	host := &hostSampler{sysRoot: root}
	sampler.measure(host, at)
	at = at.Add(time.Second)
	writeDiskStat(t, root, "sda", 500, 500)
	if value, _ := sampler.measure(host, at); value != nil {
		t.Fatalf("rolled-back reading = %v, want unavailable", *value)
	}
}
