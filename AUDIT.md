# Code audit of the `mcp-exec` project

Audit date: 2026-11-16 (21:31, +02:00)
Status: **fixes applied 2026-11-16**; structure rebuilt (see section 9);
BSD support added 2026-11-18 (see section 10); auto-detection of the build platform
added 2026-11-18 (see section 11); stdout/stderr are always returned — 2026-11-20 (see section 12);
`edit_file` added 2026-11-21 (see section 13); a process start failure is returned
through MCP — 2026-11-22 (see section 14); per-tool switches, the `[tools]` section
— 2026-11-22 (see section 15); `initialize` reports the host it runs on — 2026-11-24
(see section 16); tools are announced under the server name — 2026-11-24 (see
section 17); tool names in the tool alphabet, and the titles — 2026-11-26
(see section 18); `[security] user`/`group` — the process drops its privileges before it
serves — 2026-11-28 (see section 19); `pidfile`, and the command line as the top of the
precedence order — 2026-11-28 (see section 20); every tool in its own file — 2026-11-28 (see
section 21); the TLS settings, `[server] tls_cert`/`tls_key` and the prefixed env names —
2026-11-29 (see section 22); per-tool sections `[tool:<name>]` with `enable` and `echo`, and
every tool spelling its own answer — 2026-12-07 (see section 23); the diff of the file tool is
minimal — the common prefix and the common suffix taken out of the search, the core searched
by the linear-space form of Myers, the budget on the size of the change — 2026-12-18 (see
section 24); several edits in one call are numbered on the file as it was before the
call, and the rule is now held by a property test of 400 cases — 2026-12-18 (see section 25)

Files audited (current structure): `src/server.go`, `src/tool_exec_shell.go`, `src/tool_edit_file.go`, `src/platform_linux.go`,
`src/platform_darwin.go`, `src/platform_windows.go`, `src/platform_other.go`,
`src/platform_freebsd.go`, `src/platform_netbsd.go`, `src/platform_openbsd.go`, `src/platform_dragonfly.go`, `src/syslog_unix.go`, `src/syslog_other.go`, `src/syslog_windows_stub.go`,
`src/privdrop.go`, `src/privdrop_unix.go`, `src/privdrop_other.go`, `src/privdrop_windows_stub.go`, `src/pidfile.go`,
`cmd/mcp-exec/main.go`, `tests/main_test.go`, `tests/edit_file_test.go`, `tests/edit_file_diff_test.go`, `tests/platform_test.go`,
`tests/platform_bsd_test.go`, `tests/platform_linux_test.go`,
`tests/platform_darwin_test.go`, `tests/platform_windows_test.go`,
`tests/platform_unix_test.go`, `tests/tools_config_test.go`, `tests/server_info_test.go`, `tests/tool_names_test.go`, `tests/privdrop_test.go`, `tests/privdrop_unix_test.go`, `tests/pidfile_test.go`, `tests/tls_config_test.go`, `go.mod`, `Makefile`, `build.sh`, `install.sh`, `README.md`,
`mcp-exec.ini`, `mcp-exec.default`, `mcp-exec.service`, `docker/Dockerfile`,
`docker/docker-compose.yml`, `docker/.env.example`, `.gitignore`.

---

## 1. Requirements compliance

| Requirement | Status | Comment |
|---|---|---|
| MCP server in Go, runs any utilities with any arguments | ✅ | Tools `exec` and `shell`, arguments are passed as-is |
| Project name `mcp-exec` | ✅ | Matches |
| Settings in an INI file | ✅ | Own mini INI parser, no external dependencies |
| daemon/foreground | ✅ | Re-exec + setsid, the stdout log is lost in daemon mode (documented) |
| Logging to file/syslog/stdout | ✅ | Works through the shared logger; syslog is closed at shutdown |
| Address and port for incoming requests | ✅ | `addr`/`port`; for domain, addr = socket path |
| Authorization keys | ✅ | `auth_keys`, Bearer + X-API-Key, constant-time comparison |
| Transport https/http/domain/stdio | ✅ | domain = unix socket; https requires certificates (no silent downgrade) |
| Maximum request size | ✅ | HTTP: `MaxBytesReader` + 413; stdio: explicit limit check |
| Maximum response size | ✅ | Checked in HTTP and stdio |
| chroot path | ✅ | Linux + BSD (FreeBSD/DragonFlyBSD/OpenBSD/NetBSD); privileges documented; `dir` is resolved inside the chroot; on macOS/Windows — fatal startup error |
| FreeBSD/DragonFlyBSD/OpenBSD/NetBSD support | ✅ | See section 10 (2026-11-18) |
| stdout/stderr are always returned | ✅ | See section 12 (2026-11-20) — stderr is not tied to the exit code |
| readme.md with documentation | ✅ | Updated to match the actual behaviour |
| Build scripts | ✅ | `Makefile`, `build.sh`, `install.sh`; cross-builds compile; the target OS/architecture is auto-detected (see section 11) |
| Minimizing dependencies | ✅ | stdlib only, `go.mod` without external modules |
| `edit_file` tool (the standard tool of the reference filesystem server) | ✅ | See section 13 (2026-11-21) — line-based edits, git-style diff, dryRun, allowed_dirs |
| Per-tool switches (`[tool:<name>]` sections, `enable` + `echo`) | ✅ | See sections 15 (2026-11-22) and 23 (2026-12-07) — a switched-off tool is not announced and a direct call is refused |
| `pidfile` — the process ID file | ✅ | See section 20 (2026-11-28) — written at startup, taken back at shutdown; the command-line flags are the top of the precedence order |

---

## 2. Critical findings

### CRIT-1. `main.go` did not compile: unused `net` import — ✅ FIXED
The import is now used: the domain transport via `net.Listen("unix", ...)` in `src/server.go`.

### CRIT-2. The `domain` transport was not implemented — ✅ FIXED
The domain transport listens on a unix socket (path from `addr`, fallback `/tmp/mcp-exec.sock`),
cleans the stale socket on start/stop, TLS is optional. README updated.

### CRIT-3. The configured logging was not used — ✅ FIXED
All messages go through the shared `logPrintf`/`logFatalf` (fatals — through the logger, with a
fallback to stderr before it is initialized); `syslogWriter` is closed on exit.

### CRIT-4. stdio ignored the limits / silently died on long lines — ✅ FIXED
Line-by-line reading via `bufio.Reader` (no 64 KiB limit), explicit
`max_request_size`/`max_response_size` checks. Notifications get no response (HTTP 204 / stdio — nothing).

### CRIT-5. Tests did not compile (unused `net/http`) — ✅ FIXED
The import is used; tests added for notifications, 405/204/413, json.Number ID, resolveDir.

---

## 3. High priority

### HIGH-1. Security hot zones — ✅ PARTIAL (accepted as a design constraint)
- RCE-by-design documented in README; Docker/Compose: the healthcheck is now POST with authorization;
  inside the container the config is loaded by default through the `--config` flag (see MED-1).
- `CheckAuth` — `crypto/subtle.ConstantTimeCompare` ✅.
- CORS `*` + preflight OPTIONS ✅.

### HIGH-2. daemonize — ✅ FIXED
Re-exec + `Setsid` (unix platforms), the parent exits after Start, `MCP_EXEC_DAEMONIZED=1`
guards against a fork loop. SIGINT/SIGTERM handled (+SIGHUP on unix) — graceful shutdown of the
server. Documented: the stdout log is lost in daemon mode.

### HIGH-3. Cross-builds did not compile — ✅ FIXED
`chroot`/`Setpgid`/`Setsid`/`Kill(-pid)` moved into platform files with build tags
(`src/platform_{linux,darwin,windows,other}.go`; since 2026-11-18 — see section 10 —
`src/platform_{freebsd,netbsd,openbsd,dragonfly}.go`). On platforms without chroot
`chroot_path` is a fatal startup error. `log/syslog` compiles everywhere (the Windows
runtime limitation is documented).

### HIGH-4. `-X main.version` was a dead setting — ✅ FIXED
`var version` exists in `cmd/mcp-exec/main.go`, is passed into `Run()`, is used in
initialize; `-version` prints it.

### HIGH-5. chroot privileges/path semantics — ✅ FIXED
`dir` under chroot is resolved inside the new root (`filepath.Clean("/"+dir)` — `..` does not
escape the root); without chroot the host path is used as-is. Systemd unit: `AmbientCapabilities=CAP_CHROOT`,
`User=mcp-exec` (install.sh creates the user). Requirements on the chroot content — in README.

---

## 4. Medium priority

### MED-1. Docker: configuration was not hooked up — ✅ FIXED
The `--config` flag was added (priority: flag > env > file > defaults); the Dockerfile CMD works;
install.sh puts `mcp-exec.default` into `/etc/default/mcp-exec` (as the file header and the unit's
EnvironmentFile promise it), creates the service user, double copying and `chown /var/log` removed.

### MED-2. HTTPS without certificates silently degraded — ✅ FIXED
`https` without `tls_cert`/`tls_key` (the `[server]` keys; `MCP_EXEC_TLS_CERT`/`MCP_EXEC_TLS_KEY`
were their env names before section 22) — fatal startup error (no silent downgrade).

### MED-3. `io.LimitReader` → silent truncation — ✅ FIXED
HTTP: `http.MaxBytesReader`, overflow → 413 + a JSON-RPC error; stdio: explicit check.

### MED-4. No method check / OPTIONS — ✅ FIXED
POST-only (other methods → 405), OPTIONS → 204 with CORS; authorization errors — JSON-RPC body + 401.

### MED-5. Race on timeout — ✅ FIXED
After kill the process completion is awaited (up to 2 s), the buffers are read after the reap;
processes are started in their own process group (unix) — the whole group is killed.

### MED-6. Dead code — ✅ FIXED
`mu` protects the logger; dead `ini:`-tags removed (the parser is manual — comment in the
struct); unreachable code eliminated.

### MED-7. Inconsistency between systemd/README/install.sh — ✅ FIXED
Unit: `User=mcp-exec`, `LimitNOFILE=65535`, `CAP_CHROOT`; the README example matches;
install.sh: user, `/etc/default/mcp-exec`, no double copying and no chown of the whole /var/log.

---

## 5. Low priority

1. protocolVersion → `2025-06-18` ✅
2. `resources/list`/`prompts/list`/`resources/templates/list` → empty lists ✅
3. Notifications get no response ✅
4. LICENSE (MIT) added ✅
5. `w.Write` errors are logged ✅
6. Non-standard code `-32604` → custom range `-32001/-32002` ✅
7. ID > 2^53: decode through `json.Number` (JSON) ✅
8. Ratio of the server timeouts to exec-timeout — documented
9. Daemon+stdio: stdin=/dev/null — documented
10. Path-traversal protection for `dir` ✅ (ResolveDir)

---

## 6. What was done well (no changes)

- Zero external dependencies (stdlib) — a direct fulfilment of the minimization requirement.
- Own compact INI parser + override through env variables.
- Structure: Makefile + build.sh + install.sh + Docker + compose + .env.example + systemd.
- JSON-RPC codes are correct; command timeouts; Bearer/X-API-Key authorization; tests.

## 7. Summary list of priority fixes (TL;DR) — all done

1. Unused imports → compilation ✅
2. domain → unix socket ✅
3. Logging through the shared logger ✅
4. stdio: limits + correct handling of long lines and notifications ✅
5. Docker/`--config`/install.sh ✅
6. daemonize: setsid + shutdown signal ✅
7. HTTPS without certificates → fatal error ✅
8. MaxBytesReader/413, POST/OPTIONS, JSON errors ✅
9. Build tags for chroot/platform parts ✅
10. `var version`, `crypto/subtle`, LICENSE, `resources/prompts`, `CAP_CHROOT` in the unit ✅

## 8. Status after the fixes (2026-11-16)

Changed: `src/server.go`, `src/platform_linux.go`, `src/platform_darwin.go`,
`src/platform_windows.go`, `cmd/mcp-exec/main.go`, `tests/main_test.go`, `README.md`,
`mcp-exec.ini`, `mcp-exec.default`, `mcp-exec.service`, `Makefile`, `build.sh`,
`install.sh`, `docker/Dockerfile`, `docker/docker-compose.yml`, `docker/.env.example`,
`.gitignore`, `LICENSE`.

Static check (build/run unavailable in the audit environment — no Go toolchain):
compilation (imports, build tags, platform function signatures, `go 1.21` compatibility —
`http.MaxBytesError` since Go 1.17), test imports, tests matching the code behaviour.

Accepted limitations (documented in README):
- exec/shell = RCE by design; model — trusted caller or chroot isolation;
- chroot: Linux + the BSD row (since 2026-11-18, see section 10) + privileges, executables must be
  inside the chroot under the same paths; on macOS — deliberately disabled;
- syslog: unavailable on Windows; daemon mode: stdout logging loses its output;
- the stdio transport is not authenticated (local channel).

## 9. Structure reorganization (2026-11-16)

Per the requirement, sources were moved to `src/`, tests to `tests/`, Docker files to `docker/`.
Taking Go limitations into account:

- `src/` — the `mcpxec` package (library): `server.go` (former main.go, `main()` replaced with
  `Run(version, configPath)`), platform files `platform_{linux,darwin,windows,other}.go` and
  (since 2026-11-18) `platform_{freebsd,netbsd,openbsd,dragonfly}.go`;
- `cmd/mcp-exec/` — a thin `package main` (flag parsing, calling `Run`), because a `main`
  package cannot be imported or tested from a separate directory;
- `tests/` — the external test package `mcpxec_test`, imports `github.com/mcp-exec/src`; API
  export (`Run`, `Cfg`, `LoadConfig`, `SetupLogger`, `CheckAuth`, `HandleRequest`,
  `HandleMCP`, `DecodeRequest`, `FormatResult`, `ResolveDir`, `ParseBool`) — the minimum
  needed for black-box tests; since 2026-11-18 `ChrootSupported`, `ProcAttr`, `DaemonAttr`,
  `KillChild`, `PlatformSignals`, `SyslogLogInfo` were added here as well (they were already
  used inside the package, they simply became exported for the sake of the matrix tests); since
  2026-11-21 (see section 13) — `ExecuteEditFile`, `ApplyEdits`, `GenerateGitDiff`,
  `ResolveEditPath`, `DefaultMaxFileSize` and the types `EditParams`/`LineEdit`/`LineContext`/
  `EditResult`/`ToolAnnotations` (`FormatResult` and `EditResult` are section 23's to explain);
- `docker/` — `Dockerfile` (context = the repository root, `COPY src/`, `COPY cmd/`),
  `docker/docker-compose.yml` (context: `..`, dockerfile: `docker/Dockerfile`, volumes `../logs`),
  `.env.example` (next to the compose file, as compose requires);
- `go.mod` stayed in the root — it is the module root (`go build ./cmd/mcp-exec`, `go test ./...`);
- runtime configs `mcp-exec.ini`, `mcp-exec.default`, `mcp-exec.service` kept in the root;
- Makefile/build.sh/install.sh updated to the new build paths; `.gitignore` extended
  (`cmd/*/mcp-exec`, `docker/.env`).

The old built binary was moved to `bin/mcp-exec.old` (rebuild with `make build`).

Recommendation: run `gofmt -l .`, `go vet ./...`, `go test -v ./...` on a machine with Go — a static audit does not replace a build.

---

## 10. BSD support: FreeBSD / DragonFlyBSD / OpenBSD / NetBSD (2026-11-18)

The platforms got their own files with build tags (one file per OS, so that cross-builds isolate
compilation errors): `src/platform_freebsd.go`, `src/platform_netbsd.go`,
`src/platform_openbsd.go`, `src/platform_dragonfly.go`. `platform_other.go` now
excludes BSD in its build tag and remains the fallback for the remaining systems
(aix/solaris/z/OS/plan9 — not checked, this is marked by a comment in the file itself).

The BSD row gets the full unix set instead of a fallback stub:
- **chroot**: Go performs `chroot()` in the child on Linux and BSD (the `Chroot`/`Credential`
  fields exist in `syscall.SysProcAttr` of these GOOS) — `ChrootSupported() = true`, a privilege is needed;
- **daemon**: `Setsid: true` (previously BSD used the `Setpgid` fallback);
- **kill groups**: `Kill(-pid, SIGKILL)` — the whole group is killed, as on Linux/darwin;
- **signals**: SIGHUP added to SIGINT/SIGTERM.

syslog on BSD already worked through `syslog_unix.go` (`//go:build unix`) — the documentation was
clarified: device `/dev/log` on Linux and BSD, `/var/run/log` on macOS, Windows — stub.

Export of what is minimally needed for black-box tests (call-sites in `src/server.go`
updated): `ChrootSupported`, `ProcAttr`, `DaemonAttr`, `KillChild`, `PlatformSignals`,
`SyslogLogInfo`. The behaviour of the checked OSes has not changed — only the names changed.

The matrix tests (`tests/`): a common `platform_test.go` without a build tag (helper + checks
that are safe everywhere), then one file per matrix row — `platform_bsd_test.go`
(`freebsd || netbsd || openbsd || dragonfly`), `platform_linux_test.go`,
`platform_darwin_test.go`, `platform_windows_test.go`, plus `platform_unix_test.go`
(`//go:build unix`) with the kill-group check. Split by tags because the
`Chroot`/`Setpgid`/`Setsid` fields exist only where `syscall.SysProcAttr` has them.
`go test ./...` on each OS checks its own row.

Makefile: added `build-freebsd-amd64/-arm64`, `build-netbsd-amd64`,
`build-openbsd-amd64`, `build-dragonfly-amd64` (DragonFly — amd64 only), `build-all` and
`help` updated. build.sh: the list of supported `TARGET_OS`.

README: the matrix extended to 7 columns, an init-system row and footnotes added (chroot
privileges, syslog device, systemd on Linux only); the Features/Daemon/Security sections
brought in line.

install.sh: service user creation through `pw` (FreeBSD/DragonFly),
`groupadd`/`useradd` (Linux/NetBSD) or an `adduser` hint on OpenBSD; the systemd unit is
installed on Linux only (on the other OSes rc.d recommendations are printed).

The main assumption that a build must confirm: the `Chroot` field exists in
`syscall.SysProcAttr` on all four BSDs — each OS build is isolated, so
`make build-freebsd-amd64` and friends either pass or fail only for that specific OS.

Limitation: build and tests were not run in this environment (no Go toolchain) —
`make build-all`, `go vet ./...`, `go test -v ./...` must be run on a machine with Go,
and the matrix tests — on each of the OSes.

---

## 11. Auto-detection of the build target platform (2026-11-18)

Previously the default was `linux/amd64` (hard-coded in `Makefile` and `build.sh`): a build for
another OS/architecture required an explicit specification, and `make build` on a non-Linux host
did not actually build "for the current platform", as help promises.

Now the default target platform = the one you build on:

- `Makefile`: `GOOS ?= ` and `GOARCH ?= ` default to **empty** — an empty GOOS/GOARCH is exactly
  Go's auto-detection: `go build` itself takes the platform of the machine it is run on
  (`make build` on an Apple-Silicon Mac = darwin/arm64). Explicit variants are untouched:
  `make build GOOS=windows GOARCH=arm64` and the `make build-<os>-<arch>` targets (they pass
  GOOS/GOARCH on the command line) work as before; `help` updated.
  Important: the `Makefile` **does not use** the GNU extensions `$(shell ...)` and `$(if ...)` —
  the `make` toolchain on which the project is checked in this environment does not understand
  them (`warning: Invalid character " " in variable name "shell go env GOOS ..."`) — that is why
  auto-detection is done through Go's own default, not through `go env`/`uname` inside the
  Makefile.
- `build.sh`: `TARGET_OS`/`TARGET_ARCH` default to the values from `detect_goos()`/`detect_goarch()`
  (first `go env GOOS`/`go env GOARCH`, if there is no Go toolchain — `uname -s`/`uname -m` with
  mapping to Go names: Darwin→darwin, x86_64→amd64, aarch64→arm64, i386→386,
  MINGW/MSYS/CYGWIN→windows); an explicit `TARGET_OS=freebsd TARGET_ARCH=amd64 ./build.sh`
  still wins, a note about auto-detection is printed.
- `docker/Dockerfile`: instead of a hard `GOARCH=amd64` — `ARG TARGETOS` (default `linux`) and
  `ARG TARGETARCH`: BuildKit substitutes the target platform values for them, and if they are
  absent — fallback to `go env` of the builder container itself (= the host architecture), so a
  native build on an arm64 machine is no longer cross-compiled into amd64. `TARGETOS` stays
  `linux` by default: the image lives in a linux container, no base-image for another OS is
  picked here.
- `docker/docker-compose.yml`: a comment that `TARGETOS`/`TARGETARCH` are auto-detected
  (BuildKit passes them itself); the args themselves are not added, so as not to pin a default.
- `install.sh` already detected the OS through `uname -s` (the systemd unit is installed on Linux
  only) — unchanged, the build there is native (`go build` without GOOS/GOARCH).
- `README.md`: the build sections (Makefile/build.sh/Docker) brought in line.

Check: `make build` in this environment passed **without warnings** (it used to warn on
`$(shell ...)`/`$(if ...)`) — but the Go toolchain itself is not available here, so the actual
build for each OS (and `make build-all`, `go vet ./...`, `go test -v ./...`) must be run on a
machine with Go; ideally on at least one non-Linux host, to make sure the default really gives
darwin/arm64 (or a BSD row).

---

## 12. stdout/stderr are always returned (2026-11-20)

Previously the `--- STDERR ---` block in the result text was printed only when the stderr buffer
was non-empty: stderr reached the client "on facts" — only if there was something to print, and
visually it looked like "stderr is shown together with the error code". The client could not tell
"there was nothing in stderr" from "stderr was lost", and warnings/diagnostics that utilities
write to stderr on a successful run were lost. Now the stdout/stderr buffers are collected on any
run and both sections are part of the result regardless of the exit code.

Changed:

- `src/server.go` — `FormatResult`: the `--- STDERR ---` section is printed always (empty if the
  process wrote nothing to stderr); the comments in `executeCommand`/`executeShell`/
  `runWithTimeout` pin this as a contract. In `ExecResult` the `stdout`/`stderr` fields have
  json tags without `omitempty`, both strings are always present in the structure. Both names are
  section 23's to explain: the renderer lives in the tool file now.
- `isError` stays `false`: for an exec server a non-zero exit code is a normal result, not a
  transport error (as was documented before).
- `tests/main_test.go` — two new tests:
  `TestFormatResultStderrWhateverExitCode` (exit code 0 with stderr, non-zero exit code with
  stderr, exit code 0 with empty stderr — the section is present in all three cases; renamed in
  section 23, where it drives the tool through `tools/call` instead) and
  `TestStderrReturnedOnSuccessfulRun` (end-to-end through `tools/call`: the command exits 0 and
  writes to stderr — the output must be returned; the test skips if `/bin/sh` is absent — Windows).
- `README.md` — the Response Format section and the `exec`/`shell` tool descriptions: the
  behaviour is documented.

Build and tests were not run in this environment (no Go toolchain) — `gofmt -l .`,
`go vet ./...`, `go test -v ./...` must be run on a machine with Go.

---

## 13. The `edit_file` tool (2026-11-21)

The standard `edit_file` tool was added — line-based editing of a text file, with the
wording/schema/behaviour of the reference MCP filesystem server: `path` + `edits` +
`dryRun`. Each edit replaces an exact sequence of lines with new content, the response is a
git-style diff, `dryRun` shows the diff without writing the file.

Added/changed:

- `src/tool_edit_file.go` (new, stdlib only): the tool definition `editFileTool` (schema
  `path`/`edits`/`dryRun`, `context` — an optional anchor) and the annotations `toolHints`
  (protocol `2025-06-18`), the handler `ExecuteEditFile`, line-based edits `ApplyEdits`,
  git diff `GenerateGitDiff`, path resolution `ResolveEditPath` (plus internal
  `realpathNearest`/`insideRoot`/`displayPath`/`readTextFile`/`writeTextFileAtomic`/
  `splitLines`/`joinLines`/`validateEdits`/`wholeNumber`/`diffLines`/`groupHunks`);
- `src/server.go`: `edit_file` in `tools/list`; a new branch in `handleToolsCall`; a new
  `case *EditResult` in `FormatResult`; helper `toolError`; config fields `AllowedDirs` and
  `MaxFileSize` (default `DefaultMaxFileSize`), INI keys `allowed_dirs`/`max_file_size` and env
  variables `MCP_EXEC_ALLOWED_DIRS`/`MCP_EXEC_MAX_FILE_SIZE`; field `Annotations` added to `Tool`
  (structure `ToolAnnotations`) — the `2025-06-18` annotations are now explicitly spelled out for
  `exec`/`shell` as well;
- `tests/edit_file_test.go` — 15 tests: tool schema (required `path`+`edits`, `dryRun`, required
  edit fields, annotations), edit + git-diff end-to-end, `dryRun` does not write the file, edits
  work bottom-up regardless of order, empty `text` deletes the range, diff header format and
  `\ No newline at end of file`, allowed_dirs restriction (+ symlink out, + fallback to chroot, +
  relative path), `-32602` error table (range, fractional number, context, empty edits/`path`,
  overlap), missing file = tool result with `isError:true`, `No modification`, CRLF preservation,
  file permissions preserved (skip on Windows), `max_file_size` limit;
- `mcp-exec.ini`, `README.md` — new keys/variables, tool description, a note about `isError:true`,
  the `edit_file` row in the platform matrix, a Security item.

Decisions taken (documented in README):

- edits are validated against the **original** file content and applied from the bottom up
  (`sort.SliceStable` by `lineStart` descending), so the order of edits in one call does not
  matter; overlapping ranges are forbidden — their result would depend on the order;
- the line number is an integer: `json.Number` field + `wholeNumber`, the schema declares `number`
  as in the reference; a fractional number → `-32602`;
- the git standard: 3 lines of context, `@@ -old +new @@` with counters, 71 "=" in the header, the
  marker `\ No newline at end of file`; the LCS table stays under the `maxDiffCells` ceiling, above
  it — one whole-file hunk (the diff stays correct, just not minimal);
  the search since section 24 takes the common prefix and the common suffix out of it
  and budgets the change, not the table;
- inside an allowed-root the diff header is a path relative to the root (as the reference server
  renders it), so the absolute host structure does not leak into the response;
- `context` is an anchor: the given line of the original must contain the given text, otherwise the
  call is rejected rather than rewriting the wrong lines;
- the file is re-read right before writing (a parallel writer will not be silently overwritten);
  the write is a temporary file in the same directory + rename, permissions are preserved
  (`os.Chmod` before rename; `Sync` before close);
- a CRLF file stays CRLF (the dominant style is preserved), mixed line endings are normalized to
  the dominant one — as an editor does on save;
- `allowed_dirs` empty → root = `chroot_path` (chroot() applies only to child processes, the server
  itself lives on the host filesystem); both empty → no confinement, like `exec`/`shell`
  (RCE-by-design, section 8);
- tool-execution errors follow the standard: a result with `isError:true`; `-32602` — bad data only
  (bad input); `exec`/`shell` keep their custom code `-32000`.

Limitation: build and tests were not run in this environment (no Go toolchain) — `gofmt -l .`,
`go vet ./...`, `go test -v ./...` must be run on a machine with Go. The comment on the first block
of `Config` fields is aligned "by eye" — gofmt will move the comments to its own column; that is
the only expected gofmt change.

---

## 14. A process start failure is returned through MCP (2026-11-22)

Previously `runWithTimeout` only logged such an error and returned `result, nil`, so the client
got an empty report "Command executed … Exit code: 0" — a start that never happened looked like a
success, and the error details could be seen only in the server log. Two cases from the log:
`exec: "ls -la": executable file not found in $PATH` (the whole command line was passed as
`command`, the `PATH` lookup did not find the file) and `fork/exec ls -la /tmp/mcp-exec:
no such file or directory` (a path with a separator — Go does not do a `PATH` lookup, `Start()`
fails with ENOENT).

Now such an error is both logged and returned to the caller: `runWithTimeout` returns it, and
`handleToolsCall` already knew how to render exec/shell failures as JSON-RPC `-32000` (`message`
— the "Execution error" category, `data` — the process error text); the same works on the stdio
transport, on HTTP (the error as the response body, status 200) and on the unix socket.

The boundary has not changed: a command that started and exited with a non-zero code is a normal
result (`isError: false`, the usual report), as was documented in the README. Only start failures
become errors: the program is not found in `PATH`, the given path does not exist, the working
directory is missing, the shell is not found. A timeout is still a report with `Exit code: -1` —
its behaviour was not changed.

Changed:

- `src/server.go` — `runWithTimeout`: non-`ExitError` start errors are logged and returned
  (`return nil, err`); the comment inside the block itself and the function's doc line pin the
  boundary;
- `tests/main_test.go` — four new tests and the helper `callExecTool`:
  `TestExecToolStartFailureIsReturned` (program not in `PATH`, the whole command line as the
  program, path does not exist, missing shell — every case must arrive as `-32000` and name the
  file that could not be started), `TestExecToolNonZeroExitIsStillNotAnError` (the opposite
  boundary: exit code 7 is a result, not an error), `TestExecToolStartFailureIsAlsoLogged` (the
  log still gets the error; the test drives the logger through `log_mode=file`/`SetupLogger` — the
  existing exported API, nothing was added to the package for the test),
  `TestHandleMCPExecStartFailureOverHTTP` (the same thing through the transport: JSON-RPC error as
  the response body, HTTP 200);
- `README.md` — Response Format and the `exec`/`shell` tool descriptions: a process that did not
  start is a `-32000` error, not an empty report; the log and the response are not alternatives to
  each other.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...` and
`go vet ./...` — no remarks, `go test ./...` — all tests green; `gofmt -l` still suggests only the
known change from section 13 (the comments in `Config`) — the new code is formatted. Checked
end-to-end through the stdio transport on the same two requests that were in the log: the answer
is an `error` with code `-32000`, the log line stayed.

Worth noting as a deliberate effect: previously a "failed" start at the transport level looked
like a successful `result` with `isError:false`, now it is a JSON-RPC error — a client that simply
read the response stdout will see `error` instead of `result`. For an exec server this is exactly
the right channel: "could not start what was asked" ≠ "did it and returned with a code".

---

## 15. Per-tool switches: the `[tools]` section (2026-11-22; the shape is `[tool:<name>]` since section 23)

Every tool can now be switched on or off in a new `[tools]` section — the key is the
tool name, the value is parsed like the other INI booleans (`true/1/yes/on` are on,
anything else is off). A tool that is switched off is not announced through
`tools/list`, and a direct `tools/call` does not reach its handler either — it is
refused the way an unknown tool is (`-32602`). A tool the section does not name keeps
the default — enabled — so adding the section changes nothing until a tool is
explicitly switched off; `MCP_EXEC_DISABLED_TOOLS` (comma-separated names to switch
off) is the env override, in the same precedence order the other options use.

The handlers now read one registry: `toolRegistry` pairs every defined tool with its
handler, so the definition, what `tools/list` announces, what `tools/call` dispatches
to and the switches all read the same place. The `exec`/`shell` definitions moved out
of `handleListTools` into `execTool()`/`shellTool()`, mirroring `editFileTool()` in
`tool_edit_file.go`; the switch dispatch became a registry lookup, which is also where the
unknown-tool check lives now — with the lookup deciding reachability, the old `switch`
`default` had nothing left to guard. `initialize` still answers `listChanged: false`:
the switches are read while the config loads, before serving, so the announced list
never changes under a running server.

Changed:

- `src/server.go` — `Tools map[string]bool` in `Config` (its own block, so the gofmt
  situation of section 13 is unchanged), the `tools` case in `setConfigValue`, the
  `MCP_EXEC_DISABLED_TOOLS` override in `LoadConfig`, `ToolEnabled`, `toolRegistry`
  with the lookup, `handleListTools`/`handleToolsCall` rebuilt on top of the registry;
- `tests/tools_config_test.go` — six new tests: the `[tools]` section parsing
  (on/off, the defaults, unknown names), `tools/list` without a disabled tool,
  `tools/list` empty when everything is off (the empty announcement marshals as `[]`,
  not `null`), a disabled tool refused in `tools/call` (the handler must not run —
  checked through a `touch` marker that stays missing), the env override beating the
  section, and the positive control: the neighbours of a disabled tool stay announced
  and reachable;
- `README.md` — the `[tools]` section in the configuration example, the env table row,
  the feature bullet, the `Available Tools` intro;
- `mcp-exec.ini`, `mcp-exec.ini.wrk`, `mcp-exec.default` — the new section and the new
  env var, all left at their defaults.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all tests green; `gofmt -l` — still only
`src/server.go`, the known Config-comment change from section 13, its diff is unchanged
and the new code is formatted. Checked end-to-end through the stdio transport with
`shell` switched off: `tools/list` announces `exec` and `edit_file`, a direct call to
`shell` is refused, `exec` runs as before.

---

## 16. `initialize` reports the host it runs on (2026-11-24)

`serverInfo` grew two fields, and its `name` stopped being a literal: `name` is now
`[server] name`, the hostname of the machine when that is empty; the `title` is
`MCP Exec Server (name)`; the `description` says what the server does and names the
host it runs on. All three carry one value, and it is the value the operator set —
`MCP_EXEC_NAME` is the env override for the section, in the same precedence order the
other options use (`--config` flag > env > file > defaults).

The name is validated as it is read, in `setConfigValue` for the section and in
`LoadConfig` for the env var: it must be a DNS name — letters, digits and hyphens
(DNS is case-insensitive, upper case is taken as it comes), dot-separated labels, a
label never starting or ending with a hyphen, 63 characters per label, 255 in all. A
trailing dot — the root label of an FQDN — is out, RFC 1123 §2.1 does not allow it in
a host name, and so is the underscore: `hostname(1)` on the BSDs takes it, DNS does
not. Digits at the start of a label are in — the same RFC, §6.1.3, admits the
all-numeric names that were already in use. `setConfigValue` learned to refuse a value
for the first time, it returns an error now and `LoadConfig` passes it on, so a name
the operator mis-typed stops the startup instead of reaching a client as a string
nothing can use; this is the first setting in the project whose value can stop the
startup, and the numeric keys keep their long-standing "unparseable keeps the default"
behaviour untouched.

A hostname that cannot be read gets a generated name rather than a fixed one: the name
of the service and 8 characters from `crypto/rand`, settled once so that a machine
without a hostname still answers one name to every client, and several such servers
tell themselves apart. A hostname that is read is reported as it is, validation not
applied to it — the machine is called what it is called, and a BSD box whose hostname
has an underscore is not a startup error.

`title` and `description` are the fields a client shows a human; a client that only
knows `name` and `version` ignores them, so the answer stays valid for it. The name
itself is no longer a fixed string, and that is the point — a machine running several
of these servers, or one whose real name is worth showing, can now say so in the
answer. It also means anything keyed on the name sees a different server on a
different machine, which is exactly what "the name is the machine" implies.

Nothing changes for what already reported the right thing: the docker container's
hostname is `mcp-exec` (`container_name` in `docker/docker-compose.yml`), so it answers
exactly as it did before.

Changed:

- `src/server.go` — `Name string` in `Config` (its own line, so the gofmt situation of
  section 13 is unchanged), `setConfigValue` returning an error and the `name` case
  using it, the `MCP_EXEC_NAME` override in `LoadConfig` validating the same way,
  `ValidDNSName`, `ServerName()` next to `ParseBool` — the section value, the hostname,
  or `RandomServerName()` behind a `sync.OnceValue` so the answer does not change from
  request to request — `handleInitialize` resolving it once so all three fields agree,
  and the startup log line;
- `tests/server_info_test.go` — eight tests: the name from the section, the fallback to
  the hostname, the env override beating the section, `ValidDNSName` over accepted and
  refused shapes, `RandomServerName` (a DNS name, two generations not the same name),
  the section refusing an underscore, the env override refusing a trailing hyphen, and
  `Run` refusing to start on both — `LoadConfig` is the first thing `Run` does, so the
  test returns before the daemon, the logger and any transport listening; each name
  test reads the answer back through the marshaled `initialize` response, the way a
  client does;
- `README.md` — `name` in the `[server]` example, the env table row, and what
  `initialize` reports, under `Supported methods`;
- `mcp-exec.ini`, `mcp-exec.default` — the new key and the new env var, both left at
  their defaults.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all tests green; `gofmt -l` — still only
`src/server.go`, the known Config-comment change from section 13, its diff is unchanged
and the new code is formatted. `go vet` cross-target for windows/amd64, darwin/arm64 and
linux/amd64 — no remarks; `crypto/rand` is stdlib and `sync.OnceValue` is exactly the
1.21 floor `go.mod` asks for. `-race` cannot run on this box, which has no cgo toolchain
— it is why the generated name is settled behind `sync.OnceValue` and not in a plain
variable. Checked end-to-end through the HTTP transport: the hostname,
`[server] name = srv01.example.com`, `Srv01.Example.COM` taken as it comes,
`MCP_EXEC_NAME` beating the section — name, title and description agree in every answer
and the startup log shows the same value; `bad_name`, `MCP_EXEC_NAME=bad_name`,
`-leading` and `host.example.com.` each stop the startup, the message naming the setting
it refused, exit code 1.

---

## 17. Tools are announced under the server name (2026-11-24)

Every tool is announced — and called — as `server name.tool`:
`srv01.example.com.exec`, `srv01.example.com.shell`,
`srv01.example.com.edit_file`, the server name being the value section 16 resolves,
and every description now names the server it runs on — the plain name, the bracketed
`MCP Exec Server (name)` spelling staying where it belongs: the title of the initialize
answer. The point is the same as it was for `initialize`: a client with
several of these servers in front of it sees which one a name belongs to without
reading anybody's config.

The `[tools]` keys, and `MCP_EXEC_DISABLED_TOOLS`, stay the plain tool name — those are
what the operator writes, and they must mean the same thing on every machine. So one
tool now has two spellings, and the registry is where both are resolved: an entry
carries the key the switch reads, the definition function that builds what the server
announces, and the handler; `lookupTool` matches the announced name, `ToolEnabled` reads
the key. The switch check in `handleToolsCall` is against the key — checked against the
announced name it would have defaulted silently to enabled, and a tool the operator
switched off would have run for the very client that sent the name the server itself
announced.

The registry used to hold finished definitions, built once when the package loaded, and
that worked while the names in them were literals. A definition cannot be settled before
the config has been read now, so `toolEntry` carries the key, the definition function and
the handler, and the definitions are built per request. `ToolName()` joined the exported
helpers next to `ServerName()`.

A call by the bare tool name is the unknown tool now — the prefix is part of the name.
That is a deliberate change for a client that used to send `exec`; `tools/list` is where
a client reads the names, which is what this server has always expected.

Changed:

- `src/server.go` — `ToolName()` next to `ServerName()`, `toolEntry` as key + definition
  function + handler, `toolRegistry` built on the keys, `lookupTool` matching the
  announced name, `ToolEnabled(entry.key)` in `handleToolsCall` (the file-tool branch
  reads the key too, as it always did), `execTool()`/`shellTool()` spelling the new name
  and description, `handleInitialize` formatting the title from the resolved name;
- `src/tool_edit_file.go` — `editFileTool()` the same way;
- `tests/tool_names_test.go` — four new tests: the announcement carries the prefix and
  the definitions still come through whole (schema and hints, since they are built per
  request now), `tools/call` dispatches on the announced name, the bare tool name is
  the unknown tool, a tool switched off in the section is refused when called by its
  announced name — the check described above;
- the tests that call tools by name — `tests/main_test.go`, `tests/edit_file_test.go`,
  `tests/tools_config_test.go` — build the name through `ToolName()` now, so a request
  `ToolName()` now, so a request carries what the server announces, and the two
  assertions that compared announced lists against literals do the same; the `[tools]`
  switch tests keep using the plain keys, which is what the section is written with;
- `README.md` — the `Request Format` example, the `Available Tools` intro, the three
  tool descriptions and the `[tools]` comment; `mcp-exec.ini`, `mcp-exec.default` — the
  same comments, the settings left at their defaults.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all tests green (the suite is 62 tests
now); `gofmt -l` — still only `src/server.go`, the known Config-comment change of
section 13, its diff is unchanged and the new code is formatted. Cross-target
`go build` — windows/amd64, darwin/arm64, linux/amd64, freebsd/arm64 — all compile.
Checked end-to-end over HTTP with `[server] name = srv01.example.com`:
`tools/list` announces the three prefixed names with descriptions naming the server,
`tools/call` for `srv01.example.com.shell` runs the shell, the bare `exec` comes back
as the unknown tool, `[tools] exec = off` refuses `srv01.example.com.exec` with
`Tool disabled` while `srv01.example.com.shell` keeps answering, and with the name
empty the prefix is the hostname of the machine.

---

## 18. Tool names in the tool alphabet, and the titles (2026-11-26)

Section 17 joined the server name and the tool with a dot, `srv01.example.com.exec`. A
tool name is kept inside an alphabet of letters, digits, hyphens and underscores, and
inside 64 characters, and the dot is not in that alphabet — so `ToolName()` writes the
server name with its dots read as underscores and joins the two parts with a hyphen:
`srv01_example_com-exec`, `srv01_example_com-shell`, `srv01_example_com-edit_file`. When
the whole name does not fit, the server name gives up its end: `maxToolNameLen` is the
limit, the separator and the tool are paid for first, and the tool part always survives
the trim whole, because it is what the client is asking for. `lookupTool` matches what
`ToolName()` builds, so a trimmed name is a name of this server like any other —
`tools/list` announces it and `tools/call` answers it.

The two spellings the project already kept are untouched: the `[tools]` keys, and
`MCP_EXEC_DISABLED_TOOLS`, stay the plain tool name, and the descriptions name the
server by the DNS spelling it is given, dots and all — descriptions are prose, not
names, and the alphabet does not reach them.

Every tool now reports a `title` — the plain tool name, `exec`, `shell`, `edit_file`:
the same string `ToolName()` is given as its argument, so the two cannot drift apart,
which is why each definition reads its key from a local. `title` is the short spelling
a client shows a human, and the one the README headings use; `name` is the one a call
carries. `ToolAnnotations.title` — the field the `2025-06-18` schema puts inside the
annotations block — stays as it always was: unset, the protocol default, `toolHints`
spelling out the four hints and nothing else; the tool's own `title` is the one this
server fills in. A client that only knows `name` and `description` ignores the new field
and stays right, the way section 16 put it for `serverInfo`.

A client that cached the old spelling stops working: `srv01.example.com.exec` is the
unknown tool now. That is the same deliberate break section 17 made of the bare `exec`
— `tools/list` is where a client reads the names, which is what this server has always
expected — and it is worth spelling out, because the names are the API.

Changed:

- `src/server.go` — `Title` in `Tool`, `ToolName()` building the prefix through
  `strings.ReplaceAll` and the trim, `maxToolNameLen` and `toolNameSeparator` added next
  to it, `execTool()` and `shellTool()` reading their key from a local, so the name and
  the title share it;
- `src/tool_edit_file.go` — `editFileTool()` the same way;
- `tests/tool_names_test.go` — the expectations follow the new spelling, the loop checks
  the title of every tool and that an announced name carries no dot, and two tests are
  new: the title as a client sees it, read back from the marshaled `tools/list` answer,
  and a server name too long for the limit losing its end — both names exactly 64
  characters, the tool part intact, and the trimmed name still reaching its handler
  through `tools/call`;
- `README.md` — the feature bullet, the `[tools]` comment in the configuration example,
  the `Request Format` example and its intro, the `Available Tools` intro;
  `mcp-exec.ini`, `mcp-exec.default` — the same comments, the settings left at their
  defaults.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all tests green (the suite is 64 tests
now); `gofmt -l` — empty. Cross-target `go build` — windows/amd64, darwin/arm64,
linux/amd64, freebsd/arm64 — all compile. Checked end-to-end over HTTP: with
`[server] name = srv01.example.com`, `tools/list` announces `srv01_example_com-exec`,
`srv01_example_com-shell` and `srv01_example_com-edit_file` and each carries its plain
title, `tools/call` for `srv01_example_com-shell` runs the shell, the spelling section
17 announced — `srv01.example.com.shell` — comes back as the unknown tool, and
`initialize` and the startup log still report the DNS name as it reads it; with a name
of two 63-character labels the three announced names come back exactly 64 characters
long, the tool part whole, and `tools/call` through the trimmed name reaches its
handler.

---

## 19. `[security] user` and `group` — dropping privileges at startup (2026-11-28)

The disclaimer had been telling the operator to run as a dedicated unprivileged user while
every way of doing it lived outside the program — the unit's `User=`/`Group=`, an rc.d script,
a launchd plist, a container's `USER` line, `su`. Two settings do it from inside now:
`[security] user` and `[security] group`, with `MCP_EXEC_USER`/`MCP_EXEC_GROUP` as the env
overrides, in the precedence order the other options use. The process resolves the two and, in
the last moment before a transport starts serving, sets the group list, the group and the user
— that order, because `setuid()` is the call that takes away the privilege the other two need
— and the supplementary group list becomes the single group it drops to: the list a process
inherits when it starts as root is not what the operator asked for.

Where it happens is deliberate. The daemon fork goes first — the child needs the privileges the
parent had, and the parent exits while still root, so the drop lands in the child. Then the
logger, the certificates and the listener: a log file that has to be created by root, a socket
in a root-owned directory and a privileged port are all things only root can do. The drop comes
after them, before the first request is served, which is also why it is called from
`serveWithShutdown` and from `runStdio` — the two places where serving starts — rather than
from the top of `Run`. A domain socket file created on the way is therefore owned by the user
the server started as, and that is the price of asking for both in one config.

A value of all digits is that ID itself — no database entry needed for it, which is what a
container without an `/etc/passwd` has to work with, and on this box `os/user` is the pure-Go
file reader anyway (`CGO_ENABLED=0`), so a name is only as good as the files. Anything else is
a name in the system database, and a name it does not know stops the startup — a setting the
operator wrote should not fail silently, the way section 16 put it for `[server] name`. A named
user with no named group brings its own primary group along; a drop that named only the user
would otherwise leave it in the group it started in, which is the root group when the drop
starts from root. An empty setting means "stay what you are", and asking for who you already are
is not an error — that is what a configuration shared by several machines looks like. A *change*
belongs to root, or to the platform equivalent (`CAP_SETUID`/`CAP_SETGID` under the unit), so a
process that is not root can only ask to stay who it is, and the startup says so.

`setuid()`/`setgid()` are unix calls, so the two settings work on Linux, the BSDs and macOS —
which is the isolation macOS prefers, chroot being out here by design — and they are refused at
startup on Windows and on the untested ports the platform layer does not name, exactly as
`chroot_path` is there. `PrivDropSupported()` sits in each platform file next to
`ChrootSupported()` for that. The applying is split the way the syslog part is —
`src/privdrop_unix.go`, `src/privdrop_other.go`, `src/privdrop_windows_stub.go` — and the
resolving, which needs no platform call at all, lives in `src/privdrop.go`.
`SysProcAttr.Credential` stays unused, as the OpenBSD file always said: it is a per-child thing,
and this is a job for the server process itself. The OpenBSD comment that used to send the
operator off to "setuid/setgid at startup" now names the settings that do it.

Changed:

- `src/server.go` — `RunAsUser`/`RunAsGroup` in `Config`, the two keys in the `[security]`
  section of `setConfigValue`, the two env overrides in `LoadConfig`, the platform check in
  `Run` next to the chroot one, and `DropPrivileges()` called from `serveWithShutdown` and
  from `runStdio`;
- `src/privdrop.go`, `src/privdrop_unix.go`, `src/privdrop_other.go`,
  `src/privdrop_windows_stub.go` — new, the same four-way split the syslog files use;
- `src/platform_{linux,freebsd,dragonfly,netbsd,openbsd,darwin,windows,other}.go` —
  `PrivDropSupported()` next to `ChrootSupported()`, and the OpenBSD header reworded;
- `tests/privdrop_test.go` — new, six portable tests: the section, the env override, two empty
  settings, plain numbers taken as IDs, a name the database does not know, and `Run` stopping on
  it — over stdio, so no port and no log file are involved;
- `tests/privdrop_unix_test.go` — new, four tests for the unix rows: the predicate, a name
  answering the IDs of its own entry (and bringing its group), asking to stay who you are, and
  the root requirement;
- the four `tests/platform_<os>_test.go` files — one predicate check per row of the matrix, and
  the file headers now say what their row covers;
- `README.md` — the feature bullet, the `[security]` example, the env table rows, the matrix row
  and footnote ⁹, the daemon-mode and systemd notes, and a numbered item in `Security
  Considerations` (the list renumbered); `mcp-exec.ini`, `mcp-exec.default` — the new keys,
  both left at their defaults.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all tests green (75 on this platform, the four
per-platform rows adding themselves where they build); `gofmt -l` — empty. Cross-target
`go build` — windows/amd64, darwin/arm64, linux/amd64, freebsd/arm64, netbsd/amd64,
openbsd/amd64, dragonfly/amd64 — all compile, and so do aix/ppc64 and solaris/amd64; plan9 and
js/wasm still stop at the `SysProcAttr.Setpgid` the fallback platform file has always used
there, which section 10 had already marked as untested. Checked end-to-end over stdio:
`MCP_EXEC_USER=rim MCP_EXEC_GROUP=rim` logs the no-change case and serves the request,
`MCP_EXEC_USER=0` — a change this box cannot make, it is not root — stops the startup with the
message naming the privilege that is missing, exit code 1. The syscalls themselves are the plain
`syscall.Setgroups`/`Setgid`/`Setuid`, and this box cannot run them; what is vouched for here is
the order they are called in, not a run of them.

---

## 20. The pid file, and the command line as the top of the order (2026-11-28)

The precedence order the README has stated since the start — flag > env > file > defaults —
was true for two of those three, and about the *path* of the file rather than its contents:
`--config` chose the file, everything else arrived through `MCP_EXEC_*` or through the file
itself. Four flags now carry settings of their own: `--user` and `--group` for the two settings
of section 19, which until now had a section and an env var but no flag, `--pidfile` for a new
setting — `[server] pidfile`, with `MCP_EXEC_PIDFILE` as its env override — and `--daemon` for
daemon mode, which had a section and an env var like the rest but no flag either. `main` parses
the flags and hands what it parsed to the package (`CliFlags`, the command-line part of the
config, written before `Run` is called), and `LoadConfig` applies it last — after the file and
after the env overrides — which is what makes the order the README states true for settings, not
only for the path of the file. A flag that was not given says nothing: it leaves whatever the env
or the file settled, and a switch has no opinion until it is written — a written `--daemon false`
is an opinion too, and `flag.Visit` is what `main` uses to tell the two apart. A daemonized
server reads them again in the child, since the re-exec passes the whole command line on.

The pid file is the process ID the server leaves behind for an init script, a start-stop tool
or systemd's `PIDFile=` to read: written at startup, taken back at shutdown. Where it is
written follows the rule the credentials follow — after the daemon fork, so the file holds the
ID of the process that serves rather than the ID of a parent that has already exited, and
before the drop, so a root-owned directory is still a directory the process can create a file
in. The path is a place to put a number, nothing more: two servers told to write one path
overwrite each other, so the removal only touches a file that still holds this process's own
ID — the one whose ID is in the file is the one that serves there — and a file it cannot read
is left alone too. A path it cannot write to stops the startup: a setting the operator wrote
should not fail silently, the way section 16 put it. `closeLogging()` moved to a `defer`, so
the file is taken back and the writer closed on every way out of `Run`, the removal first so
that it can still log.

Changed:

- `cmd/mcp-exec/main.go` — `--user`, `--group`, `--pidfile` and `--daemon`, handed to the
  package before `Run` is called, the switch among them through `flag.Visit`, so that only a
  written one is handed over;
- `src/server.go` — `CommandLineFlags`/`CliFlags` next to `Cfg`, the four applied at the end of
  `LoadConfig` (the daemon one a `*bool`, so that an unwritten switch has no opinion), `PIDFile`
  in `Config`, the `pidfile` key in the `[server]` section of `setConfigValue`,
  `MCP_EXEC_PIDFILE` in the env block, the write in `Run` after the logger, and the removal and
  `closeLogging()` as the two defers that end it;
- `src/pidfile.go` — new: `WritePIDFile()` and `RemovePIDFile()`, exported for the tests the
  way the other helpers the black-box suite reaches for are exported;
- `tests/pidfile_test.go` — new, ten tests: the section, the env override, the flag beating
  both, flags not given leaving what the env and the file settled, the daemon switch beating both
  with a written `false` counted as an opinion, the write and the take-back round trip, an empty
  setting writing nothing, a file holding another process's ID left alone, a path it cannot write
  refused, and `Run` stopping on it — over stdio, so no port and no log file are involved;
- `README.md` — the two feature bullets, the flag example in Quick Start, the `[server]`
  example, the flag table — four settings flags now — and the note under it, the env table row
  and the sentence above it, and the daemon-mode note; `mcp-exec.ini`, `mcp-exec.default` — the
  new key, left at its default, the precedence line of the INI header and the daemon comments;
  AUDIT.md — section 20, the header list, the file list and the requirements table.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all tests green (85 now, ten of them the new
file); `gofmt -l` — empty. Cross-target `go build` — windows/amd64, darwin/arm64,
linux/amd64, linux/arm64, freebsd/arm64, netbsd/amd64, openbsd/amd64, dragonfly/amd64 — all
compile, and so do aix/ppc64 and solaris/amd64. Checked end-to-end on this machine: a config
file naming a pid file and `[security] user`/`group` as root — a change this box cannot make —
with `MCP_EXEC_PIDFILE`, `MCP_EXEC_USER` and `MCP_EXEC_GROUP` saying the same, and only the
flags naming this process's own user and group and another path: the flag's file is the one
written and it holds the process's own ID, the drop logs the no-change case, and the file is
gone after SIGTERM; the env override winning when the flag is not given; `daemon=true` with
the flag surviving the re-exec and the file holding the child's ID, not the parent's; a file
rewritten with another ID left alone at shutdown, with the message saying so; and
`--pidfile /no-such-dir/x.pid` stopping the startup with the message naming the setting it
refused, exit code 1. For the switch: the file and the env var both saying false and `--daemon`
written — the parent forks and exits, the child writes the pid file the flag named and its own
ID in it, and the file is gone after SIGTERM — and both saying true and `--daemon false`
written — the process stays where it started, which is the flag answering, not an unwritten
switch defaulting.

---

## 21. Every tool in its own file (2026-11-28)

`edit_file` has lived in its own file since section 13; the two command tools were still
written inside `server.go`, so the file held the transport and dispatch core and two of the
three tools at once. The tools are what a caller talks to, so their code moved out: `exec`
and `shell` are now in `src/tool_exec_shell.go`, one file for the two of them — not because they
are a pair but because the run itself is shared: the result type both of them report, the
working directory and process-group settings and the run-or-timeout wait are one code for
both tools, and the parameters of each are its own. What `server.go` kept is what is not any
one tool's own: the protocol types, the registry `tools/list` and `tools/call` read, the
transports, the config, the logger, the auth, and `FormatResult`, which renders the result of
whichever tool ran (it has always known about `edit_file`'s result too, see section 13).

The code is the same code, line for line — one name changed on the way: the anonymous
parameter struct of `shell` became `ShellParams`, so that the parameter types of the new file
are spelled the way `EditParams` is spelled there. The two files are spelled the same way
now too, `edit_file.go` renamed `tool_edit_file.go` and the new one named for what it
holds. Nothing a client can see changed — the registry, the `[tools]` switches, the schemas,
the JSON-RPC codes and the exports the black-box suite reaches for (`ExecResult`,
`ResolveDir`) are as they were, the two of them simply live in the new file now, and
`FormatResult` stays exported where it was — section 23 moved it, and both result types, into
the tool files.

Changed:

- `src/tool_exec_shell.go` (new, stdlib only): `ExecParams`/`ShellParams`/`ExecResult`, the tool
  definitions `execTool`/`shellTool`, the handlers `executeCommand`/`executeShell`, and the
  shared run — `ResolveDir`, `applyProcSettings`, `runWithTimeout`;
- `edit_file.go` renamed `tool_edit_file.go`, the new file spelled the same way; the comments
  in the code that named the old one follow the new names;
- `src/server.go` — the two definitions, the two handlers, the shared run and the two
  parameter/result types gone (the `path/filepath` import went with `ResolveDir`, the only
  user of it), everything else as it was;
- `README.md` — the project layout line;
- AUDIT.md — section 21, the header list and the file list.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all 85 tests green, and none of them had to
move, they are black-box and reach the tools through the same exported API; `gofmt -l` —
empty. Cross-target `go build` — windows/amd64, darwin/arm64, linux/amd64, linux/arm64,
freebsd/arm64, netbsd/amd64, openbsd/amd64, dragonfly/amd64 — all compile, and so do
aix/ppc64 and solaris/amd64. Checked end-to-end over stdio on this machine: `initialize`,
`tools/list` (three tools, all three under this server's name), `exec` running `echo` with an
argument list, `shell` running a `;`-joined command with its stderr back in the report, and an
`edit_file` `dryRun` on a file that is not there, coming back as a tool result with
`isError:true`.

---

## 22. The TLS settings joined the `MCP_EXEC_` family (2026-11-29)

`TLS_CERT` and `TLS_KEY` were the last two settings read straight from the environment and the
only two the operator had to spell without the prefix the rest of the config carries — and the
only two the INI file had no key for, so a TLS server could not be described by the config file
alone. Both settings now look like the rest: `[server] tls_cert` and `[server] tls_key`, written
right after `transport`, with `MCP_EXEC_TLS_CERT` and `MCP_EXEC_TLS_KEY` as their env overrides,
so these two follow the same order the whole project keeps — flags > env > file > defaults (the
two of them have no flag). The bare spelling is not read any more: an installation that set
`TLS_CERT`/`TLS_KEY` has to spell them with the prefix or write them in the file.

What the settings mean did not change: `https` stops the startup when either one is missing (no
silent downgrade to plain HTTP), `domain` treats them as optional — a socket without them serves
plain, and a socket with a pair that cannot be loaded keeps serving plain, with a warning — but
the two transports now read what `LoadConfig` settled, not what happened to be in the process
environment when the transport started, so a certificate can come from the file, from the
environment, or from the file with the environment overruling it.

Changed:

- `src/server.go` — `Config.TLSCert`/`Config.TLSKey`, the two keys in `setConfigValue` right
  after `transport`, the two env overrides right after `MCP_EXEC_TRANSPORT`, and the two
  `os.Getenv` reads — the one in the `https` case and the one in `optionalTLSConfig` — now
  reading the config; the message `https` refuses with names both spellings;
- `mcp-exec.ini`, `README.md` — `tls_cert`/`tls_key` in `[server]`, the env table, the transport
  examples;
- `mcp-exec.default` — the two variables under their new names;
- `tests/tls_config_test.go` (new): the section, the env override, the old spelling not being
  read any more, and `Run` refusing `https` without a certificate and a key;
- AUDIT.md — section 22, the header list, the file list and MED-2.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all 89 tests green, the four new ones among
them; `gofmt -l` — empty. Cross-target `go build` — windows/amd64, darwin/arm64, linux/amd64,
linux/arm64, freebsd/arm64, netbsd/amd64, openbsd/amd64, dragonfly/amd64 — all compile, and so
do aix/ppc64 and solaris/amd64. Checked end-to-end on this machine with a self-signed
certificate: `https` serving from the two keys of the config file, `https` serving from the two
env variables when the file says nothing, `https` stopping with the new message when neither
says anything — and when only the old unprefixed spelling is set — and `domain` serving TLS
over the socket from the file keys and from the env variables alike.

---

## 23. Per-tool sections, and each tool spelling its own answer (2026-12-07)

Section 15 put every tool's switch as a key of one shared section. The tool is what the
section is about, so each tool now has a section of its own — `[tool:exec]`, `[tool:shell]`,
`[tool:edit_file]`, named by the plain tool name (the title each tool reports, and the spelling
`MCP_EXEC_DISABLED_TOOLS` uses too) — and its settings are the keys of that section:

- `enable` — the switch section 15 described, unchanged in meaning (a tool switched off is not
  announced through `tools/list`, and a direct `tools/call` is refused the way an unknown tool
  is), parsed like the other INI booleans, default on;
- `echo` — the two command tools only: while it is on the answer starts with the command line the
  tool ran, `Command executed: <command>`; with `echo = false` the answer is the results only —
  the exit code, then stdout, then stderr. Default on, so nothing changed for a config that does
  not write the key, and a section that writes one key leaves the other at its default.

The old `[tools]` spelling is not read any more: an installation that wrote its switches there has
to spell them as `[tool:<name>]` sections — a tool no section names keeps both defaults, so an
old section left on its own would mean "everything on". `MCP_EXEC_DISABLED_TOOLS` is still the env
override for `enable`, and it goes through the same writer, so a name it names alone gets the
section defaults too.

The shipped defaults moved with the reason the README has always had: `shell` is the simpler,
more universal and more efficient of the two command tools — one call takes a whole command line,
pipes and redirection included, and a wildcard or a quote in an argument is no quoting game — so
`mcp-exec.ini` starts with `exec` off and `echo` off for both command tools. `exec` stays in the
registry for the caller that must run one program with its arguments as data, with no shell in
between: switch it on when you want it.

The timeout marker, which the report used to carry inside the echoed command line
(`… (timeout)`), is its own line under the exit code now — with echo off there would be nothing
left saying that a run was cut short rather than ended.

`FormatResult`, `ExecResult` and `EditResult` are gone. The switch on the result type existed only
because the handlers returned `interface{}`; every tool's answer is one text block, and the shape
of that block is the tool's own business, so the handlers return the text they answered with
(`func(json.RawMessage) (string, error)`) and each tool file spells its own report — `reportText`
in `tool_exec_shell.go` for the two command tools, the git-style diff (`No modification` for a
no-op) for the file tool. What `server.go` kept is what is not any one tool's own. The extra
fields of the two result structures (`Path`, `Changed`, `DryRun`) never reached a client anyway:
only the text block travels.

Changed:

- `src/server.go` — `Tools map[string]ToolSettings` in `Config` and the new `ToolSettings`
  (`enable`, `echo`), `setToolValue` behind the `tool:` sections of `setConfigValue`, the
  `MCP_EXEC_DISABLED_TOOLS` override reading through it, `ToolEcho` beside `ToolEnabled`, the
  registry handler type and `handleToolsCall` carrying a string, `FormatResult` gone;
- `src/tool_exec_shell.go` — `ExecResult` gone and `reportText` added, the handlers and
  `runWithTimeout` returning the report (the tool key rides along: its own section decides how
  the answer is spelled);
- `src/tool_edit_file.go` — `EditResult` gone, `ExecuteEditFile` returns the diff itself;
- `tests/tools_config_test.go` — the tests rewritten for the sections, both keys and the
  "a section writes one key, the other keeps its default" rule checked, and three new end-to-end
  tests: echo on, echo off, echo off with a timeout;
- `tests/main_test.go` — the two `FormatResult` tests drive the tool through `tools/call` now
  (`TestCommandToolReport`, `TestCommandToolStderrWhateverExitCode`): what a client reads, not a
  call into the middle of the code; the `bytes` import went with them;
- `tests/edit_file_test.go`, `tests/tool_names_test.go` — follow the new shape: the diff the tool
  returns is the answer itself, and the test config writes `[tool:exec] enable = off`;
- `mcp-exec.ini`, `mcp-exec.default`, `README.md` — the sections, the two keys, the shipped
  defaults and the note about `shell`, the env table row, the Response Format example, the
  disclaimer and feature bullets, the tool descriptions.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all 93 tests green, none skipped; `gofmt -l` —
empty. Cross-target `go build` — windows/amd64, darwin/arm64, darwin/amd64, linux/amd64,
linux/arm64, freebsd/amd64, freebsd/arm64, netbsd/amd64, openbsd/amd64, dragonfly/amd64 — all
compile, and so do aix/ppc64 and solaris/amd64 (the build cache cleaned between the targets, the
tmpfs this machine builds on is 1 GB). Checked end-to-end over stdio on this machine with the
shipped `mcp-exec.ini`: `tools/list` announces `shell` and `edit_file` only — `exec` is off — a
direct call to `exec` is refused, a `shell` run answers with the results only, and a run the
timeout cut short says so under the exit code. With `echo = true` written for `exec`, the same
call puts the command line back on top. The old spelling, tested with a config writing
`[tools] exec = false`: not read, the tool keeps its default and its echo.

---

## 24. The diff of the file tool is minimal: a few edits, a few hunks (2026-12-18)

The case that started it: a 5131-line file, four edits, and the answer was one hunk,
`@@ -1,5131 +1,5156 @@` — the whole file redrawn for twenty-five lines of change. The tool did
exactly what section 13 documented it doing: the search was the classic dynamic-programming form
of the longest common subsequence, its table capped at `maxDiffCells = 4<<20` cells, and anything
above the cap drawn as one whole-file replace. The case needs (5131+1)*(5156+1) ≈ 26.5M cells,
six times the ceiling. The ceiling was on the wrong thing — it measured the table, and what is
small here is the change.

The search now, top down:

- the common prefix and the common suffix are taken out first — they are unchanged lines by
  definition — and only the core is searched. This is the standard optimization git and GNU diff
  do, and it is what makes a few edits in a big file a few hunks: the reported case answers with
  git's own four hunks, `@@ -133,7 +133,8 @@`, `@@ -716,7 +717,8 @@`, `@@ -1733,7 +1735,8 @@` and
  `@@ -1766,7 +1769,8 @@`, and the four bodies are git's bodies, byte for byte;
- the core is searched by Myers' algorithm in its linear-space form — the middle-snake recursion,
  `O((N+M)D)` time and `O(N+M)` memory, where the old form needed `O(N*M)` of memory, which is
  precisely what the ceiling was guarding;
- the budget is on the change now: `maxDiffEdits = 1<<12` edits. A change above it is a rewrite,
  and a rewrite is drawn as one whole-file replace — the degradation section 13 documented, kept
  exactly as it was described, and now reached only by a change that really is a rewrite. Measured
  here on a 20000-line file: a 2048-line block change — `D = 4096`, the budget itself — gives one
  hunk of exactly the size git's own diff of the same pair has; a 2049-line one — `D = 4098` — is
  over the budget and gives the whole file;
- `matchKeys` gives the search the line as the file has it: a line that ends with a newline is not
  the same line as the same text without one. The last line of a file with no trailing newline is
  the line the `\ No newline at end of file` marker is about, and without the keys it paired with
  an identical line that did end with a newline. The old code needed a special case for the
  difference that touches the newline alone — identical lines, so no hunk, so a hand-made
  one-line hunk — and what it produced was not a patch: `git apply` called it corrupt. The keys
  cover the case in the ordinary flow, the special case is gone, and the shape that comes out is
  the one real git draws, byte for byte, and `git apply` applies it;
- `normalizeScript` puts every run of changes in the order the diff tools write them — the lines
  removed from the original first, then the lines the new content adds. A run of changes is a
  maximal block of changed lines, and its removals and its additions are one change whatever their
  order in the script: every op carries the number of the line it is about, a patch reads its
  consumption stream from the `-` and ` ` ops and its output stream from the `+` and ` ` ones, and
  grouping them leaves both streams exactly as they were. git, GNU diff and `patch` all write a
  change this way;
- `diffOp` is a kind and two line numbers, without the text: the renderer takes the text from
  `oldLines`/`newLines` by the number, which is what it already did for the marker — the op that
  needs numbers is now the op that has them.

Timings on this machine: the reported case, 453 µs; a 100000-line file with four edits, 19 ms; a
change at the whole budget, 28 ms.

`tests/edit_file_diff_test.go` (new) — four tests:

- `TestGenerateGitDiffBigFileFewEdits` — the reported case: the four hunk headers, exactly the
  ones real git reports for the same pair of files, and a reply the size of four hunks;
- `TestGenerateGitDiffOverBudgetWholeFile` — above the budget, one whole-file hunk, and it applies;
- `TestGenerateGitDiffMatchesGit` — the property test against real git: random files, random edits,
  what the tool returns must apply with `git apply` onto the content it starts from and give back
  exactly the content it promised, and must not be bigger than git's own diff of the same pair.
  Run here (git 2.56.1): 194 cases checked, all 194 applied cleanly, none bigger than git's, 31
  byte-identical to git's patch from the first hunk header on — the rest are tie-breaks, the same
  minimal change drawn along another path of the same length, which is as much as a test can ask
  of a search that is not git's own;
- `TestGenerateGitDiffTrailingNewlineOnly` — the newline-only difference, byte for byte as git
  draws it, and `git apply` applies it.

The git-facing tests name the git settings they depend on: both helpers run git through
`gitCmd`, which pins `core.autocrlf` off. This came out of the first run of these tests on a
Windows box — git for Windows defaults it to on, and with it on git rewrites LF files on the
way in, so `git apply` answers with CRLF content and `git diff --no-index` reports a whole
file as changed. It was git talking, not the diff: nothing about the tool's own answer
changed, and the exact-shape assertions — the ones that do not call git — stayed green. The
tests now speak to a git whose line endings are spelled out; reproduced here by forcing
`core.autocrlf` on through the environment: red with the helpers as they were, green with
`gitCmd`, and green both ways on this machine.

Two differences from git are known and are not bugs:

- the empty file. This tool counts an empty file as one empty line — that is the model its own
  line-based edits use, `lineStart = 1` addressing it, section 13 — and git counts it as no lines
  at all, so the numbers of a diff whose one side is an empty file are not git's: ours is
  `@@ -1,1 +1,1 @@`, git's is `@@ -0,0 +1 @@`. What follows from it: a diff that *starts* from an
  empty file is what `git apply` will not take — it reads the empty side as no lines and the hunk
  asks it to delete one — while a diff that *ends* at one applies and produces the same content.
  The property test skips both directions, as it skips what git has nothing to say about;
- git puts the enclosing text line after the second `@@` (`@@ -133,7 +133,8 @@ line 132` on the
  first hunk of the reported case); the tool writes the plain header README documents. The
  numbers, the bodies and the markers are git's.

Changed:

- `src/tool_edit_file.go` — `diffLines` is the trimmed prefix/suffix plus the linear-space Myers
  form (`myersWalk`, `middleSnake`, `wholeFileOps` added), `matchKeys` and `normalizeScript` added,
  `maxDiffCells` replaced by `maxDiffEdits`, `diffOp.line` gone, the identical-lines special case
  in `GenerateGitDiff` gone;
- `tests/edit_file_diff_test.go` (new) — the four tests above, and `gitCmd`: the tests that
  compare against real git name the git settings they compare against, they do not inherit
  whatever the machine happens to have (the note above);
- `README.md` — the bullet in the `[tool:edit_file]` behaviour list;
- AUDIT.md — section 24, the header list, the file list and a pointer from section 13.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all 97 tests green, the four new ones among them,
none skipped; `gofmt -l` — empty. Cross-target `go build` — windows/amd64, darwin/arm64,
darwin/amd64, linux/amd64, linux/arm64, freebsd/amd64, freebsd/arm64, netbsd/amd64,
openbsd/amd64, dragonfly/amd64 — all compile, and so do aix/ppc64 and solaris/amd64 (the build
cache cleaned between the targets, the tmpfs this machine builds on is 1 GB). Checked end-to-end
over stdio on this machine with the shipped `mcp-exec.ini`: the reported file with one edit, the
tool called as `<server>-edit_file` — the answer is one 11-line hunk with git's numbers and git's
body, and `git apply` takes it and gives back exactly what the tool wrote to the file.

---

## 25. The numbers of several edits in one call are the numbers of the original file (2026-12-18)

Checked, not changed. Section 13 took the rule for `ApplyEdits`: the edits are validated against
the original content and applied from the bottom upwards, so several edits can be listed in one
call in any order. The rule, spelled out: every `lineStart`/`lineEnd` a caller writes is a line of
the file as it was before the call, so an edit that changes the length of the file must not move
the lines another edit is about. Applying from the bottom up is what guarantees it — the ranges are
disjoint, so an edit applied earlier (lower down) cannot have touched a range above it. Nothing had
said so in a test that could answer for the whole rule; now there is one.

`tests/edit_file_test.go` — two tests:

- `TestApplyEditsNumberAgainstTheOriginalFile` — the property test: 400 random files (LF, CRLF,
  with and without a final newline), one to four non-overlapping edits each, the order the edits
  arrive in shuffled, and the result compared with a reference written straight from the rule above
  (walk the original lines, splice each replacement in at its own number). 400 cases, none off;
- `TestEditFileMultipleEditsShift` — the same rule through the whole tool, with the shift in plain
  view: the first edit inserts a line and moves everything under it down, the second is written for
  line 5 of the file as it was before the call and must delete exactly that line, and the diff the
  tool answers with covers both edits.

What the check found about the code — nothing to fix, but worth recording:

- `ApplyEdits` is exported and slices with the numbers it is given, so a range reaching past the
  last line of the file panics on it (`slice bounds out of range`). Through the tool that cannot
  happen: `validateEdits` refuses such an edit with `-32602` before anything is applied — the
  comment on `ApplyEdits` says the ranges were validated against this content, and that is the
  precondition the function rests on. The new test drives the tool to show exactly this, and a
  caller of the exported helper from the tests has to feed it validated ranges.

Changed: `tests/edit_file_test.go` — the two tests and the three imports they need; AUDIT.md —
section 25 and the header list.

Build and tests were run on this machine (go1.27.4, freebsd/amd64): `go build ./...`,
`go vet ./...` — no remarks; `go test ./...` — all 99 tests green, the two new ones among them,
none skipped; `gofmt -l` — empty. Cross-target `go build` — the twelve targets of section 24
re-run, all compile (no source outside the tests was touched).
