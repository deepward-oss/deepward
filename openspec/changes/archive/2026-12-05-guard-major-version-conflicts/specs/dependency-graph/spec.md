# Spec Delta

## ADDED Requirements

### Requirement: Requested versions on edges
An edge from a package to its dependency SHALL carry the version or range that the package asks for (`requested`) when the build output records it: the dependency ranges of package entries in npm and Yarn lockfiles, the dependency ranges of `project.assets.json` targets for NuGet, and the required versions of `go mod graph` for Go. Edges from the project root and from modules, and edges whose requested version the build output does not record, SHALL leave it empty.

#### Scenario: npm lockfile entry
- **WHEN** `package-lock.json` has `node_modules/axios` with `"dependencies": {"follow-redirects": "^1.14.0"}`
- **THEN** the edge from `axios` to `follow-redirects` has `requested` `^1.14.0`

#### Scenario: NuGet package dependency
- **WHEN** the target `Microsoft.Extensions.Logging/6.0.0` in `project.assets.json` depends on `Microsoft.Extensions.Options` `6.0.0`
- **THEN** the edge between them has `requested` `6.0.0`

#### Scenario: Maven tree
- **WHEN** the graph comes from `mvn dependency:tree`, which prints only resolved versions
- **THEN** edges have no `requested` value
