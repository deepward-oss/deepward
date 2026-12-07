# Spec Delta

## MODIFIED Requirements

### Requirement: Manual report for guard rejections
When every alternative of a target is rejected and the last rejection came from a guard, the target SHALL be reported as a manual change. Its reason SHALL quote the guard finding's message, naming the package, the resolved version, the parent library and the version it asks for.

#### Scenario: No compatible fix
- **WHEN** the only alternatives for `snakeyaml` are a pin to 2.0 and an upgrade of `jackson-dataformat-yaml`, and both introduce a conflict
- **THEN** the fix plan lists `snakeyaml` as manual with a reason such as `snakeyaml 2.0 is resolved, but jackson-dataformat-yaml 2.15.0 asks for 1.33`

#### Scenario: Published as a decision request
- **WHEN** `fix.guarded.publish` is true and the target has a guarded candidate (see "Decision requests for guard rejections")
- **THEN** the target is not listed as manual and its change is planned in a decision request instead

### Requirement: Markers in custom titles
Whatever the pattern, the system SHALL put `[unverified] ` in front of the title of a request with unverified changes, put `[needs decision] ` in front of the title of a decision request, and append ` (not built)` to the title of a request whose findings are all in packages that are not built. A request with both unverified and guarded changes SHALL get `[needs decision] ` only.

#### Scenario: Unverified pin
- **WHEN** `fix.title.pin` is `fix(deps): pin {name} to {to}` and the pin of `lz4-java` to 1.11.4 is published as unverified
- **THEN** the title is `[unverified] fix(deps): pin lz4-java to 1.11.4`

#### Scenario: Guarded pin
- **WHEN** `fix.title.pin` is `fix(deps): pin {name} to {to}` and the pin of `snakeyaml` to 2.0 is published in a decision request
- **THEN** the title is `[needs decision] fix(deps): pin snakeyaml to 2.0`

#### Scenario: Default title of a decision request
- **WHEN** no `fix.title` pattern applies and the pin of `snakeyaml` to 2.0 is published in a decision request
- **THEN** the title is `Deepward: [needs decision] …` followed by the default title text

## ADDED Requirements

### Requirement: Decision requests for guard rejections
With `fix.guarded.publish: true` (default false), a target none of whose alternatives passes SHALL be planned with its guarded candidate: the first alternative, in the order of preference, that built and cleared the targeted findings but was rejected because of new guard findings. An unverified candidate published by `fix.unverified.publish` SHALL take precedence. A request with such a change is a decision request.

#### Scenario: Pin rejected by a guard
- **WHEN** `fix.guarded.publish` is true and a pin of `snakeyaml` to 2.0 clears the advisory and builds, but introduces a conflict under `jackson-dataformat-yaml`, and no other alternative passes
- **THEN** the plan has a decision request on the group's branch that pins `snakeyaml` to 2.0

#### Scenario: No guarded candidate
- **WHEN** `fix.guarded.publish` is true and every alternative was rejected because the build failed or the advisory remained
- **THEN** no decision request is planned and the target is reported as before

#### Scenario: Default
- **WHEN** `fix.guarded.publish` is not set
- **THEN** the target is listed as manual and the summary says how to publish it as a decision request

#### Scenario: Unverified candidate wins
- **WHEN** both `fix.guarded.publish` and `fix.unverified.publish` are true, a pin to 3.0 is rejected only by a guard and a pin to 2.5 builds but leaves the advisory reported
- **THEN** the pin to 2.5 is published as unverified

#### Scenario: Same plan in both verification modes
- **WHEN** the same workspace is fixed with `fix.verify: batch` and `fix.verify: each` and `fix.guarded.publish` is true
- **THEN** both runs plan the same decision requests with the same changes

### Requirement: Decision requests are drafts
A decision request SHALL be created as a draft MR/PR and labeled with `fix.guarded.labels` (default `deepward-needs-decision`) in addition to the usual labels. When the repository does not support draft requests, the system SHALL create it as a regular request with the title marker and labels, and log a warning once per run.

#### Scenario: GitLab
- **WHEN** a decision request is created on GitLab
- **THEN** the MR title starts with `Draft: ` and the MR has the label `deepward-needs-decision`

#### Scenario: GitHub repository without draft support
- **WHEN** GitHub refuses a draft pull request for the repository
- **THEN** the pull request is created as a regular one titled `Deepward: [needs decision] …` with the label `deepward-needs-decision`, and the run logs a warning

### Requirement: Content of decision requests
A decision request's description SHALL start with a notice that the change needs a decision, list the targeted findings as fixed by the change, quote each new guard finding with its message and properties, and list the ways to resolve it given by the guard analyzer, or a generic text naming an ignore rule when the analyzer gives none. Its hidden marker SHALL record the outcome and the guard findings' fingerprints.

#### Scenario: Conflict with advice
- **WHEN** the pin of `snakeyaml` to 2.0 is published in a decision request
- **THEN** the description quotes `snakeyaml 2.0 is resolved, but jackson-dataformat-yaml 2.15.0 asks for 1.33`, lists the advisories the pin fixes, and gives the advice of `major-version-conflicts`

#### Scenario: Guard without advice
- **WHEN** a guard analyzer that gives no advice rejected the change
- **THEN** the description suggests an ignore rule for the guard finding's rule and package

### Requirement: Limit of decision requests
Decision requests SHALL NOT count toward the limit of open bot requests and SHALL be limited by `fix.guarded.limit` (default 3) open decision requests. They SHALL never bypass a limit, whatever the severity of the targeted findings, and SHALL be created after all other requests of the run. Decision requests over the limit SHALL be reported as deferred.

#### Scenario: Critical advisory behind a guard
- **WHEN** `fix.guarded.limit` is 3, three decision requests are open, and a new guarded candidate fixes a critical advisory
- **THEN** no request is created for it and it is reported as deferred

#### Scenario: Bot limit reached
- **WHEN** five regular bot requests are open (the bot limit) and a decision request is planned with no decision request open
- **THEN** the decision request is created

### Requirement: Decision request becomes a regular request
When an open decision request's group gets a verified change set, the system SHALL update the request on the same branch, mark it ready for review, and remove the `[needs decision] ` marker and the `fix.guarded.labels` labels. When a regular open request's group becomes a decision request, the system SHALL update it into a draft decision request.

#### Scenario: Conflict gone
- **WHEN** a decision request pins `snakeyaml` to 2.0 and `jackson-dataformat-yaml` was upgraded in the target branch to a release that asks for 2.x
- **THEN** the next run updates the request to a verified pin, marks it ready, and removes the marker and the label

#### Scenario: Guard appears for an open request
- **WHEN** a regular request upgrades `kafka-clients` and the new release now brings a conflict that no other alternative avoids, with `fix.guarded.publish` true
- **THEN** the request is updated in place into a draft decision request

### Requirement: Dismissed decision requests
When a decision request is planned for a branch with no open request, the system SHALL look up the most recent closed request of that branch. When that request was closed without merging, is a decision request, and its marker records the same set of guard fingerprints as the plan, the system SHALL NOT create a request and SHALL report the target as `dismissed` with a link to the closed request.

#### Scenario: Closed decision request
- **WHEN** a decision request for `snakeyaml` was closed without merging and the next run plans the same conflict, with `snakeyaml` now at 2.2 on the same major line
- **THEN** no request is created and the summary lists `dismissed` with the closed request's URL

#### Scenario: Conflict changed
- **WHEN** a decision request for a conflict with `snakeyaml` 2.x was closed and the next run plans a conflict with `snakeyaml` 3.x
- **THEN** a new decision request is created on the same branch

#### Scenario: Merged decision request
- **WHEN** the most recent request of the branch was merged
- **THEN** it does not dismiss a new decision request

#### Scenario: Reopened decision request
- **WHEN** a human reopens a dismissed decision request
- **THEN** later runs update it like any open decision request

#### Scenario: Regular requests are not dismissed
- **WHEN** a regular bot request (not a decision request) was closed without merging
- **THEN** the next run that plans it creates it again, as before

#### Scenario: Platform without closed lookup
- **WHEN** the hosting platform plugin cannot look up closed requests
- **THEN** decision requests are created without the dismissal check and the run logs a warning once

### Requirement: Decision outcomes in summaries
The dry-run and publish summaries and the JSON fix plan SHALL list decision requests apart from other change requests, with their guard reasons, and SHALL list dismissed and deferred decision requests with the reason.

#### Scenario: Dry run
- **WHEN** `deepward fix` runs without `--publish` and plans one decision request
- **THEN** the output shows its diff, marks it `needs decision` with the guard reason, and the summary counts it apart from verified and unverified requests

#### Scenario: JSON plan
- **WHEN** the fix plan is written as JSON
- **THEN** each change set says whether it is a decision request and carries its guard findings

#### Scenario: Publish result
- **WHEN** `deepward fix --publish` skips a dismissed decision request
- **THEN** the publish summary and its JSON list it as `dismissed` with the closed request's URL
