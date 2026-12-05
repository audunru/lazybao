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
  frees them.
- The OpenBao client keeps the token as a string, so it cannot be cleared either.
- A user who can read the process memory can read the secrets. This includes root, and any user
  that can attach a debugger.
- A panic inside a `tea.Exec` callback is not caught by the program, so its panic value can be
  printed. The program does not use `tea.Exec` now.

## Verify a release

Each release binary and the container image have a GitHub build provenance attestation. Verify
a downloaded file:

```sh
gh attestation verify <file> --repo audunru/lazybao
```

Verify the image:

```sh
gh attestation verify oci://ghcr.io/audunru/lazybao:<version> --repo audunru/lazybao
```

Each release also has a checksum file and SBOMs.
