package boot

// The catalog is the only place that selects tools, dependencies and installers.
// Commands are argument arrays; they are never interpreted as shell source.
type Tool struct {
	Name, Description string
	Probes            []Probe
	Dependencies      []string
	MinNodeMajor      int
	Install           map[string]Installer
	Help, Login       string
}

type Probe struct {
	Command string
	Args    []string
	Prefix  string
}

type Command struct {
	Name string
	Args []string
}

type Requirement struct{ Command, Help string }

type Installer struct {
	Kind, Source string // commands, npm, or node
	Package      string
	Requirements []Requirement
	Commands     []Command
}

func Catalog() []Tool {
	npm := func(pkg string) map[string]Installer {
		result := map[string]Installer{}
		for _, platform := range []string{"windows", "darwin", "linux"} {
			result[platform] = Installer{Kind: "npm", Package: pkg, Source: "npm: " + pkg}
		}
		return result
	}
	packages := func(win, mac, linux string) map[string]Installer {
		return map[string]Installer{
			"windows": {Kind: "commands", Source: "WinGet community source: " + win,
				Requirements: []Requirement{{"winget", "安装或更新 Microsoft App Installer：https://aka.ms/getwinget"}},
				Commands:     []Command{{"winget", []string{"install", "--exact", "--id", win, "--source", "winget", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}}}},
			"darwin": {Kind: "commands", Source: "Homebrew: " + mac,
				Requirements: []Requirement{{"brew", "先按 https://brew.sh 安装 Homebrew，再重新打开终端；不要以 root 运行 brew"}},
				Commands:     []Command{{"brew", []string{"install", mac}}}},
			"linux": {Kind: "commands", Source: "apt: " + linux,
				Requirements: []Requirement{{"apt-get", "仅支持 Ubuntu/Debian；请确认系统具有 apt-get"}},
				Commands:     []Command{{"apt-get", []string{"update"}}, {"apt-get", []string{"install", "-y", linux}}}},
		}
	}
	return []Tool{
		{Name: "codex", Description: "OpenAI Codex CLI", Probes: []Probe{{Command: "codex", Args: []string{"--version"}}},
			Dependencies: []string{"node"}, MinNodeMajor: 16, Install: npm("@openai/codex@latest"),
			Help: "检查 npm 源/代理及用户安装目录权限；官方说明：https://github.com/openai/codex", Login: "运行 codex，按官方提示登录 ChatGPT 或配置 API key"},
		{Name: "claude", Description: "Anthropic Claude Code", Probes: []Probe{{Command: "claude", Args: []string{"--version"}}},
			Dependencies: []string{"node"}, MinNodeMajor: 22, Install: npm("@anthropic-ai/claude-code@latest"),
			Help: "检查 npm 源/代理；保留 optional dependencies；官方说明：https://code.claude.com/docs/en/setup", Login: "运行 claude，按官方流程完成登录；Windows 建议另装 git 以使用 Git Bash"},
		{Name: "git", Description: "Git", Probes: []Probe{{Command: "git", Args: []string{"--version"}, Prefix: "git version "}},
			Install: packages("Git.Git", "git", "git"), Help: "检查包管理器网络与权限；官方说明：https://git-scm.com/install/"},
		{Name: "node", Description: "Node.js LTS（含 npm；缺失时安装 " + nodeVersion + "）", Probes: []Probe{{Command: "node", Args: []string{"--version"}, Prefix: "v"}},
			Install: map[string]Installer{"windows": {Kind: "node", Source: "Node.js 官方预编译包"}, "darwin": {Kind: "node", Source: "Node.js 官方预编译包"}, "linux": {Kind: "node", Source: "Node.js 官方预编译包"}},
			Help:    "检查 Node.js 下载源/代理和用户目录权限；Codex 的 npm 安装要求 Node.js >=16，Claude Code 要求 >=22，且都需要可用 npm；下载说明：https://nodejs.org/en/download"},
		{Name: "python", Description: "Python 3", Probes: []Probe{
			{Command: "python3", Args: []string{"--version"}, Prefix: "Python 3."},
			{Command: "python", Args: []string{"--version"}, Prefix: "Python 3."},
			{Command: "py", Args: []string{"-3", "--version"}, Prefix: "Python 3."}},
			Install: packages("Python.Python.3.15", "python@3.15", "python3"), Help: "检查包管理器网络与权限；Windows 若命中商店别名，请关闭 Python 应用执行别名；https://www.python.org/downloads/"},
	}
}
