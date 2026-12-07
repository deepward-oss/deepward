# Design

## Context

See proposal.md for the motivation. Today a guard rejection travels like this:

```
verify / check --> guardVerdict(found) --> verdict{why, guard: rule}   (remaining = false)
attempt / settle --> last rejection --> report() --> ManualFix{Reason, Suggestion}
Publish --> group is "blocked": its open request is neither updated nor closed
CLI --> "manual: ..." lines in the dry-run and publish summaries
```

Relevant facts from the code:

- `verify` (each mode) checks the build, then guard findings, then `judge`. A guard rejection therefore never tells whether the targeted findings were cleared. `check` (batch mode) attributes guard findings to units through `Affects` and bisects unmatched ones.
- `attempt` and `targetRun`/`settle` already keep a `candidate` for `fix.unverified.publish`: the first alternative, in order of preference, with `remaining` set. It is applied again after the loop. A guard-rejected change is never such a candidate.
- `ChangeSet.Unverified` drives the title marker (`title.go`), labels (`DefaultUnverifiedLabels`) and the description (`writeUnverified`). Post tasks run per change set after verification.
- The hidden marker is `{project, group, items, paused}` JSON. `ListChangeRequests` returns open requests only. GitHub maps every non-open PR to `closed`, and GitLab maps anything other than `opened` to `closed`.
- `UpdateChangeRequest` replaces labels on both platforms, so dropping a label means leaving it out of the spec.
- Optional plugin capabilities are expressed as extra interfaces checked with a type assertion (`RemediationRealizer`, `AddonProvider`, `DependencyLister`).

`internal/engine` and `pkg/sdk` must stay check-agnostic: nothing below may know about major versions.

## Goals / Non-Goals

**Goals:**
- A guarded candidate is chosen deterministically, the same in both verification modes, at no extra rebuild.
- The full lifecycle (draft, ready, paused, dismissed, reopened) runs on the existing deterministic branch and marker. There is no separate state store.
- Platform contract changes are additive. A third-party platform plugin keeps compiling and degrades gracefully.

**Non-Goals:**
- A general `fix.outcomes` policy table. `fix.guarded` mirrors `fix.unverified`, and a later change can fold both into one table.
- Remembering dismissals of regular requests.
- Searching parent releases for the advice (no registry reads at advice time).

## Decisions

**1. Guarded verdicts carry "cleared".** `verdict` gains `cleared bool`, set together with `guard` when the targeted findings are gone in the same scan. In `verify` the guard check moves after `judge` on the same scan result, so the order of checks has no cost. In `check`, a unit with a matched guard finding is also judged on the batch scan. A unit that bisection isolates for an unmatched guard finding is judged on the last scan of its half. A guard verdict without `cleared` is a plain rejection, as today.

*Alternative:* accept any guard-rejected alternative as candidate. Rejected: a pin that neither fixes the advisory nor keeps the graph compatible is not worth a human's decision.

**2. One extra candidate slot, next to `candidate`.** `attempt` and `targetRun` get `guarded *sdk.Remediation` plus its guard findings, set for the first alternative with `guard != "" && cleared`. After the loop the precedence is: verified alternative, then unverified candidate (when `fix.unverified.publish` is on), then guarded candidate (when `fix.guarded.publish` is on), then `report()`. An unverified candidate wins over a guarded one because it does not knowingly introduce a conflict. The guarded candidate is re-applied without verification, as the unverified one is. The resulting `FixItem` gets `Guarded bool` and `Guards []GuardNote`, where `GuardNote` holds the rule, title, message, properties, fingerprint and advice. Both verification modes go through the same helper, so the plans match. This is covered by the existing same-plan test pattern.

**3. A change set with any guarded item is a decision request.** `ChangeSet.Guarded` is the OR of its items, like `Unverified`. With the default `package` grouping a decision request holds one target. With wider grouping, verified items of the same group ride along in the draft. That matches how `Unverified` already behaves, and those items cannot be published apart from the group without changing branch naming.

*Alternative:* split guarded items into their own branch (`…/{group}-decision`). Rejected: it breaks "the same branch turns ready when the conflict is gone" and doubles the branches per group.

**4. Ordering and limit.** `PlanFixes` sorts decision change sets after all others; inside that tail the existing order applies. `Publish` counts open decision requests by marker (`outcome == "decision"`) separately from `bot`. Decision change sets never take the `Urgent` bypass, and the ones over `fix.guarded.limit` go to `Deferred`.

**5. Marker.** `Marker` gains `Outcome string` (`"decision"` or empty) and `Guards []string` (sorted guard fingerprints). Old markers parse unchanged.

**6. Description.** `writeDecision(&b, cs)` replaces the verified/unverified opening:
- a notice;
- the usual change table and fixed advisories;
- a "Why this needs a decision" section with each `GuardNote` (title and message quoted, properties as a two-column table, advice as a list);
- a closing note: "Close this request to dismiss it until the conflict changes; reopen it to resume updates."

When no advice was given, the generic text names an ignore rule from the note's rule and first package location. This moves the suggestion text out of `report()`, which keeps its current text for the manual path.

**7. Guard advice as an optional analyzer interface.** In `pkg/sdk`:

```go
// GuardAdvisor is implemented by analyzers that can explain how a human
// resolves one of their findings. Advice items are short Markdown.
type GuardAdvisor interface {
    Advise(ctx context.Context, f Finding) ([]string, error)
}
```

The engine calls it when it builds a `GuardNote`, through the same timeout and panic guard as other plugin calls. Errors become run warnings and leave the advice empty. `majorconflict` implements it from the finding's properties only (`parent`, `resolved` line, `package` purl), so it reads nothing over the network.

*Alternative:* a well-known finding property such as `advice`. Rejected: it would bloat every scan's findings and SARIF output with text that matters only during fix.

**8. Platform contract, additive.**
- `ChangeRequestSpec.Draft bool` is honored by `CreateChangeRequest` and `UpdateChangeRequest`. `ChangeRequest.Draft bool` reports the actual state, which is how the engine detects that a platform cannot do drafts.
- `ChangeRequest.State` gains `merged`.
- An optional interface:

```go
type ClosedChangeRequestFinder interface {
    // LastClosedChangeRequest returns the most recently closed or merged
    // request whose source branch is branch; ok is false if none.
    LastClosedChangeRequest(ctx context.Context, branch string) (cr ChangeRequest, ok bool, err error)
}
```

GitHub:
- `draft: true` on create. A 422 that says drafts are not supported triggers one retry without it, and the result reports `Draft: false`.
- Switching draft state on update goes through GraphQL (`markPullRequestReadyForReview` / `convertPullRequestToDraft`) with the PR's `node_id`. The GraphQL URL is derived from the API URL: `https://api.github.com/graphql`, or `https://<host>/api/graphql` on Enterprise Server.
- `merged_at != null` means `merged`.
- The closed lookup is `pulls?state=closed&head=<owner>:<branch>&sort=updated&direction=desc&per_page=1`.

GitLab:
- Draft state is the `Draft: ` title prefix, added and stripped by the plugin, so the engine's title stays clean.
- `draft` in responses sets `ChangeRequest.Draft`; `state == "merged"` sets `merged`.
- The closed lookup is `merge_requests?state=closed&source_branch=<branch>&order_by=updated_at&per_page=1`, then the same for `state=merged`, and the most recent of the two wins.

*Alternative:* new required methods on `PlatformClient`. Rejected: that breaks external implementations of a published contract.

**9. Publish flow changes.** For each change set, in the existing loop:

```
existing open request on branch?
  yes -> Paused handling as today; Update with spec.Draft = cs.Guarded
         labels = usual (+ guarded labels if cs.Guarded) -- update replaces them
  no  -> cs.Guarded?
           yes -> finder available?
                    yes -> last closed request: outcome=="decision", state=="closed",
                           same Guards set -> Dismissed, continue
                    no  -> warn once, go on
                  decision limit reached -> Deferred, continue
           Create with spec.Draft = cs.Guarded
         if cs.Guarded && !cr.Draft -> warn once "drafts not supported"
```

`PublishResult` gains `Dismissed []DismissedRequest{ChangeSet, URL}`. In dry-run mode no lookups happen, because the plan has no platform client, so dismissal shows only in publish output. The specs say the same.

**10. Config.** `FixConfig.Guarded GuardedConfig{Publish bool, Labels []string, Limit *int}` (`yaml:"guarded"`), validated by strict YAML and the JSON schema in `schema/`. `DefaultGuardedLabels = []string{"deepward-needs-decision"}`, and the default limit is 3. The summary hint for manual guard rejections mentions `fix.guarded.publish`.

## Risks / Trade-offs

- [Someone merges a draft decision request without reading it] → draft state plus the marker and label, and the description states the conflict first. It is opt-in.
- [GitHub Free private repositories have no drafts, and GraphQL may be blocked by a proxy or token scope] → the fallback to marker and label keeps the request readable. A failed ready switch is a warning, not an error, and the title and labels are still updated.
- [A closed lookup on every run, for every decision set without an open request] → one request per such branch, capped in practice by `fix.guarded.limit`; regular change sets do no lookup.
- [Dismissal keyed by the guard fingerprints: if a guard changes its fingerprint scheme, dismissed requests reappear once] → acceptable. The fingerprints are documented as stable within a release line, and the guard analyzer owns the scheme.
- [Verified items grouped with a guarded one wait in a draft] → documented; the default grouping avoids it.
- [GitLab title prefix and custom `fix.title` patterns] → the plugin adds and removes `Draft: ` around whatever title the engine renders, so patterns never see it.

## Migration Plan

Additive and off by default. Existing markers stay valid, and platform plugins built against the old SDK still compile: new fields keep their zero values and the optional interface is absent. Rollback means turning `fix.guarded.publish` off: open decision requests stay as they are, and the next run treats their groups as `blocked`, as before. The CHANGELOG entry goes under `[Unreleased]`.
