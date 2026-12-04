package boot

import (
	"errors"
	"fmt"
	"strings"
)

const englishUsage = `Agent Boot — bootstrap a new development machine
Usage:
  agent-boot list
  agent-boot doctor [codex claude git node python]
  agent-boot install codex git [--dry-run]
  agent-boot install codex claude --mirror npmmirror
  agent-boot --lang en install codex --proxy http://127.0.0.1:7890
Options (before or after tool names):
  --lang zh|en           Output language (default: zh)
  --dry-run              Show checks and plan; do not download, install, or create directories
  --mirror official|npmmirror   npm and Node.js download source (default: official)
  --registry URL         Override the npm registry
  --node-mirror URL      Override the Node.js distribution mirror root
  --proxy URL            Optional HTTP(S) proxy; inherits HTTP_PROXY/HTTPS_PROXY/NO_PROXY
  --help                 Show help
  --version              Show version
Exit codes: 0 success; 1 check/install failure; 2 invalid arguments or unsupported platform.
`

// Keys are the default Chinese messages. Keep translations at the message boundary;
// executable paths, package names, version output and installer output stay intact.
var englishMessages = map[string]string{
	"%s 不接受值":                           "%s does not accept a value",
	"--version 不接受值":                    "--version does not accept a value",
	"--dry-run 不接受值":                    "--dry-run does not accept a value",
	"%s 缺少值":                            "%s requires a value",
	"%s 不能为空":                           "%s cannot be empty",
	"--lang 仅支持 zh 或 en":                "--lang supports only zh or en",
	"--mirror 仅支持 official 或 npmmirror": "--mirror supports only official or npmmirror",
	"未知选项 %s":                           "Unknown option %s",
	"%s 必须是有效的 http:// 或 https:// 地址（不含查询参数或片段）": "%s must be a valid http:// or https:// URL without a query or fragment",
	"请选择 list、doctor 或 install 命令":               "Choose list, doctor, or install",
	"未知命令 %s":                "Unknown command %s",
	"--dry-run 仅适用于 install": "--dry-run is only valid with install",
	"list 不接受工具名":            "list does not accept tool names",
	"仅支持 Ubuntu/Debian Linux；不会在其他发行版执行安装": "Only Ubuntu/Debian Linux is supported; installation on other distributions is disabled",
	"不支持的平台:":    "Unsupported platform:",
	"无法找到用户目录:":  "Cannot find the user home directory:",
	"版本输出不符合要求:": "Unexpected version output:",
	"可用（未报告版本）":  "Available (no version reported)",
	"命令未找到":      "Command not found",
	"  当前终端 PATH 中不可见。将 %s 加入 PATH，并重新打开终端。\n": "  Not on this terminal's PATH. Add %s to PATH and open a new terminal.\n",
	"平台: %s/%s\n工具\t说明\t安装来源\n":                "Platform: %s/%s\nTool\tDescription\tInstall source\n",
	"install 至少需要一个工具名；使用 list 查看工具":           "install requires at least one tool name; use list to see available tools",
	"未知工具:":                     "Unknown tool:",
	"（使用 list 查看支持项）":           "(use list to see supported tools)",
	"当前平台不支持:":                  "Unsupported on this platform:",
	"安装清单存在循环依赖:":               "Dependency cycle in the catalog:",
	"安装清单缺少依赖:":                 "Dependency missing from the catalog:",
	"依赖不支持当前平台:":                "Dependency unsupported on this platform:",
	"%s %s\n  来源: %s\n":         "%s %s\n  Source: %s\n",
	"  前置工具:":                   "  Dependency:",
	"前置工具 %s 失败，请先修复":           "Dependency %s failed; fix it first",
	"  前置条件: %s — %s\n":         "  Prerequisite: %s — %s\n",
	"    npm 将由前置 Node.js 安装提供": "    npm will be provided by the planned Node.js installation",
	"缺少 %s：%s":                  "Missing %s: %s",
	"  内置步骤: GET %s\n  内置步骤: GET %s\n  内置步骤: SHA256 校验、解压并原子写入 %s\n": "  Built-in step: GET %s\n  Built-in step: GET %s\n  Built-in step: verify SHA256, extract, and atomically publish to %s\n",
	"已有 npm，但 node 不可用；请修复现有 Node.js 的 PATH，避免重复安装 npm":              "npm already exists, but node is unavailable; fix the existing Node.js PATH to avoid installing npm again",
	"  命令:": "  Command:",
	"%s 的 npm 安装需要 Node.js >=%d；请用现有版本管理器升级（保留已有 npm），当前为 %s": "Installing %s via npm requires Node.js >=%d; upgrade with your existing version manager (keep existing npm); current version: %s",
	"已有 Node.js，但 npm 不可用: %s；请修复现有 npm，不会重复安装":               "Node.js already exists, but npm is unavailable: %s; repair existing npm; it will not be reinstalled",
	"  复用 npm:": "  Reusing npm:",
	"安装器完成但验证失败: %s。请检查安装目录/PATH，重新打开终端后运行 doctor %s": "Installer completed, but verification failed: %s. Check the installation directory/PATH, open a new terminal, and run doctor %s",
	"  登录:": "  Sign in:",
	"失败项:":  "Failed tools:",
	"dry-run 完成：未下载、未执行安装、未修改文件。":                                 "dry-run complete: no downloads, installers, or file changes.",
	"复用现有 npm；缺失时先修复现有 Node.js/npm，或在没有 Node.js 时运行 install node": "Reuse existing npm; repair existing Node.js/npm if broken, or run install node if Node.js is absent",
	"请使用系统自带的 Windows PowerShell 运行 npm.cmd":                      "Windows PowerShell is required to run npm.cmd",
	"apt 安装需要 sudo 权限；或由管理员手动安装该工具":                               "apt installation requires sudo permission; alternatively, ask an administrator to install this tool",
	"FAIL %s: %s\n  处理办法: %s\n  网络失败可选择 --mirror npmmirror，或 --proxy http://127.0.0.1:7890；系统包使用已配置的软件源。权限失败请检查用户目录、sudo 或 Windows UAC。\n": "FAIL %s: %s\n  Remedy: %s\n  For network failures, try --mirror npmmirror or --proxy http://127.0.0.1:7890; system packages use configured sources. For permission failures, check the user directory, sudo, or Windows UAC.\n",
	"安装或更新 Microsoft App Installer：https://aka.ms/getwinget":                          "Install or update Microsoft App Installer: https://aka.ms/getwinget",
	"先按 https://brew.sh 安装 Homebrew，再重新打开终端；不要以 root 运行 brew":                         "Install Homebrew using https://brew.sh and open a new terminal; do not run brew as root",
	"仅支持 Ubuntu/Debian；请确认系统具有 apt-get":                                               "Only Ubuntu/Debian is supported; ensure apt-get is installed",
	"检查 npm 源/代理及用户安装目录权限；官方说明：https://github.com/openai/codex":                       "Check the npm registry/proxy and user directory permissions; official guide: https://github.com/openai/codex",
	"运行 codex，按官方提示登录 ChatGPT 或配置 API key":                                            "Run codex and follow the official flow to sign in with ChatGPT or configure an API key",
	"检查 npm 源/代理；保留 optional dependencies；官方说明：https://code.claude.com/docs/en/setup": "Check the npm registry/proxy and keep optional dependencies enabled; official guide: https://code.claude.com/docs/en/setup",
	"运行 claude，按官方流程完成登录；Windows 建议另装 git 以使用 Git Bash":                               "Run claude and follow the official sign-in flow; install git on Windows to use Git Bash",
	"检查包管理器网络与权限；官方说明：https://git-scm.com/install/":                                   "Check package manager networking and permissions; official guide: https://git-scm.com/install/",
	"Node.js LTS（含 npm；缺失时安装 " + nodeVersion + "）":                                    "Node.js LTS (includes npm; installs " + nodeVersion + " if absent)",
	"Node.js 官方预编译包": "Official Node.js prebuilt distribution",
	"检查 Node.js 下载源/代理和用户目录权限；Codex 的 npm 安装要求 Node.js >=16，Claude Code 要求 >=22，且都需要可用 npm；下载说明：https://nodejs.org/en/download": "Check the Node.js source/proxy and user directory permissions; npm installation requires Node.js >=16 for Codex or >=22 for Claude Code, plus working npm; https://nodejs.org/en/download",
	"检查包管理器网络与权限；Windows 若命中商店别名，请关闭 Python 应用执行别名；https://www.python.org/downloads/":                                           "Check package manager networking and permissions; disable Python Store execution aliases on Windows if needed; https://www.python.org/downloads/",
	"%s 已存在但 node 不可用；请先检查/重命名此目录再重试，不会覆盖已有 npm":                                                                                "%s exists but node is unavailable; inspect or rename this directory before retrying; existing npm will not be overwritten",
	"下载 %s: HTTP %d":               "Download %s: HTTP %d",
	"下载 %s 超出大小限制":                 "Download %s exceeds the size limit",
	"SHASUMS256.txt 中缺少有效的 %s 校验和": "SHASUMS256.txt has no valid checksum for %s",
	"%s SHA256 校验失败，拒绝安装；请重试官方源或检查镜像同步": "%s SHA256 verification failed; refusing installation; retry the official source or check mirror synchronization",
	"发行包缺少 %s":                    "Distribution is missing %s",
	"发行包缺少 npm-cli.js":            "Distribution is missing npm-cli.js",
	"非法归档路径 %q":                   "Invalid archive path %q",
	"解压内容超出限制":                    "Extracted content exceeds the size limit",
	"非法符号链接 %q":                   "Invalid symbolic link %q",
	"符号链接超出安装目录 %q":               "Symbolic link escapes the installation directory: %q",
	"不支持的归档条目 %q":                 "Unsupported archive entry %q",
	"符号链接目录不可写入":                  "Cannot write through a symbolic link directory",
	"非法符号链接目标":                    "Invalid symbolic link target",
	"zip 不允许符号链接":                 "Symbolic links are not allowed in ZIP archives",
	"找不到安装器/命令 %s":                "Installer/command not found: %s",
	"运行 %s 需要 Windows PowerShell": "Running %s requires Windows PowerShell",
}

func (o Options) text(key string, args ...any) string {
	if o.Lang == "en" {
		if translated, ok := englishMessages[key]; ok {
			key = translated
		}
	}
	if len(args) == 0 {
		return key
	}
	return fmt.Sprintf(key, args...)
}
func (o Options) usage() string {
	if o.Lang == "en" {
		return englishUsage
	}
	return usage
}

// Preserve message keys in errors until the caller selects an output language.
type messageError struct {
	key  string
	args []any
}

func message(key string, args ...any) error { return &messageError{key, args} }
func (e *messageError) Error() string       { return Options{}.text(e.key, e.args...) }
func (o Options) errorText(err error) string {
	var e *messageError
	if errors.As(err, &e) {
		return o.text(e.key, e.args...)
	}
	return err.Error()
}

// Read the language first so argument errors also respect a trailing --lang.
func requestedLanguage(args []string) string {
	lang := "zh"
	for i := 0; i < len(args); i++ {
		key, value, hasValue := strings.Cut(args[i], "=")
		switch key {
		case "--proxy", "--registry", "--node-mirror", "--mirror", "--lang":
			if !hasValue && i+1 < len(args) {
				i++
				value = args[i]
			}
			if key == "--lang" && (value == "zh" || value == "en") {
				lang = value
			}
		}
	}
	return lang
}
