# MCP Exec Server

[![CI Actions Status](https://github.com/rozhuk-im/mcp-exec/workflows/CI/badge.svg)](https://github.com/rozhuk-im/mcp-exec/actions)

An MCP (Model Context Protocol) server written in Go that allows execution of arbitrary
shell commands and utilities with configurable security features, and edits text files with
the standard line-based `edit_file` tool. Implements protocol version `2025-06-18`.


## Donate
Support the author
* **GitHub Sponsors:** [!["GitHub Sponsors"](https://camo.githubusercontent.com/220b7d46014daa72a2ab6b0fcf4b8bf5c4be7289ad4b02f355d5aa8407eb952c/68747470733a2f2f696d672e736869656c64732e696f2f62616467652f2d53706f6e736f722d6661666266633f6c6f676f3d47697448756225323053706f6e736f7273)](https://github.com/sponsors/rozhuk-im) <br/>
* **Buy Me A Coffee:** [!["Buy Me A Coffee"](https://www.buymeacoffee.com/assets/img/custom_images/orange_img.png)](https://www.buymeacoffee.com/rojuc) <br/>
* **PayPal:** [![PayPal](https://srv-cdn.himpfen.io/badges/paypal/paypal-flat.svg)](https://paypal.me/rojuc) <br/>
* **Bitcoin (BTC):** `1AxYyMWek5vhoWWRTWKQpWUqKxyfLarCuz` <br/>

## Disclaimer

**Use it at your own risk!** Preferably run the server in an isolated
environment — a virtual machine, a container, or a chroot such as
[rozhuk-im/chroot_env](https://github.com/rozhuk-im/chroot_env) (builds
read-only chroots with noexec/nosuid write areas on FreeBSD).

Everything the caller asks for is executed on this host, as the user the server
runs under, and the file tool edits files the same way. The built-in guards
reduce the blast radius, they do not remove it: authentication keeps other
clients out, not the client you already trust.

- The caller is an LLM, so a prompt injected into its context can make it call
  any tool you left switched on — "the model is a trusted caller" is a
  convention, not a guarantee.
- Anything the process can reach it can change or delete: files, devices,
  credentials, other processes, the network. `exec` and `shell` are unconfined;
  only `edit_file` is confined, and only to `allowed_dirs`.
- Command output and file contents travel back into the model's context, so
  whatever the server can read may leave this machine inside the next prompt.
- Run as a dedicated unprivileged user rather than root, and switch off every tool
  you do not use (its own `[tool:<name>]` section) — a tool that is off cannot be called.
- The project comes with no warranty of any kind (see `LICENSE`) and the author
  accepts no liability for what an executed command does to your system.

## Features

- **One LLM, several servers**: a single LLM model can use several `mcp-exec`
  instances at the same time; every tool is announced — and called — under the
  server name, `<server_name>-<tool>` (the name's dots read as underscores, the
  whole name kept within 64 characters), so a client sees which instance a call
  belongs to; every tool also reports a `title` — the plain tool name, the short
  spelling a client shows a human
- **Multiple Transport Modes**: HTTP, HTTPS, Unix domain socket, or stdio
- **Flexible Configuration**: INI format configuration file with environment variable
  overrides and command-line flags (`--config`, `--user`, `--group`, `--pidfile`,
  `--daemon`; precedence: flag > env > file > defaults)
- **Per-Tool Sections** (`[tool:<name>]`, one per tool): `enable` switches a tool on or
  off — one switched off is not announced through `tools/list` and a direct call to it is
  refused (`MCP_EXEC_DISABLED_TOOLS` is the env override for `enable`) — and the two command
  tools answer with the command line they ran only while `echo` is on, `echo = false` leaving
  the results only. The shipped config starts with `exec` off: `shell` is the simpler, more
  universal and more efficient of the two command tools
- **Security Features**:
  - API key authentication (constant-time comparison)
  - Optional chroot isolation for command execution (Linux and the BSDs —
    FreeBSD/DragonFlyBSD/OpenBSD/NetBSD; requires privileges)
  - `user` / `group` — the process drops its privileges in the last moment before it
    serves, so a privileged port, a log file and a root-owned socket are still opened
    while it has the privilege to open them (unix platforms; on Windows the two settings
    are a startup error)
  - Allowed-directory roots for the file tool (`allowed_dirs`) — confinement is checked
    after resolving symlinks, so a symlink cannot be used to escape a root
  - Configurable request/response size limits (oversize request → HTTP 413)
  - POST-only endpoint, OPTIONS preflight supported
  - Working-directory path-traversal guard (`..` cannot escape the root under chroot)
- **File Editing (`edit_file`)**: line-based edits applied from the bottom upwards,
  the git-style diff of the change in the reply, `dryRun` preview, atomic write that keeps
  the original permissions
- **Multiple Logging Options**: stdout, file, or syslog (syslog is not supported on Windows)
- **Daemon Mode**: re-exec + setsid; graceful shutdown on SIGINT/SIGTERM (+SIGHUP on unix)
- **PID File**: `pidfile` — the process ID is written at startup and taken back at
  shutdown; it is written after the daemon fork, so it holds the ID of the process that
  serves, and only while it still holds that ID of its own
- **Portability**: builds and runs natively on Linux, FreeBSD, DragonFly BSD, OpenBSD,
  NetBSD, macOS and Windows (see the platform matrix)
- **Minimal Dependencies**: Pure Go implementation with standard library only

## Project Layout

```
cmd/mcp-exec/       - binary entrypoint (package main, flag parsing)
src/                - sources, package mcpxec (config, handlers, transports, tool files, platform files)
tests/              - black-box tests (package mcpxec_test)
docker/             - Dockerfile, docker-compose.yml, .env.example
mcp-exec.ini        - default INI configuration (runtime config, stays at root)
mcp-exec.default    - /etc/default/mcp-exec template (runtime config)
mcp-exec.service    - systemd unit (runtime config)
Makefile, build.sh, install.sh, LICENSE, AUDIT.md
```

`go.mod` stays at the repository root (module root). Go requires the module root to hold
`go.mod`, and tests of a package live in `tests/` as a separate external test package,
so the binary entrypoint moved to `cmd/mcp-exec/`.

## Quick Start

### Build from Source

```bash
# Using Makefile — builds for the platform you run on (nothing to specify)
make build

# Or using build script — same auto-detected default target
./build.sh

# Or manually
go build -o mcp-exec ./cmd/mcp-exec
```

### Basic Usage

```bash
# Start with default settings (http on 0.0.0.0:8080, ./mcp-exec.ini if present)
./mcp-exec

# Explicit config file
./mcp-exec --config /etc/mcp-exec/mcp-exec.ini

# Command-line flags — the top of the precedence order, so these win over MCP_EXEC_* and
# over the file the --config flag points at
./mcp-exec --config /etc/mcp-exec/mcp-exec.ini --user mcp-exec --group mcp-exec --pidfile /run/mcp-exec.pid

# Print version / usage
./mcp-exec --version
./mcp-exec --help

# Start with stdio transport (for direct integration)
MCP_EXEC_TRANSPORT=stdio ./mcp-exec

# Start with custom configuration
MCP_EXEC_ADDR=127.0.0.1 MCP_EXEC_PORT=9090 ./mcp-exec
```

## Configuration

### Configuration File (INI Format)

Create a `mcp-exec.ini` file with the following sections:

```ini
[server]
; Server name reported by initialize: as the name, in the title
; "MCP Exec Server (name)" and in the description as the host it runs on.
; A DNS name — letters, digits and hyphens, dot-separated labels, no hyphen at
; either end of a label; an invalid value stops the startup. Empty = the hostname
; of this machine, or a generated label when the hostname cannot be read.
name =

; Network address to bind to (empty = all interfaces)
; For transport=domain this is the Unix socket path, e.g. /tmp/mcp-exec.sock
addr = 0.0.0.0

; Port to listen on (ignored for domain/stdio transports)
port = 8080

; Transport type: http, https, domain, stdio
; https needs a certificate and a key — tls_cert and tls_key, just below
transport = http

; TLS certificate and private key file paths. Both are required for the https
; transport (the startup stops without them) and optional for domain (a socket
; serves plain without them, and keeps serving plain when they are set but the pair
; cannot be loaded). MCP_EXEC_TLS_CERT and MCP_EXEC_TLS_KEY are the env overrides
; and beat what is written here.
tls_cert =
tls_key =

; Maximum request size in bytes (default: 1048576 = 1MB)
max_request_size = 1048576

; Maximum response size in bytes (default: 10485760 = 10MB)
max_response_size = 10485760

; Authorization keys (comma-separated list of API keys)
; Leave empty to disable authentication
auth_keys = your-secret-api-key-here

; Run as daemon (true/false). Daemonized via re-exec + setsid;
; log mode "stdout" loses output in daemon mode, use file/syslog.
daemon = false

; Process ID file — the ID is written at startup and taken back at shutdown, and only
; while the file still holds this process's own ID. Written after the daemon fork and
; before the credentials drop, so it holds the ID of the process that serves and a
; root-owned directory is still a directory the server can write into. Give every
; instance its own path — servers sharing one file overwrite each other.
pidfile =

[logging]
; Log mode: stdout, file, syslog
mode = stdout

; Log file path (used when mode = file)
file = /var/log/mcp-exec.log

; Syslog settings (used when mode = syslog; not supported on Windows)
syslog_tag = mcp-exec
syslog_network = udp
syslog_address = /dev/log

[security]
; Chroot path for command execution
; If set, all commands will be executed within this chroot.
; Supported on Linux and the BSDs (FreeBSD, DragonFlyBSD, OpenBSD, NetBSD);
; requires root or CAP_CHROOT. The executable, shell and any
; working directory must exist INSIDE the chroot at the same absolute paths.
chroot_path =

; User and group to drop to before the transport starts serving — names from the system
; database, or plain numeric IDs (a value of all digits is the ID itself, no database
; entry needed). A named user with no named group brings its own primary group along, and
; an empty setting means stay who you are. A name the database does not know stops the
; startup, and so does any change a process that is not root cannot make. Unix platforms
; only — on Windows these two are startup errors.
user =
group =

; Roots the file tool (edit_file) is confined to, comma-separated, e.g.
;   allowed_dirs = /srv/mcp-exec/files, /etc/mcp-exec
; With no roots set the file tool falls back to chroot_path as its root
; (chroot() is applied to the child processes only, so the server itself sees
; the host filesystem); with neither set it is unconfined, like exec/shell.
; Absolute paths are required when allowed_dirs is set, and symlinks cannot
; take the tool outside a root.
allowed_dirs =

; Largest file the file tool will read, in bytes (default: 10485760 = 10MB)
max_file_size = 10485760

[tool:exec]
; Per-tool sections — one section per tool, named by its plain tool name. enable is the
; switch (a tool switched off is not announced through tools/list, and a direct call to it
; is refused); the two command tools have a second key, echo, which puts the command line
; they ran at the top of the answer — with echo = false the answer is the results only, the
; exit code and the two outputs. A tool no section names keeps both defaults (on, on).
; exec ships off: shell is the simpler, more universal and more efficient of the two command
; tools — one call takes a whole command line, pipes and redirection included.
enable = false
echo = false

[tool:shell]
enable = true
echo = false

[tool:edit_file]
enable = true
```

### Command-Line Flags

| Flag | Description |
|------|-------------|
| `--config <path>` | Path to INI configuration file (overrides env and default path) |
| `--user <name\|id>` | User to drop to before serving — a name or a numeric ID (unix platforms) |
| `--group <name\|id>` | Group to drop to before serving — a name or a numeric ID (unix platforms) |
| `--pidfile <path>` | Write the process ID to this file at startup and take it back at shutdown |
| `--daemon` | Run as daemon — re-exec + setsid; a switch, so only a written one has an opinion |
| `--version` | Print version and exit |
| `--help` | Print usage and exit |

A flag is the top of the precedence order: what one carries beats `MCP_EXEC_*` and beats
the file the flag itself points at, and a flag that was not given says nothing — it
leaves whatever the env or the file settled. `--daemon` is a switch, so it has an opinion
only when it is written — and a written `--daemon false` is an opinion too.

### Environment Variables

All configuration options can be overridden via environment variables
(they override the config file, and the command-line flags above override them):

| Variable | Description |
|----------|-------------|
| `MCP_EXEC_CONFIG` | Path to configuration file (default: `mcp-exec.ini`) |
| `MCP_EXEC_NAME` | Server name reported by `initialize` — a DNS name (letters, digits, hyphens, labels); empty = the hostname |
| `MCP_EXEC_ADDR` | Network address; for `domain` transport — unix socket path |
| `MCP_EXEC_PORT` | Port to listen on |
| `MCP_EXEC_TRANSPORT` | Transport type: `http`, `https`, `domain`, `stdio` |
| `MCP_EXEC_TLS_CERT` | TLS certificate file path — the env name of `[server] tls_cert` (required for `https`, optional for `domain`) |
| `MCP_EXEC_TLS_KEY` | TLS private key file path — the env name of `[server] tls_key` (required for `https`, optional for `domain`) |
| `MCP_EXEC_AUTH_KEYS` | Comma-separated list of API keys |
| `MCP_EXEC_MAX_REQ_SIZE` | Maximum request size in bytes |
| `MCP_EXEC_MAX_RESP_SIZE` | Maximum response size in bytes |
| `MCP_EXEC_CHROOT` | Chroot path for command execution (Linux and the BSDs) |
| `MCP_EXEC_USER` | User to drop to before serving — a name or a numeric ID (unix platforms) |
| `MCP_EXEC_GROUP` | Group to drop to before serving — a name or a numeric ID (unix platforms) |
| `MCP_EXEC_ALLOWED_DIRS` | Roots the `edit_file` tool is confined to (comma-separated) |
| `MCP_EXEC_MAX_FILE_SIZE` | Largest file `edit_file` will read, in bytes |
| `MCP_EXEC_DISABLED_TOOLS` | Tools to switch off (comma-separated names), overrides the `enable` key of their `[tool:<name>]` sections |
| `MCP_EXEC_DAEMON` | Run as daemon (true/false/1/0/yes/no/on/off) |
| `MCP_EXEC_PIDFILE` | Process ID file — written at startup, taken back at shutdown |
| `MCP_EXEC_LOG_MODE` | Log mode: `stdout`, `file`, `syslog` |
| `MCP_EXEC_LOG_FILE` | Log file path |
| `MCP_EXEC_SYSLOG_TAG` | Syslog tag |
| `MCP_EXEC_SYSLOG_NETWORK` | Syslog network (tcp, udp, unix) |
| `MCP_EXEC_SYSLOG_ADDRESS` | Syslog address |

## API Reference

### HTTP Transport

The server accepts JSON-RPC 2.0 requests at the `/mcp` endpoint.

- **Method**: `POST` only (`GET`/`PUT`/... → `405`, `OPTIONS` → `204` with CORS headers)
- **Limits**: oversized request body → `413` (JSON-RPC error body); oversized response →
  JSON-RPC error. All limits apply on HTTP and stdio transports.
- **Notifications** (`notifications/initialized`, `notifications/cancelled`, legacy
  `initialized`) are consumed without a response (HTTP `204` / nothing on stdio).
- **Statuses**: auth failure → `401`, large request → `413`, JSON-RPC errors in the body
  are returned with `200`.

Supported methods: `initialize`, `notifications/initialized`, `notifications/cancelled`,
`ping`, `tools/list`, `tools/call`, `resources/list`, `prompts/list` (empty lists).

`initialize` reports the server as `{"name": ..., "title": ..., "version": ..., "description": ...}`:
`name` is `[server] name` (`MCP_EXEC_NAME`), the hostname of this machine when it is empty, a
generated DNS label when the hostname cannot be read — and an invalid name from the file or the
env var stops the startup. The `title` is `MCP Exec Server (name)`, the `description` says what
the server does on that host, and `version` is what `-ldflags -X main.version=` stamped.

#### Request Format

The name in `params` is the announced name — `<server_name>-<tool>`: the dots of the
server name read as underscores, a hyphen joins the two parts, and the whole name is
kept within 64 characters (a server name too long for that loses its end). The server
name is what `initialize` reports (see above); a client takes the name from
`tools/list`, where every tool also carries its `title` — the plain tool name.

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/call",
  "params": {
    "name": "srv01_example_com-exec",
    "arguments": {
      "command": "ls",
      "args": ["-la"],
      "dir": "/tmp",
      "timeout": 30
    }
  }
}
```

#### Response Format

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "content": [
      {
        "type": "text",
        "text": "Exit code: 0\n\n--- STDOUT ---\ntotal 8\n..."
      }
    ],
    "isError": false
  }
}
```

**stdout and stderr are always returned, whatever the exit code was.** A run that exits
`0` but writes warnings, progress or diagnostics to stderr still gets that stderr back, and
the `--- STDERR ---` section is emitted even when nothing was written there — so a client
can tell "nothing on stderr" from "stderr was dropped". `isError` stays `false`: a non-zero
exit code is a normal outcome for an exec server, not a transport error.

**The `Command executed:` line on top is the tool's own `echo` switch** (`[tool:exec] echo`,
`[tool:shell] echo`, default on). With `echo = false` the answer is the results only — the
exit code and the two outputs — which is what the example above shows, the shipped config
having it off. A run the timeout cut short says so whatever echo says.

**A tool that cannot do its job answers with `isError: true`.** For the file tool this
follows the protocol: an execution failure (the file is missing, a read or a write failed,
the file changed under the caller) is a tool *result* whose `content` carries the message
and whose `isError` is `true`; only bad input — unparsable arguments, out-of-range line
numbers, a path outside the allowed directories — travels the JSON-RPC error channel with
code `-32602`. The `exec`/`shell` tools keep reporting execution errors as JSON-RPC
`-32000` (the server's own custom range, `-32001`/`-32002` are used the same way).
A process that never started — the program is not in `PATH`, the path given as
`command` does not exist, the working directory is missing — is exactly such an
error: it reaches the caller as `-32000`, not as an empty "exit code 0" report.
The failure is written to the log as well; logging and answering are not alternatives.

### Authentication

Authentication can be provided via:

1. **Authorization Header**: `Authorization: Bearer <api-key>`
2. **X-API-Key Header**: `X-API-Key: <api-key>`

Key comparisons use `crypto/subtle` constant-time comparison. If `auth_keys` is empty,
authentication is disabled. Stdio transport is unauthenticated by design (local pipe).

### Available Tools

Every tool carries the `2025-06-18` annotation hints (`readOnlyHint`, `destructiveHint`,
`idempotentHint`, `openWorldHint`), so a client can see what a call is allowed to do before
making it.

Every tool has its own `[tool:<name>]` section — `enable` is the switch, parsed like the
other INI booleans, and a tool that is switched off is not announced through `tools/list`,
and a direct `tools/call` does not reach its handler either — it is refused the way an
unknown tool is. The two command tools have a second key, `echo`: with it off the report is
the results only. Both keys default to on, and a tool no section names keeps both defaults.

A tool answers to the announced name — `<server_name>-<tool>`, the server name being
what `initialize` reports (see above), its dots written as underscores and the whole
name kept within 64 characters, so a server name too long for that loses its end. The
`[tool:<name>]` section names and `MCP_EXEC_DISABLED_TOOLS` stay the plain tool names: what
operator writes does not depend on which machine the call lands on, and the plain name
is also what every tool reports as its `title` — the field a client shows a human,
`name` being the one a call carries. Every tool description names the server it runs
on; `name` below is that name, and the headings below are the plain tool names.

#### `exec` - Execute a command directly

Execute a program directly with arguments, on `name`.

**Parameters:**
- `command` (required): Command to execute
- `args` (optional): Command arguments as array
- `env` (optional): Environment variables as KEY=VALUE array
- `dir` (optional): Working directory (under chroot — path inside the chroot; `..` cannot
  escape the new root)
- `timeout` (optional): Timeout in seconds (default: 60)

**Returns:** the process report — `Command executed` while `[tool:exec] echo` is on (the
shipped config has it off, which leaves the results only), `Exit code`, `--- STDOUT ---`,
`--- STDERR ---`; stdout and stderr are always included, whatever the exit code was.
A process that could not be started — the program is not in `PATH`, the path in
`command` does not exist, the working directory is missing — comes back as the
JSON-RPC error `-32000` with the process error in `data`.

**Example:**
```json
{
  "command": "echo",
  "args": ["Hello, World!"],
  "timeout": 10
}
```

#### `shell` - Execute through shell interpreter

Execute a command through shell interpreter, on `name`.

**Parameters:**
- `command` (required): Shell command to execute
- `shell` (optional): Shell to use (default: `/bin/sh`)
- `env` (optional): Environment variables
- `dir` (optional): Working directory
- `timeout` (optional): Timeout in seconds

**Returns:** the same report as `exec` — the command line on top while `[tool:shell] echo` is
on (the shipped config has it off), then the exit code and both outputs, whatever the exit
code was — and the same JSON-RPC error `-32000` when the shell or the working directory does
not exist, so the process never started.

**Example:**
```json
{
  "command": "echo 'Hello, World!' && date",
  "shell": "/bin/bash"
}
```

#### `edit_file` - Make line-based edits to a text file

Make line-based edits to a text file. Each edit replaces exact line sequences with new
content. Returns a git-style diff showing the changes made. Only works within allowed
directories. It runs on `name`.

**Parameters:**
- `path` (required): the file to edit — absolute when `allowed_dirs` is set
- `edits` (required, at least one): the line-based edits, each one being `lineStart` and
  `lineEnd` (1-indexed, inclusive) plus `text`; `text` may itself be several lines long and
  an empty `text` deletes the range. An optional `context` (`line` + `text`) anchors an edit
  to the original file — if that line does not hold that text, the call is refused instead
  of quietly rewriting the wrong lines
- `dryRun` (optional, default `false`): preview the change as a git-style diff without
  writing the file

**Behaviour:**
- edits are applied from the bottom of the file upwards, so every edit's line numbers stay
  valid whatever order they arrive in; overlapping ranges are rejected, since their result
  would depend on the order they are applied in
- the reply is the git-style diff of the change — `Index:` / `===` / `--- ` / `+++ ` headers,
  `@@ -old +new @@` hunk headers, git's three lines of context, and the
  `\ No newline at end of file` marker where git would put it; a call that turns out to
  change nothing answers `No modification`
- the diff is minimal the way git's is: a few edits in a big file come back as a few
  hunks with the same numbers git gives the same change — only a change bigger than
  4096 edited lines is drawn as one whole-file replace, which stays a correct patch,
  just not a minimal one
- inside an allowed root the diff header shows the path relative to that root (as the
  reference server does), so the absolute layout of the server host is not leaked
- a file that predominantly uses CRLF stays CRLF; mixed line endings are normalised to the
  file's dominant style, which is what an editor does on save
- the file is written atomically — a temporary file in the target's own directory, then a
  rename — and keeps its original permissions; it is re-read immediately before writing so a
  concurrent writer is not clobbered silently
- failures to touch the file are reported as a tool result with `isError: true`; bad input
  is a JSON-RPC error `-32602`

**Example:**
```json
{
  "path": "/srv/mcp-exec/files/hosts",
  "edits": [
    {
      "lineStart": 3,
      "lineEnd": 4,
      "text": "beta\tupdated line",
      "context": { "line": 1, "text": "alpha" }
    }
  ],
  "dryRun": true
}
```

## Build Options

### Using Makefile

`make build` needs no flags to target the machine it runs on: `GOOS`/`GOARCH` are left
empty by default, and an empty GOOS/GOARCH is Go's own auto-detection — plain
`go build` builds for the host platform. Set them to cross-build; the
`build-<os>-<arch>` targets below do exactly that.

```bash
# Build for the current platform (output: ./bin/mcp-exec) —
# on an Apple-Silicon Mac this builds darwin/arm64
make build

# Build for specific platform
make build-linux-amd64
make build-linux-arm64
make build-darwin-amd64
make build-darwin-arm64
make build-windows-amd64
make build-freebsd-amd64
make build-freebsd-arm64
make build-netbsd-amd64
make build-openbsd-amd64
make build-dragonfly-amd64

# Any other GOOS/GOARCH pair the Go toolchain supports
make build GOOS=openbsd GOARCH=arm64

# Build for all platforms
make build-all

# Run tests
make test

# Clean build artifacts
make clean

# Install to /usr/local/bin
make install
```

### Using build.sh

`TARGET_OS`/`TARGET_ARCH` default to the platform the script runs on (detected via
`go env`, with `uname` as the fallback); set them only to cross-build.

```bash
# Basic build (targets the host platform)
./build.sh

# Custom build directory
BUILD_DIR=/opt/mcp-exec ./build.sh

# Cross-compilation (also freebsd/netbsd/openbsd/dragonfly; dragonfly is amd64-only)
TARGET_OS=freebsd TARGET_ARCH=amd64 ./build.sh
TARGET_OS=darwin TARGET_ARCH=arm64 ./build.sh
```

### Using Docker

Architecture is auto-detected: BuildKit passes `TARGETARCH` for the target platform, and
`go env GOARCH` covers a plain native build, so a native build on an arm64 host stays
arm64. The container OS is Linux, so `TARGETOS` defaults to `linux`.

```bash
# From the repository root:
docker compose -f docker/docker-compose.yml up --build

# Or from the docker/ directory (uses docker/.env, see docker/.env.example):
cd docker && cp .env.example .env && docker compose up --build

# To force another architecture pass the build arg explicitly:
docker build -f docker/Dockerfile --build-arg TARGETARCH=arm64 .
```

## Transport Modes

### HTTP/HTTPS

Standard HTTP/HTTPS server. Useful for network-based MCP clients.

```bash
MCP_EXEC_TRANSPORT=http ./mcp-exec
MCP_EXEC_TLS_CERT=/path/to/cert.pem MCP_EXEC_TLS_KEY=/path/to/key.pem MCP_EXEC_TRANSPORT=https ./mcp-exec
```

`https` **requires** `tls_cert`/`tls_key` — the `[server]` keys of the config file or the
`MCP_EXEC_TLS_CERT`/`MCP_EXEC_TLS_KEY` environment variables; the server exits with an
error if they are missing (no silent downgrade to plain HTTP).

### Domain Socket

Unix domain socket transport. Set `MCP_EXEC_TRANSPORT=domain` and put the socket path in
`addr` (`MCP_EXEC_ADDR` / `[server] addr`). The `port` is ignored. Stale socket files from
previous runs are cleaned up on startup and on exit. TLS is optional: set `tls_cert`/`tls_key`
(or `MCP_EXEC_TLS_CERT`/`MCP_EXEC_TLS_KEY`) to serve TLS over the socket.

```bash
MCP_EXEC_TRANSPORT=domain MCP_EXEC_ADDR=/tmp/mcp-exec.sock ./mcp-exec
```

### Stdio

Direct stdio transport. Useful for direct integration with MCP-compatible applications.
Request/response size limits are enforced on this transport as well.

```bash
MCP_EXEC_TRANSPORT=stdio ./mcp-exec
```

### Platform Support Matrix

| Feature                     | Linux     | FreeBSD | DragonFlyBSD | OpenBSD | NetBSD | macOS   | Windows |
|-----------------------------|-----------|---------|--------------|---------|--------|---------|---------|
| http / https                | ✅        | ✅      | ✅           | ✅      | ✅     | ✅      | ✅      |
| domain (unix socket)        | ✅        | ✅      | ✅           | ✅      | ✅     | ✅      | ⚠️¹     |
| stdio                       | ✅        | ✅      | ✅           | ✅      | ✅     | ✅      | ✅      |
| edit_file (file tool)       | ✅        | ✅      | ✅           | ✅      | ✅     | ✅      | ✅      |
| chroot_path                 | ✅²       | ✅²     | ✅²          | ✅²     | ✅²    | ❌³     | ❌³     |
| logging to syslog           | ✅⁴       | ✅⁴     | ✅⁴          | ✅⁴     | ✅⁴    | ✅⁴     | ❌⁵     |
| daemon (setsid)             | ✅        | ✅      | ✅           | ✅      | ✅     | ✅      | n/a⁶    |
| SIGINT/SIGTERM/SIGHUP       | ✅        | ✅      | ✅           | ✅      | ✅     | ✅      | ❌⁷     |
| init system for the service | systemd⁸  | rc.d⁸   | rc.d⁸        | rc.d⁸   | rc.d⁸  | launchd⁸ | n/a⁸   |
| user and group (setuid)     | ✅        | ✅      | ✅           | ✅      | ✅     | ✅      | ❌⁹     |

¹ Unix domain sockets exist on Windows but are not typically used; the transport works via
Go's `net` package.
² `chroot()` is applied in the child before exec: Go exposes `SysProcAttr.Chroot` on Linux
and on the BSDs, so exec-time chroot works natively there. It needs privileges — root, or
`CAP_CHROOT` under the systemd unit on Linux. The chroot must contain every executable,
shell and working directory at the same absolute paths.
³ `chroot_path` is not used on these platforms (on macOS `SysProcAttr.Chroot` exists but the
project keeps it disabled by design); setting it is a fatal startup error. It does not confine
the file tool either — the server process itself is never chrooted, so `allowed_dirs` is what
confines `edit_file` (the chroot directory is used as its root by default).
⁴ Syslog devices: `/dev/log` on Linux and the BSDs, `/var/run/log` on macOS — all handled by
`log/syslog` (`src/syslog_unix.go`, build tag `unix`).
⁵ `log/syslog` cannot connect on Windows; `log_mode=syslog` fails at startup.
⁶ Daemon mode forks with setsid on unix-like platforms; on Windows `daemon=true` re-execs the
child without setsid.
⁷ Graceful shutdown on Windows handles SIGINT/SIGTERM only; unix platforms also handle SIGHUP.
⁸ The shipped `mcp-exec.service` and `/etc/default/mcp-exec` are for Linux/systemd. On
FreeBSD/DragonFlyBSD/OpenBSD/NetBSD use the platform init system — an rc.d script running the
same `--config` command line; on macOS use a launchd plist. `daemon=true` in the config works
on every unix platform and is the simplest option when there is no init system. `install.sh`
skips the unit on non-Linux systems.
⁹ `setuid()`/`setgid()` are unix calls, so `user`/`group` work on Linux, the BSDs and
macOS, and are a startup error on Windows. The drop happens in the last moment before a
transport serves — the log file, the certificates, the socket and a privileged port are
all opened while the process is still privileged — and only root, or the platform
equivalent, can change credentials, so a process that is not root can only ask for what it
is already.

## Daemon Mode

`daemon=true` re-execs the process, the parent exits, and the child runs in a new session
(setsid) so it survives terminal closure. The child inherits stdin/stdout/stderr as
`/dev/null`, so `log_mode=stdout` produces no visible output in daemon mode — use
`file` or `syslog`. The `MCP_EXEC_DAEMONIZED=1` marker env var prevents a fork loop.
Works on Linux, FreeBSD, DragonFly BSD, OpenBSD, NetBSD and macOS (on Windows the child is
re-execed without setsid).

The re-exec keeps the credentials it started with, so `user` and `group` are applied in
the child, in the last moment before it serves — see Security Considerations.

A `pidfile` is written by the child for the same reason: the ID a pid file carries is the
ID of the process that serves, and an init script or systemd's `PIDFile=` (with
`Type=forking`) reads exactly that.

## Security Considerations

1. **Authentication**: Always use authentication in production environments.
   This server executes arbitrary commands — without keys it is an open RCE endpoint.
2. **Chroot**: available on Linux and the BSDs (FreeBSD/DragonFlyBSD/OpenBSD/NetBSD).
   `chroot()` requires root or the platform equivalent — on Linux add
   `AmbientCapabilities=CAP_CHROOT` to the systemd unit when running as a non-root user;
3. **User and group**: `user` and `group` (and `MCP_EXEC_USER`/`MCP_EXEC_GROUP`) are the
   setting version of the disclaimer's advice — run as a dedicated unprivileged user. A
   value is a name from the system database, or a plain numeric ID; a name the database
   does not know stops the startup, and so does any change a process that is not root
   cannot make — only root, or the platform equivalent (`CAP_SETUID`/`CAP_SETGID` under
   systemd), can change credentials, so a non-root process can only ask to stay who it is.
   The drop is applied in the last moment before a transport starts serving, so the log
   file, the certificates, the socket and a privileged port are all opened while the
   process still has its privileges; after it, the commands the tools run belong to the
   user the config names. Asking for the user and group you already are is not an error,
   and that is what a configuration shared by several machines looks like.
4. **`edit_file` roots**: `allowed_dirs` (and `MCP_EXEC_ALLOWED_DIRS`) confine the file
   tool, and the check is made after resolving symlinks, so a link cannot take it outside
   the roots. With no roots the tool falls back to `chroot_path` as its root; with neither
   set it is unconfined, exactly as `exec`/`shell` are. Set `max_file_size` to keep the tool
   from pulling a huge file into memory.
5. **Size Limits**: Configure appropriate request/response size limits; they are enforced
   on HTTP, domain socket and stdio transports.
6. **Network**: Bind to appropriate network interfaces; CORS is `*` by default, so any
   browser origin may POST to this endpoint.
7. **Logging**: Enable logging for audit purposes.
8. **Command injection**: The `shell` tool passes the command string to `sh -c` as is —
   that is the intended behaviour (arbitrary utilities, arbitrary arguments), so treat
   the model as a trusted caller or use chroot isolation.

## Example systemd Service

The shipped `mcp-exec.service` matches this example (create user `mcp-exec` first —
`install.sh` does it automatically):

```ini
[Unit]
Description=MCP Exec Server
Documentation=https://github.com/mcp-exec
After=network.target

[Service]
Type=simple
User=mcp-exec
Group=mcp-exec
ExecStart=/usr/local/bin/mcp-exec --config /etc/mcp-exec/mcp-exec.ini
EnvironmentFile=-/etc/default/mcp-exec
Restart=on-failure
RestartSec=5

# chroot() needs CAP_CHROOT when running as a non-root user
AmbientCapabilities=CAP_CHROOT

# Security hardening
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/log
PrivateTmp=true

# Resource limits
LimitNOFILE=65535
LimitNPROC=128

[Install]
WantedBy=multi-user.target
```

On FreeBSD, DragonFly BSD, OpenBSD and NetBSD the equivalent is an rc.d script
(`/usr/local/etc/rc.d/mcp-exec`, using `/etc/rc.subr` on FreeBSD/DragonFly, `rc.subr` on
OpenBSD/NetBSD) running the same `--config` command line; on macOS use a launchd plist.
`install.sh` installs the systemd unit only on Linux.

The unit's own `User=`/`Group=` lines are the same job as `[security] user` and
`[security] group`: they put the process into the right credentials before it starts, so the
settings have nothing left to change there. The settings are for the runs where no init
system does it — `daemon=true`, an rc.d script, a launchd plist, or a start by hand — which
is what the disclaimer's "run as a dedicated unprivileged user" costs to do by hand. Setting
both the unit lines and the settings is not a conflict: the unit gets there first, and the
process then finds itself already where it asked to be.

## License

BSD License — see `LICENSE`.

## Author

Rozhuk Ivan and AI
