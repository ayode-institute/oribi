// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package render

import "encoding/json"

// QueueListView is Eland's list_queues result.
type QueueListView struct {
	Enabled   bool        `json:"enabled"`
	StoreRoot string      `json:"storeRoot,omitempty"`
	ReadAt    string      `json:"readAt"`
	Error     string      `json:"error,omitempty"`
	Queues    []QueueInfo `json:"queues"`
}

// QueueInfo is one Eland, Nyala work, or Nyala dead-letter queue.
type QueueInfo struct {
	ID               string `json:"id"`
	Kind             string `json:"kind"`
	Name             string `json:"name"`
	Partition        string `json:"partition,omitempty"`
	Depth            int    `json:"depth"`
	Inflight         int    `json:"inflight"`
	LeasesExpiring   int    `json:"leasesExpiring,omitempty"`
	DeadLetter       int    `json:"deadLetter,omitempty"`
	AvailableAt      string `json:"availableAt,omitempty"`
	OldestEnqueuedAt string `json:"oldestEnqueuedAt,omitempty"`
	Error            string `json:"error,omitempty"`
}

// QueueLease is the claim metadata for an in-flight queue message.
type QueueLease struct {
	ID         string `json:"id,omitempty"`
	Seq        uint64 `json:"seq,omitempty"`
	Owner      string `json:"owner,omitempty"`
	LeaseUntil string `json:"leaseUntil,omitempty"`
}

// QueueMessage is one queue message with display metadata and full raw JSON.
type QueueMessage struct {
	Index       int             `json:"index"`
	Seq         uint64          `json:"seq,omitempty"`
	ID          string          `json:"id,omitempty"`
	Kind        string          `json:"kind,omitempty"`
	State       string          `json:"state,omitempty"`
	Attempts    int             `json:"attempts,omitempty"`
	MaxAttempts int             `json:"maxAttempts,omitempty"`
	EnqueuedAt  string          `json:"enqueuedAt,omitempty"`
	Lease       *QueueLease     `json:"lease,omitempty"`
	Reason      string          `json:"reason,omitempty"`
	At          string          `json:"at,omitempty"`
	Error       string          `json:"error,omitempty"`
	Message     json.RawMessage `json:"message"`
}

// QueueMessagesView is Eland's get_queue_messages result.
type QueueMessagesView struct {
	Queue    QueueInfo      `json:"queue"`
	ReadAt   string         `json:"readAt"`
	Messages []QueueMessage `json:"messages"`
}
