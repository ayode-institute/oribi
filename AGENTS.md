<!--
© 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
SPDX-License-Identifier: MIT

Licensed under the MIT License. See LICENSE in the repository root.
https://ayode.institute
-->

# oribi contributor instructions

Read `README.md`. This is a public MIT project. It reads a registry and reports
what it says. It writes nothing except the operator-confirmed removal of one
`_succeeded` index link (`r` in the TUI): that unlinks exactly the named entry
and alters nothing else.

## A reader never forms a second opinion

Every conclusion oribi prints is a conclusion a writer already recorded. If a row
does not say a thing, oribi does not infer it. Concretely:

- A verdict, counter, classification or gap comes from the row that recorded it,
  and the output names that row.
- An invalid or unrecognized value is **refused**, never coerced into the nearest
  known one. A reader that guesses at a new value reports a fiction.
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
