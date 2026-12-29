# Security Policy

## Reporting a vulnerability

Please report security issues privately through
[GitHub's advisory form](https://github.com/first-it-consulting/hlw/security/advisories/new)
rather than a public issue.

Include what an attacker can do, the steps to reproduce it, and the output of
`hlw --version`. Remove real keys and tokens from anything you attach.

## Supported versions

The latest release is the only supported version.

## What hlw handles

Worth knowing when judging whether something is a vulnerability:

- **Tokens from your environment.** `modelAuthToken` is sent only with the
  request for the model list, and only when you configured it. Sending any other
  token, or sending it anywhere else, is a security issue.
- **What it prints.** Before a launch, hlw prints the variables it sets and masks
  those whose name marks them as a credential, except for the last four characters
  of longer values. A credential shown in full despite such a name is a bug worth
  reporting. Values in `args` are printed as they are,
  so keep secrets out of them.
- **A temporary settings file.** With `envViaSettings`, the resolved variables,
  tokens included, are written to a file only your user can read, which is
  removed when the agent exits. Leaving it behind after a normal exit, or making
  it readable by others, is a security issue.
- **Downloads.** `install.sh` verifies the release archive against the published
  checksums. Any way around that check is a security issue.

These are known properties rather than vulnerabilities:

- **The config file decides what runs.** hlw starts the `executable` it names,
  with your permissions. Only use a config you trust, and keep it readable and
  writable only by you.
- **A token written directly into the config is stored in plain text.** Use
  `{{env:NAME}}` instead, as described in the
  [README](README.md#keeping-secrets-out-of-the-config-file).
- **What the launched agent does** is up to that agent and its own settings.
