# Versioning

Deepward follows [Semantic Versioning 2.0](https://semver.org/spec/v2.0.0.html).
Releases are Git tags `vMAJOR.MINOR.PATCH`, for example `v0.1.0`. Deepward
prints versions without the `v`: `deepward version` shows
`deepward 0.6.1 (commit …, built …, sdk 0.5.0)`. `deepward --version` prints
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
5. merges `main` back into `develop`, if `develop` exists on origin, with a
   token of the [release app](#release-app). If the merge conflicts, it
   opens a pull request `sync/vX.Y.Z` → `develop` to resolve by hand.

So a change that should ship needs a changelog entry under the right
heading; a change without one (CI, refactoring, docs) is merged without a
release. To release with another level, run `auto-release` by hand
(Actions → auto-release → Run workflow) and pick `patch`, `minor` or
`major`. The SDK version (`sdk.SDKVersion`) is not changed automatically:
raise it in the change that alters the plugin contracts.

### Release app

`develop` accepts changes only through pull requests with passing checks,
and `GITHUB_TOKEN` cannot bypass that. Step 5 therefore uses a GitHub App
that is the only bypass actor of the `develop` ruleset besides admins. Its
tokens are minted per run, expire after an hour, and are narrowed to
contents and pull requests of this repository.

One-time setup (an organization owner):

1. **Create the app**: organization settings → Developer settings → GitHub
   Apps → New GitHub App.
   - Name: e.g. `deepward-release`; Homepage URL: the repository URL.
   - Webhook: clear **Active**.
   - Repository permissions: **Contents: Read and write**, **Pull requests:
     Read and write**; nothing else.
   - Where can this GitHub App be installed: **Only on this account**.
2. **Generate a private key** on the app page (a `.pem` file is downloaded).
3. **Install the app** (Install App) on `deepward-oss` → **Only select
   repositories** → `deepward`.
4. **Store the credentials** in the repository (Settings → Secrets and
   variables → Actions): the variable `RELEASE_APP_CLIENT_ID` with the
   app's Client ID, and the secret `RELEASE_APP_PRIVATE_KEY` with the whole
   `.pem` file. Then delete the downloaded file.
5. **Allow the app to bypass the `develop` ruleset**: Settings → Rules →
   Rulesets → Develop → Bypass list → Add bypass → the app → Always allow.

Without the variable and the secret the step fails with a message saying
what is missing; the release itself is not affected. Rotate the key by
generating a new one, updating the secret and deleting the old key on the
app page.

### Releasing by hand

A release can still be made by hand: move the entries as in step 2, commit,
then tag and push:

```sh
git tag -a vX.Y.Z -m "vX.Y.Z"
git push origin vX.Y.Z
```

Tags with a pre-release suffix (`v0.2.0-rc.1`) are published as
pre-releases and do not move the `latest` and `X.Y` image tags.
