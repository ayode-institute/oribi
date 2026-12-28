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
	"reflect"
	"testing"
	"time"
)

// testHostSampler reads a fake proc tree. It answers disk discovery itself so a
// sample never starts the discovery goroutine.
func testHostSampler(root string, now *time.Time) *hostSampler {
	return &hostSampler{
		root:          root,
		now:           func() time.Time { return *now },
		discoverDisks: func() (string, error) { return "", nil },
		disk:          diskSampler{discovered: true, discoveredAt: *now},
	}
}

func writeHostStat(t *testing.T, root, line string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "stat"), []byte(line+"\n"), 0o644); err != nil {
		t.Fatalf("write stat: %v", err)
	}
}

// TestCPUSampleIsBusyTimeAcrossAllCPUs pins the gauge's scale: 100% means every
// logical CPU was busy, and idle plus iowait is the idle share.
func TestCPUSampleIsBusyTimeAcrossAllCPUs(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(1000, 0)
	sampler := testHostSampler(root, &now)

	// cpu user nice system idle iowait irq softirq steal guest guest_nice
	writeHostStat(t, root, "cpu 100 0 100 800 0 0 0 0 0 0") // total 1000, idle 800
	first := sampler.sample()
	if first.CPU != nil || !first.CPUWarming {
		t.Fatalf("first sample = CPU %v warming %v, want warming with no value", first.CPU, first.CPUWarming)
	}

	now = now.Add(2 * time.Second)
	writeHostStat(t, root, "cpu 150 0 150 900 0 0 0 0 0 0") // total 1200, idle 900: 100 of 200 ticks busy
	second := sampler.sample()
	if second.CPU == nil {
		t.Fatal("second sample has no CPU value")
	}
	if got := *second.CPU; math.Abs(got-50) > 1e-9 {
		t.Fatalf("CPU = %v, want 50", got)
	}
}

// TestCPUSampleKeepsTheLastValueWhenTwoTicksLandTogether pins the interval
// floor. The host ticker and the history ticker coincide every ten seconds; the
// second call must not turn a millisecond-wide window into a percentage, and it
// must leave the baseline where it was so the next real sample still spans the
// whole interval.
func TestCPUSampleKeepsTheLastValueWhenTwoTicksLandTogether(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(1000, 0)
	sampler := testHostSampler(root, &now)

	writeHostStat(t, root, "cpu 100 0 100 800 0 0 0 0 0 0")
	sampler.sample() // baseline

	now = now.Add(2 * time.Second)
	writeHostStat(t, root, "cpu 150 0 150 900 0 0 0 0 0 0") // 100 of 200 ticks busy
	measured := sampler.sample()
	if measured.CPU == nil || math.Abs(*measured.CPU-50) > 1e-9 {
		t.Fatalf("measured CPU = %v, want 50", measured.CPU)
	}

	// One millisecond later the counters advanced by 100 idle ticks. Measured on
	// its own that is a confident 0%, which is exactly the fiction the floor
	// exists to prevent.
	now = now.Add(time.Millisecond)
	writeHostStat(t, root, "cpu 150 0 150 1000 0 0 0 0 0 0") // total 1300, idle 1000
	coincident := sampler.sample()
	if coincident.CPU == nil {
		t.Fatal("the coincident sample dropped a known value")
	}
	if coincident.CPUWarming {
		t.Error("the coincident sample is warming, want the previous value")
	}
	if got := *coincident.CPU; math.Abs(got-50) > 1e-9 {
		t.Fatalf("CPU = %v, want the previous 50", got)
	}

	// Two seconds after the real sample, the counters advanced by 200 ticks of
	// which 150 were idle: 25%. It is 50% if the coincident sample was allowed
	// to move the baseline.
	now = now.Add(2 * time.Second)
	writeHostStat(t, root, "cpu 200 0 150 1050 0 0 0 0 0 0") // total 1400, idle 1050
	next := sampler.sample()
	if next.CPU == nil {
		t.Fatal("the next sample has no CPU value")
	}
	if got := *next.CPU; math.Abs(got-25) > 1e-9 {
		t.Fatalf("CPU = %v, want 25; the coincident sample moved the baseline", got)
	}
}

// TestCPUSampleDoesNotInventAValueForAWindowTooShortToMeasure covers the first
// pair of readings landing together: there is no previous value to keep, so the
// gauge stays warming instead of printing the window.
func TestCPUSampleDoesNotInventAValueForAWindowTooShortToMeasure(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(1000, 0)
	sampler := testHostSampler(root, &now)

	writeHostStat(t, root, "cpu 100 0 100 800 0 0 0 0 0 0")
	sampler.sample() // baseline

	now = now.Add(time.Millisecond)
	writeHostStat(t, root, "cpu 150 0 150 900 0 0 0 0 0 0") // 100 of 200 ticks busy
	stats := sampler.sample()
	if stats.CPU != nil {
		t.Fatalf("CPU = %v, want no value for a 1ms window", *stats.CPU)
	}
	if !stats.CPUWarming {
		t.Error("the gauge is not warming, want warming")
	}
}

// TestCPUSampleRestartsAfterTheCountersGoBackwards pins the reset path: a
// reboot or a counter rollback is a new baseline, not a percentage and not the
// stale value.
func TestCPUSampleRestartsAfterTheCountersGoBackwards(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(1000, 0)
	sampler := testHostSampler(root, &now)

	writeHostStat(t, root, "cpu 100 0 100 800 0 0 0 0 0 0")
	sampler.sample()

	now = now.Add(2 * time.Second)
	writeHostStat(t, root, "cpu 150 0 150 900 0 0 0 0 0 0")
	sampler.sample()

	now = now.Add(2 * time.Second)
	writeHostStat(t, root, "cpu 10 0 10 80 0 0 0 0 0 0") // total 100: the counters rolled back
	reset := sampler.sample()
	if reset.CPU != nil || !reset.CPUWarming {
		t.Fatalf("after a reset sample = CPU %v warming %v, want warming with no value", reset.CPU, reset.CPUWarming)
	}

	// The rollback reading is the new baseline; the next interval measures from it.
	now = now.Add(2 * time.Second)
	writeHostStat(t, root, "cpu 60 0 10 130 0 0 0 0 0 0") // total 200, idle 130: 50 of 100 ticks busy
	recovered := sampler.sample()
	if recovered.CPU == nil || math.Abs(*recovered.CPU-50) > 1e-9 {
		t.Fatalf("recovered CPU = %v, want 50", recovered.CPU)
	}
}

// TestHostSamplerReadsOnlyConfiguredFilesystemPaths pins that the gauge paths
// come from the configuration rather than a fixed list, in order, and that an
// unconfigured slot stays absent instead of being measured.
func TestHostSamplerReadsOnlyConfiguredFilesystemPaths(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(1000, 0)
	sampler := testHostSampler(root, &now)
	wantPaths := []string{"/srv", "/mnt/data", "/var", "/boot"}
	sampler.filesystemPaths = wantPaths
	var measured []string
	sampler.statfsPath = func(path string) (uint64, uint64, bool) {
		measured = append(measured, path)
		return 75, 25, true
	}
	stats := sampler.sample()
	if !reflect.DeepEqual(measured, wantPaths) {
		t.Fatalf("statfs measured %v, want %v", measured, wantPaths)
	}
	for index := range wantPaths {
		if stats.Filesystems[index] == nil || math.Abs(*stats.Filesystems[index]-75) > 1e-9 {
			t.Fatalf("Filesystems[%d] = %v, want 75", index, stats.Filesystems[index])
		}
	}
	if sampler.paths()[0] != "/srv" || len(sampler.paths()) != len(wantPaths) {
		t.Fatalf("paths = %v, want %v", sampler.paths(), wantPaths)
	}

	one := testHostSampler(root, &now)
	one.filesystemPaths = []string{"/data"}
	one.statfsPath = func(string) (uint64, uint64, bool) { return 1, 1, true }
	oneStats := one.sample()
	if oneStats.Filesystems[0] == nil {
		t.Fatal("configured single path has no gauge value")
	}
	for _, index := range []int{1, 2, 3} {
		if oneStats.Filesystems[index] != nil {
			t.Fatalf("unconfigured Filesystems[%d] = %v, want absent", index, oneStats.Filesystems[index])
		}
	}
}

func TestHostSamplerDefaultsToThreeFilesystemPaths(t *testing.T) {
	sampler := &hostSampler{}
	want := []string{"/", "/home", "/tmp"}
	if got := sampler.paths(); !reflect.DeepEqual(got, want) {
		t.Fatalf("default paths = %v, want %v", got, want)
	}
}
