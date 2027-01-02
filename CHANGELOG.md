# Changelog

## 0.5.3 (2027-01-02)

- Licensed under the Apache License 2.0 (was the Rising Sun License v1.0)
- Fixed: `runs create` dropped `--json` and `--sync` from the prompt and
  turned `--sync` on. They are flags only before the first prompt word;
  after it, and after `--`, every word is sent as the prompt
- `version` reports the module version for binaries built with
  `go install` (it said `dev`)
- `credentials add` and `register` read the key or password from stdin when
  it is not a terminal, e.g. `printf 'openai\n\n%s\n' "$KEY" | aaasp credentials add`
- `help`, `--help` and unknown subcommands answer without an API key.
  `runs create` notes on stderr when `--sync` or `--json` after the prompt
  is sent as prompt text
- `whoami` prints large credit balances in full (was `1.5e+06`)
- `whoami` prints the account's `attention` counts (refused keys, deployments
  not runnable, runs failed in 24h) and the command that lists each
- `mcp serve` answers `initialize` with the client's `protocolVersion` when
  it supports it (2025-06-18 or 2024-11-05), else with its latest (2025-06-18)
- Tests run `scripts/install.sh` against a local folder: a matching checksum
  installs; a mismatch, a missing line or a missing `checksums.txt` installs
  nothing. The folder is given with `AAASP_INSTALL_TEST_DIR`, which also
  installs into that folder's `bin/`, never into `/usr/local/bin`
- golang.org/x/sys v0.51.0 and golang.org/x/term v0.49.0; building from
  source needs Go 1.26 or later (was 1.24)
- `mcp serve` answers valid JSON that is not a request (e.g. a `method`
  that is an array) with `-32600 invalid request` and the message's id; a
  line that is not JSON still gets `-32700` with `"id": null`
- `whoami` prints an empty `active` when the server sends none (it printed
  `<nil>`), and leaves out the `credits` row when there is no balance
- Releases stop when govulncheck finds a vulnerable imported package in
  the linux, windows or darwin build

## 0.5.2 (2026-12-27)

- `register` now shows the server's error text when the error is not JSON
  (it showed an empty message). An error with only a `message` field shows
  that message once, and an empty error body shows the HTTP status text
- `mcp serve` answers a line that is not JSON with `"id": null`, as JSON-RPC
  requires
- Tests for every command's request, the MCP stdio loop and config precedence
- Release builds are reproducible: built with `CGO_ENABLED=0`, `-trimpath`,
  the commit time as file time, and Go pinned to the `toolchain` in `go.mod`.
  Linux binaries are statically linked
- `scripts/install.sh` checks the download's SHA-256 against the release's
  `checksums.txt` and stops without installing on a mismatch
- Fixed: `aaasp --json` with no command crashed. It now prints the help
- `--help` and the README list every command, including `deployments show`,
  `skills show`, `version` and `help`, and `credentials delete <id>`. A test
  checks the help text against the commands the code handles

## 0.5.1 (2026-12-27)

- `runs create --sync` keeps waiting while a failed run has `will_retry`
  true, and stops when the run is completed, cancelled, or failed with
  `will_retry` false. When the server sends no `will_retry`, failed ends the
  wait as before. The 30 min limit covers the retries

## 0.5.0 (2026-12-27)

- IDs given to `runs`, `deployments`, `skills` and `credentials` commands, and
  the `run_id` of the MCP `get_run` tool, are now URL-escaped as a single path
  segment. Empty, `.` and `..` IDs are rejected
- The base URL must use `https://`; `http://` is accepted only for
  localhost. Applies to `AAASP_BASE_URL` and to `base_url` in the config file
- Saving the config now sets `~/.aaasp` to 0700 and `config.json` to 0600,
  also when they already exist. Commands warn when other users can read them
- `register` prints the key once, and does not save `AAASP_BASE_URL`. When
  that differs from the config file's base URL, the key is not saved
- Fixed: `runs create --sync` failed after 30 s on longer runs and did not
  show the run ID. It now prints the run ID first, then checks the run every
  2 s until it ends (up to 30 min). If waiting fails, it says how to check
  the run with `aaasp runs show <id>`
- Built with Go 1.26.12

## 0.4.2 (2026-12-26)

- Fixed: `skills list` always said `No skills found.`, and `skills show`
  printed empty fields. Both now read the fields the API sends. The `source`
  row was removed (skills have no such field)

## 0.4.1 (2026-09-13)

- Fixed: `aaasp --version` printed a hard-coded `0.3.0`. `version` was a Go
  `const`, which `-ldflags -X` cannot set, so the release version was never
  injected. v0.4.0 binaries report `0.3.0`, but their code is 0.4.0

## 0.4.0 (2026-09-13)

- `deployments list` adds a READY column and lists why each non-runnable
  deployment can't run (from the API's `runnable` / `readiness_error`)
- `deployments show` shows `runnable`, `reason`, `credential` and `created`.
  The `schedule` row was removed (deployments have no such field)
- `deployments create` warns on stderr when the new deployment can't run yet
- MCP `list_deployments` description tells agents about `runnable` /
  `readiness_error`, so they check them before dispatching
- API errors show the server's `message` alongside the error code
  (e.g. `not_runnable: This deployment has no anthropic key ...`)
- Fixed: `credentials add` sent the key as `vault_key`, which the API ignores,
  so every credential added through the CLI was stored without a key. It now
  sends `encrypted_key` and defaults the required label to the provider name
- Fixed: `runs list` / `runs show` read `inserted_at`, but the API returns
  `created_at`, so CREATED was always blank. `runs show` now also prints
  `error` and `result`
- First unit tests (`go test ./...`)

## 0.3.0 (2026-07-12)

- `aaasp deployments create <agent_def_id>` — `POST /v1/deployments`
- `aaasp runs create <deployment_id> [prompt...] [--sync]` — `POST /v1/runs`;
  `--sync` waits for a terminal result instead of returning immediately
- Both verified end-to-end against a live AAASP dev server

## 0.2.0 (2026-07-12)

- `aaasp mcp serve` — MCP (Model Context Protocol) server over stdio, exposing
  `dispatch_run`, `get_run`, `list_deployments`, and `list_agents` as tools for
  MCP clients (Claude Desktop, Claude Code, etc.)
- Fixed: `deployments create` and `runs create` were documented in `--help` but
  never implemented — removed from help/README pending an actual implementation

## 0.1.0 (2026-07-12)

Initial public release — extracted from the AAASP monorepo `cli/` directory.

- `aaasp register` / `whoami` — account bootstrap
- `aaasp deployments {list,delete}`
- `aaasp runs {list,show,cancel}`
- `aaasp credentials {list,add,delete}`
- `aaasp skills list`
- `--json` global flag for machine-readable output
- Cross-platform builds (linux/darwin/windows, amd64/arm64) via goreleaser
