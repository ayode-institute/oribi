<!--
© 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
SPDX-License-Identifier: MIT

Licensed under the MIT License. See LICENSE in the repository root.
https://ayode.institute
-->

# oribi

Oribi is the human interface to an Eland MCP server. It answers two questions —
*is this step still working?* and *what do we know about this issue?* — without
touching the Sassaby registry or storage tree itself. Oribi exposes no MCP
server and starts no listener; it is an MCP client only. Every view, log, journal,
question history, classification and mutation is fetched from the Eland instance
selected with `--eland` at startup. Oribi validates Eland `view` `structuredContent`
responses against the limited JSON Schema subset it supports; action, answer,
control and assistant MCP calls are forwarded to Eland without local schema
validation. When Eland is unavailable, the interactive TUI shows a degraded
state and retries on the next poll; single-shot commands exit with an error.
Verification lives in `eland verify`.

![A male oribi standing in grassland in Murchison Falls National Park, Uganda](https://upload.wikimedia.org/wikipedia/commons/thumb/3/30/Sudan_Oribi_%28Ourebia_montana%29_male_%2818172324646%29.jpg/960px-Sudan_Oribi_%28Ourebia_montana%29_male_%2818172324646%29.jpg)

*A male oribi (Ourebia montana) in Murchison Falls National Park, Uganda; the
oribi is a small, shy antelope of African grassland, and the species uses high
ground to watch the grassland without walking it. Photograph: Bernard DUPONT,
CC BY-SA 2.0, via [Wikimedia Commons](https://commons.wikimedia.org/wiki/File:Sudan_Oribi_%28Ourebia_montana%29_male_%2818172324646%29.jpg).*

Oribi is a reader. It repairs nothing. Every conclusion it prints is a conclusion
a writer already recorded, cited to the row that recorded it. Its only mutation of
the registry is the operator-confirmed removal of a single terminal index link
(`_succeeded` or `_closed`) through Eland's `remove_terminal_link`; it unlinks
exactly that entry. Its `answer`, decision, pause, resume, assistant and
terminal-link actions make loopback MCP requests to Eland, which owns the
decision file, assistant session, queue transition and instance control state.
Oribi writes no local reader state: no `transitions.json` memory and no disk
usage cache exist, and the view is whatever Eland returns on that poll.

## Contents

- [The contract this reads](#the-contract-this-reads)
- [Two writers, one vocabulary](#two-writers-one-vocabulary)
- [Binding to Eland](#binding-to-eland)
- [Configuration files](#configuration-files)
- [Install](#install)
- [Commands](#commands)
- [AI Assistant](#ai-assistant-eland-owned)
- [The interactive view](#the-interactive-view)
- [The job line](#the-job-line)
- [The liveness decision](#the-liveness-decision)
- [What was done to help](#what-was-done-to-help)
- [What a turn ended as](#what-a-turn-ended-as)
- [Two contract errata](#two-contract-errata)
- [Rules this reader keeps](#rules-this-reader-keeps)
- [Build and validate](#build-and-validate)
- [Status](#status)
- [License](#license)
- [About ĀYŌDÈ](#about-āyōdè)

## The contract this reads

This section describes the writer contract Eland owns and serves to Oribi; Oribi
does not read files under these paths directly. Storage v2 is two trees under one
storage root. The registry holds the issue leaf and its three v2 collections; the
raw journal, telemetry, plans, evidence and the current-state snapshots live
beside it under the storage root:

```
<storage-root>/
├── registry/                       registry root, owned by the Eland daemon
├── sassaby/store/                  Sassaby backing store
├── logs/                           supervisor-level logs
└── <project>/<issue>/
    ├── logs/<run-id>/              raw journal, payloads, console
    │   └── telemetry/              provider.jsonl, summary.jsonl, tools.jsonl
    ├── plans/<run-id>/             plan/session/route/handoff documents
    ├── evidence/<run-id>/          verdicts, validation logs, diffs, attachments
    └── state/                      ready/launch/config, liveness.json,
                                    supervision.json, lease.json,
                                    workflow.json, opencode.db
```

The registry leaf is addressed **by issue first**: one leaf per issue, holding
every agent that ever worked on it, regardless of host or date.

```
<root>/<project>/<dd>/<dd>/<dd>/<dd>/<project>-<8 digits>/
        @session              ready/stop identity, with storage references
        @state                append-only route history for the issue (one or more runs)
        @interventions        wake/start/stop/adopt attempts — delivered or not
        @attempts             Eland's current-attempt projection (newest row wins)
        @control              append-only pause/resume control state (newest row per instance wins)
        @pointer              only when covered by an umbrella issue
<root>/_index/@agents     one row per instance: run · agent · step · instance → leaf
<root>/_index/@runs       one row per run: run → the leaves it touched
<root>/_index/@pendingLeases  Eland's append-only admission log: ticket, issue, resources, blockers, status
<root>/_live/<key>        a relative symlink to a leaf whose route is running
<root>/_attention/<key>   suspended routes needing a question, decision, failure or completion resolved
<root>/_waiting/<key>     suspended routes waiting on a lease or a dependency
<root>/_succeeded/<key>   terminal routes whose outcome is delivered
<root>/_closed/<key>      terminal routes with an authorised non-delivery outcome
```

The address is a pure function of one issue string:
`owner/repo#4979` → `repo/00/00/49/79/repo-00004979`. The geometry is a constant,
not configuration: four levels of two digits and eight digits of padding. There
is no version level, deliberately — if the geometry ever changes, the leaf name
is unchanged and the depth identifies the writer, so old leaves stay
interpretable. An issue number above 99,999,999 is a schema event, and the
address is refused rather than invented.

The leaf is the primary surface. There is no parallel per-role stream: a
per-role view is built from `_index/@agents`, never from a second copy of every
row.

A leaf written before the v2 reset still carries `@liveness`, `@supervision`,
`@provider`, `@tools` and `@summary`. Oribi reads those leaves through the
legacy fallback, and `verify` accepts their collections rather than failing
them; only a **new** leaf is required to keep the three-collection shape. The
current liveness, supervision and workflow records are the local snapshots
`state/liveness.json`, `state/supervision.json` and `state/workflow.json`;
`state/lease.json` is the route-level lease, and the last `@state` row is the
current route state and result.
That collection is history for the **issue**, not for one run: an issue can be
re-run, and each run's rows chain only within that
run while `seq` stays monotonic across the leaf.

Eland resolves a leaf, follows legacy fallbacks, reads the local snapshots,
telemetry and pointers, and composes the view response Oribi renders. Oribi has
no `--storage-root`, `--root`, registry-root or leaf-resolution flag; Eland owns
the SSTS storage tree and the `--eland` endpoint is Oribi's only input. The
former `--storage-root` behaviour belonged to the removed direct-file reader.

## Two writers, one vocabulary

The writers have converged on the contract's row shape: every projection row
carries `v, ts, issue, run, host, step, instance, agent`; `@session` separates
the collections an instance writes from the issues it covers and carries the
run's `storage` references; `@state` records each route transition with `from`,
`to`, `outcome`, `decision`, `reason`, `evidence` and `terminal`. Legacy leaves
also carry `@liveness`, `@tools`, `@supervision`, `@provider` and `@summary`. Rows
written before that convergence are still on disk, so the reader accepts both
spellings and says which it read:

| Field | Current | Older rows | How the reader takes it |
|---|---|---|---|
| the instant | `ts` | `at` | either; a row is dated if it carries either |
| `issue` | canonical `owner/repo#n` | a bare number | either, preserved as recorded — a number is not turned into a reference it does not contain |
| session coverage | `collections` (what it writes) and `covers` (covered issues) | one field served both vocabularies | `collections` when present, else the `covers` entries without `#`; covered issues are always the `#` entries |
| progress counters | top-level `progressSeq`, `sinceStart.{…,turns,frames}` | nested `progressSeq`, top-level `completedTurns` | both, stated once by `Progress()` |
| a tree kill | a count | a boolean | either, preserved as recorded |
| a terminal frame | its `kind` IS the provider's finish reason | paired with an `outcome`/`finishReason` summary | the kind first, the summary as fallback |

What the writers publish that a reader could otherwise discard — and this one
does not: the model identity and message shape; the full progress counter
including `frames`; a tool call's phase and in-flight input, with the record its
count came from; the summary's totals and tokens; the stop row's reason, exit
code, wall time and tree kill; the ready row's instruction digest, declared
environment names and storage references; the route row's decision (and, for a
parked route, the archivist's evidence path); and the supervision row's process
table, including the journal age — the independent witness to progress that the
instance's own record cannot supply.

Two states are refusals rather than absorptions. A collection that does not exist
is not an empty one (see [What was done to help](#what-was-done-to-help)), and a
leaf with no liveness record but a live process is **unmeasured**, not dead (see
[The liveness decision](#the-liveness-decision)).

Storage v2 moved the current state out of Sassaby without rewriting the
vocabulary: `state/liveness.json` and `state/supervision.json` carry the same
row shapes the collections did, `state/lease.json` carries the route's lease
(or a recorded `none`) without pretending to be a liveness verdict, `@session`
ready rows gained a `storage` object, and `@state` records route transitions. `@state.from` and `@state.to` are route
states; they are never the liveness `state` or `verdict`, and a reader that
confused the two would report a route move as a change in working state. The
legacy collections stay readable for the leaves that already carry them.

## Binding to Eland

`--eland` names the Eland MCP endpoint at startup; the default is the loopback
endpoint `http://127.0.0.1:18090/mcp`. The URL must use `http` or `https` with a
loopback host (`localhost` or a loopback IP), no userinfo/credentials, and either
an empty/`/` path (normalized to `/mcp`) or exactly `/mcp`; query and fragment are
stripped, and non-loopback or other-path URLs are refused. Oribi does not accept
a registry root or storage root: Eland owns the Sassaby registry, the storage
tree, classification, verification and registry mutations.

On startup Oribi fetches Eland's `view_schemas` contract and validates every
`elandview` `structuredContent` response against the schema subset it implements
(`type`, `required`, `properties`, `items`, `enum`, `additionalProperties`).
Action, answer, control and assistant calls go through the raw MCP client without
fetched-schema validation. If Eland is unavailable at startup or later becomes
unavailable, the interactive TUI keeps the last view marked with the degraded
error and retries on the next poll; single-shot commands (`live --mode=console`,
`show`, `check`, `agents`, `runs`, `interventions`, `questions`, `answer`) fail
with exit `1` when Eland is unavailable or schema fetch fails.

### Eland tools Oribi calls

View/read tools (through `internal/elandview`): `view_schemas`, `get_live_view`,
`get_issue_view`, `check_issue`, `get_models_view`, `get_server_limits`,
`list_queues`, `get_queue_messages`, `get_scheduled_jobs`,
`get_scheduled_job_logs`, `get_questions`, `get_question_history`, `list_agents`,
`list_runs`, `list_interventions`, `get_issue_record`, `get_log`,
`get_history_stat`, `get_journal_entry`, `get_issue_analysis`,
`get_issue_graph`, `get_mcp_servers`, `get_answer_context`, and
`remove_terminal_link` (the only registry mutation Oribi requests).

Mutation/action/control/assistant tools (called directly):
`answer_queue_entry` (`oribi answer`), `decide_queue_entry` (TUI decision
actions), `pause_instances`/`resume_instances` (TUI `p`/`r`), and
`assistant_start`/`assistant_send`/`assistant_status`/`assistant_stop`/
`assistant_select` (AI Assistant). `get_answer_context` precedes
`answer_queue_entry` to fetch the suspended escalation.

## Configuration files

`--config PATH` is accepted only by `oribi live` and is read only in
`--mode=tui`; `--mode=console` ignores it and other commands reject it with exit
`2`. An explicitly named path must be clean and absolute, and a missing explicit
file is refused; an absent default file uses defaults. `version` is required and
must be `1`; unknown fields and trailing JSON content are refused;
`filesystems`, if present, must be 1–4 clean absolute distinct paths.

```json
{
  "version": 1,
  "filesystems": ["/", "/home", "/tmp"]
}
```

`filesystems` names between one and four clean, absolute, distinct paths to
monitor in the TUI header band, in display order. The first three occupy the
centre column on rows 2-4; a fourth occupies the centre cell of row 7. An
unconfigured filesystem row stays blank rather than showing a value. When the
field is omitted the default paths are `/`, `/home` and `/tmp`. A path whose
`statfs` read fails shows `Unavailable`, never `0%`.

The optional AI Assistant is configured and launched by Eland, not Oribi; see
[AI Assistant](#ai-assistant-eland-owned). Oribi itself reads no assistant
configuration file; a top-level `assistant` object left by earlier Oribi
releases is accepted and ignored. Oribi's own user configuration follows the
Antelope convention: `$XDG_CONFIG_HOME/oribi/` (default `~/.config/oribi/`),
with `config.json` as the primary file. The legacy `~/.config/oribi/assistant/`
directory is obsolete and unused; assistant configuration belongs to Eland at
`~/.config/eland/assistant.json`.

## Install

Requirements: Go 1.27.4 or newer on Linux. The reading and console output need
nothing beyond the standard library; the interactive view additionally uses
`golang.org/x/term`, `github.com/mattn/go-runewidth` and
`github.com/clipperhouse/uax29/v2` for terminal raw mode and grapheme width. See
[THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).

Oribi requires a reachable loopback Eland MCP endpoint (`--eland`, default
`http://127.0.0.1:18090/mcp`). It reads no mounted store or plain directory, needs
no external network access, and performs no provider-price fetch: model pricing
and usage come from Eland's `get_models_view` data.

```sh
git clone https://github.com/ayode-institute/oribi.git
cd oribi
./install.sh --check       # report prerequisites
./install.sh --dry-run     # describe installation
./install.sh               # test, build and install bin/oribi
make build
export PATH="$PWD/bin:$PATH"
```

Oribi does not mount anything or start anything; `install.sh` installs only the
`oribi` binary and licenses.

## Commands

### `oribi live` — what is running now

```sh
oribi live --eland http://127.0.0.1:18090/mcp               # --mode=console, the default
oribi live --eland http://127.0.0.1:18090/mcp --mode=tui    # the interactive view
oribi live --eland http://127.0.0.1:18090/mcp --mode=tui --config /etc/oribi/config.json
oribi live --eland http://127.0.0.1:18090/mcp --json        # the same read as JSON
oribi live --eland http://127.0.0.1:18090/mcp
```

The live view has three output forms — `console` (default), `tui`, and `--json`
— while every other command prints either its text document or `--json` and
exits.

| Mode | Output |
|---|---|
| `console` (default) | one table, one line per instance, then each refusal in full |
| `tui` | the interactive view: see [The interactive view](#the-interactive-view) |

A leading flag names a live option, so `oribi --mode=tui --eland URL` and
`oribi live --mode=tui --eland URL` are the same command.

```
root /srv/registry at 2026-12-05T22:57:55Z — 4 live link(s), 2 suspended (1 attention, 1 waiting), 1 succeeded, 1 closed
KEY                       WORKFLOW            VERDICT    IDLE   STATE       AGENT/STEP
example-project-00004979  implemented         working    5s     tool_input  implementer/implemented-1
example-project-00005002  planned             stalled    20m0s  thinking    planner/planned-2
example-project-00004117  closed superseded   closed     -      closed      archivist/closed-2
example-project-00004118  suspended 28h 30m   suspended  -      pull-request agent-delivery/pull-request-1
example-project-00005011  closed delivered    succeeded  -      delivered   deliverer/closed-1

example-project-00005002: refused: agent declared stalled — idle 20m0s since 04:42:33Z
 (reasoning 10963, content 0, toolArgs 5579, endedToolCalls 6, turns 0)
```

The console view renders Eland's `get_live_view` response on each poll. Eland
composes the response from the registry, `_index/@pendingLeases` queue rows,
current workflow snapshots and liveness records; the old `_suspended` and
`_abandoned` buckets are not read. A pending launch is included as a queued row
from Eland's view data before it appears in `_live`. The table is live-only:
Eland moves a ticket's terminal history to
`<storageRoot>/<project>/<issue>/logs/leases.jsonl` and deletes it from the
table. Oribi performs no filesystem reads and keeps no local reader state, so
there is no `transitioning...` memory file, no usage cache, and no persisted
state across polls: each view is exactly what Eland returns.

Every action that sends a new MCP request (`answer_queue_entry`,
`decide_queue_entry`, `pause_instances`, `resume_instances`, the `assistant_*`
tools, and `remove_terminal_link`) reports its own outcome; reads issue no
mutation request.

The JSON document and table come from Eland's view response, including
`workflowSource`, `previousWorkflow`, `pendingLease`, `controlState`, and
`autoResumeAnchor`/`autoResumeAttempts`; Oribi renders those fields as recorded.

**A pending launch is an issue too.** A version-2 ticket from
`_index/@pendingLeases` with no live or finished row is drawn with its recorded
status and state (`queued`, or `suspended <elapsed>` with its reason and
attributes) and carries its ticket, resources and attributes. It is a queue
record, not a liveness verdict; a live claim for the same issue wins and the
queue row is attached to it instead of creating a second row. A row may also
carry the writer's automatic-recovery attributes (`autoResumeAnchor` and
`autoResumeAttempts`); they are read as recorded and do not change its status.

**A ticket is not the last step.** Eland appends `@attempts` rows to the issue
leaf: a small projection of the issue's current attempt (`ticket`, `kind`,
`state`, `stateKind`, `status`, the suspension or terminal object, `requestedAt`,
`ts`). The newest row is the current attempt; `@state` and
`state/workflow.json` remain the record of the last step that completed. A
running admission row may have no state yet: Eland claims the ticket before the
first workflow snapshot, and the state arrives with the next row. When both
describe an issue, the reader takes the newer writer record, so a new ticket is
never masked by the previous attempt's terminal row, while a step that recorded
a suspension after the ticket's last transition still wins. The projection is
cited as the workflow source `attempt`.

**Workflow status and liveness are separate columns.** Eland resolves one
canonical current workflow from the leaf snapshot, the newest active queue
ticket and the current attempt by writer timestamp (`workflowSource` names
`snapshot`, `queue` or `attempt`). A superseded snapshot is carried only as
`previousWorkflow` history; it never drives status, dependency waits, questions
or decision actions, and Oribi does not re-derive precedence from queue or
attempt rows. The record carries `state`, `stateKind` (`work`, `holding` or
`terminal`) and `status` (`running`, `suspended` or `terminal`). The liveness
verdict (`working`, `stalled`, `dead`, `unmeasured`) is read from the liveness
and supervision rows. Neither is inferred from the other, from Kudu, or from a
missing field. A writer that recorded no workflow record is shown as `not
recorded`.

Display follows the recorded status, never the state name:

| status | display |
|---|---|
| `running` | the current state, e.g. `implemented` |
| `suspended` | `suspended <elapsed>`, e.g. `suspended 28h 30m`, with `holding: <state>` when `stateKind` is `holding` |
| `terminal` | `<state> <outcome>`, e.g. `closed delivered` or `closed superseded` |

A suspension can occur at any state, including a terminal state: a refused
question leaves the route suspended at `closed` with `stateKind: terminal`. It is
still suspended, not terminal. A terminal row requires `status: "terminal"` **and**
a terminal object; terminality is never inferred from the state name or the state
kind. The elapsed time is display-only: age never changes a status and never
closes a route.

**No issue drops off the board.** The writer's buckets are `_attention`
(suspended for a question, decision, failure or completion), `_waiting`
(suspended on a lease or dependency), `_succeeded` (terminal, delivered) and
`_closed` (terminal, authorised non-delivery). Eland resolves the bucket for the
view response; a live claim for the same leaf always wins, then attention before
waiting before succeeded before closed. A bucket that disagrees with the
recorded status is reported by Eland, never obeyed. A resume or a new run clears
the marks — the operator acting on the issue is the acknowledgement.

Oribi's view contract expects Eland's closed vocabulary; Oribi's view client
validates the schema subset it supports and otherwise decodes standard JSON, so
unknown-field and unknown-vocabulary refusal belongs to Eland's schema/response
generation rather than being enforced by Oribi itself.

A refusal is printed in full, never folded into a column.

The reader offers one mutation: with the job-list cursor on a **completed**
job line, `r` asks `remove <index>/<key>? y/n`, where `<index>` is `_succeeded`
for a delivered outcome and `_closed` for an authorised non-delivery outcome
(such as `closed not-reproducible`). `y` unlinks exactly that index entry; `n`
cancels. Nothing else is touched — the leaf, `_live` and every other index entry
stay where they are. The option is not offered in another pane, or on a live,
stalled, suspended or unfinished issue; when neither resume nor remove applies,
lowercase `r` shows a refusal notice and never refreshes, while uppercase `R`
always refreshes.

### `oribi show` — one issue's leaf

```sh
oribi show --eland http://127.0.0.1:18090/mcp --issue ayode-institute/blesbok#1
oribi show --eland http://127.0.0.1:18090/mcp --issue ayode-institute/blesbok#1
oribi show --eland http://127.0.0.1:18090/mcp --issue ayode-institute/blesbok#1 --json
```

`oribi show` calls Eland's `get_issue_view`, which resolves the address, follows
at most one `@pointer`, and returns the leaf's verdict, route history, session,
interventions, local state and the classification of its last turn. The route
section is the newest 50 `@state` rows, newest first; each row carries its `run`,
and the first row is the current route state and result. When the leaf holds
more, the section states the total and `… N older`. A leaf may hold several runs,
so `from`/`to` continuity is read within each run and `seq` is the issue's global
counter. When a leaf has no `@state` the section is absent rather than empty, and
the legacy collections fill the rest of the record.

The tool, turn and summary detail comes from Eland's composed issue view,
resolved from the run's telemetry or legacy collections; Oribi does not read
`tools.jsonl`, `provider.jsonl`, `summary.jsonl`, `@tools`, `@provider` or
`@summary` itself. `show` prints the leaf's last tool row; the MCP servers a step
launched are stated in the interactive record pane, not in `show`.

The umbrella relation is resolved by Eland from either end: a covered issue
answers from the umbrella's leaf, and the umbrella's `@session` row names the
issues it covers. A pointer to a pointer is a defect and is refused — one hop
only.

When Eland has an active ticket for the issue, `show` also prints its queue row:
ticket, status, state, required resources, blockers and attempts, the suspension
or terminal attributes when recorded, and the leaf's `@attempts` projection as
the current attempt. Eland's `get_issue_view` supplies these queue and leaf
fields. When the suspension names a versioned escalation record, `show` prints
the correlation, owner, decision, question, reason and record path.

When the selected step has one or more arbiter decisions under
`<run>/steps/<step>/arbiter/`, `show` prints each as an `arbiter` block:
question ID, role, decision, answer and artifact paths (or reason and owner),
and the record path. An arbiter directory with no `decision.json` is stated as
in progress, never as an answer.

### `oribi check` — the liveness decision, as an exit code

```sh
oribi check --eland http://127.0.0.1:18090/mcp --issue ayode-institute/blesbok#1
```

`0` working or **lease-pending** (a route status); `1` error (including an
invalid issue, Eland unavailable / MCP failure, or a missing `--issue`); `2`
flag/usage parse error; `3` stalled; `4` dead or an issue with no data (`found:
false` prints `<issue>: no data for this issue`); `5` unmeasured. This is the
shape a launcher needs: the refusal text it prints is the text the contract
requires.
The command calls Eland's `check_issue` tool and maps Eland's returned
`verdict`/`found` to those exit codes; Oribi computes no verdict from local
snapshots and reads no storage root.

### `oribi agents`, `oribi runs` — the two index directions

```sh
oribi agents --eland http://127.0.0.1:18090/mcp --agent merge-reviewer
oribi runs   --eland http://127.0.0.1:18090/mcp --run 20261205T182655Z-7aeda88813ee614a
oribi agents --eland http://127.0.0.1:18090/mcp --json
oribi runs   --eland http://127.0.0.1:18090/mcp --json
```

The agents table columns are `AGENT RUN STEP INSTANCE LEAF`; `--agent` compares
the first (`AGENT`) cell. The runs table columns are `RUN HOST LEAVES PATHS`.
Text output omits the root; `--json` includes the index envelope returned by
Eland (`list_agents` / `list_runs`).

### `oribi interventions` — what was done to help

```sh
oribi interventions --eland http://127.0.0.1:18090/mcp --issue ayode-institute/blesbok#1
oribi interventions --eland http://127.0.0.1:18090/mcp --issue ayode-institute/blesbok#1 --limit 0
```

```
AT            KIND/ACTION    SOURCE    OUTCOME      REASON
00:00:00Z     nudge          harness   refused      no live instance

newest: tried: nudge (harness) at 00:00:00Z — refused: no live instance —
        the step was never helped, so the refusal is about the attempt
```

The newest 10 rows are listed by default, including the attempts that never
arrived and Eland's lifecycle actions; `--limit N` chooses another count and
`--limit 0` prints every row. The `newest:` line cites the newest **help** row,
not the newest row: a later `start-issued`/`stop-issued`/`adopted` cannot become
the attempt a refusal is about. A `recorded: false` result prints “not
recorded…” while a recorded but empty collection prints *nothing tried to help*,
because those are different answers.

### `oribi questions` — escalations, questions and responses

```sh
oribi questions --eland http://127.0.0.1:18090/mcp
oribi questions --eland http://127.0.0.1:18090/mcp --json
```

The command calls Eland's `get_questions` and renders one row per active issue
in the Workflow pane, even when that issue has raised no question or escalation
yet (its row is `unknown` until a record exists), plus any synthetic queue/storage
error row from Eland's response. Eland supplies the queue ticket, current state,
question, arbiter decision and response; Oribi does not walk step records or the
storage tree. One correlation is one row, so a queue escalation and the matching
`question.json` and `escalation.json` are not repeated. A bare `decision`
suspension with no readable escalation is shown as a `decision` row, not a
question; a `decision` suspension whose `decisionRef` names a readable versioned
escalation remains an answerable question.

The **STATUS** column uses one uppercase status and lowercase outcomes:
`OPEN` means a human must act before the route can proceed (only a live queue
suspension); `waiting` means a question or arbiter record is awaiting a response;
`resolved` means an answer or decision was recorded; `unresolved` is a historical
escalate/stop/unavailable record with no closing answer and no live suspension;
`expired` is an unresolved record from an older run superseded by a newer run
for the same issue; `unknown` means a referenced record is missing or could not
be identified; and
`unreadable` means a record exists but cannot be decoded or read. The **ACTOR**
column names who must act, who is awaited, or who resolved it (`human`,
`arbiter`, `policy`), and is blank for `unresolved`, `unknown` and `unreadable`.
Historical `unresolved` rows are not pending.

The header's **Questions**, **Escalations** and **Decisions** counters are
**pending** counts (`OPEN` and `waiting` questions, `OPEN` answerable
escalations, `OPEN` decisions); **Resolved** counts `resolved` questions and
decisions together. The JSON document carries the same counters, including
`resolved`, alongside the rows.

```text
root http://127.0.0.1:18090/mcp at 2026-12-21T22:18:08Z — 1 question(s) pending, 1 escalation(s) pending, 0 decision(s) pending, 0 resolved
OPEN      example-project#8751 · ticket 10 · step feature-reviewed-1 · at 2026-12-21T21:54:32Z · actor human · owner human:operator
          question  The accepted plan requires ...
          finding   no arbiter is configured for this route; owned by human:operator
          decision  escalate
          reason    no arbiter is configured for this route
          response  not recorded
          questionRecord /srv/runs/.../steps/feature-reviewed-1/question.json
          escalation     /srv/runs/.../steps/feature-reviewed-1/escalation.json
```

`oribi questions` reports the Eland endpoint as its `root` and a client-generated
timestamp, not a registry path; console live/show root comes from Eland's
returned document. A human response is read by Eland from the queue's
`decisionFile`; an arbiter response is read from `query.response.json` and its
`decision.json`. A record that cannot be decoded is printed as `unreadable` with
its reason, never skipped; a missing record is `unknown`. `--json` prints the
same rows as a document.

The list covers the live rows and their current run. A past run that the queue
no longer names is not walked by this command; its step records remain under its
run directory, and `oribi show` still prints the current step's escalation and
arbiter decisions. The interactive **Escalations** view adds the full history on
demand through Eland's `get_question_history` (including writer-published
`@session.storage.issueDir`/`runDir` references, which Eland resolves), never on
every live-board refresh. An unreadable storage directory, decisions directory or
record, and an issue directory with no readable recorded identity, are each shown
by Eland as an `unreadable` row with its reason rather than omitted.

### `oribi answer` — answer a suspended escalation

```sh
oribi answer --eland http://127.0.0.1:18090/mcp --ticket 7
oribi answer --eland http://127.0.0.1:18090/mcp --issue ayode-institute/blesbok#1
oribi answer --eland http://127.0.0.1:18090/mcp --ticket 7 --decision disposition \
  --outcome withdrawn --authorized-by human:operator --reason "no longer wanted"
```

Flags: `--ticket` or `--issue` (exactly one required), `--decision`
(`answer` default, `revise`, `repair`, or `disposition`), `--answer`,
`--outcome`, `--authorized-by`, `--reason`, `--decided-at` (RFC3339, empty means
Eland's current time), `--correlation-id` (optional; a mismatch is refused before
Eland is called), `--json`, and `--eland`. `answer` and `revise` prompt for the
answer when `--answer` is absent; `repair` and `disposition` prompt for the
reason when `--reason` is absent; empty prompt input is refused. `disposition`
locally requires non-empty `--outcome` and `--authorized-by`, while Eland
validates the non-delivery vocabulary and authorization.

The command first fetches the escalation through Eland's `get_answer_context`,
displays ticket, state, issue, finding, correlation, owner, question, reason and
record path, and then submits the human's response to Eland's
`answer_queue_entry` MCP tool. A `disposition` requires `--outcome` with a
non-delivery outcome and `--authorized-by` naming `human:<identity>` or
`policy:<name>`.

Only a suspended ticket that names a versioned escalation is answerable. A lease,
dependency, completion or failure suspension is refused, and a correlation that
does not match the record is refused before Eland is called. Oribi does not write
the decision file or the queue: Eland validates the escalation, writes the
decision Hartebeest accepts, and requeues the ticket. `--eland` names the MCP
endpoint and defaults to `http://127.0.0.1:18090/mcp`; a non-loopback URL is
refused. `--json` prints Eland's raw structured `answer_queue_entry` result,
which has no added Oribi `root`/`readAt` wrapper.

### Where questions, escalations and responses are recorded

A question is not a registry collection; it lives in the step that asked it,
under `<run>/steps/<step>/`:

| record | writer | what it holds |
|---|---|---|
| `question.json` | Klipspringer's question tool | the correlation id, step, time and the question |
| `query.response.json` | Klipspringer's question tool | the arbiter's answer for that correlation, with the request |
| `escalation.json` | Klipspringer, when the arbiter refuses, is unavailable, or none is configured | the same correlation, the question, the decision, reason and owner; the workflow's `decisionRef` points here |
| `arbiter/<question-id>/decision.json` | Hartebeest | the arbiter's decision, answer or escalation, reason, owner and artifacts; the question it read is in `prompt.txt` beside it |

The Eland queue row in `_index/@pendingLeases` (and the leaf's `@attempts`
projection) carries the suspension: reason, since, question, finding and
`decisionRef`. A human answer is written by Eland's `answer_queue_entry` as
`<storageRoot>/<project>/<number>/decisions/ticket-<n>-<hash>.json`; the queue
row keeps that path as `decisionFile` and passes it to Hartebeest on resume.

Oribi surfaces these where it reads them:

- `oribi questions` is the list: one row per correlation, with the question,
  decision, response and record paths;
- the interactive board opens the same list with `e`, with the full question
  history below it: `←`/`→` switch panes, `↑`/`↓` move, `Enter` selects the
  issue, `a` answers an open escalation, and `A` opens the AI
  Assistant for an open escalation;
- a suspended job is `s` on the live board, and its **selected details** state
  the queue ticket, the suspension, the question and finding, the `decisionRef`,
  and the escalation correlation and owner; `a` opens the answer prompt there
  too;
- `oribi show --issue …` prints the escalation block and, for the job's current
  step, each arbiter decision with its question id, decision, answer and record
  path;
- `oribi live --json` carries the queue suspension and `decisionRef` under
  `pendingLease`, so a script can list every suspended question across issues.

`@interventions` is the help record — nudges, steers, wakes and lifecycle
actions — not the question record. A past run the queue no longer names is not
walked by `oribi questions`; its `question.json`, `query.response.json` and
`escalation.json` remain in its run directory.

### `eland verify` — the writer invariants (external Eland command)

`oribi verify` is not a subcommand (it exits `2` as an unknown command). Eland
owns verification; run:

```sh
eland verify --sassaby-root /srv/registry [--storage-root DIR] [--json]
```

Checks: one file per collection, leaf totality, monotonicity, cadence,
classification, live totality, no parallel per-role storage, and the intervention
rules — plus the storage v2 rules for a new leaf:

- `@state` sequence increases globally per issue leaf; within each run every
  visit starts where the previous visit in that run ended; a new run may start at
  any route state with a higher `seq`;
- a terminal row ends its run's history: no row for the same `run` may follow it,
  while a later run is valid;
- every `@session` ready row carries complete, absolute `storage` references
  whose `stateDir`, `runDir`, `logDir`, `plansDir` and `evidenceDir` agree with
  `issueDir`;
- no `@liveness`, `@supervision`, `@provider`, `@tools` or `@summary` collection
  on a new leaf: telemetry belongs under the storage tree;
- no `projection-v1` or `registry-v2` directory at the root or in a leaf.

Attribution (`issue`, `run`, `host`, `step`, `instance`, `agent`) is reported
apart from totality and as an **advisory**, because the writers do not yet
publish all of it and its absence does not stop the reader answering what it
exists to answer. A row without a version or a timestamp is still a failure.

A legacy leaf — no `@state`, no storage references — is read under the legacy
contract and is **not** failed for the collections the new contract removed; its
liveness, supervision and telemetry records are accepted as historical. The
retired `--legacy` verification flag no longer exists; storage v2 is the only
verification surface.

Exit `0` pass, `1` findings, `2` usage error or indeterminate. A check that
cannot be performed is
**reported**, never omitted: an invariant nobody established must be visible, and
it is never counted as a pass. Findings that no reader can establish — the
absence of secrets in rows it did not write — are printed in their own section
and do not decide the exit code, because a permanently indeterminate check would
make the guard permanently red and therefore useless.

### `oribi version`

`oribi version` prints the build's version (`devel` for a plain `make build`;
`install.sh` stamps the revision). `install.sh` supports `--check` and
`--dry-run`; its next-step hint prints the Eland endpoint form
`oribi live --eland http://127.0.0.1:18090/mcp`.

## AI Assistant (Eland-owned)

Oribi shows an assistant conversation for an open, answerable escalation, but
Eland owns the session. Oribi sends only the ticket identity and operator
messages through Eland's loopback MCP endpoint; Eland resolves the question from
its own queue and escalation records, derives the requesting step's launch
context, applies its configured assistant role, model and access, and launches a
Klipspringer **observer** session. Eland also owns the transcript under its
storage root and records `assistant-*` rows in `@interventions`.

Oribi needs no assistant configuration file; `--config` selects Oribi's own
host configuration (the monitored filesystems), not an assistant configuration.
The assistant is configured in Eland (`~/.config/eland/assistant.json`); see
Eland's README for the configuration and MCP tools (`assistant_start`, `assistant_send`,
`assistant_status`, `assistant_stop`, `assistant_select`). If Eland's assistant
is disabled or refuses the ticket, the refusal is shown in the assistant view.

Oribi displays `message` as conversation and `options` as selectable rows; prose
remains prose and malformed or incomplete options are not invented. Selecting an
option records the selection with Eland and submits its exact `answer` through
the same Eland `answer_queue_entry` path as the manual prompt. The assistant
never writes the answer or the queue.

### Keys

| Key | Action |
|---|---|
| `A` | on an open answerable escalation in the questions view, start or reopen the assistant |
| `Tab` | move between the message input and the options |
| `Enter` | send a message, or choose the selected option |
| `v` | while an option is selected, show its exact `answer` text before submitting |
| `y` / `n` | confirm or cancel submitting the selected option as the answer |
| `Esc` | in confirm mode, cancel submitting the selected option; otherwise return to the questions list; the assistant keeps running |
| `x` | stop the assistant |

The assistant view is offered only for an open, answerable escalation;
disposition, repair and revision decisions remain in `oribi answer`.

## The interactive view

`--mode=tui` renders the fleet the way the board does: a **fixed nine-row header
band** that never scrolls, the live instances below it, and the selected
instance's record beside them. The body has **three columns**: the job list on
the left, the selected instance's whole record over its chosen log in the centre,
and a details column on the right that follows the centre cursor. A job is
**one line**, never a tree: the record pane carries every producer's record for
the selected job, so there is nothing to expand.

```
ORIBI · root: http://127.0.0.1:18090/mcp · read 17:31:19 UTC
CPU                       [ 42.0% ████████████████░░░░░░░░░░░░░░░|░░░|░░░] | /                    [ 55.0% ██████░░||] |          0q  0e  0d  pending  0 resolved
Memory                    [ 71.5% ████████████████████████████░░░|░░░|░░░] | /home                [ 81.0% ████████||] |
Swap                      [ 12.0% █████░░░░░░░░░░░░░░░░░░░░░░░░░░|░░░|░░░] | /tmp                 [ 95.0% ████████||] |
Processes 421/1000 (5s)   [··············································] | Disk /64             [  2.5  █░░░░░░░||] |
Load 1.2/1.1/0.9 /32 (5s) [··············································] | Disk 2.5 avgq (5s)   [·················] |
Net KB/s unavailable      [··········································] |                                            | 3 live · 2 working · 1 stalled · 2 suspended
ST  WORKFLOW          IDLE    STEP            TTOK  TOOL     COST KEY      | SELECTED DETAILS                           | SELECTION DETAILS
x  [implemented     5s      api-checked-1      -     -        - …0000002]| state     executing        | The details column follows the centre
x   implemented     20m0s   …e-reviewed-3      -     -        - …0000003 | state     tool_input · idle 5s             | cursor. With the records pane focused it
sq  suspended 28h   0s      fixing-6           -     -        - …0000006 | model     openrouter/openai/gpt-6-luna eff | describes the selected line; with the
x   implemented     1s      implemented-1      -     -        - …0000007 | ort=high                                   | strip selected it explains the strip.
?   not recorded    -       -                  -     -        - …0000008 | progress  reasoning=10963 content=0 toolAr |
sd  suspended 1h    1h0m0s  …ll-request-2      -     -        - …0000011 | gs=5579 endedToolCalls=6 turns=0 frames=0  |
                                                                       | seq=412                                    |                                           
                                                                       | message   turns=1 bytes=1000 parts{reasoni |                                           
                                                                       | ng=1}                                      |                                           
                                                                       | session   ready                            |                                           
                                                                       | tools     bash phase=input callId=call_cor |                                           
                                                                       | pus inputCharsSoFar=2216                   |                                           
                                                                       | logs      [@liveness]  @provider  @session |
                                                                       | ── logs · @liveness ────────────────────── |                                           
                                                                       | 00:00:00 liveness tool_input verdict=work… |                                           
                                                                       |                                            |                                           
                                                                       |                                            |                                           
                                                                       |                                            |                                           
                                                                       |                                            |                                           
                                                                       |                                            |                                           
                                                                       |                                            |                                           
·=no sample · [brackets]=selection | ↑/↓ · PgUp/Dn page · Home/End · ←/→ log · Tab→selection · e)questions · R refresh · q quit
```

| Row | Left column | Centre column | Right column |
|---|---|---|---|
| 1 | title, root and read state | (spans the rest) | |
| 2 | CPU | first configured filesystem | the question tally: `0q  0e  0d  pending  0 resolved` |
| 3-4 | Memory, Swap | second and third configured filesystems | (blank; reserved) |
| 5 | process-count history | `Disk` queue depth | (blank; reserved) |
| 6 | load history | disk queue-depth history | (blank; reserved) |
| 7 | machine-total `Net … KB/s` band | fourth configured filesystem (when configured) | the live tally: `2 live · 2 working` |
| 8 | **Tabs**: `Workflows` / `Escalations` / `Leases` / `Dependencies` / `Jobs` / `Queue` / `Agents` / `System` (the first character of each is underlined for its accelerator; the active tab is highlighted; the tab layer takes the cursor) | | |
| 9 | column headings — the title bar | `SELECTED DETAILS` | `SELECTION DETAILS` |
| 10 … | one line per live or finished instance, with its ST letter | the selected instance's whole record on top and one collection of its log below; the collection strip sits immediately above the history section | details of the centre selection: the selected record line's description, or the complete selected log line and its journal entry |
| last | control legend for the pane holding the cursor | | |

The **Tabs** row (row 8, immediately below the stats view) switches between the
eight screens: **Workflows** (the board), **Escalations** (the questions and
decisions list), **Leases** (the held-lease view), **Dependencies** (routes
parked on external dependencies), **Jobs** (operator-scheduled jobs and their
executions and logs), **Queue** (Nyala work and dead-letter queues, their messages and the
selected message), **Agents** (the models currently in use) and **System**
(Eland's current server limits and host slice state).
Each tab's first character
is underlined as its accelerator: `Ctrl-W` switches to Workflows, `Ctrl-E` to
Escalations, `Ctrl-L` to Leases, `Ctrl-D` to Dependencies, `Ctrl-J` to Jobs,
`Ctrl-Q` to Queue, `Ctrl-A` to Agents and `Ctrl-S` to System from any non-modal pane;
while the cursor is on the tab layer it stays there. `Tab`/`Shift-Tab`
moves the cursor to the tab layer; `←`/`→` switches the active tab while the
cursor is there; `Tab` then enters the active screen. The inverse-white cursor is
drawn only in the pane that holds it: when the cursor is on the tab layer, only
the active tab is inverse-white and no body pane draws a cursor. Selected rows in
the current and history lists, and the selected detail line, keep bright-white
`[brackets]` when the cursor moves to another pane, so each downstream pane
shows which upstream item was selected. `e` still opens Escalations directly
with the cursor on the current list.

The **Leases** view presents the held leases on the left and a right side split
into top and bottom panes. The Leases title-bar line carries the lease/issue
summary on the left and the `HELD LEASES` divider heading on the right. The next
line continues the pane-divider style with the `DURATION` and `LOCATOR`
column-header cells. The left pane lists the held leases sorted alphabetically,
with the issue holding each lease indented four characters below it and prefixed
`HELD BY `. The **right top pane** lists issues holding leases in the same order
as the Workflows left-most pane, with each issue in the `LOCATOR` column. When the
writer recorded the held lease's `acquiredAt` instant, its duration appears once
on the issue's line in the fixed-width `DURATION` column in the form
`123h 02m 03s`, so the `h`, `m` and `s` markers align down every row; an absent
or unreadable instant leaves the duration cell blank rather than inventing one.
Each held lease is prefixed `HOLDS ` at the start of the `LOCATOR` column,
directly beneath the `L` in `LOCATOR` and aligned with its issue, with the
duration cell left blank. The **right bottom pane** is the WAIT LEASES table, separated from the top
pane by a horizontal divider heading `WAIT LEASES`. The next line continues the
pane-divider style with the `AHEAD`, `DURATION` and `LOCATOR` column-header
cells. Waiting issues are listed in the `LOCATOR` column with their recorded
`AHEAD` count and their waiting duration displayed once on the issue line in
the fixed-width `DURATION` column, using the writer-recorded start instant of
the pending lease request; an absent or unreadable instant leaves the duration
cell blank. Waiting issues are sorted by waiting duration, longest first; issues with an
absent or unreadable wait instant follow the measured waits, preserving their
Workflows order, and equal durations keep that same order. Each waiting lease is
prefixed `AWAITS ` at the start of the `LOCATOR` column, directly beneath the
`L` in `LOCATOR` and aligned with its issue, with the duration cell left blank. The `AHEAD` column shows the writer-recorded FIFO
`waitersAhead` count for the issue's pending request: `0` for the first in
line, `1` for the second, and so on; `-` appears when the writer recorded no
queue ticket.
Leases in the left pane must have a
recorded state of `held`; pending and empty states are omitted there. In the
right panes, an issue that holds any lease is shown in green text, while an
issue waiting for any lease is shown in cyan (cyan takes precedence when an
issue both holds and waits). `Tab`/`Shift-Tab` move the cursor across the tab
layer, the left lease list, the right top HELD pane and the right bottom WAIT
pane; `←`/`→` switch to the lease list or HELD pane; and `↑`/`↓`, `PgUp`/`PgDn`,
`Home`/`End` move within the focused pane. Each pane scrolls independently and
shows a scrollbar when its lines outgrow the window. `Esc` returns to Workflows;
`Ctrl-W`, `Ctrl-E`, `Ctrl-L`, `Ctrl-D`, `Ctrl-J`, `Ctrl-Q`, `Ctrl-A` and `Ctrl-S` switch screens from anywhere
outside a modal editor.

The **Dependencies** view presents routes parked on external dependencies. The
left pane lists each dependency target sorted alphabetically, with the issues
parked on it indented four characters below and sorted by issue. The right pane
lists parked issues in the same order as the Workflows left-most pane, with the
dependent row shown in cyan and its recorded `DEPENDS ON <dependsOn>` and
`WAKE WHEN <wakeWhen>` attributes indented four characters below it. A
dependency suspension whose attributes were not recorded says `not recorded`
rather than guessing. `Tab`/`Shift-Tab` move the cursor across the tab layer,
the dependency list and the parked issues pane; `←`/`→` switch between the two
panes; and `↑`/`↓`, `PgUp`/`PgDn`, `Home`/`End` move within the focused pane.
Each pane scrolls independently and shows a scrollbar when its lines outgrow the
window. `Esc` returns to Workflows.

The **Jobs** view shows Eland's operator-scheduled jobs in three equal-width
columns. The
**left-most pane** is a table of all scheduled jobs with `NAME` (the job's
configured name), `CRON`, `LAST RUN`, `RESULT` and `NEXT RUN` columns; the
cursor selects a job. The
**middle pane** lists the selected job's executions newest first, with the
execution start time and result; the cursor selects an execution. All Jobs
timestamps use `YYYY-MM-DD HH:MM:SS`. Job rows and execution rows are shown in
green when the recorded exit code is zero, red when a recorded exit code is
nonzero, and unstyled when no exit code is recorded (for example a running job). The
**right-most pane** is split vertically into an upper `STDOUT` pane and a lower
`STDERR` pane showing the selected execution's captured logs. `Tab`/`Shift-Tab`
move across the tab layer, job table, executions, stdout and stderr;
`←`/`→` move between panes; and `↑`/`↓`, `PgUp`/`PgDn`, `Home`/`End` move the
cursor or scroll the focused log pane. Each pane scrolls independently and shows
a scrollbar when its lines outgrow the window. `Esc` returns to Workflows.

The **Queue** view shows Eland's Nyala queues in three equal-width panes: the
**left pane** lists every Nyala work queue (such as `board`, used for GitHub
board-update jobs) and its dead-letter queue, with queue depth, inflight,
expiring-lease and dead-letter counts; the **middle pane** lists every message
in the selected queue in queue order (head first for work queues, stored order
for dead-letter queues); the **right pane** shows the
selected message's queue, lease and dead-letter metadata followed by the entire
stored message JSON pretty-printed with jq's key-order preservation and colour
palette. `Ctrl-Q` opens the view, `Tab`/`Shift-Tab` cycle the tab layer, queue
list, message list and message pane, `←`/`→` move between adjacent panes, and
`↑`/`↓`, `PgUp`/`PgDn`, `Home`/`End` move or scroll the focused pane. Each pane
scrolls independently and shows a scrollbar when its lines outgrow the window.
`Esc` returns to Workflows and `R` refreshes. Reads are read-only: no queue is
claimed, mutated, requeued or written.

The **Agents** view is divided vertically into three panes. The **top pane**
lists all models currently in use in alphabetical order by display model name
as one column row per model, with the column headings displayed in the title bar
in the same style as the Workflows left-most pane. The columns are `PROVIDER`,
`CREATOR`, `MODEL`, `EFFORT`, per-token `IN µ¢` / `OUT µ¢` / `CACHED µ¢` /
`REASON µ¢`
(micro-cents per token: dollars per token × 1e8, shown with two decimal places;
`REASON µ¢` uses the catalog's explicit `internal_reasoning` price when present
and otherwise the output price, since reasoning tokens are billed at the output
rate),
`TOK IN`, `TOK OUT`,
`TOK CACHED`, `TOK REASON`, `CALLS` and `COST`; numeric columns are right justified,
token counts are compact and an asterisk on the total cost marks an estimated
total. Selection brackets occupy reserved cells at the line edges so selecting a
row never shifts its columns. An unavailable usage or pricing value is shown as
`-` rather than zero.

The **middle pane** lists all issues currently handled by the selected agent in
the top pane, and the **bottom pane** lists the alternative models considered
for that agent with provider, creator, model, effort, `µ¢` pricing, whether it
was selected, and why (for example `cost`, `random` or `preferred`).
`↑`/`↓`, `PgUp`/`PgDn` and `Home`/`End` move within the focused pane; `Tab` and
`Shift-Tab` cycle the cursor through the tab layer, the top models pane, the
middle issues pane and the bottom alternatives pane. `Esc` returns to
Workflows, and `R` refreshes the model read. A failed refresh keeps the previous
rows and reports the error in the control legend and agents status.

The **System** view, opened with `Ctrl-S`, displays Eland's `get_server_limits`
response in a single scrollable pane. It states whether server limits are
enabled, disabled (a configuration file exists but configures no limits), or
not configured (the limits file was not found), followed by the config path
(or `(no path configured)` / `<path> (not found)`), version (`-` when unset),
host slice state (empty `hostSlice` reads `none`; otherwise
`<hostSlice> · active` or `<hostSlice> · inactive`) and the free-memory reserve
required before new launches. Initial states are `server limits not read`,
`reading server limits…`, or `server limits unavailable: <error>`.

When limits are enabled, a `CGROUP LIMITS` table shows the host slice and every
declared `workloadCGroups` profile (sorted alphabetically by name) with columns
for memory high, memory max, swap max, CPU quota (server-wide percent with the
configured core count shown when the quota is a whole number of cores) and
tasks; unset values read `-`. A `CGROUP USAGE`
section shows live usage sampled by Eland from the host slice and each configured
`workloadCGroups` profile whose active scopes match that profile's configured
limits. For every profile it shows `Memory`, `Swap`, `CPU` and `Tasks` counters
as `current / effective limit` — the effective limit is the configured per-cgroup
limit multiplied by active matching cgroup count — with percentage bars using the
header gauges' filled/empty bar and 80%/90% marks. Memory compares against memory
max (or memory high when max is absent), swap against swap max, CPU usage
against the aggregate CPU quota, and tasks against the tasks ceiling. Every CPU
percentage uses all server CPUs as 100%, matching the header CPU gauge; a
profile's CPU quota is converted from its configured percent-of-one-core value
to that same server-wide basis. Bars are green, yellow and red at the same
usage thresholds as the header. Each bar marks its observed highpoint with an `H` in the same bar colour
(the kernel's memory/swap/tasks peak for the host slice and single-scope
profiles, or Eland's highest observed aggregate sample for multi-scope profiles
and CPU rates). Unlimited metrics show their counter and a `no CPU quota configured` /
`no tasks max configured` note, CPU shows `warming up` until Eland has two
samples, and an unavailable sampler states its reason instead of inventing
values. A `CONCURRENCY` section states the global active-route cap (`not set`
when unset) and a `CONCURRENCY LIMIT GROUPS` table lists every configured group
(sorted by name) and its maximum active launches (unset group caps read `-`).
When limits are disabled or absent, the view prints the
status/config/version/host-slice/reserve lines and
`"No server limits are enabled; Eland is running without these caps."` instead
of the tables. Below 81 columns, the CGROUP LIMITS table becomes stacked
per-profile blocks without column headers. The view explains that cgroup
profiles are selected by each machine state's `workloadCGroup` declaration and
concurrency limit groups count active launches by each state's
`concurrencyLimitGroup` declaration. `Tab` and `Shift-Tab` move the cursor
between the tab layer and the System pane, `↑`/`↓`, `PgUp`/`PgDn` and
`Home`/`End` scroll the pane, `Esc` returns to Workflows, and `R` refreshes. A
failed refresh keeps the last successful limits and reports the error alongside
them in the pane and control legend.

While the **questions list** is open, row 9's three headings become one
`ESCALATIONS / QUESTIONS` bar, and the body has three panes: the live rows'
**current** list, the **question history**, and the selected row's full
**detail**. `Tab` cycles the cursor through the tab layer, the current list, the
history list and the detail pane; `Shift-Tab` cycles backwards. `↑`/`↓`,
`PgUp`/`PgDn` and `Home`/`End` move within the focused pane; the mouse wheel
scrolls the focused pane too. A list pane shows a scrollbar at its right edge
when its rows outgrow the window. `←`/`→` switches
between the current list and the history pane. The current list has one row per
issue currently active in the Workflow pane, even when that issue has raised no
question or escalation (the row is `unknown` until a question record exists),
and it orders those rows in the same order as the Workflows pane.
The detail block follows the list pane holding the cursor, so selecting an open
issue in the middle history pane shows its detail in the bottom pane, including
its available `options` (`answer`/`assistant` for an answerable escalation, or
the decision action labels for an open decision). The top pane is the history
pane's filter: **QUESTION HISTORY** shows only the records whose issue matches
the issue of the selected row in the current list, and moving the current
selection to another issue switches the history to that issue's records,
including arbiter decisions and older escalations even for an active issue that
has no current question. The history is every question,
escalation, decision and response the storage tree records for that issue,
newest first, so the current question is the top row when it belongs to that
issue; it is read when the view opens or is refreshed (`R`), not on every
live-board refresh. An unreadable storage directory or record is shown as `unreadable`, and an
issue identity that cannot be read is `unknown`, each with its reason. The
**STATUS** column shows `OPEN` only for a live human-actionable suspension;
historical escalate/stop records are `unresolved`, or `expired` when a newer run
for that issue supersedes the run that recorded them, and neither is counted
pending.
The **ACTOR** column names the responsible party: `human` for `OPEN`, `arbiter`
for `waiting` and arbiter resolutions, and the recorded authority (`human` or
`policy`) for a resolved decision; it is blank for `unresolved`, `unknown` and
`unreadable`. The recorded owner and authorization remain in the detail pane.
While the **AI Assistant** is open
(`A`), row 9 becomes `AI ASSISTANT` and the body becomes the conversation,
options and message input. The stats rows themselves do not change.

The row-2 tally counts **pending questions** — including a question with no
response and an arbiter decision still in progress — **pending answerable
escalations**, **pending decisions**, and **resolved** records (answered
questions and answered decisions). The short form `0q  0e  0d  pending  0
resolved` is used when the right column is narrow. It is green when no pending
question, escalation or decision exists; it is yellow otherwise for the
non-alert parts. A pending escalation or decision
requires a human, so its number and label are highlighted white on red (both
counters when both are positive); `--no-color` keeps the words and drops only the
colour.

A **decision** row opens an actions panel with three writer-backed actions:
**Accept the work** (authorise the route to proceed past `route-cycle-budget`
with its approved plan and current head), **Cut a new route** (supersede the
ticket and enqueue route authoring with new instructions), and **Abandon**
(close as an authorised non-delivery outcome). The prompt collects the reason,
and for a cut the new route instructions; for abandon it first chooses the
non-delivery outcome. Oribi sends only the action, actor, reason, outcome and
instructions to Eland's `decide_queue_entry`; Eland owns authority validation,
decision records, prompt files and queue transitions.

The last row is the **control legend**, and it follows the cursor: every pane
names `↑/↓` and `PgUp/Dn page`, while `←/→ log` is named in the log
strip and the collection strip row, `f)ollow` only in the records and log
panes, and the `Tab` direction names the pane it reaches. The two non-key
legends — the no-sample mark and the selection brackets — stay wherever the
cursor is.

With the job list's cursor on a **job**, the selection details show a **progress
analysis** of that job, read from its run record. While the cursor is on the job
in the left-most pane (and before the `ROUTE GRAPH` in graphic mode `g`), a
`PROGRESS KEY` block precedes the analysis and lists,
one per line in the same order as the horizontal `PROGRESS` cells, each step's
execution count and owning-agent name — for example `1x Triage`,
`6x Planning`, `4x Plan Reviewer` — including steps that have executed `0`
times. The owning-agent name drops its `agent-` prefix and title-cases its
hyphen-separated words, keeping short acronyms such as `PR` and `RCA` upper. In
colour, each entry's count and `x` are highlighted on the same status background
used for that cell in the horizontal `PROGRESS` chart, while the step name stays
plain. A missing count in the key renders `-x`. A row without readable route
progress statuses and owning-agent names shows no key. When the
selected issue carries a title, that title is shown in bold above the
`PROGRESS ANALYSIS`
heading; a recorded description follows it when present, wrapped to the pane. The
description excerpt stops at the first five lines or the first 256 characters,
whichever comes first, and ends with an ellipsis when truncated. Nothing is
inserted when neither is recorded. No key is needed: the analysis
is read off the event loop when the cursor lands on a job and the registry is
read again, and a frame draws only the cached result — it never waits for the
read. While a read for the selected job is outstanding the column states
`Reading progress analysis…`; an analysis for another job is never shown against
the selected one. It is shown **only while the job list holds the cursor**;
moving to the records, logs or selection panes puts the selection details back,
and returning to the job list brings it back:

```
A clear issue title
Issue description, when one was recorded.

PROGRESS ANALYSIS

example-org/example-project#4117
run       20261209T225700Z-f134b4c2964e9efa
live      tool_input · idle 12s
call      shell · input · 1,766 chars · open 7s
server    api-check@c45acfd4 · pid 517002 · sleeping · cpu 12.4% now ·
          0.4% avg · io 48 KiB/s · sys 120/s
server    infra · declared, no process recorded
now       implemented-3 · working
          routed by findings.disposed.outcome equals "accepted"
tools     api-check_check_fallback_classification×8
plan      approved at plan-reviewed-3 after 2 revisions
cycle     planned×3 · plan-reviewed×3 · implemented×2 ·
          feature-reviewed×2 · disposition×2
elapsed   2h04m · 15 completed · 1 stopped
recent    01:05:06  disposition-2          completed
          01:00:40  feature-reviewed-2     completed
          00:41:27  implemented-2          completed
usage     203.0M tokens · 4,646 calls · 154 agents · $30.67*

LEASES
lease     no lease held
```

A `LEASES` block states the route's lease snapshot. When Eland has an active
ticket, a `QUEUE` block follows with its ticket, state, resources, blockers and
attempts.

It reports where the run is, not what it has been through. `live` states the
running instance's verdict, idle time, refusal and whether a wake reached it —
the journal can name a step the agent has already stopped inside. `call` states
the newest tool call: its phase, how many argument characters streamed, and how
long it has been open. A call is a broken stream only when it has no arguments
**and** the instance has been idle as long: while anything streams — reasoning,
content, another call's arguments — the stream that will feed it is still open.
A `turn` line appears only when the newest finished turn explains trouble — it
was truncated, it failed upstream, it was cancelled, or it is unrecognized — and
stays quiet otherwise: the newest
finished turn lags the one in flight, and this gateway records an ordinary
message end as `done` even when the message asked for a tool.
`server` states **every** MCP server the current step declared, read from the
route, so the list is known from the moment the step starts and never depends on
a record the launcher may not have written yet: a server with a launch record
carries its commit, pid and the statistics that show whether it is doing
anything — process state, the CPU share it has averaged, the share it is using
now, the bytes it is writing and the system calls it is making; one without says
`declared, no process recorded`; a step that declares none says `none declared`.
The rates are measured against the previous reading, so the first analysis of a
step states the average and omits them rather than inventing movement. A process
that is alive and motionless is the case they exist for: a submitted tool call
whose tool never woke looks exactly like an idle server until the movement is
stated.
`now` is the current step with the live verdict, or the journal's outcome when
nothing is running. When a step stopped, its reason follows, which
is what explains a run that has gone nowhere. A `blocked` line appears only while
the block is the open question — the current step was chosen by a blocked
verdict — and states the verdict's blockers, or its findings when it recorded
none; the summary is the last resort, because it can read like an approval. A
`loop` appears only while the same finding id **and the same failure** are in the
last two reviews: a reviewer that narrows a blocker keeps its id, and calling
that a repeat would deny the work that narrowed it. `tools` names the MCP tools
the run actually called — `none used` beside the offered servers when it called
none, and absent for a step that declared nothing, which `server` has already
said — so "the tool was missing" can be told apart from "the tool was there and
the work was blocked elsewhere". A block that has been decided, and a finding
that stopped appearing, are spent and are not shown. `recent` lists the steps the
run last took, newest first. `cycle` counts every attempt, stopped ones
included: a disposition that was refused still spent a visit.

A selected **history row** names the step it records, and the details column adds
the MCP servers that step declared (`MCP SERVERS`, or `none declared`), read from
the route that planned it — the same list the step launches. The list is read off
the event loop and cached for the selection; while it is outstanding the section
says `Reading MCP servers…`.

It states only what the record holds — nothing is inferred. **Adverse lines are
red**: a step that stopped and the reason it gives, a block and its findings, and
a finding that keeps coming back. `--no-color` drops the colour and the words
carry the meaning alone. Values wrap at word boundaries under their own heading,
so a narrow pane never splits a word.

With the job list's cursor on a job, `t` selects the **text** mode (the progress
analysis above) and `g` selects the **graphic** mode. The graphic replaces the
right column with the selected job's route graph, read from the current run's
accepted route and its `@state` history. Each node is an owning **agent role**
(`steps[<state>].agent`), not a route state, drawn as a box connected to the
others by routed lines and arrows: transitions between agents are routed through
the right-hand rails, the `[*]` start marker enters the entry state's agent, and
each terminal state points to a `[*]` terminal box. Each owning-agent box also
shows the current run's visit count as `x N.` and, when every recorded duration is
known, the current (most recent) visit's elapsed time over the cumulative wall
time of all visits to states that agent owns (for example
`🟦 agent-triage x 1. 2h 3m 12s / 2h 3m 12s`, or
`🟩 agent-disposition x 5. 1m 3s / 25m 2s`). For an actively running visit the
current time is its live elapsed time at the graph read and the total includes
the active visit's elapsed time; the graph is read off the event loop when the
cursor lands on a job, when `g` selects graphic mode, when the column width
changes, and when the registry is read again, so a frame draws the cached graph
without calling Eland. While that read is outstanding the column says
`reading route graph…`. The workflow record
supplies the active visit's start, and a missing or unparsable start or a
`@state` row without `durationMs` is reported as unavailable with its reason
rather than shown as zero. An agent with no visits in this run shows `x 0` and
no duration. The terminal sink keeps its `[*] <state>`
notation and does not carry an agent visit count; the agent that owns the
terminal state carries its closed visit. A square marks each node: 🟩
is the current agent (owning the workflow's current state) when the task is
actively running, 🟨 is the current agent when the task is not running, 🟦 an
agent the current run visited, and ⬜ an agent not visited in this run. Green is
reserved for actively running tasks; a suspended, terminal, queued or otherwise
non-running task uses yellow for its current marker. When the current state is
terminal, the current marker marks the `[*]` terminal node instead of the agent
that owns the terminal state, which is then shown as visited; the `current` line
names the route state, its owning agent, and `terminal`. The graph is laid out to
the right
column's width; at a width too narrow for boxes and rails it falls back to a
compact adjacency list. A state from an older run does not mark its agent
visited or contribute visits or wall time. An unreadable or absent accepted
route, or an unreadable `@state` history, is reported with its reason rather than
drawn as a partial graph; with unreadable history the node counts are shown as
`x ?`. The
`t`/`g` keys act only while the job list holds the cursor; moving into the right
column with `Tab` keeps the graphic so a diagram taller than the pane can be
scrolled.

Row 8 is the panes' **title bar**: black text on a cyan background, one style
across all three cells and both dividers, so no cell can come out a different
colour. Like the selection marker it is an SGR attribute, so `--no-color`
renders it as plain text; the focused pane is named in the control legend rather
than marked on the bar, because any attribute that marks it would change the
text colour the bar exists to fix. The vertical `|` dividers on the other column
rows use the same black-on-cyan style, so the pane boundaries read continuously
from the headings through the body.

The left pane's first column is the **ST code**:

| Code | Meaning |
|---|---|
| `q` | queued — arrived in Eland, no action taken |
| `r` | author routing — the authoring ticket is executing |
| `x` | executing — a route is running at a work state |
| `h` | holding — a route is running at `disposition` |
| `sq` | suspended because of question |
| `sf` | suspended because of failure |
| `sl` | suspended because awaiting lease |
| `sd` | suspended because of decision |
| `se` | suspended because of external dependency |
| `s` | suspended with no recognised reason recorded |
| `t` | terminal — the route completed; `WORKFLOW` states delivered or the non-delivery outcome |
| `pr` | pause requested — the newest Sassaby `@control` state for the running instance is `pause-requested` |
| `p` | paused — the newest Sassaby `@control` state is `pause-effective` |
| `rr` | resume requested — the newest Sassaby `@control` state is `resume-requested` |
| `?` | unknown or not actively executing — no usable workflow, queue or verdict record, or a stale running workflow whose liveness verdict is dead, stalled, suspended, failed or unmeasured |

The code is chosen in that order: `q`, suspended (`sq`/`sf`/`sl`/`sd`/`se`, or
`s` when the reason is absent), `t`, the active Sassaby `@control` state
(`pr`/`p`/`rr`), `r`, `h`, `x`, `?`. A queued authoring ticket is therefore
`q`, not `r`; a suspended disposition is `sd`, not `h`; a suspended route at
`closed` keeps its suspension code, not `t`; and a terminal route keeps `t`
even if its last instance left a control row behind. An
implementation agent is `x`: `implemented` is a work state, never a holding
state. `r`, `h` and `x` apply only while the verdict is `working` (or empty).
For a running workflow record with another non-empty verdict, an active control
state (`pr`/`p`/`rr`) is still shown unless the verdict is `dead` or `failed`;
otherwise such a verdict yields `?` in the verdict's tone instead of claiming
execution. An active control state therefore shows for `stalled`, `suspended`
and `unmeasured` as well as `working`, but not `dead` or `failed`. A control
state of `running` or an absent `@control` row leaves
the ordinary code unchanged. In the left-most Workflows pane, `p` asks Eland to
pause the selected open instance only while its `@control` state is `running`;
`r` asks Eland to resume it only while its state is `pause-effective` (paused).
Requested, resuming, absent or unreadable control states do not send a pause or
resume request; the board reports the refusal in its notice. For a suspended
route the center pane's top line states the full phrase, for example
`state     suspended because of decision`; for an active control state it states
`state     pause requested`, `state     paused` or
`state     resume requested`. A job row that requires a
human — a suspension because of decision, or a readable human escalation —
highlights the entire left-pane line white on red, the same alert style as the
Escalations/Decisions tally counters; while the job-list cursor sits on it, the
foreground and background are reversed (red on bright white) so the cursor
stays visible. An arbiter wait or other suspension does not highlight.

A suspended route shows `suspended <elapsed>`; a terminal route shows
`<state> <outcome>`. The column's pad keeps the `ST` heading clear of the
`WORKFLOW` values. A finished route leaves the board only when the operator
acknowledges it — a resume or a new run clears the mark, as does removing the
link. The Workflows pane groups its rows: every row except a terminal one is
listed first in key order, then a horizontal divider, then the terminal rows
(delivered or any authorised non-delivery outcome, such as `not-reproducible`)
in key order. Two subtotal lines sit after their groups: `TOTAL open` after the
open rows and `TOTAL closed` after the terminal rows. Each subtotal sums its
group's `TTOK`, `TOOL`,
`COST`, `AGENTS` and `WALL` in the same aligned columns as the rows (with
`AGENTS`/`WALL` present when the pane is wide enough for those columns); a
running row's wall time advances with the frame clock. A row whose usage is
unavailable contributes nothing, so the subtotal still shows the sum of the
values that are available; a subtotal with no measured usage (or no recorded
cost) shows a dash for that cell. The cursor skips the divider and both subtotal
lines.

`STEP` is the step the job's newest instance served: the liveness row's `step`,
with the supervisor's row as the fallback when the liveness row recorded none.
It is the same first field the record's `history` row shows, so the board names
the gate that is running without opening the record. A job with no step reads
`-`; a step too long for the column keeps its distinguishing tail
(`…-reviewed-12`). The gateway's own `state` and `idle` remain in the record
pane.

After `STEP` the job line carries the job's measured use, summed over **every
agent log** the leaf records — every session that has worked the issue, across
every step and every route, not only the current instance. Each agent's
completion summary supplies its counts when the leaf carries `@summary`; a new
leaf keeps its summary under `logs/<run-id>/telemetry/summary.jsonl`, so its
counts are measured from the raw journal, and that measurement is cached.
`TTOK` is total tokens: input plus output, because cached tokens are part of
input and reasoning is reported beside output, so adding either again would
count it twice. `TOOL` is the number of tool calls across those logs. `COST` is
the sum of the recorded charges, and it is followed by `*` when at least one
log's charge had to be priced from the catalog instead of reported by the
provider. When any log with measured usage has no charge at all, the total is
unknown and reads `-`, because a partial sum is not a total; a row whose logs
cannot be read shows `-` in all three rather than a zero, because an unreadable
log is not an idle one. The counts are compact (`4.9M`, `263.4K`) so a fixed
column never shifts its neighbours. When the pane is too narrow for the whole
key, the head is elided and the issue number at the tail is kept.

When the pane has room — about 273 columns and wider — two more columns follow
`COST`, before `KEY`: `AGENTS` is the number of history rows (agent instances)
the leaf lists, and `WALL` is their elapsed time summed, measuring a running
instance up to now. Both `WALL` and the selected history block's `Wall time`
advance once a second while the instance is running, without waiting for the
registry refresh; a stopped instance keeps its recorded total. The narrower
layout above omits the two columns so the key stays readable.

After `KEY`, the `PROGRESS` column shows one cell per unique agent on the
accepted route, in the canonical entry-to-terminal order followed by any
branch-only agents exactly once. Each cell prints the number of times that step
executed in the current run, right aligned in a fixed-width cell (`0` for a
future step), with the cell's background carrying the ROUTE GRAPH colour
scheme: green for the current running agent, yellow for the current agent when
not running, blue for an agent already visited in the current run (including one
reached before a regression), and white for a future step. A missing count is
shown as `-`; a row without a readable accepted route shows blanks.

The **centre column** is split horizontally: the records pane on top, the chosen
log below it. The records pane is the record line by line, with the cursor, drawn
with jq's palette: a line's label is a key (blue), every name before an `=` is a
key too, and the values are coloured by shape — strings green, numbers and
booleans in the terminal's default colour, and an absent field bright black. A
wrapped continuation is a value, never a new label, and the cursor's line drops
the palette so the inverse stays one surface; `--no-color` drops it everywhere.
The **right column** follows the centre cursor. While the records pane holds it, the
right column is a **description** of the line the cursor is on. The description
is chosen by the line's field label — its first word — and says what that field
is, not what most of this instance's values happen to be, so it cannot be read as
a second conclusion. The collection strip sits immediately above the history
section and has its own description; an indented continuation keeps the
description of the section it continues; and a label the reader does not know is
reported as having no description rather than given a plausible one. When the log pane holds the
cursor, the right column shows the selected log line **in full** — including the
part the centre had to truncate — its named fields, and, for a tool call, the
raw journal entry. `Tab` reaches the right column itself. Its cursor is the
inverse line, like the cursor in every other pane; `↑`/`↓` move it a line and
`Page Up`/`Page Down` a page, with `Home` and `End` at the ends. The column
scrolls to keep the cursor visible. A **scrollbar** appears in the last cell when
the text is taller than the body; the thumb shows where the window sits. Moving
the centre selection starts the new text with the cursor on its first line.
Three paragraphs add one instance fact each, all described below: the purpose of
a role the selected line names, why a suspended job is halted, and the measured
metrics of a selected history instance.

A line that names a role carries one more paragraph: the purpose the agents
configuration records for that role. The `role` line names it directly; each
`history` span names the agent that served the past instance. The purpose comes
from the configuration the run's planning receipt records, so it is the purpose
of the configuration the run was planned with. A run that recorded no
configuration, or a configuration that carries no `description`, shows the
field's gloss alone.

A **suspended** job carries a paragraph of its own, whichever line is selected:
`Why this job is suspended:` followed by the recorded status, the state and
agent, the elapsed time, and the suspension reason, question, finding and any
lease or dependency attributes. A suspension at a terminal state is still
suspended; terminality comes from `status` plus the terminal object, never from
the state name. The note ends by saying that a recorded decision or a new run
resumes it, and that elapsed time never closes the route.

The first column is the **execution status**, read from the version-2 workflow
record (`state`, `stateKind`, `status`); the liveness verdict is stated
separately in the gateway record (`verdict working`, `verdict stalled`, `verdict
dead`, `verdict unmeasured`). A leaf whose writer recorded no workflow says `not
recorded`. A suspended record names its `reason` and `since`; a lease wait names
`lease.pending`, `lease.heldBy`, `lease.expiresAt` and `lease.retryCount`; a
dependency wait names `dependency.dependsOn` and `dependency.wakeWhen` and is
displayed as `parked on <dependsOn>`; a terminal record names `outcome`,
`delivered`, and, for an authorised non-delivery, `authorizedBy`, `reason` and
`decidedAt`. A field the writer did not record is printed as `not recorded`,
never inferred.

The band is fixed so that moving the selection can never move the resource
graphs. The terminal must be at least **143 columns by 14 rows**; a narrower
screen renders `Unable to render with screen width < 143 characters`, a shorter
one renders `oribi TUI requires at least 14 rows (current N)`, and the board
returns as soon as the terminal is large enough again.

Every chart states its scale in its label, and is drawn on that fixed scale so a
column's height means a value rather than a position in whatever the window
happens to contain: processes against 1000, load against the logical CPU count,
the Disk queue-depth bar against 64 average requests in flight, and the byte
rate against 0–4000 KB/s. A busier interval clips at the top instead of
rescaling its neighbours. Each pane's label column is exactly as wide as that pane's longest label
(narrowed only if the pane cannot spare the room for a readable bar), so every
bar graph in the pane starts as far left as the label text allows and all share
one pair of bracket edges. All gauges also share the same value-column width, so
the 80% and 90% scale marks fall on the same cells across rows; the Disk gauge
states its `/64` ceiling in the label for the same reason.

The **Disk** gauge and history report the busiest whole disk's **average I/O
queue depth** — weighted busy milliseconds (field 11) divided by elapsed
milliseconds, the mean number of requests in flight — not disk busy time and not
filesystem space. Unweighted busy time (`io_ticks`, field 10) sits at 100% on
fast devices whenever one request stays outstanding, so it hides how much the
queue is actually building. The gauge draws a bar graph against the fixed
64-request ceiling, clipping a deeper queue at the top while still printing its
actual value; the history is drawn relative to the greatest value in the
visible window and its label states the current average.

The byte band is labelled **Net**, not TCP: `/proc/net/dev` counts every byte on
the interface, so it is a link total — UDP, ICMP and non-IP frames included — and
naming a protocol would claim more than the source says. It is the **machine
total**: receive plus transmit bytes summed across every interface including
loopback, sampled every ten seconds and converted to
KB/s (1000 bytes per KB) over the elapsed interval. The first sample only sets a
baseline, and a counter that moved backwards — an interface reset — records no
rate rather than a negative one.

Host metrics are **whole local host** metrics, and they stay live when the
registry is stale or unreadable — an unreadable registry marks the view `STALE`;
the next successful read restores the rows. Each
history character is one five-second interval; `·` means no sample for that
interval, never zero. All percentage gauges — CPU, memory, swap and each
configured filesystem — share the 80% and 90% thresholds for colour and draw
both as `|` scale marks; they are scale references, not alerts, and they survive
`--no-color`. A gauge with no value reads `Unavailable`, never `0%`.

The **CPU** gauge is the share of CPU time the host spent busy, from the
aggregate `cpu` line of `/proc/stat` over the two-second host interval: `100%`
means every logical CPU was busy for the whole interval. The **Load** line is
the kernel's one-, five- and fifteen-minute load average, and its chart's full
height is the logical CPU count, so the top of that chart is one
runnable-or-blocked task per CPU. They answer different questions: the load
average also counts tasks blocked in uninterruptible I/O and is an average over
minutes, so a host can show a high load while the CPU gauge shows little busy
time, and a burst that has just ended keeps the load elevated for a while. Two
CPU readings closer together than 100 ms cannot measure an interval; the gauge
keeps its previous value until a real interval has passed.

| Key | Action |
|---|---|
| `↑`/`↓` or `k`/`j` | move the job-list selection, the records' cursor, the log's line cursor, or the selection details cursor |
| `Page Up`/`Page Down` | move one page in the records, log and selection panes; move ten rows in the job list |
| `Home` / `End` | the first or last job-list row, or the start or end of the pane |
| `←` / `→` | on the `logs` strip or in the log pane, choose the collection; on a history row, walk its MCP-server nodes |
| `f` | start or stop **follow** in the records or log pane, offered only at the newest entry — or on a history log's identity banner, which then takes that entry: while the cursor is on it a new line carries it along |
| `Tab` / `Shift-Tab` | move the cursor between the tab layer, the job list, the records, the log and the selection details on Workflows, between the tab layer, the current list, the history list and the detail pane on Escalations, between the tab layer and the two panes on Leases, between the tab layer and the two panes on Dependencies, between the tab layer and the four panes on Jobs, between the tab layer and the three panes on Agents, or between the tab layer and the single pane on System, forward or back |
| `←` / `→` | on the tab layer, switch between Workflows, Escalations, Leases, Dependencies, Jobs, Queue, Agents and System; in Escalations, switch between the current list and the history list; in Leases, switch between the lease list and the issue list; in Dependencies, switch between the dependency list and the parked issues pane; in Jobs, switch between the job table, executions, stdout and stderr |
| `Ctrl-W` / `Ctrl-E` / `Ctrl-L` / `Ctrl-D` / `Ctrl-J` / `Ctrl-Q` / `Ctrl-A` / `Ctrl-S` | switch the top-level screen to **Workflows** / **Escalations** / **Leases** / **Dependencies** / **Jobs** / **Queue** / **Agents** / **System** from any non-modal pane |
| `Esc` | close the Leases, Dependencies, Jobs, Queue, Agents or System view and return to Workflows |
| `t` / `g` | in the job list, show the selected job's **text** (progress analysis) or **graphic** (owning-agent route diagram) in the right column |
| `p` | on an open job line in the Workflows job list whose newest Sassaby `@control` state is `running`, ask Eland to pause the instance; unavailable for `pause-effective`, `pause-requested`, `resume-requested` and absent `@control` rows |
| `r` | on an open job line whose newest Sassaby `@control` state is `pause-effective` (paused), ask Eland to resume the instance; on the job list's completed job line, ask to remove its terminal index link (`_succeeded` or `_closed`) (y/n). The two states are mutually exclusive; lowercase `r` no longer refreshes |
| `R` | re-read the registry now, including from a succeeded job line |
| `a` | on a job line suspended on a human escalation, open the one-line answer prompt; `Enter` submits it to Eland and `Esc` cancels |
| `Enter` | on a job line in the Workflows job list, open the Escalations view at that issue: select its line in the current list, select the first open row in its history list, and put the cursor on the detail pane's `options` line |
| `e` | open the **questions** view: the live rows' escalations, questions and decisions above the full question history and detail pane; `Tab`/`Shift-Tab` move the cursor across the tab layer, current list, history list and detail, `←`/`→` switch between the current list and the history, `↑`/`↓` move the focused pane, `Enter` selects the issue or opens decision actions, `o` opens decision actions, `a` answers an open escalation, `A` starts the AI Assistant for an open escalation, and `Esc` closes the view |
| `A` | in the questions list, start or reopen the AI Assistant for the selected open escalation |
| `o` | on a selected decision row, open the decision actions panel: Accept the work, Cut a new route, Abandon |
| `y` / `n` | confirm or cancel the removal prompt |
| `q` | quit |

Navigation never waits for Eland. The periodic refresh runs on its own goroutine,
and every selection read — record, log, history metrics, journal, progress
analysis, route graph and MCP servers — runs off the event loop through a
per-resource coalescer: a cursor move restarts a short debounce, cancels the
superseded in-flight read, and asks only for the row the cursor settles on, so
holding an arrow key does not queue one request per crossed row. Results carry
the generation of their request and a superseded result is discarded without
being applied. The pane is never cleared for a read: whatever is on screen stays
until the new record lands, because a pane that empties for several seconds is
more distracting than text a moment old. While a read is outstanding the heading
marks it `· reading…`, and when the text still belongs to another job the heading
names that job too
(`SELECTED DETAILS · blesbok-00000002 · reading…`) rather than attributing it to the
wrong one. Reads are cached per selection: returning to a job read within the
last five seconds paints its own record and derived data immediately with no
Eland request at all; a stale cache entry paints at once and refreshes behind the
cursor. Only a pane that has never held anything says `reading…`, which is
startup.

Exactly one pane shows the cursor — the inverse line — and it is the one with
focus. `Tab` moves it rather than adding a second, so the highlight always marks
what the arrow keys will act on.

The cursor **stays on the line it is on** when a read brings new lines. It is held
by the line's content, not by its index, so a job that appears above the selection
or a row that lands at the top of a log does not carry the cursor off to a
different line. Two panes can **follow** instead: in the records or the log pane,
`f` starts follow, and a new line then carries the cursor with it. The key is
offered **only on the newest entry** — the legend names `f)ollow` there and
nowhere else — because a mode that keeps the cursor where new lines arrive has
nothing to do anywhere else, and a key that would do nothing is not offered. In a
record's **history** the newest entry is the first row under its heading, because
the history is written newest first; everywhere else it is the record's last line.
A **history log** is the one place the newest line is not at the top of the pane:
its first rows are the instance's identity banner — `=== instance … ===` and the
step, agent, run, start and telemetry rows — which is written last precisely so it
reads first, above the newest activity. The key is offered on that banner too, and
takes the newest activity line when it is pressed there. Moving the cursor off the
newest line stops follow, so a reader who scrolls back is never dragged forward
again. A following pane's cursor is drawn **black on bright
yellow** rather than black on white, and the legend reads `f)ollow=on`, so a pane
that will move on its own is never mistaken for one that will stay where it is.

`--interval` sets the refresh interval (default 5s; a zero or negative interval
falls back to the internal 15s default; host metrics update every two seconds).
The header shows Eland's `readAt` time and changes to
`STALE read ...` when a refresh fails, preserving the last successful read time
rather than presenting old rows as current. `--no-color` disables colour for the
interactive TUI and `--print-frame` while keeping the selection marker; `NO_COLOR`
is honored by the interactive TUI only. `--print-frame` requires `--mode=tui`
(and is silently ignored in console mode); `--mode=tui --json` is an error.
`--eland` names the MCP endpoint the answer prompt submits to and defaults to
`http://127.0.0.1:18090/mcp`; a non-loopback URL is refused.
`A` is offered for an open, answerable escalation; Eland owns the assistant
session, its availability and its configuration, and shows any refusal in the
assistant view.

A job line suspended on a human escalation names the correlation, owner,
question, finding and record path in the selection details, and the control
legend offers `a)nswer`. The prompt is one line: typing is plain text, `Enter`
submits the answer through Eland's `answer_queue_entry`, and `Esc` cancels. A
failed submission keeps the prompt and its text so the operator can correct it;
the refusal is shown in the legend. The board itself never writes the decision
file or the queue.

The selected job's record also names each independent arbiter decision recorded
under its step: question ID, role, decision, answer and artifacts or reason and
owner, and the record path. A directory with no decision is stated as in
progress. The arbiter never writes the board; Oribi only reads its record.

The pause/resume control state comes only from the leaf's Sassaby `@control`
collection, newest row for the current instance. The flat
`control-events.jsonl` audit file is never used as a status source. Unreadable
`@control` rows are reported on the record's `control   refused:` line without
replacing the ordinary state phrase.

## The job line

Each live instance is **one line**: its ST letter, the writer-recorded
execution status, its idle time, the step it is serving, the measured use summed
over every agent log, and the key. Nothing hangs under it, and no key expands it.

```
x  [implemented     5s      implemented-1      -     -        - …-00000002]
x   implemented     20m0s   feature-reviewed-3 -     -        - …-00000003
sq  suspended 28h   1h0m0s  fixing-6           -     -        - …-00000011
t   closed superseded 1h0m0s closed-2          -     -        - …-00000012
```

The fixed column fits the status and the first unit of a suspension's age; the
record pane states the full `suspended <elapsed>`, the holding state and the
reason. An outcome too long for the column is elided there; the record pane
states it in full.

The three producers — Hartebeest (the route), Klipspringer (the session and its
processes) and Blesbok (the gateway) — are **records of the selected job**, not
rows. Selecting the job line shows all of them in the centre pane, gateway status
first so the state the operator acts on is not pushed off by the history.

Every producer's fact is therefore still on screen: the gateway's **verdict, state
and idle time** lead the pane, and the **issue** the job serves and the **role and
step** its session serves follow — after the route state and lease, before the
process table and the run's instance history. The pane's title bar says
`SELECTED DETAILS` because it is the whole record, not one producer's slice of it.

With a job selected, the pane reads:

```
SELECTED DETAILS
state     executing
state     tool_input · idle 5s
session   ready liveKey=blesbok-00000002
model     vercel/anthropic/claude-sonnet-4.5 effort=high
tools     shell phase=end callId=call-1 inputCharsSoFar=0
turn      final-answer — terminal{kind:done, source:gateway}
summary   turns=2 modelCalls=2 toolCalls=1 longestTurnMs=900 longestGapMs=1400
tried     nothing — the collection exists and holds no help attempt
issue     ayode-institute/blesbok#2
leaf      blesbok/00/00/00/02/blesbok-00000002
route     run=20261208T140634Z-1fe0b951f41a031e triaged → fixing · completed · seq=3
role      reviewer
step      implemented-1
instance  000315s703402Z-251317-reviewer
pid       251450 alive=true rss=304.4MiB cpu=115.320s openFiles=24
journal   seq=16902 age=0s
opencode  ses_dbbb00357ffe…
logs      [@attempts]  @interventions  @session  [@state]
history   2 instance(s), newest first
          pull-request-2  deliverer  stopped shutdown  wall=10m0s  mcp  api-check
          implemented-1   reviewer   running
```

The process line is the supervisor's own sample, in the units a reader can use:
`rss` is resident memory, `cpu` is elapsed CPU time — the row's `cpuTicks` at
USER_HZ, so 11532 ticks read as `115.320s` — and `openFiles` is a descriptor
count. `rss` and `cpu` show `-` when the row omitted them; `alive` and
`openFiles` print their decoded `false`/`0`.

Every producer's record states what that producer recorded, after the job's
gateway status, and nothing more:

| Producer | Source | Shows |
|---|---|---|
| Hartebeest | `@state`, `state/workflow.json`, `state/lease.json`, the leaf's identity | the issue the job serves, its execution status with any suspension or terminal completion, the current route state and result, and the lease the route holds or is waiting for |
| Klipspringer | `state/supervision.json`, `state/liveness.json` (legacy: `@supervision`, `@liveness`) | the role and step, the process table — the one record a wedged agent cannot write for itself — the OpenCode session the gateway is speaking to, and the run's instance history |
| Blesbok | `state/liveness.json`, `@session`, and on a legacy leaf `@provider`, `@tools` | state, verdict and idleness, then the model, the counters and the last turn |

Eland's `_index/@pendingLeases` row is shown in the record when the issue has an
active ticket: `queue ticket <n> <status>` with the suspension or terminal
attributes and its blockers. The analysis and `show` add the required resources,
pending-lease keys and attempt count. A missing collection is not an empty queue;
a row that cannot be decoded is
refused with its reason.

The session record carries the job's **history**, not only its present. A leaf is
per issue, so every instance that ever worked it appended its own `ready` row, and
a `stop` row when it ended; the list is newest first and marks the current
instance as running, with the wall it has accumulated so far in the same column
as the stopped visits' wall — the record is read again every second while the
selected job is live, so the figure advances on screen. An instance with no stop
row that is not the current one ended without recording an ending, and is
reported that way rather than as stopped — that is what a killed process looks
like. Every instance is listed, in aligned step, agent and outcome columns; the
instance id is not repeated in the row, because the log pane's title names it
when the row is selected. The record pane scrolls the whole list rather than
truncating it, and a scrollbar appears at its right edge when the list overflows.

Each history row names the **MCP servers** its step was meant to have: the route's
declaration for that step, then any server the step launched that the route does
not name. The names trail the row, so a reader looking for the step that ran a
tool reads it there.

Each history row also carries nodes, and the **left and right arrows** walk them
while the cursor is on the row: the row itself is the instance, and each server
named on it is a node. Choosing the instance switches the log pane to
`history/<instance>.log` — its identity banner, tool calls, turn summaries and
the step's launch log, filtered from the run telemetry by that instance id.
Choosing a server points the pane at `mcp/<instance>/<server>`, which states what
the step declared and launched — commit, pid — the statistics that show whether
the process is doing anything now, and the server's own **output**: Klipspringer
captures every process of the step, and the rows named for the server are its
log. The cover is above it; the tail is what the node is for.

The selection is in the history list, not in the strip: the strip stays the
leaf's collections. The chosen node is marked in place, the way the strip marks a
chosen collection — `[feature-reviewed-2]` on the step for the instance node, or
`[api-check]` on the server the arrows walked to — and the description column
repeats it under `MCP SERVERS` and names the keys. Neither name is a collection
of the leaf; they belong to the row, and another leaf's node is never carried
over. A legacy
instance whose ready row records no storage has no log to read.

A tool log row states its `phase`, its `status` and `inputChars` while input
streams. The details column adds `status`, `durationMs`, `outputBytes`, `exit`
and `truncated` when the row records them. The tool's **arguments** are
not in `tools.jsonl`; they live in the run's raw capture journal. Tab to the log
pane and the details column reads that journal entry for the selected call: the
tool, its status, the permission decisions, the input (the patch text, the shell
command, the path) and the result. A JSON document passed as a string — a
review verdict written as `content: "{\"…\"}"`, for example — is detected and
laid out as JSON rather than left escaped on one line. JSON in the details
column is coloured with the same palette as the log pane: names blue, string
values green, `null` bright black, numbers and booleans in the terminal's
default colour. A call whose input was still streaming when the run ended shows
the partial input the session stream recorded instead.

An `archivist` row is the exception: the archivist writes a **report**, not
a tool log, and may archive the issue more than once. Its row selects
`history/<instance>.md`, the step evidence that instance's own `@state` row
names — the same artifact every other agent produces — and the pane draws it
**top-to-bottom** with the cursor at the top. A leaf written before `@state`
carried evidence falls back to the instance's banner-delimited section of the
append-only `state/archivist.md`. The whole issue archive is never a strip entry.

Selection is marked with **brackets in bright white**: the selected job line
keeps its brackets when the cursor moves to another pane, the chosen log in the
`logs` strip is bracketed while it is shown, and a selected agent-history row is
bracketed in its indent and its pad so its step/agent/status columns do not
shift. A row that wraps is selected as the **logical line** it came from: the
opening bracket is on the first row's indent, the closing bracket on the last
row's pad, and every row of the line carries the cursor, so no part of the
selected line is left unmarked. The cursor **steps by line, not by row**: a
single Down leaves a three-row line for the next line's first row, and scrolling
brings the whole line into the window (or its first row, when the line is taller
than the pane). The cursor is **black on a white background**; it is not the
selection.
Tabbing into the records pane lands on a real collection — the first one when
the selected history row had chosen a `history/<instance>` log, which is not a
strip entry.

The selected history row also adds the instance's **measured metrics** to the
details column: start, end and wall time, cost, input, cached, output and reasoning
tokens, cache rate (cached / input) and tool calls. Tokens are summed from the
measured provider attempts in the gateway journal; cost uses the provider's
published per-token price for those attempts when the gateway did not record
the provider's own `usage.cost`; a total that includes any such estimate is
marked `* estimated`, while a fully provider-recorded total is unmarked. A cost
that cannot be determined is `—`, never an invented zero. A stopped instance's end is its
stop row; a running one says `running`.

**Hartebeest writes `@state`**, so the record carries the current route state
and the result of the visit. A legacy leaf has no `@state`; the record then
carries only the issue the job serves. Hartebeest's run id —
`<date>T<time>Z-<16 hex>` — is carried by every `@state` row as `run`, so the
history names the run that produced it. The record also counts the current run's
non-approving feature-review rounds as `cycle` with the newest decision; two
rounds are shown while the run is still developing, so a review loop is visible
before the visit bound stops it.

**Two kinds of identifier are in play, and only one of them is an address.** The
registry is issue-addressed — `<root>/<project>/<dd>/<dd>/<dd>/<dd>/<project>-<8d>/`
— so a leaf is found from an issue and never from a host or a date. Klipspringer's
raw evidence tree is not addressed that way and never was: it lives at
`<state-root>/raw/<host>/<date>/<time>-<pid>-<role>/`, in its own store, which the
registry contract does not govern. `@supervision.run` is printed in the details
pane as `evidence`; the ready row's `storage.runDir` is carried in `show --json`
and used to resolve telemetry, but is not printed in the details pane.

The job list reads each live leaf's current state and its measured use; the
selected job's full record — the tool, turn and summary detail — is read only for
the selection. Reading every leaf for the rows nobody is looking at is the cost
this view avoids.

Finding a job's last turn means walking back through `@provider` from the newest
row, because a mid-turn instance writes deltas after its last `finish` — up to 64
rows on a mount. That answer is cached per job and keyed by the collection's
record count: the count is appended to on every write, so an unchanged count is
proof the cached turn is still current, and moving the cursor back to a job costs
one cheap read instead of repeating the walk. Everything above is a summary
built from the reads the list already needs.

**The log pane.** The lower half of the centre column shows one collection of the
selected job's leaf (see the layout above).

Which collection is chosen **explicitly**, not inferred from the selected line.
The collection strip, in the record column immediately above the history
section, is the log selector: the leaf's
collections with the current one marked. `Tab` to that pane and the cursor lands
on the strip, where `←`/`→` choose among the names; `↑`/`↓` move between the
strip and the record's own lines. With the strip selected, the description
column explains the strip rather than a field.

```
logs      @interventions  @session  [@state]  local/liveness.json  local/supervision.json
issue     ayode-institute/blesbok#2
leaf      blesbok/00/00/00/02/blesbok-00000002
...
── logs · @state ──────────────────────────────────────────────────────────────
03:18:45 state feature-reviewed→fixing completed run=… seq=7 decision=request_changes
02:57:05 state implemented-1→feature-reviewed completed seq=6
```

The heading names the pane and the collection it is showing, in the same
black-on-cyan band as every other pane heading, so the centre reads as two
panes rather than one long list.

When the storage root resolves, the strip also lists `local/liveness.json` and
`local/supervision.json`: the current snapshots are part of the leaf's record
even though they live outside the registry. They render through the same field
formatter as the legacy collections, so the two cannot state different units.

The archivist's report is **not** a collection in the strip. It is reached from
the archivist's history row, one record per instance, read from the step evidence
the leaf's `@state` row names, so a suspended, stopped or closed job carries the record
of why it stopped without a single `local/archivist.md` claiming to be the whole
issue's archive.

**The choice is a name, not a position.** Picking `@state` and then moving
through the job list keeps showing `@state`, job after job, as long as that leaf
publishes it; only a leaf that does not falls back, and only to a collection it
does have. The log therefore does not follow the selection: moving to another
job keeps the chosen collection as long as that leaf publishes it.

Rows are shown **newest first**, like a history. The pane has its own **line
cursor**: `Tab` into it and the selected line is inverse, `↑`/`↓` move it one line at
a time — down toward older entries, up toward newer ones — and the window scrolls to
keep it in view. It starts on the newest line whenever the job or the collection
changes.

Fields sit in **columns**: a name begins at a fixed column and its value ends at
one, so a run of samples reads down the pane instead of across every line.

```
03:38:50 liveness thinking verdict=working idleMs= 585 progress=374
03:38:40 liveness thinking verdict=working idleMs= 545 progress=369
03:38:30 liveness thinking verdict=working idleMs= 119 progress=365
```

Columns are measured over the whole read, as one table: every key that appears in
any row gets a column, and a row that does not carry it leaves the column blank
rather than shifting the keys after it. The same key therefore starts at the same
cell on every line, including a `@state` history whose rows carry different fields.
A value column is capped at 20 columns: a long reason is free text, and letting it
set the width would push every shorter reason off the pane.

Each line carries **jq's palette**, the one a reader of `jq -C` already
knows: the collection and every field name in bold blue, string values in green,
numbers and booleans in the terminal's default colour, and the pane's `-` marker in
the bright black jq gives `null`. A row the reader could not decode is shown in
yellow — a message about the row, not a value it recorded.

The line under the cursor is the exception: it is **plain inverse across its whole
width**, with no palette inside it. Colours within an inverse line break the
highlight into ragged patches and make the cursor hard to follow; one surface reads
as a selection.

The chosen collection carries the inverse of the cursor while the strip
has it, and the brackets mark it whether or not it does. The list is the leaf's own
— `@attempts`, `@interventions`, `@pointer`, `@session`, `@state`, and the legacy
`@liveness`, `@provider`, `@summary`, `@supervision`, `@tools`, whichever the
writers produced, followed by `local/liveness.json` and `local/supervision.json`
when the local state directory resolves and the file exists. A collection with no rows says
`(no rows)`, which is distinct from a read still in flight.

Units are the details pane's, so the two cannot disagree: memory in MiB, CPU as
elapsed seconds. `@interventions` is read in either spelling the writers use — the
contract's `kind` rows and the supervisor's `action` rows — rather than reporting
one vocabulary as unreadable, and a `@pointer` is printed as the address it is.

The record pane states the producers' records in the order gateway, route,
session; the console prints one table row per instance plus its refusal, queue
and workflow summaries.

What the view reads is deliberately narrow. The job list needs one current-state
read and one measured-use read per live instance — the local
`state/liveness.json`, `state/supervision.json` and `state/workflow.json`, or the
legacy collections when those files are absent, plus the usage totals the row
shows; the details pane is filled for the **selected** instance only, on
startup and whenever the selection moves. Its tool, turn and summary detail comes
from the run's local telemetry (`logs/<run-id>/telemetry/*.jsonl`), with the
legacy collections as the fallback. Filling every leaf's full record for the rows
nobody is looking at cost 1.4 seconds to open a 300-instance registry, and a
details pane shows one record. On a legacy leaf, the last `finish` row is found
by walking back at most 64 rows with the store's index selectors where the mount
serves them, rather than decoding a whole `@provider` collection — on a run of a
few hours that collection is the largest thing in the leaf. The first host sample does not hold
up the first frame: `lsblk` runs on its own goroutine, and a second CPU reading
200 ms later stops the gauge reporting `warming up`.

To review the layout without a terminal — in a test, a review, a CI check — use
`--print-frame`, which renders one frame at 160×30 and exits:

```sh
oribi live --mode=tui --print-frame --no-color --eland http://127.0.0.1:18090/mcp
```

## The liveness decision

Eland owns this calculation and returns its result in `check_issue` (used by
`oribi check`) and `get_live_view` (rendered by `oribi live`); Oribi computes no
verdict from local files. The rules below describe the writer contract Eland
evaluates: read `state/liveness.json` and `state/supervision.json` for the leaf;
if a file is absent, read the legacy `@liveness`/`@supervision` collection for
that half; if both are absent, the instance was not measured. The local snapshot
is the writer's current record and wins over a legacy row when both exist.

| Reading | Action |
|---|---|
| `verdict:"working"` | **Do not refuse.** Elapsed time is irrelevant; only idleness is. |
| `verdict:"stalled"` | Refuse. The message must carry `idleMs`, `lastProgressAt`, every `sinceStart` counter it prints (`reasoning`, `content`, `toolArgs`, `endedToolCalls`, `turns`), and what was done to help. |
| `verdict:"dead"` | Fail immediately, regardless of `idleMs`, naming the record that said so. |
| `"working"` but `supervision.alive:false` | Treat as **dead** — the supervisor wins. |
| no liveness record, no supervision record | **Unmeasured.** A missing record is not a death, and the reader does not fall back to guessing. Exit code `5`. |
| `state/lease.json` says `lease-pending` | **Lease pending.** This is a route status, not a liveness verdict: the writer recorded that acquisition is blocked by another holder. Report the pending key and holder; do not coerce the liveness verdict to `working`, `stalled`, `dead` or `suspended`. The workflow record beside it is `status: suspended` with `suspension.reason: lease`; the lease wait is a suspension reason, not a separate workflow status or a second liveness verdict. |
| no liveness record, `supervision.alive:true` | **Unmeasured.** The instance is not dead, and nothing recorded whether it is working. Exit code `5`. |
| no liveness record, `supervision.alive:false` | Treat as **dead** — the supervisor wins. |

The decision is the writer's, not the reader's. Oribi contains no threshold, no
timer and no heuristic: every question it could be tempted to answer by
inference is answered by Eland from the writer's own `verdict` field.

The progress rule behind that field, for reference:

```
P = reasoningChars + contentChars + toolArgChars + endedToolCalls + completedTurns
```

`P` is monotone and `progressSeq` increments on every change. Counted: model
reasoning, model answer tokens, model tool-call argument tokens, a tool call
that finished, a turn that finished. **Never counted**: keep-alive frames,
`[DONE]`, usage-only frames, repeated identical deltas, transport heartbeats,
process liveness, tool execution output, message-object size, the number of tool
parts, a tool call that has merely started.

An unrecognized verdict is refused rather than coerced. A reader that guesses at
a new value reports a fiction.

## What was done to help

Eland computes the intervention/help summary delivered in `get_live_view` and
`list_interventions`; Oribi renders those rows without reading leaf collections
or local files. The contract below is the writer/Eland vocabulary.

A step can be corrected while it runs: a nudge from the harness when it stops
checkpointing, a steer from an operator, an interrupt. All three are
**interventions**, and all three are recorded — **including the ones that
failed**.

That is not bookkeeping. A stalled step that was never helped and a stalled step
that was helped and did not respond are different situations, and only the
intervention record tells them apart: *silence about a failed intervention is how
a stalled step gets mistaken for a stubborn one.*

`@interventions` records both vocabularies the writers use:

| row | fields | meaning |
|---|---|---|
| contract attempt | `kind` = `nudge` \| `steer` \| `interrupt`; `source` = `harness` \| `operator`; `delivery` = `steer` \| `queue`; `outcome` = `delivered` \| `refused` \| `undelivered`; `reason` required unless delivered; `inboxID`, `text`, `textDigest` | an attempt to help the running step |
| Eland help action | `action` = `wake-issued` \| `wake-refused`; `source`, `reason` | a wake attempt: issued reached the session, refused did not |
| Eland lifecycle action | `action` = `start-issued`, `stop-issued`, `adopted`, `unobservable`, ... | what Eland did to the session; displayed, but **not** a nudge/steer help attempt |

Oribi reads the union rather than refusing a row that chose the other
vocabulary. Only the help rows — contract nudges/steers/interrupts and Eland
wakes — take part in the liveness decision. A lifecycle action is shown in
`show`, `interventions` and the log strip, but it never becomes "the newest
attempt" and never turns a silence into a refused or delivered help.

**An absent collection is not an empty one.** Until a producer writes
`@interventions`, a refused steer is recorded elsewhere: Klipspringer emits
`steer.issued` and `steer.refused` into its own run's `@events`, keyed by that
run's path and carrying no field that names the leaf. Oribi does not join them —
the row holds no correlation key, and inventing one would be a guess dressed as a
fact. So a leaf with no collection reports **`not recorded`**, which is true,
instead of **`nothing tried`**, which would be the false negative the collection
exists to prevent.

Oribi reads the newest **help** row before it reports idleness, and what it says
depends on the answer:

| newest help row | the refusal is about |
|---|---|
| contract `outcome:"delivered"`, or `wake-issued` | the **agent** — it was helped and did not respond |
| contract `outcome:"refused"`/`"undelivered"`, or `wake-refused` | the **attempt** — the step was never helped, and the reason is quoted |
| no help row, collection exists (empty or lifecycle rows only) | the **agent** — nothing tried to help |
| no `@interventions` collection at all | **unknown** — the leaf records nothing about interventions, and an absent record is not evidence that nothing was attempted |

```
refused: agent declared stalled — idle 20m0s since 00:00:00Z
 (reasoning 2048, content 0, toolArgs 0, endedToolCalls 1, turns 1)
 tried: nudge (harness) at 00:00:00Z — refused: no live instance — the step was
 never helped, so the refusal is about the attempt
```

Two rules this reader enforces rather than repeats:

- **An intervention never counts as progress.** It is a fact about the run, not
  about the work: landing one does not renew the idle window and does not move
  `progressSeq`. What renews the window is the agent's *response* to it. Oribi
  therefore still reports `stalled` after a delivered nudge or wake — with a
  different refusal, not a different verdict.
- **A contract refusal must say why.** A `nudge`/`steer`/`interrupt` row whose
  outcome is not `delivered` and whose reason is empty is refused at decode and
  reported by `verify` against its leaf, because a reasonless failure leaves the
  next reader unable to decide whether to retry or to stop retrying. Other
  writers' action rows are displayed as recorded and are not judged by that
  contract rule.

`live` reads `@interventions` only for an instance whose verdict is not
`working`. A working verdict never depends on the record, so the fleet view stays
at one read per live leaf; a stalled or dead verdict cannot be stated honestly
without it.

## What a turn ended as

Eland classifies each turn and returns the classification in `get_issue_view`
and `get_live_view`; Oribi renders the returned `turn` field and does not decode
`@provider` or `provider.jsonl` itself. The vocabulary below describes what the
writers record.

Classify the **terminal frame**, never the summary label. A client that
disconnects after receiving an upstream error frame produces a cancellation on
our side; an attribution rule that checks the client first files the turn as our
cancellation — the wrong conclusion, drawn confidently. Measured 2026-12-05, all
three summary fields were misleading:

```
upstream frame   20:32:35.038  finish_reason:"error"  id:"gen-1796501261-…"  provider:"Cohere"
attempt summary  failure:"partial_stream"  error.kind:"parent_canceled"  terminal:"none"
```

So `@provider` finish rows carry `terminal:{kind,source,frameId,provider,model}`,
and oribi classifies from it. On a new leaf the same rows are read from
`logs/<run-id>/telemetry/provider.jsonl`; the legacy `@provider` collection is
the fallback. The rule is unchanged, and the reader does not invent a turn from
a journal it did not parse.

> A new leaf keeps provider telemetry under the storage tree, not in Sassaby, so
> this classification is read from the run's local `provider.jsonl`. The last
> **finish** row is used, never the newest delta.

| Terminal | Outcome |
|---|---|
| `{kind:"stop"}` or `{kind:"done"}` | **final answer** |
| `{kind:"tool_calls"}` or `{kind:"tool_use"}` | **turn boundary** — the work continues |
| `{kind:"length"}`, `{kind:"truncated"}` or `{kind:"response_limit"}` | **truncated** |
| `{kind:"error", source:"upstream"}` | **provider failure** — not a stall, not our failure; waiting cannot fix it. Reports `frameId`, `provider`, `model`. |
| `{kind:"error"}` with another source | **unrecognized** |
| `{kind:"none"}` | **caller cancellation** — never a provider failure. |
| otherwise | the `outcome`/`finishReason` pair, or `unrecognized`. |

Two traps this reader handles explicitly:

- **`@provider._last` is not necessarily a finish row.** Mid-turn it is the
  newest delta, whose `chars` is an integer rather than a class triple. Oribi
  walks to the last *finish* row and refuses to read delta chars as a triple.
- **`@tools._count` is never a liveness signal.** An `input` phase with
  `inputCharsSoFar` growing is work, not idleness.

## Two contract errata

Oribi was written against the registry contract, and found two places where the
contract as written cannot be implemented as written. Both are reported here
rather than silently worked around.

**1. `@liveness._last.verdict` is `EINVAL`.** The store's dot helpers are
*terminal*: `@table._last` yields the last data-record **position**, and the
store refuses a field composed onto it. The composable form is the bracket form.

```sh
cat "$ROOT/$LEAF/@liveness._last.verdict"    # EINVAL
cat "$ROOT/$LEAF/@liveness[_last].verdict"   # the last row's verdict
```

This affects every dot-form read in the contract, including the newest addition:
§5.5's instruction to "read `<leaf>/@interventions._last`" asks for a *position*,
not for the newest attempt, and §6's query block uses the same form throughout.
The correct reads are `@interventions[_last]` for the row and
`@interventions[_last].outcome` for its field.

Oribi uses the bracket form everywhere. Any producer test written against the
dot form will fail at the mount, and the failure will look like a missing row
rather than a malformed path.

**2. The leaf path drops the owner, so two owners collide.** The declared
geometry is `<project>/…/<project>-<8 digits>`, where `project` is the
repository name only, so `alice/api#1` and `bob/api#1` address the same leaf. The
owner survives in every row's `issue` field, which makes the collision visible
after the fact but not preventable at the address. Oribi implements the geometry
as declared; a fix belongs in the contract, because a leaf name must never
change.

## Rules this reader keeps

1. **Read-only, with narrow exceptions.** Oribi never writes to a leaf, never
   repairs a stale `_live` link and never replays a journal. Link repair belongs
   to the next launch on that issue. Its only registry mutation is the
   operator-confirmed removal of one terminal index link (`_succeeded` or
   `_closed`; `r` in the TUI), requested through Eland's `remove_terminal_link`.
   Its mutation requests are all loopback MCP calls to Eland — `answer_queue_entry`
   (`oribi answer` and TUI `a`), `decide_queue_entry` (TUI decision actions),
   `pause_instances`/`resume_instances` (TUI `p`/`r`), the `assistant_*` tools,
   and `remove_terminal_link`; Eland owns the decision, session, queue transition
   and instance control state. Oribi writes no local reader state and keeps no
   `transitions.json` memory or usage cache.
2. **No second opinion.** Verdicts, counters and classifications are requested
   from Eland and rendered, not recomputed.
3. **No silent absence.** A dangling link or unreadable record returned by Eland
   is reported with its reason; a collection past the read bound is refused
   rather than truncated.
4. **Every report names its endpoint and instant where applicable.** Eland's view
   documents carry `root` and `readAt`; `live`, `show`, `interventions`,
   `agents` and `runs` JSON carry them while text forms name the root where they
   report one. `oribi questions` uses the Eland endpoint as `root` and a
   client-generated timestamp; `answer --json` prints Eland's raw structured
   result with no wrapper; `check` prints only the verdict and refusal.
5. **No direct storage access.** Oribi calls Eland's MCP view tools; it does not
   select rows from Sassaby, read local telemetry, or implement a second
   registry reader.

## Build and validate

```sh
make check      # gofmt, go vet, the full test suite
make build      # bin/oribi
make test
```

`make check` must be green. The tests need no network, no credentials and no
FUSE: they use loopback synthetic Eland view fixtures.

Oribi reads Eland's view MCP contract; Eland owns storage-v2/legacy leaf reading
and verification. The acceptance tests live under `internal/elandview`,
`internal/render`, and `internal/tui`; there is no `oribi corpus` command or
conformance-tree generator.

## Status

`v0.x`, pre-release. Oribi consumes Eland's view MCP contract; the CLI, TUI and
AI assistant are implemented and tested. No compatibility promise is published
yet: a breaking change may land in a minor release, and its commit message says
so.

Everything outside `cmd/` is under `internal/` and may change in any release.

## License

MIT. Source headers carry the ĀYŌDÈ notice and `SPDX-License-Identifier: MIT`.
See [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).

## About ĀYŌDÈ

ĀYŌDÈ is a public benefit corporation dedicated to advancing youth through
opportunities in digital education. As part of that public mission, we develop our
internal tooling in the open and release it under the [MIT License](LICENSE), so
that what we build for our own programs can be inspected, reused and improved by
anyone.

This project is one of the components we have chosen to release; our educational
platform and client applications are proprietary. Learn more at
[ayode.institute](https://ayode.institute).
