# Security policy

## Report a vulnerability

Use GitHub private vulnerability reporting. Open the Security tab of this repository and select
"Report a vulnerability". Do not open a public issue for a vulnerability.

## What lazybao promises

- No secret value and no token appears in output, error messages, files or panic output.
- The program writes no log file and no temporary file.
- Core dumps are disabled at start (`RLIMIT_CORE` is set to 0).

## What lazybao does not promise

- Go cannot clear memory on demand. Secret values stay in memory until the garbage collector
  frees them. A search by key name reads each secret under a folder, so their values are in memory
  for a moment too, although the search keeps only the key names.
- The OpenBao client keeps the token as a string, so it cannot be cleared either.
- A user who can read the process memory can read the secrets. This includes root, and any user
  that can attach a debugger.
- A panic inside a `tea.Exec` callback is not caught by the program, so its panic value can be
  printed. The program does not use `tea.Exec` now.

## Verify a release

Each release has a GitHub build provenance attestation for these subjects:

| Subject | Where |
|---|---|
| Each archive, `lazybao_<version>_<os>_<arch>.tar.gz` | release assets |
| Each SBOM, `lazybao_<version>_<os>_<arch>.tar.gz.sbom.json` | release assets |
| The `lazybao` binary inside each archive | after you extract the archive |
| The container image `ghcr.io/audunru/lazybao` | the registry |

The archives and the SBOMs are the files in `checksums.txt`. The checksum file itself has no
attestation.

Verify an archive or an SBOM that you downloaded:

```sh
gh attestation verify lazybao_<version>_<os>_<arch>.tar.gz --repo audunru/lazybao
gh attestation verify lazybao_<version>_<os>_<arch>.tar.gz.sbom.json --repo audunru/lazybao
```

Verify the binary after you extract the archive:

```sh
tar -xzf lazybao_<version>_<os>_<arch>.tar.gz lazybao
gh attestation verify lazybao --repo audunru/lazybao
```

Verify the image:

```sh
gh attestation verify oci://ghcr.io/audunru/lazybao:<version> --repo audunru/lazybao
```
