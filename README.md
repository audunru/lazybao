# lazybao

A terminal UI for OpenBao KV v2 secrets. It is modelled on the OpenBao web UI.

**Status: v1.** All functions of the [v1 design](https://github.com/audunru/lazybao/issues/1) are
in. The program connects to OpenBao and logs in with a token. It can browse the paths, show a
secret, change, add and delete its keys, and show its version history. On quit, it lists the paths
that it wrote.

## Install

Each [release](https://github.com/audunru/lazybao/releases) has an archive for Linux and macOS, on
amd64 and arm64, and a `checksums.txt`. Download an archive, check its checksum, and extract the
binary:

```sh
version=0.1.0
platform=linux_amd64 # or linux_arm64, darwin_amd64, darwin_arm64
base=https://github.com/audunru/lazybao/releases/download/v$version
curl -fsSLO "$base/lazybao_${version}_${platform}.tar.gz"
curl -fsSLO "$base/checksums.txt"
sha256sum --ignore-missing -c checksums.txt # macOS: shasum -a 256 --ignore-missing -c checksums.txt
tar -xzf "lazybao_${version}_${platform}.tar.gz" lazybao
./lazybao --version
```

The checksum shows that the archive matches the release. To check that the release was built from
this repo, verify its attestation with the [GitHub CLI](https://cli.github.com/):

```sh
gh attestation verify "lazybao_${version}_${platform}.tar.gz" --repo audunru/lazybao
```

[Verify a release](SECURITY.md#verify-a-release) shows how to verify the binary and the image too.
For the image, see [Run with Docker](#run-with-docker).

## Build from source

You need Go 1.27 or newer.

```sh
go build ./cmd/lazybao
./lazybao --version
```

## Run during development

You need Docker with Compose. `compose.yaml` starts OpenBao in dev mode on `127.0.0.1:18200`.
The token below is the fixed dev root token from `compose.yaml`. It is not a real secret.

```sh
# 1. Start OpenBao in dev mode
docker compose up -d --wait

# 2. Put some test secrets in the dev server (dev mode has a KV v2 mount at secret/)
docker compose exec -e BAO_ADDR=http://127.0.0.1:8200 -e BAO_TOKEN=lazybao-it-root-795987686fbc openbao \
  sh -c 'bao kv put secret/app/db user=admin password=hunter2 && bao kv put secret/app/api key=abc123 && bao kv put secret/top note=hello'

# 3. Build and run lazybao
go build ./cmd/lazybao
BAO_ADDR=http://127.0.0.1:18200 BAO_TOKEN=lazybao-it-root-795987686fbc ./lazybao

# 4. Stop OpenBao and remove its data
docker compose down -v
```

`make integration` uses the same container and removes it at the end. Do not run it while you
test by hand, because it also removes your test secrets.

## Connect

lazybao reads the standard client environment variables:

| Variable | Use |
|---|---|
| `BAO_ADDR` | The address of OpenBao. Default: `https://127.0.0.1:8200`. |
| `BAO_TOKEN` | The token. When it is not set, lazybao reads `~/.vault-token`, the file of `bao login`. When there is no token there, lazybao asks for the token and does not show it. |
| `BAO_CACERT` | A CA certificate file for TLS. |
| `BAO_SKIP_VERIFY` | Do not verify the TLS certificate. |
| `BAO_NAMESPACE` | The namespace. |

When a `BAO_*` variable is not set, the client also reads the same name with `VAULT_`.

lazybao does not run token helpers and does not read the CLI configuration. When `token_helper`
is set there, the `bao` CLI does not use `~/.vault-token`, but lazybao still does. The token from
`~/.vault-token` can be a root token from an earlier session: the top line shows its display name
and its policies. At start, lazybao sends this token to the server at `BAO_ADDR`, also when that is
not the server of `bao login`. The `bao` CLI does the same. To connect to another server without
this token, set `BAO_TOKEN` or move the file.

After login, the top line shows the display name of the token, the time until it expires and its
policies. It never shows the token.

## Browse

lazybao lists the KV v2 mounts that the token can see, as the OpenBao web UI does. When the
token cannot list the mounts, start lazybao with `--mount <name>`. You can use the flag more
than once. lazybao then shows only these mounts and does not list them.

| Key | Action |
|---|---|
| `j`/`k`, `↓`/`↑` | move the cursor |
| `enter`, `l`, `→` | open a mount, folder or secret. A mount or folder loads its list each time it opens. An open folder does not load again: close and open it |
| `h`, `←` | close a mount or folder, or move to the parent |
| `/` | filter the visible rows by name |
| `g` | go to a path that you type. The input shows the folder of the cursor: `enter` goes there, `tab` puts it in the input. A folder loads its list again |
| `f` | find the secrets under the folder of the cursor that have a key name that you type (see "Search by key name") |
| `n` | make a new secret at a path that you type. The input works as for `g` |
| `d` | delete the secret at the cursor with all its versions (see "Delete a whole secret") |
| `esc` | cancel the input, or clear the filter |
| `?` | show or hide all keys. While an input has focus, `?` types a `?` |
| `q`, `ctrl+c` | quit. While an input has focus, `q` types a `q`: use `ctrl+c` to quit |

## View

`enter` on a secret opens its current version on the right. The values are hidden until you
show them.

| Key | Action |
|---|---|
| `j`/`k`, `↓`/`↑` | move the cursor |
| `enter` | show or hide the value at the cursor |
| `a` | show all values; when all are shown, hide all |
| `y` | copy the value at the cursor to the clipboard (OSC 52, see below) |
| `v` | open the version history (see "Versions") |
| `D`, `U`, `X` | delete, undelete or destroy the current version (see "Delete, undelete and destroy a version") |
| `h`, `←`, `esc` | back to the tree, or to the result list when the secret came from a search. The values are hidden and dropped |
| `?` | show or hide all keys |
| `q`, `ctrl+c` | quit |

Shown values hide after 30 s with no key press. `--hide-after` sets that idle time, for example
`--hide-after 1m`.

`y` sends the value to the terminal with OSC 52, and the terminal puts it in the clipboard. This
also works over SSH. lazybao cannot see if the terminal accepted it, so it says "sent … to the
clipboard". Some terminals ignore OSC 52, for example macOS Terminal. In tmux, set
`set -g set-clipboard on`. lazybao does not clear the clipboard.

## Edit

`e` on a secret starts edit mode. The head line shows `version N · edit · M staged`. The values are
hidden until you show them. Nothing is written before you press `s` and then `y`.

| Key | Action |
|---|---|
| `j`/`k`, `↓`/`↑` | move the cursor |
| `enter` | open the editor for the value at the cursor |
| `n` | add a key: type the name, `enter`, then the value |
| `a` | show all values; when all are shown, hide all |
| `y` | copy the staged value at the cursor to the clipboard |
| `s` | save. It asks for confirmation. With no change: "nothing to save" |
| `esc` | leave edit mode. With staged changes, it asks "Discard the staged changes? y/N" |
| `h`, `←` | leave the secret. With staged changes, it asks the same question |
| `q`, `ctrl+c` | quit. With staged changes, it asks "Quit and discard the staged changes? y/N" |
| `?` | show or hide all keys |

In a question, `y` is yes and every other key is no. In the quit question, a second `ctrl+c` also
quits.

A changed key has a `~` before its name, and an added key a `+`. There is no show key for one value in edit mode: the
editor shows the value in clear text.

A string with no line break opens in a one-line editor. A string with a line break, and every
value that is not a string, opens in a text area. A value that is not a string shows as JSON, and
the text must be valid JSON when you stage it. A string stays a string: the text is the value.

| Key | Action |
|---|---|
| `enter` | one-line editor: stage the value |
| `ctrl+d` | text area: stage the value. `enter` adds a line |
| `ctrl+e` | one-line editor: move the text to the text area |
| `ctrl+u` | one-line editor: erase the text |
| `esc` | cancel. The staged value does not change |

In an editor, all keys are typed, also `q` and `?`. Use `ctrl+c` to quit. You can paste text.
Shown values do not hide while an editor is open.

A new key has a string value. Its name must not be empty, and the secret must not have a key with
that name. `esc` in the name or the value cancels the new key.

`n` in the tree makes a new secret. Type the full path with the mount, for example
`secret/app/db`. The path must end in the name of the secret, and the tree must not show a secret
at that path. Edit mode then opens on an empty secret, with the head line `new secret · edit · M
staged`. Nothing is written before the first save. `esc` and `h` go back to the tree, after the
question when you added keys. After the save, the tree shows the new secret.

`s` asks "Save version N+1?" and lists the keys that changed or were added. It shows only the key names, never
a value. `y` writes. Every other key cancels and writes nothing. One save writes one new version of
the whole secret, as the OpenBao web UI does. lazybao sends the version that you read as `cas`, so
OpenBao refuses the write when somebody else wrote a newer version. The first save of a new secret
sends `cas=0`, so OpenBao refuses it when somebody made a secret at that path in the meantime.
lazybao never merges changes.
After a save, edit mode ends and the values are hidden.

When the write is refused because the secret changed, lazybao says so and keeps your staged
changes. Copy what you need, then press `esc` and `y` to discard the changes and read the new
version. When the token cannot write to the path, lazybao says so. When the token is not valid
any more, lazybao goes to the login screen. Other errors show a short text, and `s` tries again.

When the token expires, lazybao asks for a new token and keeps your staged changes. After the
login, lazybao reads the secret again. The save still uses the version that you read. When the new
token cannot read the secret, the staged changes are lost, and lazybao names the keys.

`--read-only` blocks all writes. `e` and `n` then show a note and do not start edit mode.

Known limitation: you cannot edit a string value with a tab, a carriage return, another control
character or the replacement character U+FFFD in this version. The editor would change it. lazybao
shows a note and opens no editor.

## Versions

`v` on a secret opens its version history, also when the current version is deleted or destroyed.
The list shows the versions newest first, with the created time and the state: `current`,
`deleted` or `destroyed`. The token needs `read` on the metadata path of the secret.

| Key | Action |
|---|---|
| `j`/`k`, `↓`/`↑` | move the cursor |
| `enter` | view the version. The values are hidden; the keys are the same as in View |
| `d` | diff the version against the version that you read |
| `e` | make a new version from the version ("Create new version from" in the web UI) |
| `D` | delete the version. You can undelete it later |
| `U` | undelete a deleted version |
| `X` | destroy the version. This cannot be undone |
| `h`, `←`, `esc` | back: from a view or a diff to the list, from the list to the secret |
| `?` | show or hide all keys |

`d`, `e`, `D`, `U` and `X` also work in the view of a version.

The diff lists only the keys that changed, from the older to the newer version: `+` for a key that
only the newer version has, `-` for a key that only the older version has, `~` for a changed value. The values are hidden.
`enter` shows the two values of the key at the cursor.

`e` starts edit mode with the data of the old version. The markers and the save question compare
with the version that you read, and you can change more keys before you save. When the list shows
a version newer than the one that you read, `e` shows a note: open the secret again first. `s` and `y` write
one new version, with the version that you read as `cas`. So OpenBao refuses the write when
somebody wrote a newer version. `--read-only` blocks `e`.

### Delete, undelete and destroy a version

`D`, `U` and `X` act on one version: the current version in the secret view, the version at the
cursor in the list, or the version that you view. They do what "Delete this version", "Undelete"
and "Destroy this version" do in the OpenBao web UI.

- `D` asks "Delete version N? It can be undeleted later. y/N". `y` deletes it: the data stays on the
  server, but nobody can read it until it is undeleted.
- `U` asks "Undelete version N? y/N". The web UI does not ask here. lazybao asks before every write.
- `X` asks you to type the version number. `enter` destroys the version only when the text is that
  number, and any other text destroys nothing. `esc` cancels. The data of a destroyed version is
  gone for good.

Every other key answers no. After the action, lazybao reads the secret and the version list again.
The path gets the `*` marker and is in the session summary. `--read-only` blocks the three keys.

Each action names the version: lazybao sends `{"versions": [N]}` to
`<mount>/delete/<path>`, `<mount>/undelete/<path>` or `<mount>/destroy/<path>`. The token needs
`update` on that path. The web UI falls back to "Delete latest version"
(`DELETE <mount>/data/<path>`) when the token cannot use `<mount>/delete/<path>`. lazybao does not.
That request deletes the version that is the latest when it arrives, and that can be a version that
somebody wrote after you read the secret.

## Delete a whole secret

`d` on a secret in the tree deletes the secret, all its versions and its metadata. It does what
"Permanently delete" in the list and "Destroy all versions" on the secret page do in the OpenBao
web UI. lazybao asks you to type the full path, for example `secret/app/db`. `enter` deletes the
secret only when the text is that path, and any other text deletes nothing. `esc` cancels. The web
UI only asks you to confirm. A deleted secret is gone for good.

After the delete, the row goes from the tree and the cursor moves to its folder. lazybao lists each
folder above it again, so a folder with no secrets left goes too. The path is in the session
summary. `--read-only` blocks `d`. `d` on a folder deletes nothing: delete its secrets one by one.

lazybao sends `DELETE <mount>/metadata/<path>`, as the web UI does. The token needs `delete` on that
path. This request names no version and has no `cas`, so it also deletes a version that somebody
wrote after you looked. It is the only write in lazybao that does not name the version that you
read.

The web UI also has this action on the secret page. lazybao has it only in the tree: in the secret
view, `D`, `U` and `X` act on one version and `d` deletes a key in edit mode, so a fourth delete key
there is easy to mix up.

## Search by key name

`f` in the tree asks for a key name, and `enter` searches the folder of the cursor and all folders
under it. On a mount row, that is the whole mount. On a secret, it is the folder of the secret. A
key name matches when it contains the text that you typed, in any case: `pass` finds `password` and
`DB_PASSWORD`. lazybao never searches in values.

The left panel lists the secrets that have a matching key, and it fills while the search runs. The
right panel shows the number of secrets that were read, and the matching key names of the secret
at the cursor. It never shows a value.

| Key | Action |
|---|---|
| `j`/`k`, `↓`/`↑` | move the cursor |
| `enter`, `l`, `→` | open the secret, with the cursor on its first matching key. `h` comes back to the list |
| `h`, `←`, `esc` | stop the search and go back to the tree |

KV v2 has no request that gives the key names without the values. So the search lists each folder
and reads the current version of each secret under the folder, one request at a time. Each read is
an entry in the audit log of OpenBao. A large folder takes time: `esc` stops the search. lazybao
keeps only the key names that match, and drops each secret after its read.

A secret whose current version is deleted or destroyed has no key names, so it is not found. A
folder or a secret that the token cannot read is skipped and counted as "not readable". When the
token cannot list the folder of the cursor, the search stops: use `g` to open a folder that it can
list, and search there. The OpenBao web UI has no search across paths, so this function has no
model there.

## Session summary and hints

The tree shows `*` before each secret that lazybao wrote in this session: a save, or a delete,
undelete or destroy of a version. A deleted secret has no row, but it is in the summary. When you quit, lazybao prints the paths that it wrote, after the
terminal UI closes. It prints no values. When it wrote nothing, it prints nothing. A save or an
action that failed is not in the list.

```text
lazybao wrote these paths in this session:
  secret/app/db
  secret/app/production
    Restart the app to load the change: <command>
```

A hint file adds a text under a written path, for example the next step after a change. It is a
JSON object that maps `<mount>/<path>` to a text:

```json
{"secret/app/production": "Restart the app to load the change: <command>"}
```

Give the file with `--hints <file>` or `LAZYBAO_HINTS=<file>`. The flag wins. lazybao only prints
the text. It never runs it. When the file cannot be read or is not valid, lazybao does not start.
The message gives the file name and the line and column of the error, and no other text from the
file.

## Run with Docker

The image is `ghcr.io/audunru/lazybao`. The release workflow publishes it.
The examples use the `latest` tag. A version tag, such as `ghcr.io/audunru/lazybao:0.1.0` (no `v`),
pins one release.

When OpenBao runs in a container with no published port, start lazybao in the network namespace of
that container. lazybao then connects to OpenBao on `127.0.0.1`:

```sh
docker run --rm -it --network container:<openbao-container> \
  -e BAO_ADDR=http://127.0.0.1:8200 \
  ghcr.io/audunru/lazybao
```

To use a hint file, mount it read-only and set `LAZYBAO_HINTS`:

```sh
docker run --rm -it --network container:<openbao-container> \
  -e BAO_ADDR=http://127.0.0.1:8200 \
  -v "$PWD/hints.json:/hints.json:ro" -e LAZYBAO_HINTS=/hints.json \
  ghcr.io/audunru/lazybao
```

Do not give the token with `-e BAO_TOKEN=<token>` on the command line: the shell history and the
process list keep it. Without `BAO_TOKEN`, lazybao asks for the token. The summary goes to the
terminal of `docker run`.

## License

MIT. See [LICENSE](LICENSE).

See also [SECURITY.md](SECURITY.md) and [CONTRIBUTING.md](CONTRIBUTING.md).
