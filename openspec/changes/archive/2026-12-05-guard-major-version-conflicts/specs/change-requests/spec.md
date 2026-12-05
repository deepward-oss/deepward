# Spec Delta

## MODIFIED Requirements

### Requirement: Verification by graph rebuild
Before publishing, the system SHALL rebuild the project's graph on the edited files and publish only if the targeted advisories are gone, the build tool succeeded, and no guard analyzer reports a finding that the scan before the fix did not have. Otherwise no MR/PR is created and the reason is reported.

#### Scenario: Vulnerability persists after the edit
- **WHEN** the rebuilt graph still contains the vulnerable version after upgrading the direct dependency
- **THEN** the change is not published and is marked `verification-failed`

#### Scenario: Pin moves a library's dependency to another major
- **WHEN** a pin of `snakeyaml` to 2.0 clears the advisories, the project builds, and the rebuilt graph has a new `major-version-conflict` finding for `snakeyaml` under `jackson-dataformat-yaml`
- **THEN** the pin is rejected and the next alternative is tried

## ADDED Requirements

### Requirement: Guard analyzers
`fix.guards` SHALL list the analyzers whose findings reject changes during verification; the default is `[major-version-conflicts]` and `[]` turns guards off. Verification rescans SHALL run the guard analyzers together with the targeted ones. A guard that is not an enabled analyzer SHALL be skipped with a warning.

#### Scenario: Guards turned off
- **WHEN** `fix.guards` is `[]`
- **THEN** verification does not run `major-version-conflicts` and accepts changes as before

#### Scenario: Guard that is not enabled
- **WHEN** `fix.guards` names `major-version-conflicts` and that analyzer is disabled in `plugins`
- **THEN** `deepward fix` warns that the guard is skipped and verifies without it

### Requirement: New guard findings reject changes
A guard finding SHALL reject a change only when it is not suppressed and its fingerprint was not in the scan before the fix. This SHALL apply to every change verified: pins, ancestor upgrades, direct upgrades and merged updates.

#### Scenario: Ancestor upgrade that brings a new major
- **WHEN** upgrading `kafka-clients` brings `zstd-jni` 2.x while another library asks for 1.x, and the scan before the fix had no such conflict
- **THEN** the upgrade is rejected and the next alternative is tried

#### Scenario: Existing conflict
- **WHEN** a `major-version-conflict` finding was already in the scan before the fix and is still there after a change
- **THEN** it does not reject the change

#### Scenario: Suppressed conflict
- **WHEN** an ignore rule suppresses `major-version-conflict` for `snakeyaml`
- **THEN** a pin of `snakeyaml` to 2.0 is accepted if it passes the other checks

### Requirement: Guard rejections in batches
In batch verification, a new guard finding SHALL be attributed to the changes whose declared affected packages include a package of the finding's locations, and those changes SHALL be rejected. When a new guard finding matches no change of the batch, the batch SHALL be bisected as when it does not build. Both verification modes SHALL produce the same plan.

#### Scenario: Conflict among independent changes
- **WHEN** a batch of eight independent changes has one pin that makes a new major conflict for the pinned package
- **THEN** only that pin is rejected, with no extra rebuild, and the seven others keep their verdicts

#### Scenario: Conflict that matches no declared package
- **WHEN** a new guard finding names a package no change of the batch declares as affected
- **THEN** the batch is bisected until the changes that introduce the finding are found

### Requirement: Manual report for guard rejections
When every alternative of a target is rejected and the last rejection came from a guard, the target SHALL be reported as a manual change. Its reason SHALL quote the guard finding's message, naming the package, the resolved version, the parent library and the version it asks for.

#### Scenario: No compatible fix
- **WHEN** the only alternatives for `snakeyaml` are a pin to 2.0 and an upgrade of `jackson-dataformat-yaml`, and both introduce a conflict
- **THEN** the fix plan lists `snakeyaml` as manual with a reason such as `snakeyaml 2.0 is resolved, but jackson-dataformat-yaml 2.15.0 asks for 1.33`
