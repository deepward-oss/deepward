# Proposal

## Why

When every alternative for a target is rejected by a verification guard (for example a pin of `snakeyaml` to 2.0 that clears the advisory but conflicts with `jackson-dataformat-yaml`, which asks for 1.x), `deepward fix` lists the target as `manual` only in its console output and JSON plan. In CI nobody reads that log, the scan report shows only an unfixed vulnerability without the reason, and an earlier request for the group is left open with a stale description. The case needs a human decision, but nothing puts it in front of a human.

## What Changes

- New opt-in outcome for guard rejections: with `fix.guarded.publish: true`, a target whose alternatives were all rejected only because of guards is published as a **decision request**, which is a draft MR/PR on the group's usual branch that carries the first alternative (in the order of preference) that built and cleared the targeted findings but introduced a guard finding.
- Decision requests are titled with a `[needs decision] ` marker (also in custom `fix.title` patterns), labeled with `fix.guarded.labels` (default `deepward-needs-decision`), and their description states the vulnerability, quotes each guard finding with its properties, and lists the ways to resolve it. The ways to resolve it come from the guard analyzer, with a generic fallback.
- Lifecycle on the same deterministic branch:
  - when a later run verifies a change for the group, the request is updated and marked ready, and the marker and label are removed;
  - commits by other authors pause it, as for any bot request;
  - closing it without merging dismisses it: later runs do not reopen it while the guard findings keep the same fingerprints, and they list it as `dismissed` in the summary and the JSON plan;
  - reopening it lets Deepward update it again.
- Decision requests are limited separately by `fix.guarded.limit` (default 3), never bypass limits, and are ordered after the other requests.
- Hosting platforms: change requests can be created as drafts and switched to ready (GitHub through GraphQL, GitLab through the `Draft:` title prefix), with a fallback to title marker and label when the repository does not support drafts. Merged requests are told apart from closed ones, and closed requests can be looked up by source branch. These are additive, optional parts of the platform contract.
- Guard analyzers can explain how to resolve their findings through a new optional analyzer interface; `major-version-conflicts` implements it (allow the conflict with an ignore rule, or upgrade the parent library to a release on the new line).
- Without `fix.guarded.publish` nothing changes: the target stays `manual`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `change-requests`: decision requests for guard-rejected targets, their markers, labels, limit, content, lifecycle and dismissal; draft and merged state on GitLab and GitHub.
- `plugin-framework`: optional guard advice from analyzers and optional platform capabilities (drafts, closed request lookup).
- `version-compatibility`: `major-version-conflicts` gives advice on resolving its findings.

## Impact

- `pkg/sdk`: `ChangeRequestSpec.Draft`, `ChangeRequest.Draft`, `ChangeRequest.State` value `merged`, optional `ClosedChangeRequestFinder` platform interface, optional `GuardAdvisor` analyzer interface. All additive.
- `plugins/platform/github` (draft create, GraphQL ready/draft switch, `merged_at`, closed lookup by `head`), `plugins/platform/gitlab` (`Draft:` prefix, `merged` state, closed lookup by `source_branch`).
- `plugins/analyzer/majorconflict` (advice).
- `internal/engine`: guarded candidates in `attempt` and in batch `settle`, `fix.guarded` config, change set marking, description, marker fields, publish path (limit, ready switch, dismissal), JSON plan.
- `internal/cli`: dry-run and publish summaries.
- Docs: `docs/configuration.md`, `docs/publishing.md`, `docs/plugins.md`, `docs/analyzers/major-version-conflicts.md`, `CHANGELOG.md`.
- No new dependencies.

## Out of scope

- Dismissal by closing for regular bot requests (security fixes and updates); they keep being recreated as today.
- Combined alternatives built from a guard finding's own remediations (for example pin plus parent upgrade).
- Issues for manual changes that have no diff (Go `replace`, vendored modules).
- CI job summaries, SARIF notes and a `--fail-on manual` exit code for manual outcomes.
- Publication of other manual outcomes (ecosystem manual changes, verification failures).
