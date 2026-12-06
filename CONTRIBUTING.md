# Contributing

Direct pushes are limited to the maintainer. Everyone else contributes through pull requests.

1. Fork the repository and clone your fork.
2. Create a topic branch from `develop` (not `main`).
3. Make your change and run the checks locally:
   - `make lint`
   - `make cover-check`
   - `make integration`
4. Open a pull request **against `develop`**. PRs against `main` will be retargeted.

CI (`lint`, `test`, `integration`) must pass before a PR can be merged. The first workflow run of a PR from a new contributor needs maintainer approval.

`main` only receives releases, merged from `develop` by the maintainer.
