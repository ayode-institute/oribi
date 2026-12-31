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

// ServerLimitsWorkloadCGroup is one named cgroup profile declared in the
// server-limits configuration.
type ServerLimitsWorkloadCGroup struct {
	Name string `json:"name"`
	ServerLimitsCgroup
}

// ServerLimitsConcurrencyLimitGroup is one named concurrency cap declared in
// the server-limits configuration.
type ServerLimitsConcurrencyLimitGroup struct {
	Name      string `json:"name"`
	MaxActive int    `json:"maxActive"`
}

// ServerLimitsConcurrency holds the active-route cap and named limit groups.
type ServerLimitsConcurrency struct {
	MaxActiveRoutes int                                 `json:"maxActiveRoutes"`
	LimitGroups     []ServerLimitsConcurrencyLimitGroup `json:"limitGroups"`
}

// ServerLimitsCgroupUsage is live usage sampled from one cgroup or an aggregate
// of the cgroups assigned to a workload profile.
type ServerLimitsCgroupUsage struct {
	MemoryCurrentBytes     uint64   `json:"memoryCurrentBytes"`
	MemoryPeakBytes        uint64   `json:"memoryPeakBytes"`
	MemorySwapCurrentBytes uint64   `json:"memorySwapCurrentBytes"`
	MemorySwapPeakBytes    uint64   `json:"memorySwapPeakBytes"`
	CPUUsageUsec           uint64   `json:"cpuUsageUsec"`
	CPUUsagePercent        *float64 `json:"cpuUsagePercent,omitempty"`
	CPUUsagePercentPeak    *float64 `json:"cpuUsagePercentPeak,omitempty"`
	TasksCurrent           int      `json:"tasksCurrent"`
	TasksPeak              int      `json:"tasksPeak"`
	CgroupCount            int      `json:"cgroupCount"`
}

// ServerLimitsWorkloadCGroupUsage is live usage for one named workload profile.
type ServerLimitsWorkloadCGroupUsage struct {
	Name string `json:"name"`
	ServerLimitsCgroupUsage
}

// ServerLimitsUsage is the live cgroup-usage section of get_server_limits.
type ServerLimitsUsage struct {
	Available       bool                              `json:"available"`
	Reason          string                            `json:"reason,omitempty"`
	ReadAt          string                            `json:"readAt,omitempty"`
	Host            ServerLimitsCgroupUsage           `json:"host"`
	WorkloadCGroups []ServerLimitsWorkloadCGroupUsage `json:"workloadCGroups"`
}

// ServerLimitsView is Eland's get_server_limits structuredContent.
type ServerLimitsView struct {
	Present         bool                         `json:"present"`
	Enabled         bool                         `json:"enabled"`
	ConfigPath      string                       `json:"configPath"`
	Version         int                          `json:"version"`
	Host            ServerLimitsHost             `json:"host"`
	WorkloadCGroups []ServerLimitsWorkloadCGroup `json:"workloadCGroups"`
	Concurrency     ServerLimitsConcurrency      `json:"concurrency"`
	HostSlice       string                       `json:"hostSlice"`
	HostScopeActive bool                         `json:"hostScopeActive"`
	CgroupUsage     ServerLimitsUsage            `json:"cgroupUsage"`
}
