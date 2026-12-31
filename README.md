# clover2-cli

Manage Clover2 project versions, releases, artifacts and robots from the command line.

## Install

```sh
curl -fsSL https://github.com/klever-coex/clover2-cli/releases/latest/download/install.sh | sh
```

The [Debian package](https://github.com/klever-coex/clover2-cli/releases) also includes
shell completions and the optional `clover2-agent@.service` systemd unit.

## Usage

Run from a project containing `tooling/tooling.json` or pass `--root PATH`.

```sh
clover2 version status
clover2 version check
clover2 version bump patch
clover2 artifact push build/app.tar.gz
```

## Release planning

Fetch the full Git history, remote branches and tags first. Each command prints
a plan for one stage. CI creates branches, opens PRs, tags commits and publishes releases.

```sh
clover2 release prepare --version 0.3.0
clover2 release development --version 0.4.0
clover2 release candidate --version 0.3.0
clover2 release promote --from v0.3.0-rc.1
```

Use `--json` for the full plan or `--field sha` for the commit.
In GitHub Actions, pin the CLI binary with `with.version`.
