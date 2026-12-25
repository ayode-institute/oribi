<!--
© 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
SPDX-License-Identifier: MIT

Licensed under the MIT License. See LICENSE in the repository root.
https://ayode.institute
-->

# oribi contributor instructions

Read `README.md`. This is a public MIT project. It reads a registry and reports
what it says. It writes nothing except the operator-confirmed removal of one
terminal index link (`_succeeded` or `_closed`, `r` in the TUI): that unlinks exactly the named entry
and alters nothing else. Its answer, assistant and decision actions are loopback
MCP calls to Eland, which owns the decision, session and queue transition.

## A reader never forms a second opinion

Every conclusion oribi prints is a conclusion a writer already recorded. If a row
does not say a thing, oribi does not infer it. Concretely:

- A verdict, counter, classification or gap comes from the row that recorded it,
  and the output names that row.
- An invalid or unrecognized value is **refused**, never coerced into the nearest
  known one. A reader that guesses at a new value reports a fiction.
- Version-2 workflow records are read by `status`, never by a state name: a
  refusal can suspend a route at a terminal state, and only `status: terminal`
  with a terminal object closes it. `_suspended` and `_abandoned` are not read.
- A check that cannot be performed is reported as not performed. It is never
  omitted, because silence reads as a pass.
- Absence is not a measurement. A dangling link, an unreadable leaf and a missing
  collection are each reported with their reason, and none of them is a zero.

## The root is a parameter

The registry root arrives as a launch parameter. Do not add a default, a search
path, an environment fallback or a compatibility mode for a retired layout: each
one gives the reader a second behaviour and the contract a second meaning.

## What must not appear here

No client's role set, repository slug, issue number, train or board vocabulary,
and no credentials. Every example uses a generic project and stands on its own.
The registry's own generic vocabulary — project, issue, run, host, step,
instance, agent, leaf — is the contract, and is the only vocabulary that belongs
here.

## Every change is measured

`make check` must be green: gofmt, go vet, and the full test suite. A test uses
no network, no credentials and no FUSE. A new invariant or conclusion needs a
test that fails without it, and the conformance tree in `internal/corpus` is
where a scenario belongs so that a producer can be judged against the same
bytes.

A refusal is a first-class result: name the input that was refused, never repair
it silently.

## Code retrieval

`.puku.json` selects the curated documentation and source paths for puku. When
puku is available, build or refresh the index (`puku index build` or
`puku index refresh`) and use its code-graph and search commands (`puku query
callers|affected|symbol|references|explain`, `lexical|exact|semantic|hybrid`)
to inspect callers and documentation. Verify cited files before relying on an
answer; puku is a static index, not proof of behaviour.

## Workflow

Every change travels the same five steps: plan, plan review, implement, review,
merge. The normative description is [.agents/workflow.md](.agents/workflow.md);
the state machine is [.agents/machine.json](.agents/machine.json); this
repository's layout, commands and prerequisites are
[.agents/repository.md](.agents/repository.md).

Optional board automation is project-owned under
[.agents/board/](.agents/board/); it is disabled unless `transition-map.json`
sets `enabled: true`.

- A plan names its files, its proof and its non-goals. A plan that cannot name
  its proof is refused.
- `make check` green is the floor, not the proof: a behaviour change needs a test
  that fails without it.
- A review verdict is `approve`, `request_changes` or `blocked`, bound to a
  commit. A green check proves no behaviour.
- Only a reviewed, approved commit is merged to `main`. Never force-push `main`.
- Identity is the operator's own: `git` and `gh` resolve it. Never commit a
  token, a username or a credential.
