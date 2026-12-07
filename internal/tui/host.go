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
	"strings"
	"syscall"
	"time"
)

// filesystemRows fixes the number of filesystem gauges in the header band.
const filesystemRows = 3

// filesystemLabels are the mountpoints shown on rows 2-4 of the right pane.
// They are the contract for those rows, not a discovery result.
var filesystemLabels = [filesystemRows]string{"/", "/home", "/tmp"}

// historyInterval is one history column. historyRetention is twelve hours of
// five-second observations.
const (
	historyInterval  = 5 * time.Second
	historyRetention = 8640
)

// historyStart is the column the history graph begins at, so the process and
// load labels line up with each other.
const historyStart = 26

// historySample is one observation in one five-second bucket.
type historySample struct {
	slot  int64
	value float64
	valid bool
}

// hostStats is one reading of the whole local host. A nil field means the value
// is unavailable, which is never the same as zero.
type hostStats struct {
	CPU         *float64
	CPUWarming  bool
	Memory      *float64
	Swap        *float64
	SwapTotal   uint64
	SwapKnown   bool
	Processes   *int
	Load        *[3]float64
	Filesystems [filesystemRows]*float64
	Disk        *float64
}

// hostSampler reads the host on its own timer. The zero value samples the real
// host; root and sysRoot are the injection seams tests use.
type hostSampler struct {
	root            string
	sysRoot         string
	filesystemPaths [filesystemRows]string
	statfsPath      func(string) (uint64, uint64, bool)
	discoverDisks   func() (string, error)
	now             func() time.Time

	lastTotal uint64
	lastIdle  uint64
	haveCPU   bool
	processes []historySample
	loads     []historySample
	disk      diskSampler
}

func (s *hostSampler) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *hostSampler) procRoot() string {
	if s.root != "" {
		return s.root
	}
	return "/proc"
}

func (s *hostSampler) sysRootPath() string {
	if s.sysRoot != "" {
		return s.sysRoot
	}
	return "/sys"
}

func (s *hostSampler) paths() [filesystemRows]string {
	if s.filesystemPaths != ([filesystemRows]string{}) {
		return s.filesystemPaths
	}
	return filesystemLabels
}

func (s *hostSampler) measure(path string) (uint64, uint64, bool) {
	if s.statfsPath != nil {
		return s.statfsPath(path)
	}
	return statfs(path)
}

// sample reads the host once. CPU needs two valid readings before it is
// meaningful, so the first sample reports warming rather than a value.
func (s *hostSampler) sample() hostStats {
	root := s.procRoot()
	var out hostStats

	if data, err := os.ReadFile(filepath.Join(root, "stat")); err == nil {
		if total, idle, ok := parseHostCPU(string(data)); ok {
			if s.haveCPU && total > s.lastTotal && idle >= s.lastIdle && idle-s.lastIdle <= total-s.lastTotal {
				value := 100 * float64((total-s.lastTotal)-(idle-s.lastIdle)) / float64(total-s.lastTotal)
				out.CPU = &value
			} else {
				out.CPUWarming = true
			}
			s.lastTotal, s.lastIdle, s.haveCPU = total, idle, true
		} else {
			s.haveCPU = false
		}
	} else {
		s.haveCPU = false
	}

	if data, err := os.ReadFile(filepath.Join(root, "meminfo")); err == nil {
		out.Memory, out.Swap, out.SwapTotal, out.SwapKnown = parseHostMemory(string(data))
	}

	if entries, err := os.ReadDir(root); err == nil {
		count := 0
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			if pid, err := strconv.Atoi(entry.Name()); err == nil && pid > 0 {
				count++
			}
		}
		out.Processes = &count
	}

	if data, err := os.ReadFile(filepath.Join(root, "loadavg")); err == nil {
		if load, ok := parseHostLoad(string(data)); ok {
			out.Load = &load
		}
	}

	for index, path := range s.paths() {
		used, available, ok := s.measure(path)
		if !ok {
			continue
		}
		out.Filesystems[index] = filesystemPercent(used, available)
	}

	// Disk busy time is sampled on this same host tick. Renderers never take a
	// sample, so a redraw or a keypress cannot move the gauge.
	out.Disk = s.disk.sample(s, s.clock())
	return out
}

// filesystemPercent reports df's used/(used+bavail) percentage, or nothing when
// the mount reports no usable capacity. A mount is never shown as another
// mount's value and never as a confident zero.
func filesystemPercent(used, available uint64) *float64 {
	denominator := used + available
	if denominator == 0 {
		return nil
	}
	value := 100 * float64(used) / float64(denominator)
	return &value
}

// statfs measures one path with statfs(2). f_bavail is the space available to
// unprivileged users, which is exactly the column df divides by.
func statfs(path string) (uint64, uint64, bool) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0, false
	}
	blockSize := uint64(stat.Bsize)
	if stat.Frsize > 0 {
		blockSize = uint64(stat.Frsize)
	}
	if stat.Bfree > stat.Blocks {
		return 0, 0, false
	}
	used := (stat.Blocks - stat.Bfree) * blockSize
	available := stat.Bavail * blockSize
	return used, available, true
}

func appendHistory(history []historySample, sample historySample) []historySample {
	if len(history) > 0 {
		last := history[len(history)-1].slot
		if sample.slot < last {
			history = nil // the wall clock moved backward
		}
		if len(history) > 0 && sample.slot == last {
			history[len(history)-1] = sample
			return history
		}
	}
	cutoff := sample.slot - historyRetention + 1
	first := 0
	for first < len(history) && history[first].slot < cutoff {
		first++
	}
	history = history[first:]
	history = append(history, sample)
	if len(history) > historyRetention {
		history = history[len(history)-historyRetention:]
	}
	return history
}

// recordHistory files the sample in its bucket. Missing buckets are never
// synthesized: a failed read leaves a gap, and a gap is drawn as a gap.
func (s *hostSampler) recordHistory(stats hostStats, at time.Time) {
	slot := at.UnixNano() / int64(historyInterval)
	process := historySample{slot: slot}
	if stats.Processes != nil {
		process.value, process.valid = float64(*stats.Processes), true
	}
	load := historySample{slot: slot}
	if stats.Load != nil {
		load.value, load.valid = stats.Load[0], true
	}
	s.processes = appendHistory(s.processes, process)
	s.loads = appendHistory(s.loads, load)
}

func parseHostCPU(input string) (uint64, uint64, bool) {
	first := strings.SplitN(input, "\n", 2)[0]
	fields := strings.Fields(first)
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, false
	}
	var total, idle uint64
	// guest and guest_nice are already included in user and nice.
	for index, field := range fields[1:] {
		if index >= 8 {
			break
		}
		value, err := strconv.ParseUint(field, 10, 64)
		if err != nil || ^uint64(0)-total < value {
			return 0, 0, false
		}
		total += value
		if index == 3 || index == 4 {
			idle += value
		}
	}
	return total, idle, total > 0 && idle <= total
}

func parseHostMemory(input string) (*float64, *float64, uint64, bool) {
	values := map[string]uint64{}
	for _, row := range strings.Split(input, "\n") {
		fields := strings.Fields(row)
		if len(fields) < 2 {
			continue
		}
		if value, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
			values[strings.TrimSuffix(fields[0], ":")] = value
		}
	}
	var memory, swap *float64
	if total, ok := values["MemTotal"]; ok && total > 0 {
		if available, ok := values["MemAvailable"]; ok && available <= total {
			percent := 100 * float64(total-available) / float64(total)
			memory = &percent
		}
	}
	total, totalOK := values["SwapTotal"]
	free, freeOK := values["SwapFree"]
	if totalOK && freeOK && total > 0 && free <= total {
		percent := 100 * float64(total-free) / float64(total)
		swap = &percent
	}
	return memory, swap, total, totalOK && freeOK && free <= total
}

func parseHostLoad(input string) ([3]float64, bool) {
	var values [3]float64
	fields := strings.Fields(input)
	if len(fields) < 3 {
		return values, false
	}
	for index := range values {
		value, err := strconv.ParseFloat(fields[index], 64)
		if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return values, false
		}
		values[index] = value
	}
	return values, true
}

// historyGraph emits exactly one cell per five-second bucket; the rightmost is
// the current bucket. Missing or failed samples are dots, never repeated values.
// The vertical scale is relative to the greatest value in the visible window.
func historyGraph(samples []historySample, width int, now time.Time) string {
	if width <= 0 {
		return ""
	}
	end := now.UnixNano() / int64(historyInterval)
	start := end - int64(width) + 1
	maximum := 0.0
	for _, sample := range samples {
		if sample.valid && sample.slot >= start && sample.slot <= end && sample.value > maximum {
			maximum = sample.value
		}
	}
	levels := []rune("▁▂▃▄▅▆▇█")
	cells := make([]rune, width)
	for index := range cells {
		cells[index] = '·'
	}
	for _, sample := range samples {
		if !sample.valid || sample.slot < start || sample.slot > end {
			continue
		}
		index := 0
		if maximum > 0 {
			index = int(sample.value / maximum * 7)
		}
		if index < 0 {
			index = 0
		}
		if index >= len(levels) {
			index = len(levels) - 1
		}
		cells[int(sample.slot-start)] = levels[index]
	}
	return string(cells)
}
