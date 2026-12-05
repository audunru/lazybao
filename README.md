# lazybao

A terminal UI for OpenBao KV v2 secrets. It is modelled on the OpenBao web UI.

**Status: Not ready for use.** The program connects to OpenBao and logs in with a token. It
cannot show secrets yet. There is no release yet.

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

## License

MIT. See [LICENSE](LICENSE).

See also [SECURITY.md](SECURITY.md) and [CONTRIBUTING.md](CONTRIBUTING.md).
