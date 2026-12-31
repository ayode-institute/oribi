// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package render

// ServerLimitsCgroup is one cgroup profile returned by Eland's
// get_server_limits view tool.
type ServerLimitsCgroup struct {
	MemoryHigh      string `json:"memoryHigh"`
	MemoryMax       string `json:"memoryMax"`
	MemorySwapMax   string `json:"memorySwapMax"`
	CPUQuotaPercent int    `json:"cpuQuotaPercent"`
	TasksMax        int    `json:"tasksMax"`
}

// ServerLimitsHost is the configured host budget and admission reserve.
type ServerLimitsHost struct {
	Cgroup             ServerLimitsCgroup `json:"cgroup"`
	MinAvailableMemory string             `json:"minAvailableMemory"`
}

// ServerLimitsStep holds the ordinary and builder step cgroup limits.
type ServerLimitsStep struct {
	Cgroup  ServerLimitsCgroup `json:"cgroup"`
	Builder ServerLimitsCgroup `json:"builder"`
}

// ServerLimitsConcurrency holds the active-route and heavy-step caps.
type ServerLimitsConcurrency struct {
	MaxActiveRoutes int `json:"maxActiveRoutes"`
	MaxHeavySteps   int `json:"maxHeavySteps"`
}

// ServerLimitsView is Eland's get_server_limits structuredContent.
type ServerLimitsView struct {
	Present         bool                    `json:"present"`
	Enabled         bool                    `json:"enabled"`
	ConfigPath      string                  `json:"configPath"`
	Version         int                     `json:"version"`
	Host            ServerLimitsHost        `json:"host"`
	Step            ServerLimitsStep        `json:"step"`
	Concurrency     ServerLimitsConcurrency `json:"concurrency"`
	HostSlice       string                  `json:"hostSlice"`
	HostScopeActive bool                    `json:"hostScopeActive"`
}
