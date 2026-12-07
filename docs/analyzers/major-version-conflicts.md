# Major version conflicts

The `major-version-conflicts` analyzer reports packages whose resolved version
is on another major version line than a library that depends on them asks
for. Such a library was built against the other major, so it can fail at run
time with missing classes or methods even when the project resolves and
compiles. A typical case is a pin or an upgrade of a shared dependency:
`snakeyaml` pinned to 2.0 while `jackson-dataformat-yaml` 2.15.0 asks for
1.33.

The analyzer is enabled by default and runs on every project with a
dependency graph.

## What it checks

For every package in the graph and every parent **package** that depends on
it, the analyzer compares the version the parent asks for with the resolved
version. Edges from the project itself and from its modules are not checked:
they are the project's own declarations.

The requested version comes from the graph when the build output records it,
and otherwise from the parent's published metadata:

| Ecosystem | Requested versions |
| --- | --- |
| Maven, sbt | the parent's published POM (with its parents, properties and imported BOMs), read from the configured repositories and cached |
| npm, Yarn | the dependency ranges in the lockfile |
| pnpm | the dependency ranges in the parent's npm registry metadata (the lockfile keeps only resolved versions), read from the configured registries and cached |
| NuGet | the dependency ranges in `project.assets.json` |
| Go | the versions `go mod graph` prints |
| Cargo | not checked: Cargo keeps every requirement on a semver-compatible line, so no conflict can exist |

Edges whose requested version is unknown (for example a POM that is in no
configured repository, or an uncached POM in offline mode) are skipped, and
one `requested-version-unknown` warning per project says how many.

## Compatibility lines

Two versions are on the same line when:

- Maven, sbt, NuGet, Go: their first numbers are equal (`1.33` and `1.34`,
  but not `1.33` and `2.0`). In Go, majors from 2 on are different module
  paths, so in practice only `v0` → `v1` is reported.
- npm: they share the semver caret line, that is the major version, or
  `0.minor` for `0.x` versions, or `0.0.patch` for `0.0.x` versions
  (`^0.21.1` does not cover `0.27.2`).

A requested range with an explicit upper bound that contains the resolved
version is compatible (`^1.0.0 || ^2.0.0` and `2.3.0`, `[12.0, 14.0)` and
`13.0.3`). Otherwise the lowest version of the range is compared: a NuGet
minimum `[9.0.1, )` and a resolved `13.0.3` are on different lines.

## Findings

Each conflict is one finding of kind `compatibility` and rule
`major-version-conflict`, with severity `low` and no remediations, for
example:

```text
org.yaml:snakeyaml 2.0 is resolved, but com.fasterxml.jackson.dataformat:jackson-dataformat-yaml 2.15.0 asks for 1.33
```

Its properties name the `package`, the `parent`, the `requested` and
`resolved` versions and their lines. The fingerprint depends on the project,
the package, the parent and the two lines, not on the exact versions, so the
finding keeps its identity while versions move within the same lines. Low
severity keeps `failOn: medium` and higher unchanged.

`deepward fix` uses this analyzer as a guard: a change that introduces a new
conflict is rejected, and the next alternative is tried (see `fix.guards` in
[configuration.md](../configuration.md)).

## Decision requests

When every fix of a vulnerability is rejected because of a new conflict,
the target is listed as `manual`. With `fix.guarded.publish: true`, Deepward
publishes it instead as a draft decision request that carries the rejected
change (see [publishing.md](../publishing.md#decision-requests)). The
request quotes the conflict and gives this analyzer's advice:

- upgrade the parent library to a release that asks for the resolved line
  of the package (for example `jackson-dataformat-yaml` to a release that
  asks for `snakeyaml` 2.x), then run `deepward fix` again;
- if the parent works with the new major, add the ignore rule shown in the
  request to `deepward.yaml` and merge the request.

The advice is built from the finding alone; the analyzer does not look up
parent releases for it.

## Allowing a conflict

Many libraries work with several majors even though their POM names one.
When you have checked that a conflict is harmless, allow it with an ignore
rule; suppressed conflicts neither count in reports nor reject fixes:

```yaml
ignore:
  - id: major-version-conflict
    purl: pkg:maven/org.yaml/snakeyaml
    reason: jackson-dataformat-yaml 2.15 works with snakeyaml 2.x
```

To turn the analyzer off:

```yaml
plugins:
  major-version-conflicts:
    enabled: false
```
