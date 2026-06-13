# Contributing

Thanks for contributing! This repo is a production-grade template, so we hold
PRs to a production bar. New here? Start with
[`docs/guides/onboarding.md`](docs/guides/onboarding.md).

## Workflow

1. **Branch** from `main`: `feat/<scope>-<short-desc>` / `fix/...` / `docs/...`.
2. **Develop** against the local stack: `make up` then `make run-user`.
3. **Validate locally**: `make ci` (tidy + vet + lint + test). Add tests for new behavior.
4. **Open a PR** using the template. Fill in the *why*, not just the *what*.
5. **Green CI + 1 CODEOWNER approval** required to merge. Squash-merge.

## Commit messages — Conventional Commits

```
<type>(<scope>): <summary>

<body — the why>

BREAKING CHANGE: <if any>
```

`type ∈ {feat, fix, perf, refactor, docs, test, build, ci, chore, revert}`.
Releases and the changelog are derived from these (see the release workflow).

## Code standards

- **Architecture**: respect the hexagonal layering — `domain` has zero
  infrastructure imports; dependencies point inward (see
  [`docs/adr/0001-hexagonal-architecture.md`](docs/adr/0001-hexagonal-architecture.md)).
- **Errors**: wrap with `%w`, use `pkg/errors` typed errors at boundaries.
- **Context**: every I/O call takes a `context.Context` (first arg).
- **Logging**: structured only (`slog`); never log secrets or PII.
- **Tests**: table-driven; `-race` must pass; integration tests behind the
  `integration` build tag.
- **Formatting**: `make fmt` (gofumpt + goimports). CI enforces it.

## Architecture changes

Anything that changes a boundary, a dependency, or an operational contract
needs an **ADR** in [`docs/adr/`](docs/adr/). Copy `0000-template.md`.
