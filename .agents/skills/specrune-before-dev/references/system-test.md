# System test

## Planning

Number PRD criteria. For observable behavior record `System test: required`
on its own line with journey, target, permissions and data limits below.
Otherwise record `System test: skipped` then why. Missing tools block execution only.

## Author

At development start (including TDD Red), resume existing work or dispatch
an isolated tester in parallel. Supply only task path, protocol and approved
requirements. No implementation context, product edits, delegation or commits.
If inline or unavailable, disclose serial fallback and follow project rules.

**Cases first.** Write task-local `system-test-cases.md` with case and criterion
IDs, roles, setup, actions and sourced expectations. Cover boundary values,
error paths, permission differences and historical data. Block ambiguities
for human decision. Never derive expectations from code.

**Scripts second.** Inspect interfaces, use Playwright for browsers or project
runners otherwise. Map cases, verify outcomes and reopen saved data.
Review scripts and gaps alongside code. Preserve independent TDD and review.

## Execute

Verify target/version and authorization. Writes need explicitly authorized,
isolated resettable fixtures. Missing prerequisites mean BLOCKED.
Append sanitized runs to `system-test-report.md` with time, version, target,
IDs, commands, observations, evidence and PASS/FAIL/BLOCKED/NOT RUN/MANUAL.
Preserve failures. Fix defects, repeat code review and retest without weakening checks.

## Review

Present cases, scripts, failures, gaps and results together. Record explicit
human acceptance of this version, scope and exceptions before finish or archive.
Rerun changes and renew approval.
