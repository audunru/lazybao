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
make integration
```

CI also runs `go vet` and `govulncheck`.

## Integration tests

The integration tests run against a real OpenBao in dev mode. Run them with one command. It
needs Docker with Compose:

```sh
make integration
```

The command starts OpenBao from `compose.yaml`, seeds it, runs `go test -tags integration ./...`,
scans the test output for leaks and stops OpenBao. The CI job `integration` runs the same command.
The OpenBao image is pinned in `compose.yaml` only. CI does not use a GitHub Actions service
container, because then the pin and the settings are in two files and can become different.

The tests use the address in `LAZYBAO_IT_ADDR` (default `http://127.0.0.1:18200`). They never use
`BAO_ADDR` or `BAO_TOKEN`, because these can point to a real server.

### Add an integration test

1. Put `//go:build integration` on the first line of the test file.
2. Call `integration.Setup(t)` at the start of each test. It seeds the server once per test
   process. It stops the test when a `BAO_*` or `VAULT_*` variable is set, because lazybao code
   would then reach the server that it names. A test that needs such a variable sets it with
   `t.Setenv` after `Setup`.
3. Use the constants in `internal/integration/seed`: the paths, the values, `seed.RootToken` and
   `seed.NarrowToken`. The narrow token can create, read, update and list under
   `secret/lazybao-test/app/` only. It cannot read `sys/mounts` and cannot use PATCH.
4. Log each error that lazybao code returns with `integration.LogErr(t, err)`, so that the leak
   scan reads its text.

To add seed data, change `seed.Secrets()`. Use only `string`, `float64`, `bool`, `nil`, `[]any`
and `map[string]any` values. The leak scan finds the new values automatically.

Never write to a seed path. The tests of more than one package run at the same time against the
same server, and the seed tests expect the seed data and versions as they are. A test that writes
uses its own path under `secret/lazybao-test/app/write/`, with the test name and a random part in
the path, for example `app/write/TestSaveSecret-<random>/db`. The narrow token can write there.

### The leak scan

After the tests, `internal/integration/leakcheck` searches the test output for both tokens and for
each seed string of 8 characters or more and each seed number. It searches for the raw value, the
`%q` form, the JSON form, and each line of a multi-line value. It cannot search for `true`,
`false`, `null` or short values, because these occur in all output. One match fails the run. The
scan prints the name of the value, never the value.

The scan finds a leak only in code that a test runs. Thus it is a safety net and not a proof that
nothing leaks. Tests of the desired result (for example "the error has no request body") are the
primary protection.

There is no test that leaks a value on purpose to prove that the scan works. Two other checks
prove it:

- A unit test of the scanner (`go test ./internal/integration/leakcheck/`) gives it output that
  has a value in each form, and makes sure that it finds the value.
- `integration.Setup` writes a marker line to the test output. The scan fails when the marker is
  not in the output, because then the scan did not read the real run.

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
