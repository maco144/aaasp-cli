# Launch audit, round 2: aaasp-cli

Task 1374, 2026-12-29. Read-only audit of `main` at 3bdccf7. Meant for `docs/launch/` in rising-team; that repo is
not on the worker machine, so it is written here to be moved.

Scope: the CLI, the MCP server and `scripts/install.sh`. Left out: billing, anything that makes the CLI more public,
cosign signing and key rotation (shelved). Round 1 gaps 2-4 and 6-8 are done. Gap 1 (release with current Go) and
gap 5 (nightly against live) are Alex's and still open; they are not repeated below.

## How it was checked

- `go test -count=1 -race ./...`: all 5 packages pass. `go vet ./...`: clean. `gofmt -l .`: clean.
- Cross-builds for windows/amd64, darwin/arm64 and linux/arm64: all build.
- The built binary against a local stub API on `http://127.0.0.1` (allowed for localhost): `runs create`,
  `credentials add` with piped input, subcommand help with no key.
- `govulncheck` was not run: v1.1.4 crashes under the local Go 1.27.5. Not checked.
- Reading all non-test code (about 1,300 lines).

## What works

- Every request path is covered by a test (`cmd/aaasp/requests_test.go`), and the help text is checked against the
  commands `main` handles (`help_test.go`).
- IDs are sent as one escaped path segment; empty, `.` and `..` are refused (`internal/api/path.go`).
- The base URL must be `https://`, except for localhost. The config file is written 0600 in a 0700 folder, through
  a temp file and a rename, and commands warn when it is readable by others.
- `register` prints the key once and does not save it for a different `AAASP_BASE_URL`. Passwords and credential
  keys are read without echo.
- `runs create --sync` prints the run ID first, polls every 2 s up to 30 min, keeps waiting on `will_retry`, and
  says how to check the run when waiting fails.
- The MCP server answers parse errors with id null, invalid requests with -32600 and their id, ignores
  notifications, and keeps logs on stderr.
- Release builds are reproducible and pinned to the `go.mod` toolchain (`.goreleaser.yaml`); `install.sh` checks
  the SHA-256 and stops on a mismatch. LICENSE (Apache-2.0) and NOTICE are in place.

## Gaps

Ordered by what matters most for launch.

### 1. `--json` and `--sync` are taken out of a run's prompt
`main.go:19-26` removes every `--json` anywhere in the arguments, and `runCreate` (`runs.go:47-55`) removes every
`--sync`. `aaasp runs create dep1 summarise the --json flag and --sync docs` sent the prompt
`"summarise the flag and docs"` and silently turned on `--sync`. There is no `--` to stop flag parsing, so a user
cannot send those words at all, and gets no warning.
**Done when:** flags after `--` (or after the first prompt word) are kept as prompt text, and a test checks that
`runs create d -- explain --json --sync` sends exactly `explain --json --sync` with sync off.

### 2. `aaasp version` says `dev` for `go install` users
`version` is only set by `-ldflags` (`main.go:14`). The README's second install way, `go install …@latest`, passes no
ldflags, so `aaasp version` and the MCP `serverInfo.version` say `dev`. A built binary without ldflags printed `dev`.
Bug reports from those users carry no version.
**Done when:** when `version` is `dev`, it falls back to `debug.ReadBuildInfo().Main.Version` (e.g. `v0.5.2`), and a
test covers the fallback.

### 3. `credentials add` and `register` cannot be scripted
Both read secrets with `term.ReadPassword` on stdin. With piped input,
`printf 'openai\nlbl\nsk-x\n' | aaasp credentials add` failed with `failed to read key: inappropriate ioctl for
device`. The `bufio.Reader` before it may also have read the key line already. CI and agents, the main users of
an Agent-as-a-Service CLI, have no way to add a credential.
**Done when:** when stdin is not a terminal, the key (and the password) is read as a line from the same reader;
a test pipes in provider, label and key and checks the request body. Flags that take a secret on the command line
are not the fix, since they end up in shell history.

### 4. Subcommand help needs an API key
`cmdRuns`, `cmdDeployments`, `cmdCredentials` and `cmdSkills` load the config before they look at the subcommand.
With no key, `aaasp runs --help`, `aaasp deployments help` and `aaasp runs bogus` all say `no API key found`,
not usage or `unknown subcommand`. A new user's first look at a command fails.
**Done when:** `help`, `--help`, `-h` and unknown subcommands answer without loading the config (usage on stdout,
exit 0 for help, 1 for unknown), with a test for each command group run with no key set.

### 5. Nothing runs the tests on a pull request
There is no `.github/` folder. Every check above depends on a worker running `go test` by hand. Workers cannot
add workflows (the runner refuses `.github/workflows`), so this is Alex's to add.
**Done when:** a workflow runs `go test -race ./...`, `go vet ./...` and `gofmt -l .` on every pull request, and a
pull request with a failing test shows red.

### 6. The checksum check in `install.sh` has no test
`scripts/install.sh` is the README's first install way and the main defence since signing is shelved. Its
SHA-256 check (missing `checksums.txt`, missing line, mismatch) is only covered by reading it; the GitHub URLs are
fixed in the script, so it cannot be pointed at a test release.
**Done when:** the download base can be overridden for tests (e.g. `AAASP_CLI_BASE_URL`, `file://` allowed), and a
test runs the script against a local folder for: match installs, mismatch, missing line and missing
`checksums.txt` each stop with exit 1 and install nothing.

### 7. MCP `initialize` always answers protocol `2024-11-05`
`internal/mcp/protocol.go:8`. The server ignores the client's `protocolVersion`. It works with today's clients,
which still accept that version, but it is the oldest one, and newer clients may stop accepting it.
**Done when:** the server answers the client's version when it supports it, else its latest, and a test sends
both a known and an unknown version.

### 8. `whoami` shows large credit balances as `1e+06`
`whoami.go:27` formats `credit_balance` with `%v`, so 1,000,000 shows as `1e+06`, and a missing field shows
`<nil>`. Display only; it does not touch billing.
**Done when:** whole numbers print without an exponent and a missing field prints empty, with a test for both.
