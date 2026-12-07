# Changelog

All notable changes to Deepward are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html) as described in
[docs/versioning.md](docs/versioning.md).

## [Unreleased]

## [0.6.1] - 2026-12-07

### Fixed

- Maven: a `pom.xml` with text outside its root element, such as the `##`
  comments of a Velocity archetype template, made project detection panic,
  so no Maven project of the repository was scanned.
- Maven: a `pom.xml` under `src/main/resources` or `src/test/resources`
  (archetype templates, test fixtures) is no longer detected as a project.
- A wrapper such as `mvnw` is probed once per run instead of once per
  project, so parallel first runs no longer race while it installs its
  distribution and report the tool as not found.
- `tool-not-found` errors name the candidates that were found but failed,
  such as a wrapper whose version probe failed.
- A plugin panic is logged with its stack trace.

## [0.6.0] - 2026-12-07

### Added

- Decision requests (`fix.guarded.publish`, off by default): a target whose
  every fix a verification guard rejected is published as a draft merge or
  pull request marked `[needs decision]`, with the guard findings and the
  ways to resolve them. It turns into a regular request when the conflict
  goes away, and closing it without merging dismisses it until the conflict
  changes. `fix.guarded.labels` and `fix.guarded.limit` (default 3, apart
  from `fix.limit`) configure it.
  See [docs/publishing.md](docs/publishing.md#decision-requests).
- `major-version-conflicts` advises how to resolve a conflict: upgrade the
  parent library, or allow the conflict with an ignore rule.
- The dry-run and publish summaries count decision requests and list
  dismissed ones, and suggest `fix.guarded.publish` for targets a guard
  blocked.
- `pkg/sdk`: `ChangeRequestSpec.Draft`, `ChangeRequest.Draft`, the `merged`
  state, `DraftError`, and the optional `ClosedChangeRequestFinder` platform
  and `GuardAdvisor` analyzer interfaces; all additive. The GitHub and GitLab
  plugins implement drafts, the merged state and the closed lookup.
  The SDK version is now 0.5.0.

### Fixed

- GitHub releases carry their CHANGELOG.md section as release notes
  (0.4.0 and 0.5.0 were published without notes).

## [0.5.0] - 2026-12-05

### Added

- `major-version-conflicts` analyzer (enabled by default): reports packages
  resolved to another major version than a library in the graph asks for,
  as low-severity `compatibility` findings without remediations. Requested
  versions come from npm and Yarn lockfiles, NuGet `project.assets.json`,
  `go mod graph`, for Maven and sbt the libraries' published POMs, and for
  pnpm the npm registry metadata.
  See [docs/analyzers/major-version-conflicts.md](docs/analyzers/major-version-conflicts.md).
- `fix.guards` (default `[major-version-conflicts]`): analyzers whose new
  findings reject a change during verification, in both verification modes.
- Vulnerability findings of transitive packages list `pinConflicts` when the
  fixed version is on another major than a library asks for, and the
  recommendation points to upgrading the library instead.
- sbt reads published POMs and npm reads registry metadata, so for sbt,
  npm, Yarn and pnpm projects too Deepward finds the release of a direct
  dependency that brings a fixed transitive version.
- SDK 0.4.0: `deps.Edge.Requested`, `deps.RequestedBy`, `deps.SameLine`,
  `deps.Line`, `deps.RequestedLine`, `deps.ParseRequirement` (with
  `Contains` and `Highest`), `sdk.KindCompatibility`, `sdk.Remediation.Last`, and
  `mavenrepo.Resolver` (the effective-POM resolver, moved from the maven
  plugin).

### Changed

- **BREAKING (deepward fix):** `deepward fix` no longer proposes changes
  that move a package to another major version than a library in the graph
  asks for (for example pinning `snakeyaml` 2.0 under
  `jackson-dataformat-yaml`). Such targets are listed
  as manual with the conflict as the reason; allow a checked conflict with an
  ignore rule on `major-version-conflict`, or set `fix.guards: []` for the
  previous behavior. A conflicting pin is tried after the ancestor upgrades
  even with `fix.transitive: pin`.
- Scans report existing major version conflicts as new low-severity
  findings; they do not affect a `failOn` of `medium` or higher.
- **BREAKING (SDK):** `deps.Edge` has a third field, so unkeyed
  `deps.Edge{from, to}` literals no longer compile; use field names.
- The ancestor probe of the dependency-vulnerabilities analyzer resolves
  npm and Cargo ranges to the highest published version they allow.

### Fixed

- POMs declaring `ISO-8859-1` (such as `org.apache.commons:commons-parent`)
  are read instead of failing with an encoding error, so their dependencies
  and managed versions count for Maven and sbt.

## [0.4.0] - 2026-11-27

### Added

- `fix.title`: change request titles from patterns per kind of request
  (`security`, `pin`, `update`, `group`) with placeholders such as `{name}`,
  `{from}`, `{to}`, `{severity}` and `{project}`, for example Conventional
  Commits. An empty `{project}` at the repository root disappears with the
  brackets or preposition around it, `[unverified]` and `(not built)` are
  always kept, and the commit subject follows a pattern title.
- Modules of multi-module builds. Maven reactors with more than one module
  and sbt builds with more than one subproject report their members as
  modules: dependency paths start at a module, every package records its
  scope in each module (a test library is no longer shown as `compile`), and
  vulnerability and outdated findings list the affected modules and point at
  the declaring line in the module's own manifest. The HTML report shows the
  modules, makes them searchable and draws paths from them; change request
  descriptions list the modules of each change. Finding fingerprints do not
  change, so ignore rules keep working.
- SDK 0.3.0: module nodes in the dependency graph (`deps.KindModule`,
  `deps.ModuleID`, `Node.Kind`, `Node.Modules`, `Graph.Modules`,
  `Graph.ModuleRefs`, `Graph.DeclaringModule`) and `PackageLocation.Modules`.
  Graphs without modules are unchanged.
- Batch verification (`fix.verify: batch`, the default): `deepward fix`
  verifies independent changes of different change requests in one graph
  rebuild per round instead of one rebuild per alternative, splits a batch
  that breaks the build in halves until the breaking change is found, and
  verifies changes that break only together one by one. On a Maven reactor
  with a dozen vulnerable packages this cuts verification from a dozen or
  more `mvn dependency:tree` runs to one or two. `fix.verify: each` keeps the
  previous verification.
- The `fixes verified` log line reports `graphBuilds`, the number of graph
  rebuilds verification needed.
- SDK: `Remediation.Affects`, the packages a remediation may alter, which
  decides which changes can share a batch, and `Graph.Affected` to compute it
  (additive). The vulnerability and outdated analyzers fill it.

### Changed

- **BREAKING (post tasks):** `fix.postTasks` run once per change request,
  after its changes are verified and before they are committed, in a copy
  that holds only that request's changes, like Renovate's
  `postUpgradeTasks`. They no longer run before each verification, so
  verification does not see their output, and a failing task drops the
  change request instead of making Deepward try the next alternative.
  Migration: a task whose output must be verified (for example a lockfile a
  tool regenerates) is no longer supported; lockfiles of npm, pnpm, Yarn and
  Cargo are regenerated by Deepward and still verified.
- A cancelled `deepward fix` returns an error instead of a plan built from
  interrupted verification.
- **BREAKING (NuGet):** a NuGet project is now bounded by the nearest
  `Directory.Packages.props` above a project file, else by the nearest `.sln`
  or `.slnx` above it that lists it, else by its directory, and its project
  files are modules. Restore runs once per solution instead of once per
  project file, a vulnerable package is reported and fixed once per solution,
  and a pin of a transitive package goes to the modules it enters through (or
  to `Directory.Packages.props` with central transitive pinning). Migration:
  project IDs and change request branches change, so open requests of the old
  per-directory projects are closed with a comment and replaced by new ones on
  the first run; settings under `projects.<dir>` for a project-file directory
  must move to the new project directory; finding fingerprints change, so
  SARIF alerts in code scanning are reopened once.
- Open change requests of projects that became part of a larger project are
  closed with a comment naming the new project.
- SDK: `PackageChange.Targets` and `Graph.EntryModules` (additive).
- The `modules` (Maven) and `projects` (sbt) attributes of direct
  dependencies in the dependency graph are replaced by `Node.Modules`.
- In graphs with modules, `paths` in findings start with a module ID
  (`module:...`); `PackageLocation.Modules` maps it to the module name.

## [0.3.0] - 2026-11-27

### Added

- `fix.transitive`: `upgrade` (default) or `pin`, which change is tried
  first for a vulnerable transitive dependency; the other is tried when the
  first does not pass verification.
- `fix.postTasks`: commands run in the copy of the project after each change
  and before verification, like Renovate's `postUpgradeTasks`; their changes
  to the files matching `files` (globs with `**`) go into the change
  request, other changes are undone, and a failing task rejects the change.
- `fix.unverified.publish`: changes after which the targeted findings are
  still reported, but the project builds, get a merge/pull request titled
  `[unverified]`, labeled `deepward-unverified`, with a warning, the reason
  and a command to inspect the dependency tree.

### Changed

- The HTML report has a new, compact layout: fixed-width tables with
  identifiers in a monospace font that never wrap, the package namespace
  muted, short severity labels with one colored dot per advisory, dependency
  paths as chains that end in the highlighted vulnerable package, advisories
  as a small table inside each row with descriptions and references folded,
  a one-line summary, a sticky toolbar with section links, filters,
  expand/collapse all, and `/` to search.
- Rejected changes are logged as warnings (`change rejected`) with the
  reason, and the summary says how to publish them as unverified, so failed
  verifications no longer pass silently.

## [0.2.1] - 2026-11-26

### Added

- `fix.minSeverity` and `fix.kinds` choose which findings get merge/pull
  requests, for example only critical vulnerabilities; `deepward fix
  --min-severity` overrides the severity for one run. Open requests of the
  findings left out are kept as they are, not closed.
- Progress logs on stderr for `deepward scan` and `deepward fix`: projects,
  dependency graphs, analyzers and every change being verified, with
  durations. The new `log` section sets `level`, `format` and `progress`.
- `fix.concurrency` (default 2): change groups are verified in parallel.

### Changed

- `deepward fix` copies each project once per worker and reuses the copy for
  all of its change groups, instead of copying the project for every group.
- `--log-format` no longer defaults to `text` explicitly, so `log.format` in
  the configuration applies when the flag is not given.

## [0.2.0] - 2026-11-26

### Changed

- The HTML report shows one row per vulnerable package version, with all of
  its advisories inside, instead of one row per advisory. JSON and SARIF still
  carry one finding per advisory, so suppressions and the quality gate are
  unchanged.
- For a transitive vulnerability, the closest direct dependency is now the
  one recommended for an upgrade (it used to be the alphabetically first one).
- SDK 0.2.0: `deps.Graph.DirectAncestors` returns the closest ancestors
  first instead of sorting them by ID.

### Added

- Maven: the recommendation for a transitive vulnerability names the oldest
  version of the direct dependency whose published POM brings a fixed version
  (`ancestorUpgrade` in the finding properties), and `deepward fix` tries that
  version first. When no release brings a fix, or the direct dependency is not
  in any configured repository, the report says so and recommends a pin.
- SDK: `deps.DependencyLister`, optionally implemented by version registries,
  lists the dependencies a published package version declares.

### Removed

- Build provenance attestations of release archives and the container image:
  GitHub does not offer them for this repository on its current plan.
  Verify downloads with `checksums.txt`.

## [0.1.0] - 2026-11-26

First public release.

### Added

- `deepward scan`: dependency graphs from the native build tools and
  lockfiles of Maven, sbt, NuGet, npm, Yarn, pnpm, Go modules and Cargo,
  including transitive dependencies.
- Vulnerability analysis with data from OSV.dev (online and offline with
  `deepward db update`) and the GitHub Advisory Database. Data licenses are
  checked and credited in every report.
- Outdated dependency detection with patch, minor and major updates and
  per-package policies.
- Go modules that are resolved but not compiled for the target platforms are
  reported as "not built": real severity and fixes, shown apart, excluded from
  the quality gate.
- HTML, JSON and SARIF reports; CycloneDX SBOM output; `deepward report`
  renders reports from a saved JSON result.
- Quality gate (`failOn`), ignore rules with reasons and expiry dates.
- `deepward fix`: edits verified by rebuilding the graph, for direct and
  transitive dependencies (ancestor upgrades or pins), with lockfiles
  regenerated by the project's package manager.
- `deepward fix --publish`: GitLab merge requests and GitHub pull requests,
  one per package or batched per type or project (`fix.grouping`), on
  configurable branches (`fix.branch`), with limits, labels and pause on
  human commits. The update of a package is merged into its security fix.
- Toolchain with config path, wrapper, `PATH`, container and
  checksum-verified download resolvers; setup steps; config-only integrations
  of external checkers with SARIF import; `deepward doctor`.
- Public plugin SDK (`pkg/sdk`) and an entry point for custom binaries
  (`pkg/app`).
- Release binaries for Linux, macOS and Windows (amd64 and arm64), a
  container image at `ghcr.io/deepward-oss/deepward`, SBOMs and build
  provenance attestations.

[Unreleased]: https://github.com/deepward-oss/deepward/compare/v0.6.1...HEAD
[0.6.1]: https://github.com/deepward-oss/deepward/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/deepward-oss/deepward/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/deepward-oss/deepward/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/deepward-oss/deepward/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/deepward-oss/deepward/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/deepward-oss/deepward/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/deepward-oss/deepward/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/deepward-oss/deepward/releases/tag/v0.1.0
