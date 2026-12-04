# Agent Boot

[English](README.en.md) | 简体中文

给新机器用的开发环境引导 CLI。下载对应平台的单文件后，就能检查和安装 AI 编程 Agent 与常用开发工具。Agent Boot 使用 Go 标准库实现，运行自身无需预装 Go、Node.js 或 Python。

首版提供固定工具清单与确定的安装路线，不依赖大模型决定安装命令。已有工具检查可用后直接跳过；安装失败会给出原因、处理建议和非零退出码。安装器及所装工具仍需要满足各自的系统、网络和权限要求。

## 快速开始

从 [Releases](https://github.com/agent-boot/agent-boot/releases) 获取已发布版本的对应文件及 `SHA256SUMS`。如果 Releases 还没有附件，请按下文从源码构建；仅提交源码不会自动上传二进制或发布版本。

| 系统 | x86-64 / amd64 | ARM64 / arm64 |
| --- | --- | --- |
| Windows | `agent-boot-windows-amd64.exe` | `agent-boot-windows-arm64.exe` |
| macOS | `agent-boot-darwin-amd64` | `agent-boot-darwin-arm64` |
| Ubuntu / Debian | `agent-boot-linux-amd64` | `agent-boot-linux-arm64` |

Windows PowerShell，在下载目录运行：

```powershell
Get-FileHash .\agent-boot-windows-amd64.exe -Algorithm SHA256
.\agent-boot-windows-amd64.exe list
.\agent-boot-windows-amd64.exe doctor
.\agent-boot-windows-amd64.exe install codex git --dry-run
.\agent-boot-windows-amd64.exe install codex git
```

macOS Apple Silicon（Intel Mac 将文件名中的 `arm64` 改成 `amd64`）：

```sh
shasum -a 256 agent-boot-darwin-arm64
chmod +x agent-boot-darwin-arm64
./agent-boot-darwin-arm64 list
./agent-boot-darwin-arm64 install codex git --dry-run
./agent-boot-darwin-arm64 install codex git
```

Ubuntu / Debian x86-64（ARM 机器改用 `arm64`）：

```sh
sha256sum agent-boot-linux-amd64
chmod +x agent-boot-linux-amd64
./agent-boot-linux-amd64 doctor git node python
./agent-boot-linux-amd64 install codex git --dry-run
./agent-boot-linux-amd64 install codex git
```

将计算结果与 `SHA256SUMS` 中的对应行比较。macOS 二进制尚未签名或公证，系统可能要求通过“隐私与安全性”允许打开。请按系统提示核对来源。

## 命令

下列示例假定文件已改名为 `agent-boot` 并放在 PATH 中；Windows 也可以直接使用带 `.exe` 的完整文件名。

使用 `--lang zh` 或 `--lang en` 选择中文/英文输出，默认中文。语言参数可以放在命令或工具名前后；帮助、参数错误、检查结果、安装计划、失败建议和登录提示均随之切换。第三方安装器的原始输出和工具版本输出保持原样，安装行为不受语言影响。

```sh
agent-boot --lang en list
agent-boot doctor git node --lang zh
agent-boot install codex git --dry-run --lang en
agent-boot --help --lang en
```

```sh
agent-boot list
agent-boot doctor
agent-boot doctor codex claude git node python
agent-boot install codex git
agent-boot install codex git --dry-run
agent-boot --version
agent-boot --help
```

- `list`：列出当前平台的工具和安装来源。
- `doctor [工具名...]`：默认检查全部工具，显示版本和发现的路径；缺失或无法运行则返回 `1`。
- `install 工具名...`：按用户指定顺序处理工具，必要的依赖先安装。同一项只处理一次；可用工具直接跳过。某项失败后继续处理后续独立工具，最终返回 `1`。
- `install ... --dry-run`：显示来源、前置工具、安装器、命令或内置下载步骤。执行只读版本检查，不下载安装、不创建安装目录、不修改配置。已知前置条件不满足时同样返回 `1`。

选项可放在工具名前后。所有工具名会在任何安装动作之前统一校验。

| 退出码 | 含义 |
| --- | --- |
| `0` | 检查通过、安装成功、跳过已有项，或计划可执行 |
| `1` | 工具缺失、前置条件不满足、下载/权限/安装/验证失败或中断 |
| `2` | 参数错误、未知工具或不支持的平台 |

## 首批工具与安装方式

| 工具名 | 检查 | Windows | macOS | Ubuntu / Debian |
| --- | --- | --- | --- | --- |
| `codex` | `codex --version` | npm `@openai/codex@latest` | 同左 | 同左 |
| `claude` | `claude --version` | npm `@anthropic-ai/claude-code@latest` | 同左 | 同左 |
| `git` | `git --version` | WinGet `Git.Git` | Homebrew `git` | apt `git` |
| `node` | `node --version` | Node.js 官方 ZIP | 官方 tar.gz | 官方 tar.gz |
| `python` | Python 3 的 `--version` | WinGet `Python.Python.3.15` | Homebrew `python@3.15` | apt `python3` |

Node.js 缺失时安装固定 LTS **v26.13.1**，包含 npm。Node.js 包的版本与下载文件名固定；npm 工具取 `latest`，系统工具取所配置包管理器的可用版本。因此安装路线确定，但不承诺未来每次安装都获得相同的 Agent 或系统包版本。

### 复用已有 Node.js / npm

优先使用当前 PATH 中的工具，同时检查 Agent Boot 管理的目录及常见安装目录。已有 npm 不会重复安装，也不会更改用户的 npm registry、全局 prefix 或版本管理器配置。

- 已有 Node.js 和可用 npm：直接复用 npm，将 Agent 安装到专用用户目录。
- 两者都没有：先下载 Node.js LTS，再使用其中的 npm。
- 已有 npm 但 Node.js 不可用：报错并提示修复 PATH，避免重复安装。
- 已有 Node.js 但 npm 缺失或损坏：报错，提示修复现有 npm。
- Node.js 版本不足：提示用现有版本管理器升级，不自动替换。当前 npm 路线中 Codex 需要 Node.js >=16，Claude Code 需要 >=22。
- Agent 本身已可用：直接跳过，不为它另装 Node.js 或 npm。

`doctor node` 检查 Node.js 可用性，不代表该版本符合所有 Agent 的安装要求；Agent 的要求在 `install` 中另外检查。

### 安装目录与 PATH

| 内容 | Windows | macOS / Linux |
| --- | --- | --- |
| 根目录 | `%LOCALAPPDATA%\agent-boot` | `~/.local/share/agent-boot` |
| 自带 Node.js / npm | 根目录下 `node` | 根目录下 `node/bin` |
| npm 安装的 Agent 命令 | 根目录下 `npm` | 根目录下 `npm/bin` |

Agent Boot 能在同次安装中发现这些目录，并检查新装命令。它不自动编辑系统 PATH 或 shell 启动文件；如果安装目录不在当前 PATH 中，会明确提示加入目录并重新打开终端。

在当前 PowerShell 会话中添加路径：

```powershell
$env:Path += ";$env:LOCALAPPDATA\agent-boot\node;$env:LOCALAPPDATA\agent-boot\npm"
codex --version
```

macOS / Linux 当前会话：

```sh
export PATH="$PATH:$HOME/.local/share/agent-boot/node/bin:$HOME/.local/share/agent-boot/npm/bin"
codex --version
```

需要长期生效时，将目录添加到用户 PATH 或相应 shell 的启动配置，再打开新终端。已有 Node.js 版本管理器应保留在这些路径之前。

## 镜像与代理

能连接镜像时不需要填写代理。选择 npmmirror 同时切换 npm registry 和 Node.js 发行包镜像：

```sh
agent-boot install codex claude --mirror npmmirror --dry-run
agent-boot install codex claude --mirror npmmirror
```

默认使用官方源：`https://registry.npmjs.org` 和 `https://nodejs.org/dist`。npmmirror 分别使用 `https://registry.npmmirror.com` 和 `https://npmmirror.com/mirrors/node`。

可单独指定 HTTP(S) 源；显式地址优先于 `--mirror`，不受选项顺序影响：

```sh
agent-boot install codex --registry https://registry.npmmirror.com
agent-boot install node --node-mirror https://npmmirror.com/mirrors/node
agent-boot install codex git --proxy http://127.0.0.1:7890
```

代理可选，也会继承 `HTTP_PROXY`、`HTTPS_PROXY`、`NO_PROXY` 等环境变量。显式 `--proxy` 会传给内置下载器、npm、apt 和 WinGet；Homebrew 通过环境变量接收。`--mirror` 不会修改 apt、Homebrew 或 WinGet 的系统软件源，也不保证第三方安装器的所有下载都走 npm 镜像。

Node.js 从所选源下载发行包和 `SHASUMS256.txt`，校验 SHA256 后解压到临时目录，再重命名到正式目录。校验或解压失败会清理临时文件；不会覆盖已有 Node.js 目录。此处校验下载完整性，校验表同样来自所选源，未额外验证 Node.js 的 GPG 签名。

## 前置条件与故障处理

Windows 支持 amd64 / arm64，安装 Git 和 Python 需要系统已有 WinGet；缺失时提示安装/更新 [App Installer](https://aka.ms/getwinget)。npm 的 `.cmd` 启动器使用系统自带 Windows PowerShell；系统包安装可能弹出 UAC。重开终端后仍找不到 Python 时，检查 Windows 的 Python 商店执行别名和实际安装目录。

macOS 支持 Intel / Apple Silicon。安装 Git 和 Python 需要先按 [Homebrew 官方说明](https://brew.sh) 配置 brew；Agent Boot 不自动执行 Homebrew 安装脚本，也不要求用 root 运行 brew。

Linux 首版仅接受 `/etc/os-release` 中 `ID=ubuntu` 或 `ID=debian`；apt 操作先更新索引再安装包。普通用户使用 `sudo -- apt-get ...`，需要 sudo 权限；root 直接运行 apt。依赖发行版、CPU、glibc 和系统库的最低要求仍由各工具决定，交叉编译成功不代表支持所有旧发行版。

其他常见情况：

- 网络失败：输出失败项，检查所选源、代理和证书；可使用 `--mirror npmmirror` 后重试。
- 权限失败：检查用户目录写权限、sudo 或 UAC。npm 使用专用用户 prefix，不需要 `sudo npm`。
- 安装器返回成功但工具仍不可用：记为失败，提示检查安装目录/PATH，重开终端后运行 `doctor`。
- 中断：Ctrl+C 取消当前操作，返回非零退出码。系统包管理器产生的修改由包管理器自身管理，Agent Boot 不执行自动回滚。

每次版本检查限时 10 秒，每项安装限时 20 分钟；内置 HTTP 客户端每次请求限时 5 分钟。重复执行会重新检查并跳过可用项。

安装完成后，由用户运行 `codex` 或 `claude`，按各自官方流程完成登录。Agent Boot 不处理账户登录或 API key。

## 开发、测试与构建

开发机需要 Go **1.22+**，没有第三方 Go 依赖：

```sh
go test ./...
go vet ./...
go build -trimpath -o agent-boot ./cmd/agent-boot
./agent-boot list
./agent-boot install codex git --dry-run
```

一次构建六个平台的单文件和校验清单：

```sh
go run ./scripts/build.go -version 0.1.0
```

结果位于 `dist/`，使用 `CGO_ENABLED=0`、`-trimpath` 和版本注入。构建脚本可在 Windows/macOS/Linux 上运行，需要从仓库根目录执行。生成文件不会自动发布到 Releases。

维护者可以在仓库 **Actions → Release → Run workflow** 中指定版本标签（例如 `v0.1.0`）发布。该流程先运行测试与静态检查，再构建六个平台程序、验证 SHA256，最后创建 Release 并上传六个程序及 `SHA256SUMS`。需要先添加对应的 `docs/releases/<标签>.md` 发布说明；流程只在手动触发时运行，使用 GitHub 提供的临时仓库令牌，无需配置个人 Token。已有同名 Release 时发布命令会报错，不覆盖附件。

单独交叉构建示例（POSIX shell）：

```sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o dist/agent-boot-windows-amd64.exe ./cmd/agent-boot
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -o dist/agent-boot-darwin-arm64 ./cmd/agent-boot
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/agent-boot-linux-amd64 ./cmd/agent-boot
```

测试包括真实子进程调用的模拟 npm/apt 安装器、模拟 HTTP 下载服务器、SHA256 校验、解压与目录穿越防护；不会真的安装系统软件或连接 Agent 账户。验证环境及实测范围见 [验证记录](docs/验证记录.md)。

## 添加工具

固定清单位于 [`internal/boot/catalog.go`](internal/boot/catalog.go)：

1. 添加 `Tool`，设置工具名、说明、版本探针 `Probes` 和帮助信息。
2. 按平台填写 `Install`：固定命令使用 `commands`；npm 包使用 `npm` 并设置包名、Node.js 依赖和最低版本。
3. 设置 `Requirements`、`Dependencies`，必要时补充安装目录发现规则。
4. 增加缺失/已安装/安装失败的测试，更新工具表和官方来源，运行测试与六平台构建。

新增面向用户的文本时，在 `internal/boot/i18n.go` 补齐英文翻译，并验证 `--lang en` 输出。

命令在清单中保存为程序名和参数数组，执行时不接受任意 shell 安装代码。Windows 批处理启动器由 PowerShell 使用逐参数字面量引用执行。

## 安装依据

安装路线于 **2026-12-04** 核对以下官方资料；上游可能调整要求，新增或更新清单时需要重新核对：

- [Codex CLI](https://github.com/openai/codex) 和 [npm 包配置](https://github.com/openai/codex/blob/main/codex-cli/package.json)
- [Claude Code 安装说明（含 npm 路线）](https://code.claude.com/docs/en/setup#install-with-npm)
- [Node.js v26.13.1 LTS](https://nodejs.org/en/blog/release/v26.13.1) 与 [发行包目录](https://nodejs.org/dist/v26.13.1/)
- [Git 安装说明](https://git-scm.com/install/)
- [WinGet 安装命令](https://learn.microsoft.com/en-us/windows/package-manager/winget/install) 与 [Python 3.15 清单](https://github.com/microsoft/winget-pkgs/tree/master/manifests/p/Python/Python/3.15)
- [Homebrew Python 3.15](https://formulae.brew.sh/formula/python@3.15)
- [Python 下载](https://www.python.org/downloads/)
