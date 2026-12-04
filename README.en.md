# Agent Boot

English | [简体中文](README.md)

A single-file CLI for bootstrapping a new development machine. Agent Boot checks and installs AI coding agents and common development tools using a fixed catalog and installation rules. It uses only the Go standard library and needs no preinstalled language runtime to start.

## Run

Get the matching executable and `SHA256SUMS` from [Releases](https://github.com/agent-boot/agent-boot/releases). If no release assets are available yet, build from source below. Committing source does not publish a release automatically.

| Platform | amd64 | arm64 |
| --- | --- | --- |
| Windows | `agent-boot-windows-amd64.exe` | `agent-boot-windows-arm64.exe` |
| macOS | `agent-boot-darwin-amd64` | `agent-boot-darwin-arm64` |
| Ubuntu / Debian | `agent-boot-linux-amd64` | `agent-boot-linux-arm64` |

On macOS/Linux, grant execute permission with `chmod +x <filename>`. Rename the executable to `agent-boot` (or `agent-boot.exe`) if desired. Windows PowerShell requires `./` or `.\` before a local executable. macOS builds are not signed or notarized.

```sh
agent-boot --lang en list
agent-boot --lang en doctor
agent-boot doctor git node python --lang en
agent-boot install codex git --dry-run --lang en
agent-boot install codex git --lang en
agent-boot --help --lang en
```

Select output language with **`--lang zh`** or **`--lang en`**, before or after the command or tool names. The default is Chinese (`zh`). Language affects Agent Boot's help, diagnostics, plans, errors, and sign-in hints; it does not affect installation commands or translate raw third-party installer/version output.

- `list`: list supported tools and install sources for this platform.
- `doctor [names...]`: check selected tools, or all tools if omitted; display versions when available.
- `install names...`: process names in order, installing dependencies first. Skip tools that already work. Continue with independent tools after failures and return a nonzero exit code.
- `install ... --dry-run`: perform read-only version checks and print sources, prerequisites, commands, and download steps. No downloads, installers, or installation-directory writes.

Exit codes: `0` success; `1` missing tools, prerequisite/install/verification failure, or cancellation; `2` invalid arguments or unsupported platform.

## Installation routes

| Tool | Windows | macOS | Ubuntu / Debian |
| --- | --- | --- | --- |
| `codex` | npm `@openai/codex@latest` | Same | Same |
| `claude` | npm `@anthropic-ai/claude-code@latest` | Same | Same |
| `git` | WinGet `Git.Git` | Homebrew `git` | apt `git` |
| `node` | Official ZIP | Official tar.gz | Official tar.gz |
| `python` | WinGet `Python.Python.3.15` | Homebrew `python@3.15` | apt `python3` |

Both architectures are build targets. Runtime compatibility still depends on each installed tool and the system libraries. Only Linux distributions with `/etc/os-release` ID `ubuntu` or `debian` are accepted in this version.

Existing Node.js/npm are reused. If neither exists, install pinned Node.js LTS **v26.13.1**, which includes npm. If npm exists but Node.js is unavailable, or existing npm is broken, report a repair instruction instead of reinstalling npm. Existing Node.js versions are never automatically replaced: npm installation needs Node.js >=16 for Codex and >=22 for Claude Code. Already working agents are skipped without installing a runtime for them.

Git/Python require preinstalled WinGet on Windows, Homebrew on macOS, or apt on Ubuntu/Debian. Missing package managers produce setup guidance. apt uses sudo for non-root users; Windows installers may request UAC permission. Use a normal user account for Homebrew and npm installations.

## Mirrors and proxy

No proxy address is needed if the selected mirror is reachable:

```sh
agent-boot install codex claude --mirror npmmirror --lang en
agent-boot install codex --registry https://registry.npmmirror.com --lang en
agent-boot install node --node-mirror https://npmmirror.com/mirrors/node --lang en
agent-boot install codex git --proxy http://127.0.0.1:7890 --lang en
```

Default sources are `https://registry.npmjs.org` and `https://nodejs.org/dist`. `--mirror npmmirror` selects `https://registry.npmmirror.com` and `https://npmmirror.com/mirrors/node`. Explicit registry/mirror URLs take precedence regardless of option order. System package sources are unchanged. Proxy environment variables are inherited; explicit `--proxy` applies to the downloader and child installers.

Node.js archives are checked against SHA256 sums from the selected source, extracted into a staging directory, and renamed into place only after checks pass. Failed staging files are cleaned up. Existing Node.js directories are never overwritten. This checks integrity against that source; it does not verify the upstream GPG signature. npm uses `latest`; package managers use their available versions, so tool versions are not fully pinned.

## PATH and sign-in

The installation root is `%LOCALAPPDATA%\agent-boot` on Windows and `~/.local/share/agent-boot` on macOS/Linux. Agent Boot finds its managed commands during the same run and warns if they are not on the terminal's PATH. It does not edit your shell profiles, PATH, or global npm configuration.

Add managed directories to the current session's PATH if needed:

```powershell
$env:Path += ";$env:LOCALAPPDATA\agent-boot\node;$env:LOCALAPPDATA\agent-boot\npm"
```

```sh
export PATH="$PATH:$HOME/.local/share/agent-boot/node/bin:$HOME/.local/share/agent-boot/npm/bin"
```

For permanent changes, update your user PATH or shell profile and open a new terminal. Preserve your existing version manager's priority. Run `codex` or `claude` and follow its official sign-in flow yourself; Agent Boot does not handle account credentials.

Failures include repair hints for networking, permissions, missing installers, or post-install PATH problems. Version probes time out after 10 seconds, each tool installation after 20 minutes, and each built-in HTTP request after 5 minutes. Ctrl+C cancels the current operation. Package-manager changes are not automatically rolled back.

## Build and extend

Development requires Go **1.22+**. There are no third-party Go dependencies.

```sh
go test ./...
go vet ./...
go build -trimpath -o agent-boot ./cmd/agent-boot
go run ./scripts/build.go -version 0.1.0
```

Run from the repository root. The build script generates six executables and `dist/SHA256SUMS` with CGO disabled. It does not upload release assets. See [validation details](docs/验证记录.md) for native tests versus cross-compilation; Windows/macOS installations have not been tested on physical machines in this run.

Maintainers can publish through **Actions → Release → Run workflow** with a version tag such as `v0.1.0`. First add matching release notes at `docs/releases/<tag>.md`. The manually triggered workflow tests the source, builds and checks all six executables, then creates the Release with its binaries and `SHA256SUMS`. It uses GitHub's temporary repository token; no personal token is needed. An existing release with the same tag causes the command to fail instead of overwriting assets.

Add tools to `internal/boot/catalog.go` with version probes, dependencies, platform-specific installers, requirements, and help text. Add English messages to `internal/boot/i18n.go`, update the tool tables, and test installed/missing/failure paths. Installation commands are fixed program/argument arrays; Windows batch launchers use PowerShell with literal argument quoting.

Official installation references, checked on **2026-12-04**, are linked in the [Chinese README](README.md#安装依据).
