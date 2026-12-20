# CLAUDE.md

lazybao is a terminal UI for OpenBao KV v2 secrets. The design is
[issue #1](https://github.com/audunru/lazybao/issues/1). These rules are what a reviewer must
check.

## Behaviour

- The OpenBao web UI (KV v2 pages) is the model for behaviour. A deviation needs a written reason
  in the code or the PR. The reason must come from the terminal or from the anti-goals.

## Anti-goals as review rules

- No secret value and no token in output, error messages, files, temporary files, logs or panic
  output. Panic values are dropped (`internal/ui/safe.go`). Errors never wrap a request body.
- These rules apply to all write code.
- Every data write is a full write with `cas` set to the version that the user read (`cas=0` for a
  new path). A version action (delete, undelete, destroy) names the version that the user saw;
  never `DELETE <mount>/data/<path>`. Every write needs an explicit confirmation, default No.
  Destroy needs the typed version number. Deleting a whole path (`DELETE <mount>/metadata/<path>`)
  is the one write without a version: it needs the typed full path. Never use PATCH. Never merge
  changes automatically.
- `--read-only` blocks all writes.
- A release must be verifiable as built from this repo.

## Structure

- Only `internal/bao` imports the OpenBao client. `internal/ui` uses the `internal/bao` interface
  only.
- UI tests use a fake of that interface.

## Dependencies

- The allowed direct dependencies are Bubble Tea, Bubbles, Lip Gloss, the OpenBao client
  (`github.com/openbao/openbao/api/v2`, from issue #4) and test helpers. Also
  `github.com/charmbracelet/x/term`: it is part of the Bubble Tea project and already in its
  module graph. `go.mod` shows which are in use now. Anything else needs a reason in the PR and
  the list of transitive modules it adds (`go mod graph` diff).
- GitHub Actions are pinned by full commit SHA, with the tag in a trailing comment.

## Commits

- Conventional Commits. `feat` releases a minor version; `fix`, `perf`, a revert and
  `build(deps)` a patch; a breaking change a major. Other types release nothing. The table in
  `CONTRIBUTING.md` has the details.
- Before a PR: `go test -race ./...`, `golangci-lint run` and `make integration`.
