package boot

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const usage = `Agent Boot — 新机器开发环境引导
用法：
  agent-boot list
  agent-boot doctor [codex claude git node python]
  agent-boot install codex git [--dry-run]
  agent-boot install codex claude --mirror npmmirror
  agent-boot install codex --proxy http://127.0.0.1:7890
选项（可放在工具名前后）：
  --lang zh|en           输出语言（默认 zh）
  --dry-run              只检查和展示计划，不下载、不安装、不创建目录
  --mirror official|npmmirror   选择 npm 和 Node.js 下载源（默认 official）
  --registry URL         单独指定 npm registry
  --node-mirror URL      单独指定 Node.js 发行包镜像根地址
  --proxy URL            可选 HTTP(S) 代理；也继承 HTTP_PROXY/HTTPS_PROXY/NO_PROXY
  --help                 显示帮助
  --version              显示版本
退出码：0 成功；1 检查/安装失败；2 参数错误或平台不支持。
`

type Status struct {
	Available             bool
	Path, Version, Detail string
}
type App struct {
	Language             string
	Host                 Host
	Platform, Arch, Root string
	IsRoot               bool
	Env                  []string
	Tools                []Tool
	Out, Err             io.Writer
	InstallNode          func(context.Context, NodeConfig) error
}

func Run(ctx context.Context, args []string, out, errOut io.Writer, version string) int {
	o, err := parseOptions(args)
	if err != nil {
		fmt.Fprintln(errOut, o.errorText(err))
		fmt.Fprint(errOut, o.usage())
		return 2
	}
	if o.Help {
		fmt.Fprint(out, o.usage())
		return 0
	}
	if o.Version {
		fmt.Fprintln(out, "agent-boot", version)
		return 0
	}
	platform := runtime.GOOS
	if platform == "linux" {
		release, err := os.ReadFile("/etc/os-release")
		if err != nil || !debianFamily(string(release)) {
			fmt.Fprintln(errOut, o.text("仅支持 Ubuntu/Debian Linux；不会在其他发行版执行安装"))
			return 2
		}
	}
	if (platform != "windows" && platform != "darwin" && platform != "linux") || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		fmt.Fprintln(errOut, o.text("不支持的平台:"), platform, runtime.GOARCH)
		return 2
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(errOut, o.text("无法找到用户目录:"), err)
		return 1
	}
	root := filepath.Join(home, ".local", "share", "agent-boot")
	if platform == "windows" {
		local := os.Getenv("LOCALAPPDATA")
		if local == "" {
			local = filepath.Join(home, "AppData", "Local")
		}
		root = filepath.Join(local, "agent-boot")
	}
	env := os.Environ()
	sys := &System{Platform: platform, Root: root, Env: env, Out: out, Err: errOut}
	app := App{Host: sys, Platform: platform, Arch: runtime.GOARCH, Root: root, Env: env, IsRoot: platform != "windows" && os.Geteuid() == 0, Tools: Catalog(), Out: out, Err: errOut, InstallNode: installNode}
	return app.Execute(ctx, o)
}
func debianFamily(release string) bool {
	values := map[string]string{}
	for _, line := range strings.Split(release, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok {
			values[key] = strings.Trim(value, "\"'")
		}
	}
	return values["ID"] == "debian" || values["ID"] == "ubuntu"
}
func (a *App) tool(name string) (Tool, bool) {
	for _, t := range a.Tools {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}
func (a *App) check(ctx context.Context, t Tool) Status {
	var details []string
	for _, probe := range t.Probes {
		for _, path := range a.Host.Candidates(probe.Command) {
			probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			output, err := a.Host.Capture(probeCtx, Command{path, probe.Args})
			cancel()
			if err != nil {
				details = append(details, fmt.Sprintf("%s: %s %s", path, (Options{Lang: a.Language}).errorText(err), output))
				continue
			}
			if probe.Prefix != "" && !strings.HasPrefix(output, probe.Prefix) {
				details = append(details, path+": "+a.text("版本输出不符合要求:")+" "+output)
				continue
			}
			if output == "" {
				output = a.text("可用（未报告版本）")
			}
			return Status{Available: true, Path: path, Version: strings.SplitN(output, "\n", 2)[0]}
		}
	}
	detail := a.text("命令未找到")
	if len(details) > 0 {
		detail = strings.Join(details, "; ")
	}
	return Status{Detail: detail}
}
func (a *App) showStatus(name string, s Status, o Options) {
	if !s.Available {
		fmt.Fprintf(a.Out, "MISSING %s — %s\n", name, o.redact(s.Detail))
		return
	}
	fmt.Fprintf(a.Out, "OK %s — %s [%s]\n", name, s.Version, s.Path)
	if !a.Host.OnPath(s.Path) {
		fmt.Fprint(a.Out, o.text("  当前终端 PATH 中不可见。将 %s 加入 PATH，并重新打开终端。\n", filepath.Dir(s.Path)))
	}
}
func (a *App) Execute(ctx context.Context, o Options) int {
	a.Language = o.Lang
	if o.Command == "list" {
		fmt.Fprint(a.Out, o.text("平台: %s/%s\n工具\t说明\t安装来源\n", a.Platform, a.Arch))
		for _, t := range a.Tools {
			if spec, ok := t.Install[a.Platform]; ok {
				fmt.Fprintf(a.Out, "%s\t%s\t%s\n", t.Name, o.text(t.Description), o.redact(o.text(spec.Source)))
			}
		}
		return 0
	}
	names := o.Names
	if len(names) == 0 {
		if o.Command == "install" {
			fmt.Fprintln(a.Err, o.text("install 至少需要一个工具名；使用 list 查看工具"))
			return 2
		}
		for _, t := range a.Tools {
			if _, ok := t.Install[a.Platform]; ok {
				names = append(names, t.Name)
			}
		}
	}
	// Validate the entire request before executing any installer.
	for _, name := range names {
		t, ok := a.tool(name)
		if !ok {
			fmt.Fprintln(a.Err, o.text("未知工具:"), name, o.text("（使用 list 查看支持项）"))
			return 2
		}
		if _, ok := t.Install[a.Platform]; !ok {
			fmt.Fprintln(a.Err, o.text("当前平台不支持:"), name)
			return 2
		}
	}
	if o.Command == "doctor" {
		code := 0
		for _, name := range names {
			t, _ := a.tool(name)
			s := a.check(ctx, t)
			a.showStatus(name, s, o)
			if !s.Available {
				code = 1
			}
		}
		return code
	}
	results := map[string]bool{}
	planned := map[string]bool{}
	visiting := map[string]bool{}
	var failed []string
	var install func(string) bool
	install = func(name string) bool {
		if done, ok := results[name]; ok {
			return done
		}
		if visiting[name] {
			fmt.Fprintln(a.Err, o.text("安装清单存在循环依赖:"), name)
			return false
		}
		t, ok := a.tool(name)
		if !ok {
			fmt.Fprintln(a.Err, o.text("安装清单缺少依赖:"), name)
			return false
		}
		spec, ok := t.Install[a.Platform]
		if !ok {
			fmt.Fprintln(a.Err, o.text("依赖不支持当前平台:"), name)
			return false
		}
		s := a.check(ctx, t)
		if s.Available {
			fmt.Fprint(a.Out, "SKIP ")
			a.showStatus(name, s, o)
			results[name] = true
			return true
		}
		if ctx.Err() != nil {
			results[name] = false
			failed = append(failed, name)
			return false
		}
		visiting[name] = true
		defer delete(visiting, name)
		fmt.Fprint(a.Out, o.text("%s %s\n  来源: %s\n", map[bool]string{true: "PLAN", false: "INSTALL"}[o.DryRun], name, o.redact(a.source(spec, o))))
		for _, dep := range t.Dependencies {
			fmt.Fprintln(a.Out, o.text("  前置工具:"), dep)
			if !install(dep) {
				a.fail(name, message("前置工具 %s 失败，请先修复", dep), t, o)
				results[name] = false
				failed = append(failed, name)
				return false
			}
		}
		commands, requirements := a.commands(spec, o)
		var problem error
		for _, r := range requirements {
			fmt.Fprint(a.Out, o.text("  前置条件: %s — %s\n", r.Command, o.text(r.Help)))
			if o.DryRun && r.Command == "npm" && planned["node"] {
				fmt.Fprintln(a.Out, o.text("    npm 将由前置 Node.js 安装提供"))
				continue
			}
			if len(a.Host.Candidates(r.Command)) == 0 {
				problem = message("缺少 %s：%s", r.Command, o.text(r.Help))
			}
		}
		if spec.Kind == "node" {
			cfg := a.nodeConfig(o)
			fmt.Fprint(a.Out, o.text("  内置步骤: GET %s\n  内置步骤: GET %s\n  内置步骤: SHA256 校验、解压并原子写入 %s\n", o.redact(cfg.archiveURL()), o.redact(cfg.checksumsURL()), filepath.Join(a.Root, "node")))
			// npm without a visible node is a broken/hidden existing runtime. Do not replace it.
			if len(a.Host.Candidates("npm")) > 0 {
				problem = message("已有 npm，但 node 不可用；请修复现有 Node.js 的 PATH，避免重复安装 npm")
			}
		}
		for _, c := range commands {
			fmt.Fprintln(a.Out, o.text("  命令:"), o.redact(displayCommand(c)))
		}
		if problem != nil {
			a.fail(name, problem, t, o)
			results[name] = false
			failed = append(failed, name)
			return false
		}
		if spec.Kind == "npm" && !planned["node"] {
			node, _ := a.tool("node")
			current := a.check(ctx, node)
			if major := nodeMajor(current.Version); !current.Available || major < t.MinNodeMajor {
				a.fail(name, message("%s 的 npm 安装需要 Node.js >=%d；请用现有版本管理器升级（保留已有 npm），当前为 %s", name, t.MinNodeMajor, current.Version), t, o)
				results[name] = false
				failed = append(failed, name)
				return false
			}
			npm := a.check(ctx, Tool{Probes: []Probe{{Command: "npm", Args: []string{"--version"}}}})
			if !npm.Available {
				a.fail(name, message("已有 Node.js，但 npm 不可用: %s；请修复现有 npm，不会重复安装", npm.Detail), t, o)
				results[name] = false
				failed = append(failed, name)
				return false
			}
			fmt.Fprintln(a.Out, o.text("  复用 npm:"), npm.Version, "["+npm.Path+"]")
		}
		if o.DryRun {
			planned[name] = true
			results[name] = true
			return true
		}
		installCtx, cancel := context.WithTimeout(ctx, 20*time.Minute)
		var err error
		if spec.Kind == "node" {
			err = a.InstallNode(installCtx, a.nodeConfig(o))
		} else {
			for _, c := range commands {
				if err = a.Host.Execute(installCtx, c, a.childEnv(o)); err != nil {
					break
				}
			}
		}
		cancel()
		if err != nil {
			a.fail(name, err, t, o)
			results[name] = false
			failed = append(failed, name)
			return false
		}
		verified := a.check(ctx, t)
		if !verified.Available {
			a.fail(name, message("安装器完成但验证失败: %s。请检查安装目录/PATH，重新打开终端后运行 doctor %s", verified.Detail, name), t, o)
			results[name] = false
			failed = append(failed, name)
			return false
		}
		a.showStatus(name, verified, o)
		if t.Login != "" {
			fmt.Fprintln(a.Out, o.text("  登录:"), o.text(t.Login))
		}
		results[name] = true
		return true
	}
	success := true
	for _, name := range names {
		if !install(name) {
			success = false
		}
	}
	if !success {
		fmt.Fprintln(a.Err, o.text("失败项:"), strings.Join(failed, ", "))
		return 1
	}
	if o.DryRun {
		fmt.Fprintln(a.Out, o.text("dry-run 完成：未下载、未执行安装、未修改文件。"))
	}
	return 0
}
func nodeMajor(version string) int {
	v := strings.TrimPrefix(version, "v")
	major, _ := strconv.Atoi(strings.SplitN(v, ".", 2)[0])
	return major
}
func (a *App) source(s Installer, o Options) string {
	switch s.Kind {
	case "npm":
		return o.text(s.Source) + " @ " + o.Registry
	case "node":
		return o.text(s.Source) + " " + nodeVersion + " @ " + o.NodeMirror
	}
	return o.text(s.Source)
}
func (a *App) commands(spec Installer, o Options) ([]Command, []Requirement) {
	requirements := append([]Requirement(nil), spec.Requirements...)
	if spec.Kind == "npm" {
		requirements = append(requirements, Requirement{"npm", "复用现有 npm；缺失时先修复现有 Node.js/npm，或在没有 Node.js 时运行 install node"})
		if a.Platform == "windows" {
			requirements = append(requirements, Requirement{"powershell", "请使用系统自带的 Windows PowerShell 运行 npm.cmd"})
		}
		return []Command{{"npm", []string{"install", "--global", "--prefix", filepath.Join(a.Root, "npm"), "--registry", o.Registry, "--include=optional", spec.Package}}}, requirements
	}
	var commands []Command
	for _, original := range spec.Commands {
		c := Command{original.Name, append([]string(nil), original.Args...)}
		if c.Name == "apt-get" {
			proxy := o.Proxy
			if proxy == "" {
				proxy = envValue(a.Env, "https_proxy")
			}
			if proxy == "" {
				proxy = envValue(a.Env, "HTTPS_PROXY")
			}
			if proxy == "" {
				proxy = envValue(a.Env, "http_proxy")
			}
			if proxy == "" {
				proxy = envValue(a.Env, "HTTP_PROXY")
			}
			if proxy != "" {
				c.Args = append([]string{"-o", "Acquire::http::Proxy=" + proxy, "-o", "Acquire::https::Proxy=" + proxy}, c.Args...)
			}
			if !a.IsRoot {
				c.Args = append([]string{"--", "apt-get"}, c.Args...)
				c.Name = "sudo"
				requirements = append(requirements, Requirement{"sudo", "apt 安装需要 sudo 权限；或由管理员手动安装该工具"})
			}
		}
		if c.Name == "winget" && o.Proxy != "" {
			c.Args = append(c.Args, "--proxy", o.Proxy)
		}
		commands = append(commands, c)
	}
	return commands, requirements
}
func displayCommand(c Command) string {
	parts := []string{c.Name}
	for _, arg := range c.Args {
		parts = append(parts, strconv.Quote(arg))
	}
	return strings.Join(parts, " ")
}
func (a *App) childEnv(o Options) map[string]string {
	values := map[string]string{}
	if o.Proxy != "" {
		for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy", "npm_config_proxy", "npm_config_https_proxy"} {
			values[key] = o.Proxy
		}
	}
	return values
}
func (a *App) nodeConfig(o Options) NodeConfig {
	return NodeConfig{Root: a.Root, Platform: a.Platform, Arch: a.Arch, Mirror: o.NodeMirror, Proxy: o.Proxy}
}
func (a *App) fail(name string, err error, t Tool, o Options) {
	fmt.Fprint(a.Err, o.text("FAIL %s: %s\n  处理办法: %s\n  网络失败可选择 --mirror npmmirror，或 --proxy http://127.0.0.1:7890；系统包使用已配置的软件源。权限失败请检查用户目录、sudo 或 Windows UAC。\n", name, o.redact(o.errorText(err)), o.text(t.Help)))
}

func (a *App) text(key string, args ...any) string {
	return (Options{Lang: a.Language}).text(key, args...)
}
