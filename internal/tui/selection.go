// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package tui

import (
	"context"
	"strconv"
	"strings"
	"time"
)

const (
	// selectionDebounce is how long a selection must settle before its reads
	// start. Holding an arrow key crosses rows faster than this, so only the
	// row the reader stops on asks Eland for data.
	selectionDebounce = 50 * time.Millisecond
	// selectionCacheTTL is how long a read of a selected row is served from
	// memory without asking Eland again. Returning to a recently viewed row
	// paints from this cache with no request at all.
	selectionCacheTTL = 5 * time.Second
)

// selectionForces names the reads an event requires to be refreshed even when
// the selection cache still holds a fresh value. A registry refresh or an
// explicit R refreshes the selected record, log and derived views; the
// one-second wall tick refreshes only the selected record.
type selectionForces struct {
	record   bool
	log      bool
	analysis bool
	graph    bool
	mcp      bool
}

func snapshotForces() selectionForces {
	return selectionForces{record: true, log: true, analysis: true, graph: true, mcp: true}
}

type cacheEntry[T any] struct {
	value T
	at    time.Time
}

type graphPayload struct {
	width int
	lines []AnalysisLine
}

// selectionLoader owns every read that follows the cursor: the selected job's
// record and log, the selected history row's metrics and journal, the progress
// analysis, the route graph and the MCP servers a history row names. Each read
// has its own coalescer, so a newer selection cancels the superseded request
// and debounces the replacement; the event loop only applies results whose
// generation still matches the latest request.
type selectionLoader struct {
	model   *Model
	details Details
	logs    Logs
	stats   Stats
	journal Journal
	now     func() time.Time
	ttl     time.Duration

	recordFetch   *coalescer[Record]
	logFetch      *coalescer[[]string]
	statFetch     *coalescer[HistoryStat]
	journalFetch  *coalescer[[]string]
	analysisFetch *coalescer[[]AnalysisLine]
	graphFetch    *coalescer[graphPayload]
	mcpFetch      *coalescer[[]string]

	recordCached   map[string]cacheEntry[Record]
	logCached      map[string]cacheEntry[[]string]
	statCached     map[string]cacheEntry[HistoryStat]
	journalCached  map[string]cacheEntry[[]string]
	analysisCached map[string]cacheEntry[[]AnalysisLine]
	graphCached    map[string]cacheEntry[graphPayload]
	mcpCached      map[string]cacheEntry[[]string]

	recordWanted   string
	recordGen      uint64
	logWanted      string
	logGen         uint64
	statWantedID   string
	statGen        uint64
	journalWanted  string
	journalGen     uint64
	analysisWanted string
	analysisGen    uint64
	graphWanted    string
	graphGen       uint64
	mcpWanted      string
	mcpGen         uint64

	logShown   string
	logShownAt time.Time
}

func newSelectionLoader(model *Model, details Details, logs Logs, stats Stats, journal Journal) *selectionLoader {
	return newSelectionLoaderWith(model, details, logs, stats, journal, selectionDebounce, selectionCacheTTL)
}

func newSelectionLoaderWith(model *Model, details Details, logs Logs, stats Stats, journal Journal, debounce, ttl time.Duration) *selectionLoader {
	return &selectionLoader{
		model:          model,
		details:        details,
		logs:           logs,
		stats:          stats,
		journal:        journal,
		now:            time.Now,
		ttl:            ttl,
		recordFetch:    newCoalescer[Record](debounce),
		logFetch:       newCoalescer[[]string](debounce),
		statFetch:      newCoalescer[HistoryStat](debounce),
		journalFetch:   newCoalescer[[]string](debounce),
		analysisFetch:  newCoalescer[[]AnalysisLine](debounce),
		graphFetch:     newCoalescer[graphPayload](debounce),
		mcpFetch:       newCoalescer[[]string](debounce),
		recordCached:   map[string]cacheEntry[Record]{},
		logCached:      map[string]cacheEntry[[]string]{},
		statCached:     map[string]cacheEntry[HistoryStat]{},
		journalCached:  map[string]cacheEntry[[]string]{},
		analysisCached: map[string]cacheEntry[[]AnalysisLine]{},
		graphCached:    map[string]cacheEntry[graphPayload]{},
		mcpCached:      map[string]cacheEntry[[]string]{},
	}
}

func (l *selectionLoader) close() {
	l.recordFetch.close()
	l.logFetch.close()
	l.statFetch.close()
	l.journalFetch.close()
	l.analysisFetch.close()
	l.graphFetch.close()
	l.mcpFetch.close()
}

func (l *selectionLoader) isFresh(at, now time.Time) bool {
	if at.IsZero() || now.Before(at) {
		return false
	}
	return l.ttl > 0 && now.Sub(at) < l.ttl
}

// sync asks for everything the current selection needs. It never blocks: cache
// hits paint immediately and misses are handed to the coalescers.
func (l *selectionLoader) sync(forces selectionForces) {
	l.wantRecord(forces.record)
	l.wantLog(forces.log)
	l.wantStat()
	l.wantJournal()
	l.wantAnalysis(forces.analysis)
	l.wantGraph(forces.graph)
	l.wantMCP(forces.mcp)
}

func (l *selectionLoader) wantRecord(force bool) {
	m := l.model
	key := m.SelectedKey()
	if l.details == nil || key == "" {
		if key == "" {
			m.RecordPending = false
		}
		if l.recordWanted != "" {
			l.recordFetch.cancel()
			l.recordWanted = ""
		}
		return
	}
	now := l.now()
	entry, known := l.recordCached[key]
	fresh := known && l.isFresh(entry.at, now)
	willFetch := !fresh || force
	if known && (m.RecordKey != key || !m.RecordAt.Equal(entry.at)) {
		l.paintRecord(key, entry.value, entry.at)
	}
	if m.RecordKey == key && m.RecordAt.IsZero() {
		// A caller that rendered a record without a timestamp still gets the
		// pending marker rather than an attribution to another job.
		m.RecordKey = key
	}
	if !willFetch {
		m.RecordPending = false
		return
	}
	if l.recordWanted == key {
		m.RecordPending = true
		return
	}
	if !known {
		if len(m.Records.Whole) == 0 {
			m.Records = pendingRecord()
		}
	}
	m.RecordPending = true
	l.recordWanted = key
	l.recordGen = l.recordFetch.submit(key, func(ctx context.Context) Record {
		return l.details(ctx, key)
	})
}

func (l *selectionLoader) paintRecord(key string, record Record, at time.Time) {
	m := l.model
	m.adoptRecords(record, key)
	m.RecordAt = at
	if m.adoptLogNames(record.Collections) {
		m.Log, m.LogCursor, m.LogOffset = nil, 0, 0
		l.logShown = ""
	}
	if m.adoptHistoryLog() {
		m.Log, m.LogCursor, m.LogOffset = nil, 0, 0
		l.logShown = ""
	}
}

func (l *selectionLoader) applyRecord(res coalesceResult[Record]) bool {
	if res.gen != l.recordGen {
		return false
	}
	l.recordWanted = ""
	entry := cacheEntry[Record]{value: res.value, at: l.now()}
	l.recordCached[res.id] = entry
	if l.model.SelectedKey() != res.id {
		return false
	}
	l.paintRecord(res.id, res.value, entry.at)
	l.model.RecordPending = false
	return true
}

func (l *selectionLoader) wantLog(force bool) {
	m := l.model
	key := m.SelectedKey()
	if l.logs == nil || key == "" || m.LogName == "" {
		m.Log, m.LogPending = nil, false
		if l.logWanted != "" {
			l.logFetch.cancel()
			l.logWanted = ""
		}
		l.logShown = ""
		return
	}
	if m.RecordKey != key {
		// Wait for the selected job's own record: its collections choose the
		// log, and the previous job's collection may not exist on this leaf.
		if l.logWanted != "" {
			l.logFetch.cancel()
			l.logWanted = ""
		}
		m.LogPending = true
		return
	}
	collection := m.LogName
	id := key + "\x00" + collection
	now := l.now()
	entry, known := l.logCached[id]
	fresh := known && l.isFresh(entry.at, now)
	willFetch := !fresh || force
	if known {
		if l.logShown != id || !l.logShownAt.Equal(entry.at) || (len(m.Log) == 0 && len(entry.value) > 0) {
			m.adoptLog(entry.value)
			l.logShown, l.logShownAt = id, entry.at
		}
	}
	if !willFetch {
		m.LogPending = false
		return
	}
	if l.logWanted == id {
		m.LogPending = true
		return
	}
	m.LogPending = true
	l.logWanted = id
	l.logGen = l.logFetch.submit(id, func(ctx context.Context) []string {
		return l.logs(ctx, key, collection)
	})
}

func (l *selectionLoader) applyLog(res coalesceResult[[]string]) bool {
	if res.gen != l.logGen {
		return false
	}
	l.logWanted = ""
	entry := cacheEntry[[]string]{value: res.value, at: l.now()}
	l.logCached[res.id] = entry
	m := l.model
	if res.id != m.SelectedKey()+"\x00"+m.LogName {
		return false
	}
	m.adoptLog(res.value)
	l.logShown, l.logShownAt = res.id, entry.at
	m.LogPending = false
	return true
}

func (l *selectionLoader) wantStat() {
	m := l.model
	key := m.SelectedKey()
	instance := m.selectedHistoryInstance()
	if l.stats == nil || key == "" || instance == "" {
		if l.statWantedID != "" {
			l.statFetch.cancel()
			l.statWantedID = ""
		}
		if instance == "" {
			m.HistoryStatPending = false
		}
		return
	}
	id := key + "\x00" + instance
	now := l.now()
	entry, known := l.statCached[id]
	fresh := known && l.isFresh(entry.at, now)
	if known {
		if m.HistoryStat == nil || m.HistoryStatInstance != instance {
			stat := entry.value
			m.HistoryStat, m.HistoryStatInstance = &stat, instance
		}
	}
	if fresh {
		m.HistoryStatPending = false
		return
	}
	if l.statWantedID == id {
		m.HistoryStatPending = true
		return
	}
	if !known && (m.HistoryStat == nil || m.HistoryStatInstance != instance) {
		m.HistoryStat, m.HistoryStatInstance = nil, instance
	}
	m.HistoryStatPending = true
	l.statWantedID = id
	l.statGen = l.statFetch.submit(id, func(ctx context.Context) HistoryStat {
		return l.stats(ctx, key, instance)
	})
}

func (l *selectionLoader) applyStat(res coalesceResult[HistoryStat]) bool {
	if res.gen != l.statGen {
		return false
	}
	l.statWantedID = ""
	entry := cacheEntry[HistoryStat]{value: res.value, at: l.now()}
	l.statCached[res.id] = entry
	m := l.model
	key, instance, ok := strings.Cut(res.id, "\x00")
	if !ok || m.SelectedKey() != key || m.selectedHistoryInstance() != instance {
		return false
	}
	stat := res.value
	m.HistoryStat = &stat
	m.HistoryStatInstance = instance
	m.HistoryStatPending = false
	return true
}

func (l *selectionLoader) invalidateStat(key, instance string) {
	id := key + "\x00" + instance
	delete(l.statCached, id)
	if l.statWantedID == id {
		l.statFetch.cancel()
		l.statWantedID = ""
	}
}

func (l *selectionLoader) journalSelection() (ok bool, cacheID, displayID, phase, key, instance, callID string) {
	m := l.model
	key = m.SelectedKey()
	instance = m.historyInstance()
	callID = m.selectedToolCallID()
	phase = m.selectedToolPhase()
	if m.RecordKey != key {
		callID = ""
	}
	if l.journal == nil || key == "" || instance == "" || callID == "" {
		return false, "", "", "", key, instance, callID
	}
	displayID = key + "\x00" + instance + "\x00" + callID
	cacheID = displayID + "\x00" + phase
	return true, cacheID, displayID, phase, key, instance, callID
}

func (l *selectionLoader) wantJournal() {
	m := l.model
	ok, cacheID, displayID, phase, key, instance, callID := l.journalSelection()
	if !ok {
		if l.journalWanted != "" {
			l.journalFetch.cancel()
			l.journalWanted = ""
		}
		m.Journal, m.JournalFor, m.JournalPhase, m.JournalPending = nil, "", "", false
		return
	}
	if displayID == m.JournalFor && phase == m.JournalPhase {
		return
	}
	if entry, known := l.journalCached[cacheID]; known {
		m.Journal, m.JournalFor, m.JournalPhase, m.JournalPending = entry.value, displayID, phase, false
		return
	}
	m.Journal, m.JournalFor, m.JournalPhase, m.JournalPending = nil, displayID, phase, true
	if l.journalWanted == cacheID {
		return
	}
	l.journalWanted = cacheID
	l.journalGen = l.journalFetch.submit(cacheID, func(ctx context.Context) []string {
		return l.journal(ctx, key, instance, callID)
	})
}

func (l *selectionLoader) applyJournal(res coalesceResult[[]string]) bool {
	if res.gen != l.journalGen {
		return false
	}
	l.journalWanted = ""
	entry := cacheEntry[[]string]{value: res.value, at: l.now()}
	l.journalCached[res.id] = entry
	ok, cacheID, displayID, phase, _, _, _ := l.journalSelection()
	if !ok || cacheID != res.id {
		return false
	}
	l.model.Journal = res.value
	l.model.JournalFor, l.model.JournalPhase = displayID, phase
	l.model.JournalPending = false
	return true
}

func (l *selectionLoader) setAnalysisDisplay(key string, lines []AnalysisLine, has, pending bool) {
	m := l.model
	if m.analysisKey != key {
		m.analysis = nil
		m.analysisKey = key
	}
	if has {
		m.analysis = lines
	} else if m.analysisKey == key {
		m.analysis = nil
	}
	m.analysisPending = pending
}

func (l *selectionLoader) wantAnalysis(force bool) {
	m := l.model
	key := m.SelectedKey()
	if m.Analyse == nil || key == "" {
		if l.analysisWanted != "" {
			l.analysisFetch.cancel()
			l.analysisWanted = ""
		}
		m.clearAnalysis()
		return
	}
	now := l.now()
	entry, known := l.analysisCached[key]
	fresh := known && l.isFresh(entry.at, now)
	willFetch := !fresh || force
	if known {
		l.setAnalysisDisplay(key, entry.value, true, willFetch)
	} else {
		l.setAnalysisDisplay(key, nil, false, true)
	}
	if !willFetch {
		m.analysisPending = false
		return
	}
	if l.analysisWanted == key {
		m.analysisPending = true
		return
	}
	l.analysisWanted = key
	l.analysisGen = l.analysisFetch.submit(key, func(ctx context.Context) []AnalysisLine {
		return m.Analyse(ctx, key)
	})
}

func (l *selectionLoader) applyAnalysis(res coalesceResult[[]AnalysisLine]) bool {
	if res.gen != l.analysisGen {
		return false
	}
	l.analysisWanted = ""
	entry := cacheEntry[[]AnalysisLine]{value: res.value, at: l.now()}
	l.analysisCached[res.id] = entry
	if l.model.SelectedKey() != res.id {
		return false
	}
	l.setAnalysisDisplay(res.id, res.value, true, false)
	return true
}

func (l *selectionLoader) setGraphDisplay(key string, width int, lines []AnalysisLine, has, pending bool) {
	m := l.model
	if m.graphKey != key || m.graphWidth != width {
		m.graph = nil
		m.graphKey, m.graphWidth = key, width
	}
	if has {
		m.graph = lines
	} else {
		m.graph = nil
	}
	m.graphPending = pending
}

func (l *selectionLoader) wantGraph(force bool) {
	m := l.model
	if !m.Graphic {
		if l.graphWanted != "" {
			l.graphFetch.cancel()
			l.graphWanted = ""
		}
		m.clearGraph()
		return
	}
	if m.GraphFor == nil || len(m.entries) == 0 {
		if l.graphWanted != "" {
			l.graphFetch.cancel()
			l.graphWanted = ""
		}
		return
	}
	key := m.SelectedKey()
	width := m.graphPaneWidth
	if key == "" || width <= 0 {
		return
	}
	id := key + "\x00" + strconv.Itoa(width)
	now := l.now()
	entry, known := l.graphCached[id]
	fresh := known && l.isFresh(entry.at, now)
	willFetch := !fresh || force
	if known {
		l.setGraphDisplay(key, width, entry.value.lines, true, willFetch)
	} else {
		l.setGraphDisplay(key, width, nil, false, true)
	}
	if !willFetch {
		m.graphPending = false
		return
	}
	if l.graphWanted == id {
		m.graphPending = true
		return
	}
	l.graphWanted = id
	l.graphGen = l.graphFetch.submit(id, func(ctx context.Context) graphPayload {
		return graphPayload{
			width: width,
			lines: m.GraphFor(ctx, key, width, l.now()),
		}
	})
}

func (l *selectionLoader) applyGraph(res coalesceResult[graphPayload]) bool {
	if res.gen != l.graphGen {
		return false
	}
	l.graphWanted = ""
	entry := cacheEntry[graphPayload]{value: res.value, at: l.now()}
	l.graphCached[res.id] = entry
	key, _, ok := strings.Cut(res.id, "\x00")
	if !ok {
		return false
	}
	m := l.model
	if !m.Graphic || m.SelectedKey() != key || m.graphPaneWidth != res.value.width {
		return false
	}
	l.setGraphDisplay(key, res.value.width, res.value.lines, true, false)
	return true
}

func (l *selectionLoader) setMCPDisplay(id string, servers []string, has, pending bool) {
	m := l.model
	if m.mcpKey != id {
		m.mcpServers = nil
		m.mcpKey = id
		m.mcpLoaded = false
	}
	if has {
		m.mcpServers = servers
		m.mcpLoaded = true
	}
	m.mcpPending = pending
}

func (l *selectionLoader) wantMCP(force bool) {
	m := l.model
	key := m.SelectedKey()
	step := m.selectedHistoryStep()
	if m.MCPFor == nil || key == "" || step == "" {
		if l.mcpWanted != "" {
			l.mcpFetch.cancel()
			l.mcpWanted = ""
		}
		m.clearMCP()
		return
	}
	id := key + "\x00" + step
	now := l.now()
	entry, known := l.mcpCached[id]
	fresh := known && l.isFresh(entry.at, now)
	willFetch := !fresh || force
	if known {
		l.setMCPDisplay(id, entry.value, true, willFetch)
	} else {
		l.setMCPDisplay(id, nil, false, true)
	}
	if !willFetch {
		m.mcpPending = false
		return
	}
	if l.mcpWanted == id {
		m.mcpPending = true
		return
	}
	l.mcpWanted = id
	l.mcpGen = l.mcpFetch.submit(id, func(ctx context.Context) []string {
		return m.MCPFor(ctx, key, step)
	})
}

func (l *selectionLoader) applyMCP(res coalesceResult[[]string]) bool {
	if res.gen != l.mcpGen {
		return false
	}
	l.mcpWanted = ""
	entry := cacheEntry[[]string]{value: res.value, at: l.now()}
	l.mcpCached[res.id] = entry
	m := l.model
	key, step, ok := strings.Cut(res.id, "\x00")
	if !ok || m.SelectedKey() != key || m.selectedHistoryStep() != step {
		return false
	}
	l.setMCPDisplay(res.id, res.value, true, false)
	return true
}
