<!--
© 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
SPDX-License-Identifier: MIT

Licensed under the MIT License. See LICENSE in the repository root.
https://ayode.institute
-->

# This repository

Oribi reads a registry and reports what it says. It answers two questions — *is
this step still working?* and *what do we know about this issue?* — without
guessing and without scanning on the live board; the question history is read on
demand when Escalations opens or is refreshed. Its only registry mutation is the
operator-confirmed removal of one terminal index link (`_succeeded` or `_closed`). Its answer, assistant,
decision, pause and resume actions are loopback MCP calls to Eland, which owns
the decision, session, queue transition and instance control state.

## Layout

| Path | What lives there |
|---|---|
| `cmd/oribi` | the reader binary and TUI |
| `internal/registry` | the registry and its leaves |
| `internal/records` | record shapes: workflow, liveness, supervision |
| `internal/sassaby` | the store adapter |
| `internal/address` | the `owner/repo#issue` address and its geometry |
| `internal/decide` | decision rendering |
| `internal/render` | output rendering |
| `internal/corpus` | the conformance tree a producer is judged against |
| `internal/verify` | repository and build verification |
| `internal/roles` | reads a role's recorded purpose, opaquely |
| `internal/{textwidth,tui}` | terminal width and interaction |

## Commands

| Command | What it proves |
|---|---|
| `make check` | `gofmt`, `go vet ./...`, and `go test ./...` |
| `make build` | the binary builds |
| CI (`ci` workflow) | the same formatting, build, vet and test checks on every push to `main` and every pull request |

CI runs with read-only `contents` permission and uses no secrets. It is the same
gate as `make check`, so a green local check and a green PR agree.

## Environment

Go 1.27.4. Tests use no network, no credentials, and no FUSE. A test that needs a
registry writes a temporary one.

## Workflow records

`state/workflow.json`, Eland's `_index/@pendingLeases` rows and the `@attempts`
projection are version 2. They carry `state`, `stateKind` (`work`, `holding`,
`terminal`) and `status` (`queued`, `running`, `suspended`, `terminal`), with a
nested `suspension` or `terminal` object when one is recorded. Display follows
`status`, never the state name or state kind: a refused question may suspend the
route at `closed` with `stateKind: terminal`, and it is still suspended. A
terminal row requires `status: terminal` **and** a terminal object. The elapsed
time on a suspension is display-only; it never changes the status. A queue row
may carry the writer's automatic-recovery attributes (`autoResumeAnchor` and
`autoResumeAttempts`), which are read as recorded and do not change its status.

Pause/resume control state lives in the leaf's Sassaby `@control` collection:
the newest row for an instance is authoritative, and the flat
`control-events.jsonl` audit file is not a status source. The states are
`running`, `pause-requested`, `pause-effective` and `resume-requested`; the
Workflows ST code is `pr`, `p` or `rr` for the last three, and the selected
record's state line states `pause requested`, `paused` or `resume requested`.

The indexes are `_live` (running), `_attention` (suspended on a question,
decision, failure or completion), `_waiting` (suspended on a lease or
dependency), `_succeeded` (terminal, delivered) and `_closed` (terminal,
authorised non-delivery). `_suspended` and `_abandoned` belong to the retired
model and are not read.

## Invariants that must hold

- A reader never forms a second opinion. Every conclusion printed is one a writer
  recorded, and the output names the row that recorded it.
- An invalid or unrecognised value is refused, never coerced into the nearest
  known one.
- A check that cannot be performed is reported as not performed. It is never
  omitted, because silence reads as a pass.
- Absence is not a measurement: a dangling link, an unreadable leaf, and a
  missing collection are each reported with their reason, and none is a zero.
- The registry root is a parameter. Do not add a default, a search path, an
  environment fallback, or a compatibility mode for a retired layout.
- Every change is measured: a new invariant or conclusion needs a test that fails
  without it, and a conformance scenario belongs in `internal/corpus`.
- A refusal is a first-class result: name the input that was refused.

## Code search

`.puku.json` configures the curated documentation and source paths used by
puku's semantic and hybrid search. When puku is available, use
`puku query callers|affected|symbol|references|explain` for code-graph
questions and `puku query lexical|exact|semantic|hybrid` for text evidence; the
index must exist (`puku index build` or `puku index refresh`). Puku is a static
index: verify cited files and never treat an unavailable or stale index as
coverage.

## Out of scope

Writing or repairing a registry, client vocabulary, and any second behaviour
granted through a fallback.
