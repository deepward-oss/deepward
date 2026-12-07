# version-compatibility Specification

## Purpose

Report packages whose resolved version is on a different major line than the libraries that depend on them ask for, so that such conflicts are visible in scans and are not introduced by `deepward fix`.

## Requirements

### Requirement: Major version conflicts
The `major-version-conflicts` analyzer SHALL report a finding of kind `compatibility` and rule `major-version-conflict` for every package node and every parent package node whose requested version of it is on a different compatibility line than its resolved version. Edges from the project root and from modules SHALL NOT be checked.

#### Scenario: Pinned major under a library
- **WHEN** `jackson-dataformat-yaml` 2.15.0 is in the graph, its published POM asks for `snakeyaml` 1.33, and `snakeyaml` resolves to 2.0
- **THEN** a `major-version-conflict` finding reports `snakeyaml` 2.0 with parent `jackson-dataformat-yaml` 2.15.0 asking for 1.33

#### Scenario: Same line
- **WHEN** a library asks for `commons-io` 2.11.0 and `commons-io` resolves to 2.16.1
- **THEN** no finding is reported

#### Scenario: Project's own declaration
- **WHEN** a module declares `guava` 33.0.0-jre and a library asks for `guava` 31.1-jre
- **THEN** a finding names the library as the parent, and the module's declaration is not reported

### Requirement: Requested versions of parents
The requested version SHALL come from the edge's `requested` value, or else from the dependencies that the ecosystem lists for the parent at its resolved version (Maven and sbt: published POMs). Edges whose requested version is unknown SHALL be skipped.

#### Scenario: Requested version on the edge
- **WHEN** the edge from `axios` to `follow-redirects` has `requested` `^1.14.0`
- **THEN** that range is used and no registry is queried

#### Scenario: Unknown requested version
- **WHEN** the parent's POM is in no configured repository
- **THEN** that edge is skipped and the analyzer reports a warning once per project

### Requirement: Compatibility lines
Two versions SHALL be on the same compatibility line when their first numeric segments are equal for Maven, sbt, NuGet and Go, and when they share the semver caret line for npm and crates.io (the major version, or `0.minor` for `0.x`, or `0.0.patch` for `0.0.x`). A requested range with an explicit upper bound that the resolved version satisfies SHALL count as compatible; otherwise the lower bound of the range is compared.

#### Scenario: npm 0.x line
- **WHEN** a package asks for `^0.21.1` and `axios` resolves to 0.27.2
- **THEN** the versions are on different lines and a finding is reported

#### Scenario: Range that allows two majors
- **WHEN** a package asks for `"^1.0.0 || ^2.0.0"` and the resolved version is 2.3.0
- **THEN** no finding is reported

#### Scenario: NuGet minimum version
- **WHEN** a package asks for `Newtonsoft.Json` `[9.0.1, )` and it resolves to 13.0.3
- **THEN** a finding is reported, because the lower bound is on line 9

### Requirement: Conflict findings
Conflict findings SHALL have severity `low` and no remediations. Their message SHALL name the package and its resolved version, the parent and its version, and the requested version. Their fingerprint SHALL depend on the project, the package and parent names and the two compatibility lines, not on the exact versions, so that a change within the same lines keeps the finding's identity. Ignore rules SHALL suppress them like other findings.

#### Scenario: Version moves within the conflicting line
- **WHEN** a conflict between `snakeyaml` 2.0 and a parent asking for 1.33 exists, and `snakeyaml` becomes 2.2
- **THEN** the finding keeps its fingerprint

#### Scenario: Allowing a known conflict
- **WHEN** an ignore rule has `id: major-version-conflict` and `purl: pkg:maven/org.yaml/snakeyaml`
- **THEN** conflict findings for `snakeyaml` are suppressed

### Requirement: Advice for conflicts
`major-version-conflicts` SHALL give two pieces of advice for each conflict finding: upgrade the parent library to a release that asks for the resolved line of the package, naming the parent and that line; and, when the parent works with the new major, allow the conflict with a ready-to-paste ignore rule on rule `major-version-conflict` for the package. Giving advice SHALL NOT read registries or repositories.

#### Scenario: Pinned major under a library
- **WHEN** `snakeyaml` 2.0 conflicts with `jackson-dataformat-yaml` 2.15.0, which asks for 1.33
- **THEN** the advice suggests upgrading `jackson-dataformat-yaml` to a release that asks for `snakeyaml` 2.x, and shows an ignore rule with `id: major-version-conflict` and `purl: pkg:maven/org.yaml/snakeyaml`

#### Scenario: npm caret line
- **WHEN** `axios` 0.27.2 conflicts with a parent that asks for `^0.21.1`
- **THEN** the advice names the line `0.27.x` as the one the parent release must ask for
