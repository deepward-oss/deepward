# Versioning

Deepward follows [Semantic Versioning 2.0](https://semver.org/spec/v2.0.0.html).
Releases are Git tags `vMAJOR.MINOR.PATCH`, for example `v0.1.0`. Deepward
prints versions without the `v`: `deepward version` shows
`deepward 0.6.0 (commit …, built …, sdk 0.5.0)`. `deepward --version` prints
the same line.

## Before 1.0

Deepward is in its `0.x` series:

- a **minor** release (`0.2.0`) may contain breaking changes;
- a **patch** release (`0.1.1`) contains only fixes and never breaks
  anything listed below;
- only the latest minor release gets fixes.

Breaking changes are listed under "Changed" or "Removed" in the
[changelog](../CHANGELOG.md) with what to do. Where possible, the old
behavior keeps working with a deprecation warning for one minor release.

From `1.0.0` on, breaking changes need a new major version.

## What the version covers

These are the public interface. Breaking changes to them follow the rules
above:

- commands, flags and exit codes of the CLI ([cli.md](cli.md));
- keys and values of `deepward.yaml` ([configuration.md](configuration.md),
  [schema](../schema/deepward.schema.json));
- the JSON result: its fields can be added in any release, while removing
  or changing a field raises `schemaVersion`;
- the SARIF output and the `not-built` tag;
- branch names, labels and the metadata marker of change requests, so open
  requests keep being updated after an upgrade;
- the Go packages `pkg/sdk`, `pkg/sdk/...` and `pkg/app`.

Not covered: report layout and wording, log messages, the order of findings
with the same severity, Go packages under `internal/` and `plugins/`.

## Other version numbers

| Number | Where | Changes when |
|--------|-------|--------------|
| `schemaVersion` | JSON result | a field is removed or changes meaning |
| SDK version | `deepward version`, `sdk.SDKVersion` | the plugin contracts change; plugins built for another SDK version may not compile |
| plugin version | `deepward plugins list` | built-in plugins show the Deepward version; third-party plugins show their own |

## Releasing

Releases are automatic. Every push to `main` (a merge from `develop`) runs
the `auto-release` workflow, which reads the "Unreleased" section of
`CHANGELOG.md` and picks the version from the kinds of changes listed there:

| Entries under "Unreleased" | Before 1.0 | From 1.0 on |
|----------------------------|------------|-------------|
| only "Fixed" and "Security" | patch (`0.6.1`) | patch |
| any "Added", "Changed", "Deprecated" | minor (`0.7.0`) | minor |
| any "Removed", or an entry marked `**Breaking**` | minor | major (`2.0.0`) |
| none | no release | no release |

The workflow then:

1. runs `make cover-check`;
2. moves the entries to a new `## [X.Y.Z] - YYYY-MM-DD` section, updates the
   links at the bottom and the version in `README.md` and this page
   (`go run ./internal/tools/release -from vX.Y.Z` shows the result without
   writing anything);
3. commits "Release X.Y.Z" to `main`, tags it `vX.Y.Z` and pushes both;
4. runs the `release` workflow, which runs the tests, builds the binaries,
   archives, checksums, SBOMs and the container image with GoReleaser and
   publishes the GitHub release with the changelog section as notes;
5. merges `main` back into `develop`, if `develop` exists on origin.

So a change that should ship needs a changelog entry under the right
heading; a change without one (CI, refactoring, docs) is merged without a
release. To release with another level, run `auto-release` by hand
(Actions → auto-release → Run workflow) and pick `patch`, `minor` or
`major`. The SDK version (`sdk.SDKVersion`) is not changed automatically:
raise it in the change that alters the plugin contracts.

A release can still be made by hand: move the entries as in step 2, commit,
then tag and push:

```sh
git tag -a vX.Y.Z -m "vX.Y.Z"
git push origin vX.Y.Z
```

Tags with a pre-release suffix (`v0.2.0-rc.1`) are published as
pre-releases and do not move the `latest` and `X.Y` image tags.
