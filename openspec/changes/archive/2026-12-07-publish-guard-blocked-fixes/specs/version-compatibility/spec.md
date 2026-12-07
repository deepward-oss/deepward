# Spec Delta

## ADDED Requirements

### Requirement: Advice for conflicts
`major-version-conflicts` SHALL give two pieces of advice for each conflict finding: upgrade the parent library to a release that asks for the resolved line of the package, naming the parent and that line; and, when the parent works with the new major, allow the conflict with a ready-to-paste ignore rule on rule `major-version-conflict` for the package. Giving advice SHALL NOT read registries or repositories.

#### Scenario: Pinned major under a library
- **WHEN** `snakeyaml` 2.0 conflicts with `jackson-dataformat-yaml` 2.15.0, which asks for 1.33
- **THEN** the advice suggests upgrading `jackson-dataformat-yaml` to a release that asks for `snakeyaml` 2.x, and shows an ignore rule with `id: major-version-conflict` and `purl: pkg:maven/org.yaml/snakeyaml`

#### Scenario: npm caret line
- **WHEN** `axios` 0.27.2 conflicts with a parent that asks for `^0.21.1`
- **THEN** the advice names the line `0.27.x` as the one the parent release must ask for
