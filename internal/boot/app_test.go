package boot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type fakeHost struct {
	versions map[string]string
	broken   map[string]bool
	commands []Command
	envs     []map[string]string
	onRun    func(Command) error
}

func (h *fakeHost) Candidates(name string) []string {
	if _, ok := h.versions[name]; ok {
		return []string{name}
	}
	return nil
}
func (h *fakeHost) Capture(_ context.Context, c Command) (string, error) {
	if h.broken[c.Name] {
		return "broken", errors.New("exit status 1")
	}
	return h.versions[c.Name], nil
}
func (h *fakeHost) Execute(_ context.Context, c Command, env map[string]string) error {
	h.commands = append(h.commands, c)
	h.envs = append(h.envs, env)
	if h.onRun != nil {
		return h.onRun(c)
	}
	return nil
}
func (h *fakeHost) OnPath(string) bool { return true }

func testApp(t *testing.T, platform string, versions map[string]string) (*App, *fakeHost, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	host := &fakeHost{versions: versions, broken: map[string]bool{}}
	app := &App{Host: host, Platform: platform, Arch: "amd64", Root: filepath.Join(t.TempDir(), "not-created"), IsRoot: true, Tools: Catalog(), Out: out, Err: errOut}
	app.InstallNode = func(context.Context, NodeConfig) error { t.Fatal("unexpected Node installation"); return nil }
	return app, host, out, errOut
}
func options(t *testing.T, args ...string) Options {
	t.Helper()
	o, err := parseOptions(args)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestDryRunMissingRuntimeHasPlanAndNoWrites(t *testing.T) {
	a, h, out, errOut := testApp(t, "linux", map[string]string{"apt-get": "", "sudo": ""})
	a.IsRoot = false
	code := a.Execute(context.Background(), options(t, "install", "codex", "git", "--dry-run", "--mirror", "npmmirror"))
	if code != 0 || len(h.commands) != 0 {
		t.Fatalf("code=%d commands=%v error=%s", code, h.commands, errOut)
	}
	if _, err := os.Stat(a.Root); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote its root: %v", err)
	}
	for _, want := range []string{"PLAN codex", "PLAN node", "PLAN git", "前置工具: node", "前置条件: npm", "npmmirror.com/mirrors/node", "SHA256", "registry.npmmirror.com", "sudo", "apt-get", "未修改文件"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
}

func TestInstallSkipsAvailableWithoutPrerequisites(t *testing.T) {
	a, h, out, errOut := testApp(t, "linux", map[string]string{"codex": "codex-cli 1.0", "git": "git version 2.50"})
	code := a.Execute(context.Background(), options(t, "install", "codex", "git", "codex"))
	if code != 0 || len(h.commands) != 0 || strings.Count(out.String(), "SKIP") != 2 {
		t.Fatalf("code=%d commands=%v out=%s err=%s", code, h.commands, out, errOut)
	}
}

func TestInstallReusesExistingNpmAndPreservesRequestOrder(t *testing.T) {
	a, h, out, errOut := testApp(t, "linux", map[string]string{"node": "v26.13.1", "npm": "11.20.0", "apt-get": ""})
	h.onRun = func(c Command) error {
		if c.Name == "npm" {
			h.versions["codex"] = "codex-cli 1.0"
		}
		if c.Name == "apt-get" && c.Args[0] == "install" {
			h.versions["git"] = "git version 2.50"
		}
		return nil
	}
	code := a.Execute(context.Background(), options(t, "install", "codex", "git"))
	if code != 0 || len(h.commands) != 3 || h.commands[0].Name != "npm" || h.commands[1].Args[0] != "update" || h.commands[2].Args[0] != "install" {
		t.Fatalf("code=%d commands=%v err=%s", code, h.commands, errOut)
	}
	if !strings.Contains(out.String(), "复用 npm: 11.20.0") || !strings.Contains(out.String(), "登录:") {
		t.Fatal(out.String())
	}
	if !strings.Contains(strings.Join(h.commands[0].Args, " "), "--prefix "+filepath.Join(a.Root, "npm")) {
		t.Fatal("npm must use a writable user prefix")
	}
}

func TestInstallMissingNodeOnceForTwoAgents(t *testing.T) {
	a, h, _, errOut := testApp(t, "linux", map[string]string{})
	installed := 0
	a.InstallNode = func(_ context.Context, cfg NodeConfig) error {
		installed++
		if cfg.Root != a.Root || cfg.Arch != "amd64" {
			t.Fatal(cfg)
		}
		h.versions["node"], h.versions["npm"] = "v26.13.1", "11.20.0"
		return nil
	}
	h.onRun = func(c Command) error {
		pkg := c.Args[len(c.Args)-1]
		if strings.Contains(pkg, "@openai/codex") {
			h.versions["codex"] = "codex-cli 1.0"
		} else {
			h.versions["claude"] = "2.1.211 (Claude Code)"
		}
		return nil
	}
	if code := a.Execute(context.Background(), options(t, "install", "codex", "claude")); code != 0 || installed != 1 || len(h.commands) != 2 {
		t.Fatalf("code=%d node installs=%d commands=%v err=%s", code, installed, h.commands, errOut)
	}
}

func TestPartialFailureContinuesAndReturnsNonzero(t *testing.T) {
	a, h, out, errOut := testApp(t, "linux", map[string]string{"node": "v26.13.1", "npm": "11.20.0", "apt-get": ""})
	h.onRun = func(c Command) error {
		if c.Name == "npm" {
			return errors.New("network unavailable")
		}
		if c.Args[0] == "install" {
			h.versions["git"] = "git version 2.50"
		}
		return nil
	}
	if code := a.Execute(context.Background(), options(t, "install", "codex", "git")); code != 1 || len(h.commands) != 3 || !strings.Contains(out.String(), "OK git") || !strings.Contains(errOut.String(), "FAIL codex") {
		t.Fatalf("code=%d commands=%v out=%s err=%s", code, h.commands, out, errOut)
	}
}

func TestPrerequisiteErrorsNeverReplaceExistingNpm(t *testing.T) {
	for _, tc := range []struct {
		name, tool, message string
		versions            map[string]string
		brokenNpm           bool
	}{
		{"npm without node", "codex", "已有 npm", map[string]string{"npm": "11"}, false},
		{"old node", "claude", "Node.js >=22", map[string]string{"node": "v20.0.0", "npm": "10"}, false},
		{"missing npm", "codex", "缺少 npm", map[string]string{"node": "v26.13.1"}, false},
		{"broken npm", "codex", "npm 不可用", map[string]string{"node": "v26.13.1", "npm": "11"}, true},
		{"missing installer", "git", "缺少 apt-get", map[string]string{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, h, _, errOut := testApp(t, "linux", tc.versions)
			h.broken["npm"] = tc.brokenNpm
			if code := a.Execute(context.Background(), options(t, "install", tc.tool)); code != 1 || len(h.commands) != 0 || !strings.Contains(errOut.String(), tc.message) {
				t.Fatalf("code=%d commands=%v err=%s", code, h.commands, errOut)
			}
		})
	}
}

func TestPostInstallVerificationIsRequired(t *testing.T) {
	a, h, _, errOut := testApp(t, "linux", map[string]string{"apt-get": ""})
	if code := a.Execute(context.Background(), options(t, "install", "git")); code != 1 || len(h.commands) != 2 || !strings.Contains(errOut.String(), "验证失败") {
		t.Fatalf("code=%d commands=%v err=%s", code, h.commands, errOut)
	}
}

func TestUnknownToolFailsBeforeAnyInstall(t *testing.T) {
	a, h, _, errOut := testApp(t, "linux", map[string]string{"apt-get": ""})
	if code := a.Execute(context.Background(), options(t, "install", "git", "typo")); code != 2 || len(h.commands) != 0 {
		t.Fatalf("code=%d commands=%v err=%s", code, h.commands, errOut)
	}
}

func TestDoctorAndList(t *testing.T) {
	a, h, out, _ := testApp(t, "linux", map[string]string{"git": "git version 2.50", "python": "Python 2.7", "py": "Python 3.15.2"})
	if code := a.Execute(context.Background(), options(t, "list")); code != 0 || strings.Count(out.String(), "\n") != 7 {
		t.Fatal(out.String())
	}
	out.Reset()
	if code := a.Execute(context.Background(), options(t, "doctor", "git", "python", "codex")); code != 1 || !strings.Contains(out.String(), "Python 3.15.2") || !strings.Contains(out.String(), "MISSING codex") || len(h.commands) != 0 {
		t.Fatal(out.String())
	}
}

func TestCancelledInstallDoesNotRun(t *testing.T) {
	a, h, _, _ := testApp(t, "linux", map[string]string{"apt-get": ""})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := a.Execute(ctx, options(t, "install", "git")); code != 1 || len(h.commands) != 0 {
		t.Fatalf("code=%d commands=%v", code, h.commands)
	}
}

func TestCatalogPlansForEveryPlatform(t *testing.T) {
	for _, platform := range []string{"windows", "darwin", "linux"} {
		t.Run(platform, func(t *testing.T) {
			a, h, out, errOut := testApp(t, platform, map[string]string{"winget": "", "brew": "", "apt-get": "", "powershell": ""})
			if code := a.Execute(context.Background(), options(t, "install", "codex", "claude", "git", "python", "--dry-run")); code != 0 || len(h.commands) != 0 {
				t.Fatalf("code=%d out=%s err=%s", code, out, errOut)
			}
			installer := map[string]string{"windows": "winget", "darwin": "brew", "linux": "apt-get"}[platform]
			if !strings.Contains(out.String(), installer) {
				t.Fatal(out.String())
			}
		})
	}
}

func TestOptions(t *testing.T) {
	for _, args := range [][]string{
		{}, {"unknown"}, {"install", "--unknown"}, {"list", "git"}, {"doctor", "--dry-run"},
		{"install", "git", "--proxy"}, {"install", "git", "--mirror", "bad"},
		{"install", "git", "--proxy", "socks5://localhost:1080"},
		{"install", "git", "--registry", "https://registry.example/?x=1"},
		{"install", "git", "--node-mirror", "https://node.example/#fragment"},
		{"install", "git", "--dry-run=false"}, {"--help=false"}, {"--version=x"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			if _, err := parseOptions(args); err == nil {
				t.Fatal("expected argument error")
			}
		})
	}
	a := options(t, "--dry-run", "install", "codex", "--registry=https://registry.example", "git", "--mirror=npmmirror")
	if !reflect.DeepEqual(a.Names, []string{"codex", "git"}) || a.Registry != "https://registry.example" || a.NodeMirror != "https://npmmirror.com/mirrors/node" {
		t.Fatal(a)
	}
	if !debianFamily("ID=debian\n") || !debianFamily("ID=\"ubuntu\"\n") || debianFamily("ID=fedora\nID_LIKE=debian\n") {
		t.Fatal("unexpected distribution detection")
	}
}

func TestRedactAndCommandPlans(t *testing.T) {
	a, _, _, _ := testApp(t, "linux", map[string]string{})
	a.IsRoot = false
	o := options(t, "install", "git", "--proxy", "http://user:secret@127.0.0.1:8080")
	tool, _ := a.tool("git")
	commands, reqs := a.commands(tool.Install["linux"], o)
	if commands[0].Name != "sudo" || !strings.Contains(fmt.Sprint(reqs), "sudo") || strings.Contains(o.redact(displayCommand(commands[0])), "secret") {
		t.Fatalf("commands=%v reqs=%v", commands, reqs)
	}
	if a.childEnv(o)["npm_config_https_proxy"] != o.Proxy {
		t.Fatal("proxy not forwarded to npm")
	}
	for _, arg := range []string{"--help", "--version"} {
		var out, errOut bytes.Buffer
		if code := Run(context.Background(), []string{arg}, &out, &errOut, "0.1.0"); code != 0 || out.Len() == 0 {
			t.Fatalf("code=%d out=%s err=%s", code, &out, &errOut)
		}
	}
}
