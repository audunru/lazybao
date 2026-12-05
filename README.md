# lazybao

A terminal UI for OpenBao KV v2 secrets. It is modelled on the OpenBao web UI.

**Status: Not ready for use.** The program starts, shows an empty screen and quits with `q`. It
does not connect to OpenBao yet. There is no release yet.

## Build from source

You need Go 1.27 or newer.

```sh
go build ./cmd/lazybao
./lazybao --version
```

## License

MIT. See [LICENSE](LICENSE).

See also [SECURITY.md](SECURITY.md) and [CONTRIBUTING.md](CONTRIBUTING.md).
