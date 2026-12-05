# Tasks

## 1. SDK

- [x] 1.1 Add `Edge.Requested` (`json:"requested,omitempty"`) to `pkg/sdk/deps/graph.go`, keeping the first non-empty value when `NewGraph` deduplicates edges; verify with graph tests for deduplication and JSON round trip
- [x] 1.2 Add `deps.SameLine(eco, requested, resolved) (same, known bool)` with range parsing for npm/Cargo semver ranges and Maven/NuGet interval notation, moving the npm range parser from `plugins/ecosystem/npm/domain` into `pkg/sdk/deps` (the npm plugin then imports it); verify with table tests: Maven `1.33`/`2.0`, NuGet `[9.0.1, )`/`13.0.3`, npm `^0.21.1`/`0.27.2`, `^1.0.0 || ^2.0.0`/`2.3.0`, Go `v0.9.0`/`v1.2.0`, unparsable range → `known=false`
- [x] 1.3 Add `deps.RequestedBy(ctx, project, g, registry, nodeID)` returning each parent package with its requested version, taken from the edge or else from `DependencyLister` at the parent's resolved version, memoized per graph; root and module parents are left out; verify with tests on `depstest` graphs with and without a lister
- [x] 1.4 Add `sdk.KindCompatibility` and `Remediation.Last`, and describe both, `Edge.Requested` and `RequestedBy` in `docs/plugins.md`; verify with `go test ./pkg/sdk/... ./test/docs`

## 2. Requested versions from ecosystems

- [x] 2.1 npm, pnpm and Yarn: fill `Requested` from the dependency ranges of lockfile package entries in `plugins/ecosystem/npm/domain/tree.go` (npm and Yarn; pnpm lockfiles keep only resolved versions, so the npm plugin implements `DependencyLister` from the registry metadata, and the ancestor probe resolves ranges to the highest published version they allow); verify with fixture tests for `axios` → `follow-redirects ^1.14.0` in the npm and Yarn lockfile formats and registry tests for pnpm
- [x] 2.2 NuGet: fill `Requested` from the dependencies of `project.assets.json` targets in `plugins/ecosystem/nuget/domain/assets.go`; verify with the existing assets fixtures
- [x] 2.3 Go: fill `Requested` from `go mod graph` in `plugins/ecosystem/golang/domain/domain.go`; verify with the existing graph fixtures
- [x] 2.4 sbt: implement `DependencyLister` through `pkg/sdk/deps/mavenrepo` for the repositories the project resolves against, keeping Scala suffixes in the keys; verify with a recorded POM test for a `_2.13` artifact

## 3. The major-version-conflicts analyzer

- [x] 3.1 Create `plugins/analyzer/majorconflict` (ID `major-version-conflicts`, project scope, requires the dependency graph, enabled by default) and register it in `plugins/all`; emit one `compatibility` finding per (package, parent) conflict with rule `major-version-conflict`, severity `low`, package location and paths, properties `package`, `parent`, `requested`, `resolved`, and the message `<pkg> <resolved> is resolved, but <parent> <version> asks for <requested>`; verify with analyzer tests for the snakeyaml, same-line, module-declaration and unknown-POM scenarios (one warning per project)
- [x] 3.2 Make the fingerprint depend on project, package, parent and the two compatibility lines; verify that `snakeyaml` 2.0 → 2.2 under a parent asking for 1.33 keeps the fingerprint, and that an ignore rule on `major-version-conflict` with a purl suppresses it
- [x] 3.3 Add a docs page for the analyzer (what it checks, lines per ecosystem, how to allow a conflict, Cargo not checked) and list it in `docs/plugins.md`; verify with `go test ./test/docs`

## 4. Version selection in dependency-vulnerabilities

- [x] 4.1 In `plugins/analyzer/depvuln`, compare the fixed version of a transitive package with `RequestedBy`, ignoring conflicts the current version already has; set `pinConflicts`, extend the recommendation, and mark the pin remediation `Last`; verify with tests for the three scenarios of "Conflicts of the fixed version"
- [x] 4.2 Honor `Remediation.Last` in `Engine.ordered` after `fix.transitive`; verify with an engine test where `fix.transitive: pin` and a `Last` pin put the pin after the upgrades

## 5. Guards in verification

- [x] 5.1 Add `fix.guards` to `internal/engine/config.go` (default `[major-version-conflicts]` when unset, `[]` disables) and the JSON schema; drop guards that are not enabled analyzers with a warning; collect baseline guard fingerprints per project in `PlanFixes`; verify with config tests (default, empty, unknown analyzer warning)
- [x] 5.2 Run guards in every verification rescan and apply ignore rules to those scans; add a guard verdict to `verify` (`each` mode) that is never `remaining`; verify with engine tests using a fake guard analyzer: a new guard finding rejects, a baseline one does not, a suppressed one does not, and `fix.guards: []` accepts
- [x] 5.3 In `check` (`batch` mode), attribute new guard findings to applied units by `Affects` and give matched units guard verdicts; return unmatched new guard findings as a batch failure so `verifySlots` bisects, and give the unit found at the bottom a guard verdict; verify with engine tests: one conflicting pin among eight needs no extra rebuild, an unattributable conflict is found by bisection, and both modes produce identical plans
- [x] 5.4 Report a target whose last rejection came from a guard as a `ManualFix` with the guard finding's message as the reason, not as `verification-failed`; verify with engine tests for both modes

## 6. End to end and docs

- [x] 6.1 Add an e2e fixture where the only fix of a transitive Maven package is the next major and a library in the graph asks for the old one (extend `test/e2e/fakemvn` with that library's POM); assert the scan reports `pinConflicts`, `deepward fix` reports the target as manual with the conflict message, and with an ignore rule the pin is proposed; verify with `go test ./test/e2e`
- [x] 6.2 Update `docs/configuration.md` (`fix.guards`, ignoring `major-version-conflict`), `docs/publishing.md` (guards in the verification steps) and `CHANGELOG.md` under `[Unreleased]` (new analyzer, guards, `pinConflicts`, SDK additions, behavior change for fixes crossing a major); verify with `go test ./test/docs`
- [x] 6.3 Run `make lint`, `make cover-check` and `make integration`; check that the real npm, NuGet and Maven fixtures show no unexpected conflicts and that their fixes are unchanged
