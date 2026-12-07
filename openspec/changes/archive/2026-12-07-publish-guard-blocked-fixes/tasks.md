# Tasks

## 1. SDK contracts

- [x] 1.1 Add `ChangeRequestSpec.Draft`, `ChangeRequest.Draft` and the `merged` value of `ChangeRequest.State` to `pkg/sdk/platform.go`, plus the optional `ClosedChangeRequestFinder` interface (`LastClosedChangeRequest(ctx, branch)`); extend the fake platform in `pkg/sdk/sdktest/fakes.go` to record drafts, keep closed and merged requests, and optionally refuse drafts or omit the finder; verify with `go test ./pkg/sdk/...`
- [x] 1.2 Add the optional `GuardAdvisor` analyzer interface (`Advise(ctx, Finding) ([]string, error)`) to `pkg/sdk/contracts.go`; verify with a compile-time assertion in a test and `go test ./pkg/sdk/...`
- [x] 1.3 Describe `Draft`, `merged`, `ClosedChangeRequestFinder` and `GuardAdvisor` in `docs/plugins.md`, including the fallback when a platform cannot do drafts; verify with `go test ./test/docs`

## 2. Hosting platforms

- [x] 2.1 GitHub: send `draft` on create and retry once without it on the "drafts not supported" 422, reporting `Draft: false`; read `draft`, `merged_at` and `node_id`; verify with `httptest` cases for draft create, refused draft and merged state in `plugins/platform/github/github_test.go`
- [x] 2.2 GitHub: switch draft state on update through GraphQL (`markPullRequestReadyForReview`, `convertPullRequestToDraft`) at the GraphQL URL derived from the API URL (github.com and Enterprise Server); a failed switch returns the request with its real `Draft` and a non-fatal error the engine logs; verify with `httptest` cases for both directions and both URL forms
- [x] 2.3 GitHub: implement `LastClosedChangeRequest` with `pulls?state=closed&head=<owner>:<branch>&sort=updated&direction=desc&per_page=1`; verify with `httptest` cases for closed, merged and none
- [x] 2.4 GitLab: map `Draft` to the `Draft: ` title prefix on create and update (added and stripped by the plugin), read `draft` and the `merged` state, and implement `LastClosedChangeRequest` from the most recent of the `closed` and `merged` lookups by `source_branch`; verify with `httptest` cases in `plugins/platform/gitlab/gitlab_test.go`, including a title that round-trips without the prefix

## 3. Guard advice

- [x] 3.1 Implement `GuardAdvisor` in `plugins/analyzer/majorconflict` from the finding's properties only: the parent upgrade advice with the resolved line, and a ready-to-paste ignore rule for the package purl; verify with analyzer tests for the Maven snakeyaml case and the npm `0.27.x` caret line
- [x] 3.2 Document the advice in `docs/analyzers/major-version-conflicts.md` (decision requests section); verify with `go test ./test/docs`

## 4. Guarded candidates in verification

- [x] 4.1 Add `cleared` to `verdict` and judge the targeted findings on the same scan when a guard rejects a change in `verify` (each mode); verify with engine tests: a guard rejection with the advisory gone is `cleared`, one with the advisory still reported is not
- [x] 4.2 In `check` (batch mode), judge matched guard units on the batch scan and the unit isolated by bisection on its last scan; verify with batch tests that both cases set `cleared` without extra rebuilds counted in `graphBuilds`
- [x] 4.3 Add `fix.guarded` (`publish`, `labels` default `[deepward-needs-decision]`, `limit` default 3) to `internal/engine/config.go` and `schema/deepward.schema.json`; verify with config tests for defaults, explicit values and an unknown key
- [x] 4.4 Keep a guarded candidate with its guard findings in `attempt` and in `targetRun`/`settle` through one shared helper, with the precedence verified, unverified, guarded, manual; re-apply it without verification and mark the item `Guarded` with `GuardNote`s (rule, title, message, properties, fingerprint, advice from `GuardAdvisor` through the plugin call guard); verify with engine tests in both modes: guarded publish on and off, unverified wins over guarded, no `cleared` alternative stays manual, a panicking advisor gives a warning and empty advice, and identical plans for `batch` and `each`
- [x] 4.5 Mark change sets `Guarded` when any item is, sort them after all other change sets, and keep `ManualFix` for guard rejections only when no decision request is planned; add the summary hint about `fix.guarded.publish` to the manual path; verify with engine tests on plan order and the manual list

## 5. Decision request content

- [x] 5.1 Render the `[needs decision] ` marker in default and custom titles, taking precedence over `[unverified] `, and use it in the commit subject; verify with cases in `internal/engine/title_test.go` for the "Markers in custom titles" scenarios
- [x] 5.2 Add `Outcome` and `Guards` to `Marker`, written for decision requests and parsed from old markers unchanged; verify with marker round-trip tests including an old marker
- [x] 5.3 Write the decision description (notice, change table, fixed advisories, guard notes with properties and advice or the generic ignore-rule text, close/reopen note) and add `fix.guarded.labels`; verify with description golden tests for advice and no advice

## 6. Publishing decision requests

- [x] 6.1 In `Publish`, create decision requests as drafts, update existing requests with `Draft` set from the change set (regular to draft, draft to ready), and replace labels so the guarded labels are dropped when a request turns ready; warn once per run when a created request is not a draft or a switch fails; verify with publish tests against the fake platform for create, ready switch, regular-to-draft and refused drafts
- [x] 6.2 Count open decision requests by marker outcome apart from the bot limit, never let them bypass a limit, and report the ones over `fix.guarded.limit` as deferred; verify with publish tests for the "Limit of decision requests" scenarios
- [x] 6.3 Before creating a decision request with no open request on its branch, call `LastClosedChangeRequest` when the platform offers it and skip a request closed without merging whose marker has outcome `decision` and the same guard fingerprints, recording it in `PublishResult.Dismissed` with its URL; warn once when the finder is absent; verify with publish tests for closed-same, closed-changed, merged, reopened, regular closed request and missing finder
- [x] 6.4 Show decision requests, dismissed and deferred ones in the dry-run and publish summaries and in the JSON plan and publish result (`internal/cli/fix.go`); verify with CLI tests on the printed summary and the JSON fields

## 7. End to end and docs

- [x] 7.1 Extend the e2e conflict fixture: with `fix.guarded.publish: true` the dry run plans a `needs decision` request pinning the conflicting package with the guard reason, and with a fake platform a closed decision request is dismissed on the next run while a changed conflict creates a new one; verify with `go test ./test/e2e`
- [x] 7.2 Update `docs/configuration.md` (`fix.guarded`), `docs/publishing.md` (decision requests, drafts, dismissal by closing, reopening, platform fallbacks) and `CHANGELOG.md` under `[Unreleased]`; verify with `go test ./test/docs`
- [x] 7.3 Run `make lint`, `make cover-check` and `make integration`, and check that runs without `fix.guarded` produce the same plans and publish calls as before

## Workflow follow-up

- Open a pull request from `feature/publish-guard-blocked-fixes` against `develop`.
- Archive the change after review.
