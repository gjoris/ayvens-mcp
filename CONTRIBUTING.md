# Contributing

Thanks for helping. This project is small and strict: every change is
test-driven, and CI only passes with 100% line and function coverage.

## Workflow

1. **Issue first.** Describe the bug or feature in a GitHub issue.
2. **Branch** from `main`, for example `fix/<topic>` or `feat/<topic>`.
3. **Behaviour first (BDD).** For a change in what a tool does, add or adapt a
   Gherkin scenario in [`features/`](features). Steps live in `bdd_test.go`. The
   scenarios run against the real server and a fake Ayvens site
   (`service_test.go`), never against the network.
4. **Test first (TDD).** Write a failing unit test, then the code that makes it
   pass, then refactor.
5. **Run the checks** that CI runs:

   ```bash
   gofmt -l .                # must print nothing
   go vet ./...
   ./scripts/coverage.sh     # all tests with -race, fails below 100% coverage
   ```

6. **Open a pull request** with `Closes #<issue>` in the description. Squash-merge
   once CI is green.

## Commits

- [Conventional Commits](https://www.conventionalcommits.org/), one line, one logical
  change per commit: `feat: ...`, `fix: ...`, `test: ...`, `docs: ...`, `ci: ...`,
  `refactor: ...`, `chore: ...`.
- Use your GitHub noreply address as commit email.

## Fixtures and site data

- `testdata/` holds real Ayvens pages. When the site changes, save a fresh page
  with a plain desktop User-Agent and add a test that fails on the old parser.
- Downloaded pages are untrusted data. Parse them, never execute them.
- Do not add personal data. License plates on public listings are fine.
- `AYVENS_LIVE=1 go test -run TestLiveSmoke -v ./...` checks the live site. CI runs
  it every Monday.

## Releasing

Versions follow [Semantic Versioning](https://semver.org/):

- **MAJOR:** an incompatible change to tool names, parameters or result fields
- **MINOR:** a new tool, parameter or field
- **PATCH:** a fix

To release:

1. Make sure `main` is green and every issue planned for the release is closed.
2. Tag `main` and push the tag:

   ```bash
   git checkout main && git pull
   git tag -a v1.2.3 -m "v1.2.3"
   git push origin v1.2.3
   ```

3. The [release workflow](.github/workflows/release.yml) runs the full test suite with
   the coverage gate. It then builds `ayvens-mcp` for macOS and Linux (arm64 and
   amd64), with the version stamped in, and publishes a GitHub release with the
   archives, `SHA256SUMS` and release notes generated from the merged PRs.
4. Check the release page, and install it locally (see the README).
