// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package registry

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HistoryStat is one past instance's measured cost and activity. Token counts
// come from the provider-attempt records in the raw gateway journal; tool calls
// from the run telemetry; start, end and wall from the leaf's session rows.
// Cost is absent when no session store recorded one: a zero would be a price
// the writers never observed.
type HistoryStat struct {
	Start           time.Time
	End             time.Time
	Running         bool
	Wall            time.Duration
	CostUSD         *float64
	CostEstimated   bool
	InputTokens     int64
	CachedTokens    int64
	OutputTokens    int64
	ReasoningTokens int64
	ToolCalls       int
}

// HistoryStat gathers one instance's metrics. It is called for the selected
// history row only, so a long history does not parse every journal on refresh.
func (l *Leaf) HistoryStat(instance string) (HistoryStat, error) {
	spans, _, err := l.Sessions(0)
	if err != nil {
		return HistoryStat{}, err
	}
	var span *SessionSpan
	for index := range spans {
		if spans[index].Instance == instance {
			span = &spans[index]
			break
		}
	}
	if span == nil {
		return HistoryStat{}, fmt.Errorf("no instance %q in this leaf's session history", instance)
	}
	stat := HistoryStat{Running: !span.Stopped}
	if start := parseInstant(span.StartedAt); !start.IsZero() {
		stat.Start = start
	}
	if span.Stopped {
		if end := parseInstant(span.StoppedAt); !end.IsZero() {
			stat.End = end
		} else if !stat.Start.IsZero() && span.WallMs > 0 {
			stat.End = stat.Start.Add(time.Duration(span.WallMs) * time.Millisecond)
		}
		stat.Wall = time.Duration(span.WallMs) * time.Millisecond
	} else if !stat.Start.IsZero() {
		stat.Wall = time.Since(stat.Start)
	}
	if span.Storage == nil || strings.TrimSpace(span.Storage.RunDir) == "" {
		return stat, nil
	}
	// The session row's `run` names the gateway run; the raw instance directory
	// is named by the supervisor instance. Resolve it by the instance under the
	// step's raw tree rather than guessing from the gateway key.
	rawPattern := filepath.Join(span.Storage.RunDir, "steps", span.Step, "klipspringer", "raw", "*", "*", span.Instance)
	rawDirs, _ := filepath.Glob(rawPattern)
	if len(rawDirs) > 0 {
		usage := rawTokenUsage(rawDirs[0])
		stat.InputTokens, stat.CachedTokens, stat.OutputTokens, stat.ReasoningTokens =
			usage.input, usage.cached, usage.output, usage.reasoning
		stat.CostUSD = usage.cost
		stat.CostEstimated = usage.costEstimated
	}
	stat.ToolCalls = toolCalls(telemetryDir(span.Storage.LogDir), instance)
	if cost := sessionCost(span.SessionID); cost != nil {
		stat.CostUSD = cost
	}
	return stat, nil
}

// rawTokenUsage sums the measured usage on each provider attempt in the step's
// raw journal. Attempts are deduplicated by record id: a journal may report the
// same attempt's start and finish, and a retried call is a second attempt with
// its own cost and tokens.
type rawUsage struct {
	input, cached, output, reasoning int64
	cost                             *float64
	costEstimated                    bool
}

// rawTokenUsage sums the measured usage on each provider attempt in the step's
// raw journal. Attempts are deduplicated by record id: a journal may report the
// same attempt's start and finish, and a retried call is a second attempt with
// its own cost and tokens. Cost is computed from the provider catalog only when
// every attempt names a provider and model whose price is available; a partial
// estimate is not reported as a total.
func rawTokenUsage(rawDir string) rawUsage {
	type attemptUsage struct {
		input, cached, output, reasoning int64
		provider, model                  string
		cost                             *float64
		known                            bool
	}
	files, _ := filepath.Glob(filepath.Join(rawDir, "journal", "*.jsonl"))
	sort.Strings(files)
	attempts := map[string]*attemptUsage{}
	for _, file := range files {
		handle, err := os.Open(file)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(handle)
		scanner.Buffer(make([]byte, 64*1024), 4<<20)
		for scanner.Scan() {
			var outer map[string]any
			if json.Unmarshal(scanner.Bytes(), &outer) != nil {
				continue
			}
			data, _ := outer["data"].(map[string]any)
			if line, ok := data["line"].(map[string]any); ok {
				data, _ = line["data"].(map[string]any)
			}
			if data == nil || data["kind"] != "provider-attempt" {
				continue
			}
			id, _ := data["recordId"].(string)
			if id == "" {
				id = fmt.Sprintf("%v", data["eventId"])
			}
			attempt, _ := data["providerAttempt"].(map[string]any)
			usage, _ := attempt["usage"].(map[string]any)
			row := attempts[id]
			if row == nil {
				row = &attemptUsage{}
				attempts[id] = row
			}
			if value, ok := measuredValue(usage, "input"); ok {
				row.input, row.known = value, true
			}
			if value, ok := measuredValue(usage, "cached"); ok {
				row.cached, row.known = value, true
			}
			if value, ok := measuredValue(usage, "output"); ok {
				row.output, row.known = value, true
			}
			if value, ok := measuredValue(usage, "reasoning"); ok {
				row.reasoning, row.known = value, true
			}
			if provider, ok := knownString(attempt, "provider"); ok {
				row.provider = provider
			}
			if model, ok := knownString(attempt, "model"); ok {
				row.model = model
			}
			// Blesbok carries the provider charge as canonical decimal text,
			// because its record schema encodes no float.
			if cost, ok := attempt["costUSD"].(string); ok {
				if value, err := strconv.ParseFloat(cost, 64); err == nil && value >= 0 {
					row.cost = &value
				}
			}
		}
		_ = handle.Close()
	}
	var total rawUsage
	estimated := 0.0
	allPriced := true
	estimatedAny := false
	for _, row := range attempts {
		if !row.known {
			continue
		}
		total.input += row.input
		total.cached += row.cached
		total.output += row.output
		total.reasoning += row.reasoning
		if row.cost != nil {
			estimated += *row.cost
			continue
		}
		price, ok := catalogPrice(row.provider, row.model)
		if !ok {
			allPriced = false
			continue
		}
		estimated += price.cost(row.input, row.cached, row.output)
		estimatedAny = true
	}
	if allPriced && len(attempts) > 0 {
		total.cost = &estimated
		total.costEstimated = estimatedAny
	}
	return total
}

// knownString reads a provider/model identity only when the writer marked it
// known.
func knownString(attempt map[string]any, name string) (string, bool) {
	field, _ := attempt[name].(map[string]any)
	if field == nil || field["state"] != "known" {
		return "", false
	}
	value, _ := field["value"].(string)
	return value, value != ""
}

// price is one model's per-token prices from the provider catalog.
type price struct {
	input, cached, output float64
}

func (p price) cost(input, cached, output int64) float64 {
	if cached > input {
		cached = input
	}
	return float64(input-cached)*p.input + float64(cached)*p.cached + float64(output)*p.output
}

// catalogPrice fetches the provider's published price once per provider/model.
// The catalog is public; a failure is cached as an absence so a repeated
// selection does not retry a blocked network on every refresh.
var catalogCache sync.Map

type catalogResult struct {
	price price
	ok    bool
}

func catalogPrice(provider, model string) (price, bool) {
	if provider == "" || model == "" {
		return price{}, false
	}
	key := provider + "\x00" + model
	if cached, ok := catalogCache.Load(key); ok {
		result := cached.(catalogResult)
		return result.price, result.ok
	}
	endpoint := ""
	switch provider {
	case "vercel":
		endpoint = "https://ai-gateway.vercel.sh/v1/models"
	case "openrouter":
		endpoint = "https://openrouter.ai/api/v1/models"
	default:
		catalogCache.Store(key, catalogResult{})
		return price{}, false
	}
	client := &http.Client{Timeout: 6 * time.Second}
	response, err := client.Get(endpoint)
	if err != nil {
		catalogCache.Store(key, catalogResult{})
		return price{}, false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		catalogCache.Store(key, catalogResult{})
		return price{}, false
	}
	var page struct {
		Data []struct {
			ID      string         `json:"id"`
			Pricing map[string]any `json:"pricing"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(&page) != nil {
		catalogCache.Store(key, catalogResult{})
		return price{}, false
	}
	for _, entry := range page.Data {
		if entry.ID != model {
			continue
		}
		in := parsePrice(entry.Pricing, "input", "prompt")
		out := parsePrice(entry.Pricing, "output", "completion")
		cachePrice := parsePrice(entry.Pricing, "input_cache_read")
		if in == 0 && out == 0 {
			break
		}
		if cachePrice == 0 {
			cachePrice = in
		}
		result := catalogResult{price: price{input: in, cached: cachePrice, output: out}, ok: true}
		catalogCache.Store(key, result)
		return result.price, true
	}
	catalogCache.Store(key, catalogResult{})
	return price{}, false
}

func parsePrice(fields map[string]any, names ...string) float64 {
	for _, name := range names {
		switch value := fields[name].(type) {
		case string:
			if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
				return parsed
			}
		case float64:
			return value
		}
	}
	return 0
}

// measuredValue reads one usage count only when the writer marked it known. An
// unreported count is not a zero.
func measuredValue(usage map[string]any, name string) (int64, bool) {
	field, _ := usage[name].(map[string]any)
	if field == nil || field["state"] != "known" {
		return 0, false
	}
	switch value := field["value"].(type) {
	case float64:
		return int64(value), true
	case json.Number:
		number, err := value.Int64()
		return number, err == nil
	}
	return 0, false
}

// toolCalls counts the distinct tool calls the run telemetry attributes to one
// instance. The phase rows pair start/end by callId.
func toolCalls(dir, instance string) int {
	file, err := os.Open(filepath.Join(dir, "tools.jsonl"))
	if err != nil {
		return 0
	}
	defer file.Close()
	calls := map[string]bool{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 4<<20)
	for scanner.Scan() {
		var row struct {
			Instance string `json:"instance"`
			CallID   string `json:"callId"`
			Phase    string `json:"phase"`
		}
		if json.Unmarshal(scanner.Bytes(), &row) != nil || row.Instance != instance {
			continue
		}
		if row.CallID != "" {
			calls[row.CallID] = true
		}
	}
	return len(calls)
}

// sessionCost reads the OpenCode session store's cost when the session id is
// present. The store is external to the registry and may be absent or rotated;
// an absent cost stays absent rather than becoming a zero.
func sessionCost(sessionID string) *float64 {
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}
	// Filled by the command layer, which owns the external store. The registry
	// deliberately does not shell out to a database from a read.
	return nil
}
