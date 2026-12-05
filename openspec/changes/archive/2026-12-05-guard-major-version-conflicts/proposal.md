# Proposal

## Why

`deepward fix` picks the lowest version that clears a package's advisories and accepts a change when the project still builds and the targeted findings are gone. Neither step looks at what the other libraries in the graph ask for. A pin through Maven `dependencyManagement`, a NuGet `PackageVersion` or an npm `overrides` entry, and an ancestor upgrade that brings a newer shared dependency, can move a package to a major version that some library was never built against (for example `snakeyaml` 1.33 → 2.0 under `jackson-dataformat-yaml`, which asks for 1.x). Resolving the graph and even compiling the project usually succeed, because the break is a missing method or class at run time. Such a change request looks verified but is very likely to break the application.

## What Changes

- Graph edges can carry the version or range the parent package asks for (`Edge.Requested`). npm, NuGet and Go fill it from the lockfile, `project.assets.json` and `go mod graph`. Maven and sbt leave it empty; their requested versions are read from the parents' published POMs, as the ancestor probe already does.
- New built-in analyzer `major-version-conflicts`: for every package whose resolved version is on a different compatibility line than a parent library asks for, it reports a `compatibility` finding naming the package, the parent and the requested version. Compatibility lines follow each ecosystem: the first number for Maven, NuGet and Go, and semver caret lines (`1.x`, `0.4.x`) for npm and crates.io. Edges from the project root and from modules are not checked, because they are the project's own declarations. The findings have severity `low` and no remediations.
- Version selection in `dependency-vulnerabilities`: when the fixed version of a transitive package conflicts with what its parents ask for, the finding says so (`pinConflicts`), the recommendation points to the ancestor upgrade instead of the pin, and the pin is tried last whatever `fix.transitive` says.
- Verification guards: `fix.guards` lists analyzers whose new findings reject a change. The default is `[major-version-conflicts]`. During verification, a change that introduces a guard finding that was not in the scan before the fix is rejected and the next alternative is tried. When no alternative passes, the target is reported as a manual change whose reason names the libraries and the majors they ask for. This applies to every kind of change: pins, ancestor upgrades, direct upgrades and merged outdated updates.
- Allowing a conflict: an ignore rule on rule `major-version-conflict` for the package suppresses the finding, and suppressed findings do not reject changes. `fix.guards: []` turns the guard off.
- `pkg/sdk`: `Edge.Requested`, `deps.SameLine`, `deps.RequestedBy`, the `compatibility` finding kind and `Remediation.Last` ("try this alternative last"); all additive.

## Capabilities

### New Capabilities

- `version-compatibility`: major version conflicts between the resolved version of a package and the versions its parent libraries ask for.

### Modified Capabilities

- `dependency-graph`: requested versions on edges.
- `vulnerability-analysis`: conflicts of the fixed version in transitive findings and the order of pins that conflict.
- `change-requests`: guard analyzers in verification, including batches, and manual reports for changes rejected by a guard.

## Impact

- `pkg/sdk/deps` (`Edge.Requested`, `SameLine`, `RequestedBy`), `pkg/sdk` (`KindCompatibility`, `Remediation.Last`).
- `plugins/ecosystem/npm`, `nuget`, `golang` (fill `Requested`), `plugins/ecosystem/sbt` (requested versions from POMs through the Maven repository client).
- New `plugins/analyzer/majorconflict`, registered in `plugins/all`.
- `plugins/analyzer/depvuln` (`pinConflicts`, recommendation, order of conflicting pins).
- `internal/engine` (`fix.guards`, guard findings in `verify`, `check` and bisection, manual reports). The engine compares analyzer findings and package keys only, so it stays check-agnostic.
- Users: scans gain low-severity `compatibility` findings for existing conflicts, which do not trip a `failOn` of `medium` or above. Some changes that were published before become manual. Maven and sbt scans read more POMs; they are cached like other registry metadata.
- Docs: `docs/configuration.md`, `docs/publishing.md`, `docs/plugins.md`, a page for the new analyzer, `CHANGELOG.md`.
- No new dependencies.

## Out of scope

- Detecting API breaks inside a major line (binary compatibility checks such as japicmp or `ApiCompat`).
- Cargo: its resolver keeps every requirement on a semver-compatible line and deepward only rewrites the project's own requirements, so no conflict can be introduced; Cargo edges stay unchecked.
- Choosing a different ancestor release to avoid a conflict that release brings; verification rejects it and the next alternative is tried.
