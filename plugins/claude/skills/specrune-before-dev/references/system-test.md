# System test

Use this protocol only where the project workflow calls for it. The main session
coordinates. The tester owns cases, test scripts and evidence, never product code,
deployment, task state or commits. A tester does not dispatch other agents.

## Planning

In `prd.md`, number the acceptance criteria. Record one decision on its own line.

- `System test: required` for a change observable through a running system.
  Identify the user journey, target, permitted operations and data constraints.
  Use Playwright for browser behavior. Use the project's API, CLI or other
  system runner for non-browser behavior. No browser dependency is needed there.
- `System test: skipped` with the reason on the next line for changes with no
  affected journey, such as documentation alone. Reassess if scope changes.

A missing environment, permission or runner blocks execution, not case design.
Keep the decision required. Leave existing custom workflows that do not call
for this protocol alone.

## Author

At implementation start (including TDD Red), the main session starts a fresh,
independent tester in parallel with development. Do not wait for code to finish.
First check for a running tester and existing task artifacts. Resume the same
work on retries. Avoid duplicate writers. Preserve human edits, original
expectations and previous evidence.

Use the host's isolated general-purpose sub-agent. Start its assignment with
`Active task: <task path>`. Supply this reference, the test role, the approved
requirements, acceptance IDs, business rules and existing black-box cases.
Do not fork the implementation conversation or inject implementation manifests,
diffs or design solutions. If inline-only, isolation is unavailable or dispatch
fails, disclose the limitation. Follow the project's permitted serial fallback,
writing cases before implementation where possible. Never claim independent
parallel coverage in that mode.

1. **Cases first.** Write `system-test-cases.md` in the task directory before
   inspecting the implementation or writing scripts. For each stable case ID
   give acceptance ID, role, preconditions, inputs, actions, observable expected
   outcome and its source. Challenge confirmed requirements for boundary values,
   error paths, permission differences and compatibility with historical data.
   Where the rules settle a gap, add a case. Otherwise record the concrete
   question and affected IDs for human decision, mark them blocked and continue
   unaffected cases. Append decisions with their source. Never infer expected
   behavior from the implementation.
2. **Scripts second.** Only now inspect selectors and interfaces. Reuse project
   fixtures and runners, map scripts to case IDs and assert the business outcome.
   For persistence, reopen the record and verify the saved value. A successful
   click alone proves nothing. Document any manual checks and missing coverage.
   Tell the coordinator when scripts are ready. Defer execution until authorized.

The main session checks coverage against every acceptance ID, including gaps,
before final code review. Include relevant scripts in normal review and commits.
Keep TDD unit tests and the fresh code review independent of this work.

## Execute

Run when scripts and the intended version are ready, within project and user
authorization. Deployment alone grants no permission. Confirm target and version.
Respect read-only limits. Writes require explicitly authorized, isolated,
resettable fixtures. Never overwrite shared records or human work. If permission,
fixtures, environment or tools are missing, report BLOCKED without attempting
the affected operation. Exclude credentials and sensitive data from all evidence.

Append each run to `system-test-report.md` in the task directory. Record time,
target, version, command, acceptance ID, case ID, script or manual step, actual
result and evidence location. Distinguish PASS, FAIL, BLOCKED, NOT RUN and
MANUAL. Only a verified expectation earns PASS. Keep the initial failure and
each rerun separately, even when a retry succeeds.

Return product defects to implementation and fresh review, then retest the fixed
version. Correct script defects in the test lane. Resolve setup issues before
retrying. Never weaken an assertion to turn a failure green. If requirements
change, record the human decision, revise affected cases and rerun them.

## Review

Present cases, scripts, latest results, original failures, uncovered criteria
and manual checks together for one human review. Ask whether coverage,
expectations and evidence are sufficient. Script success or a request to finish
does not imply acceptance. Record the actual human decision, version, scope
and any explicitly accepted exceptions in the report. Keep unresolved checks
visible with their true status. If changes are requested, rerun the affected
checks and return the updated evidence. Do not claim acceptance or finish and
archive until the human explicitly accepts the current scope and version.
