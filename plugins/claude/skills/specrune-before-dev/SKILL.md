---
name: specrune-before-dev
description: Load task requirements, specs and conventions before coding. Use in the main session before dispatch, or as the dispatched specrune-implement sub-agent.
---

# specrune-before-dev

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

Main session: check specs and scope, then dispatch `specrune-implement`.
Name needed skills explicitly. Coordinate [system tests](./references/system-test.md)
when required.

## Sub-agent boundaries

If you are the dispatched `specrune-implement` sub-agent, use the supplied task
path. Do not run `task current` to discover the parent task. Leave task state
unchanged and do not commit.

## Dispatch note

Load role skills and those named in your dispatch prompt. Report incomplete
context before editing.

## Steps

1. Read `prd.md`, then available `design.md` and `implement.md`.
   Main session: `specrune task current` and `specrune task show <task>`.
   Online mode (`external_tracker.mode: online`): read/write sections with `specrune task doc <task> <prd|design|implement>` and `--set --stdin`. `task show` reports mode and cache; a missing cache is not a blocker — run `specrune task doc <task> --refresh` with network.
2. Run `specrune packages` and `specrune specs`. Follow
   `.specrune/spec/<package>/<layer>/index.md` to applicable specs, including
   `spec/guides/index.md`.
3. Before non-trivial edits (multiple files, cross-layer, public API or
   existing code), state the behavior gap, owner, files and reasons,
   exclusions and regression checks. Report wider scope before proceeding.
