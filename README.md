# lazybao

A terminal UI for OpenBao KV v2 secrets. It is modelled on the OpenBao web UI.

**Status: Not ready for use.** The program connects to OpenBao and logs in with a token. It
can browse the paths and show the current version of a secret. It cannot change secrets yet.
There is no release yet.

## Build from source

You need Go 1.27 or newer.

```sh
go build ./cmd/lazybao
./lazybao --version
```

## Connect

lazybao reads the standard client environment variables:

| Variable | Use |
|---|---|
| `BAO_ADDR` | The address of OpenBao. Default: `http://127.0.0.1:8200`. |
| `BAO_TOKEN` | The token. When it is not set, lazybao asks for the token and does not show it. |
| `BAO_CACERT` | A CA certificate file for TLS. |
| `BAO_SKIP_VERIFY` | Do not verify the TLS certificate. |
| `BAO_NAMESPACE` | The namespace. |

When a `BAO_*` variable is not set, the client also reads the same name with `VAULT_`.

After login, the top line shows the display name of the token, its policies and the time until
it expires. It never shows the token.

## Browse

lazybao lists the KV v2 mounts that the token can see, as the OpenBao web UI does. When the
token cannot list the mounts, start lazybao with `--mount <name>`. You can use the flag more
than once. lazybao then shows only these mounts and does not list them.

| Key | Action |
|---|---|
| `j`/`k`, `↓`/`↑` | move the cursor |
| `enter`, `l`, `→` | open a mount, folder or secret |
| `h`, `←` | close a mount or folder, or move to the parent |
| `/` | filter the visible rows by name |
| `g` | go to a path that you type |
| `esc` | cancel the input, or clear the filter |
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
| `h`, `←`, `esc` | back to the tree. The values are hidden and dropped |
| `q`, `ctrl+c` | quit |

Shown values hide after 30 s with no key press. `--hide-after` sets that idle time, for example
`--hide-after 1m`.

`y` sends the value to the terminal with OSC 52, and the terminal puts it in the clipboard. This
also works over SSH. lazybao cannot see if the terminal accepted it, so it says "sent … to the
clipboard". Some terminals ignore OSC 52, for example macOS Terminal. In tmux, set
`set -g set-clipboard on`. lazybao does not clear the clipboard.

## License

MIT. See [LICENSE](LICENSE).

See also [SECURITY.md](SECURITY.md) and [CONTRIBUTING.md](CONTRIBUTING.md).
