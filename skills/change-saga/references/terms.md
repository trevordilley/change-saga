# Overview and project vocabulary

Read this reference for the Saga title, pitch, description, Ways of Working or terms.
Read [query.md](query.md) first for an existing Saga. Use CLI writers or
[schema-aware raw authoring](raw-data.md); both are supported.

## Overview

The overview consists of the Saga title, an elevator pitch, a short project
description, and the vocabulary, with defined Technical Design and Ways of Working
areas. Keep the pitch concise and the description oriented around the product's
purpose and boundaries. Missing areas are growth suggestions, not automatic blockers.

Ways of Working has four fixed pages: Definition of Done (a Markdown essay),
Version Control Strategy, Reviewing Work and Releasing Work (native process decks).
See [the exact layout and authoring contract](format.md#ways-of-working). This is
SDLC guidance, not arbitrary Overview navigation. Definition of Done explains how work becomes defined and what makes it complete,
with fixed Features, Tasks and Bugs child workflow essays. Keep workflow rules and
any Jira mappings grounded in actual supplied context. Describe documented policy and
mechanisms honestly; preserve unknown settings and do not invent agreements.

Recover wording from the user and authoritative project material. Do not
invent positioning, audiences, definitions, or promises merely to remove an
overview gap.

## Terms

A term is a domain word the team uses routinely that a newcomer cannot decode
without product or code context. It may carry:

- its stable ID, display name, definition, and aliases;
- the stories or other records that use it; and
- an exact pinned code reference to a defining enum, constant, type, or other
  focused declaration.

Term code references are watched for staleness but do not count toward
changed-line implementation coverage. From a term, query its current revision,
lifecycle, links, and code health. From a story or code location, use the
public term and traceability queries to find relevant vocabulary.

Definition maturity and implementation-evidence availability are independent:

- definition maturity is `unknown`, `proposed`, or `accepted`;
- implementation evidence is `unknown`, `absent`, `partial`, or `present`;
- `term add` and `term revise` accept `--definition-maturity` and
  `--implementation-evidence`; both default to `unknown`; and
- lifecycle state (`active` or `retired`) remains a separate axis.

Evidence availability never proves that the implementation is correct or
complete. `absent` is an observed gap; `unknown` means not verified or not
assessed. Current and stale code-link health also remain separate from the
availability value.

The terms query always projects both semantic axes; missing values are
`unknown`. When legacy content is ambiguous, preserve the authored files and resolve its
meaning explicitly before normalization. Never choose a value by timestamp.

Use `query term-references --term ID|URN` for direct incoming and outgoing
typed uses with exact owners and selectors. Its completeness metadata excludes
free-form prose, embedded SVG text, history, and transitive expansion; never
describe those classes as searched. Follow its independent unresolved-owner
pages with `--conflict-cursor`, even when no primary references resolve.
Use `query terms --limit N` for bounded enumeration and follow
every cursor at one snapshot.

A generated stale-term edit action carries the current values of both
axes forward while asking for the repaired code reference. Preserve those
values unless the task also has evidence for a semantic change; repairing a
stale selector must not reset either axis to `unknown`.

A rename, definition edit, or semantic-axis change updates the current record.
Preserve its identity and exact defining source references. Git records prior
values. Do not introduce a separate content revision or lifecycle graph.

Status may suggest vocabulary for added enum values or typed constants. Treat
the suggestion as a question: confirm that the identifier represents a word
the team actually uses and confirm its meaning. Never turn a mechanically
derived name into a fabricated domain definition.

## Focused workflow

1. Query the current overview or term set and page it completely at one
   snapshot.
2. Confirm wording and provenance from the user or authoritative source.
3. Use the focused overview or term command, preserving stable identity,
   aliases, record links, and exact defining code.
4. Re-query current content and stale references, then validate.

Overview and term work does not obligate the user to add unrelated stories,
designs, tests, or decks.
