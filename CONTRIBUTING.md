# Contributing

## Behaviour

The OpenBao web UI (the KV v2 pages) is the model for how lazybao behaves. Read the
[design](https://github.com/audunru/lazybao/issues/1) first. A deviation from the web UI needs a
written reason in the code or in the PR.

## Commits

Use [Conventional Commits](https://www.conventionalcommits.org/): `<type>(<scope>): <description>`.
semantic-release makes a release from the commits on `main`:

| Commit | Release |
|---|---|
| `feat` | minor |
| `fix` | patch |
| `perf` | patch |
| revert (`git revert`, or `revert:` with `This reverts commit <sha>.` in the body) | patch |
| `build(deps)` | patch |
| breaking change (`!` or `BREAKING CHANGE:`) | major |
| other types (`docs`, `chore`, `ci`, `test`, `refactor`, ...) | none |

## Before a pull request

```sh
go test -race ./...
golangci-lint run
```

CI also runs `go vet` and `govulncheck`.

## Dependencies

The dependency tree must stay small enough for one person to review. A new direct dependency
needs a reason in the PR description. The PR description also lists the transitive modules that
it adds. Get the list with a `go mod graph` diff:

```sh
start=$(git branch --show-current)
before=$(mktemp); after=$(mktemp)
git switch -q main && go mod graph > "$before"
git switch -q "$start" && go mod graph > "$after"
diff "$before" "$after"
rm -f "$before" "$after"
```
