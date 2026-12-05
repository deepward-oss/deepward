# Design

## Context

See proposal.md for the motivation. Today a transitive finding gets its fixed version from `domain.FixedVersion` (the lowest version above the current one that no advisory affects, whatever its major) and remediations from `depvuln.remediations`: an ancestor upgrade found by `probeAncestor` (which follows published POMs through `deps.DependencyLister`), or blind ancestor candidates, then a pin. `fix.transitive` orders upgrades and pins. `deepward fix` verifies each alternative by rescanning a copy of the project (`Engine.verify` in `each` mode, `Engine.check` per batch in `batch` mode, with bisection in `verifySlots` when a batch does not build) and accepts a change when the project builds and the targeted fingerprints are gone (`judge`). Nothing looks at what the other libraries in the graph ask for.

The graph model has no requested versions: `deps.Edge` is `{From, To}`. The build outputs differ in what they keep. npm and Yarn lockfiles and NuGet `project.assets.json` keep each package's dependency ranges (pnpm lockfiles keep only resolved versions, so pnpm reads the ranges from the npm registry metadata through `DependencyLister`), `go mod graph` prints required versions, and Cargo.lock keeps none. `mvn dependency:tree` and the sbt report keep only resolved versions, but `maven.Plugin.Dependencies` already reads what a published POM asks for, with parents, properties and BOMs, and caches it.

`internal/engine` must stay check-agnostic, so the dependency knowledge has to live in an analyzer, and the engine may only compare findings, fingerprints and the opaque `Affects` keys.

## Goals / Non-Goals

**Goals:**
- `deepward fix` never publishes a change that moves a package to another major than a library in the graph asks for, unless the user allows that conflict.
- The check covers every kind of change, including side effects of ancestor upgrades, and works in both verification modes without extra rebuilds in the common case.
- Scans show existing conflicts, and transitive findings say up front when the only pin crosses a major.

**Non-Goals:**
- API-level compatibility checks within a major line.
- Picking another ancestor release to avoid a conflict that it brings.
- Cargo (no conflicts can be introduced, see the proposal).

## Decisions

**Requested versions on edges.** `deps.Edge` gains `Requested string` (`json:"requested,omitempty"`), kept by `NewGraph` deduplication: the first non-empty value wins. npm (`domain/tree.go`), NuGet (`domain/assets.go`) and Go (`domain/domain.go`, from `go mod graph`) fill it. Maven and sbt do not, because their tools do not print it. Alternative: run `mvn dependency:tree -Dverbose` to get "version managed from". Rejected: the output depends on the plugin version, and the verbose tree is much larger and slower on big reactors.

**Requested versions from POMs.** For an edge without `Requested` whose parent is a package, the analyzer asks the project's `VersionRegistry`, if it implements `DependencyLister`, for the parent's dependencies at its resolved version. Maven already implements it. sbt gets the same through the `mavenrepo` client, which it can use for the repositories it already resolves against (`Scala` names keep their `_2.13` suffix in the key). Results are memoized per run, and the POMs are cached on disk with the registry TTL, so verification rescans read no new POMs except for versions that a change introduced. In offline mode, POMs that are not cached are unknown, and the analyzer reports one warning per project.

**Compatibility lines.** `deps.SameLine(eco, requested, resolved) (same, known bool)` in `pkg/sdk/deps/version.go`. It parses requested as a version or as a range in the ecosystem's syntax (npm/Cargo semver ranges, NuGet and Maven interval notation). A range with an explicit upper bound that contains resolved is compatible. Otherwise it compares lines: the first numeric segment for Maven, NuGet and Go (Go majors ≥ 2 are different module paths and never meet, so in practice only `v0` → `v1` is reported), and caret lines for npm and crates.io. If requested cannot be parsed, `known` is false and the edge is skipped. The npm range parsing reuses what `plugins/ecosystem/npm/domain` uses to rewrite ranges, moved to `pkg/sdk/deps` so the analyzer does not import an ecosystem plugin.

**The `major-version-conflicts` analyzer** (`plugins/analyzer/majorconflict`, project scope, requires the dependency graph fact, enabled by default) walks edges whose `From` is a package node, not the root or a module. For each conflict it emits one finding per (package, parent) pair: kind `compatibility` (new `sdk.KindCompatibility`), rule `major-version-conflict`, severity `low`, the package location with paths as `depvuln` does, and properties `package`, `parent`, `requested`, `resolved`. Its message is `<pkg> <resolved> is resolved, but <parent> <version> asks for <requested>`. Its fingerprint is built from project, package name, parent name, requested line and resolved line, through the finding's fingerprint key, so moving within the same conflicting line keeps its identity. Low severity keeps existing `failOn: medium|high` gates unchanged. The findings have no remediations, so `deepward fix` never targets them.

**Selection in `depvuln`.** A small shared helper (`deps.RequestedBy(ctx, project, g, registry, nodeID) []Request`), used by both analyzers, returns each parent package of a node with its requested version (edge value or POM). In `findings`, for a transitive node with a fix, the analyzer compares `fixed` with every request. The current version is compared too, so conflicts that already exist are not blamed on the pin. New conflicts go into `pinConflicts` and into the recommendation, and `remediations` gets a flag that makes the engine order the pin last. The flag is `Remediation.Last bool`, honored by `Engine.ordered` after applying `fix.transitive`; it is generic ("try this alternative last"), so the engine stays check-agnostic. Alternative: drop the conflicting pin. Rejected, because an ignore rule may allow the conflict, and the analyzer does not know the engine's guards. The pin then costs one verification and is rejected by the guard when the conflict is not allowed.

**Guards in verification.** `FixConfig.Guards []string` (`yaml:"guards"`, default `["major-version-conflicts"]` when unset, `[]` disables). At the start of `PlanFixes`, guards that are not enabled analyzers are dropped with a warning, and the fingerprints of the remaining guards' findings in the baseline scan (`res.Findings`, per project, suppressed or not) are collected. `rescan` callers append the guard IDs to `analyzersOf(findings)`, so the memo key covers them. A new function `guardFindings(scan, p, baseline)` returns the unsuppressed guard findings of the project whose fingerprints are not in the baseline. Ignore rules are applied to verification scans as to the main scan, so suppression works without special cases.

- `each` mode: `verify` checks build failure, then guard findings, then `judge`. Any new guard finding rejects the change with `verdict{why: msg, guard: true}`. `remaining` is false, so a change rejected by a guard never becomes an unverified candidate.
- `batch` mode: in `check`, after the build succeeds, every new guard finding is matched against the applied units. A unit matches when its `alt.Affects` contains the version-less purl of one of the finding's package locations. Matched units get a guard verdict; the other applied units are judged as today. If some new guard finding matches no unit, `check` returns it as a batch failure (`why` = its message, plus a `guard` mark) and `verifySlots` bisects exactly as for a build failure. The single unit at the bottom of the bisection gets a guard verdict, not "the project no longer builds". Matching first keeps the common case (a pin or upgrade conflicting on a package it declares) at zero extra rebuilds. Bisection handles side effects that `Affects` does not predict. Accepted changes of earlier rounds are in the copy, so their guard findings already appear in the round's scans. Those changes pass only if they introduce no conflict, so a later round sees no new finding from them.

**Manual report.** `attempt` and the batch settle step keep the last verdict per target. When it is a guard verdict, the outcome becomes a `ManualFix` whose reason is the guard finding's message, prefixed with `major version conflict:` taken from the finding's title, not hard-coded in the engine. It is not reported as `verification-failed`. That matches the user's choice: the decision to allow a conflict is a human one, made with an ignore rule.

**Performance.** No extra rebuilds in the common case. Analyzer cost is one map lookup per edge plus POM reads for Maven and sbt parents. Those reads are the same POMs `depvuln` already reads for ancestors, and the shared memo serves both analyzers.

## Risks / Trade-offs

- [Existing projects gain many `compatibility` findings, for example Maven BOM-managed versions that older libraries ask for] → severity `low`, no fix attempts, documented; users can disable the analyzer, or suppress per package, and conflicts that already exist never reject fixes.
- [False positives where a library supports several majors but its POM names the old one (common in Maven)] → the change becomes manual with a precise reason; an ignore rule allows it once and for all.
- [POMs of internal libraries that are in no configured repository] → those edges are skipped with a warning, the same limit as the ancestor probe.
- [Attribution by `Affects` can reject a unit for a conflict another unit caused, when both declare the package] → independent units never share declared packages (that is how batches are built), so this cannot happen within a batch; same-group units are published together and rejected together, which matches what would be published.

## Migration Plan

Additive. On upgrade, scans show the new findings, and fixes that crossed a major become manual. `fix.guards: []` restores the old behavior. The CHANGELOG entry under `[Unreleased]` calls out both.
