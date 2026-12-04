package boot

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Host interface {
	Candidates(string) []string
	Capture(context.Context, Command) (string, error)
	Execute(context.Context, Command, map[string]string) error
	OnPath(string) bool
}

type System struct {
	Platform, Root string
	Env            []string
	Out, Err       io.Writer
}

func nodeBin(root, platform string) string {
	if platform == "windows" {
		return filepath.Join(root, "node")
	}
	return filepath.Join(root, "node", "bin")
}
func npmBin(root, platform string) string {
	if platform == "windows" {
		return filepath.Join(root, "npm")
	}
	return filepath.Join(root, "npm", "bin")
}
func envValue(env []string, key string) string {
	for _, v := range env {
		k, value, ok := strings.Cut(v, "=")
		if ok && strings.EqualFold(k, key) {
			return value
		}
	}
	return ""
}
func mergeEnv(env []string, values map[string]string) []string {
	result := make([]string, 0, len(env)+len(values))
	for _, v := range env {
		key, _, _ := strings.Cut(v, "=")
		replaced := false
		for k := range values {
			if strings.EqualFold(key, k) {
				replaced = true
				break
			}
		}
		if !replaced {
			result = append(result, v)
		}
	}
	for k, v := range values {
		result = append(result, k+"="+v)
	}
	return result
}
func (s *System) extraPaths() []string {
	home := envValue(s.Env, "HOME")
	if home == "" {
		home = envValue(s.Env, "USERPROFILE")
	}
	paths := []string{nodeBin(s.Root, s.Platform), npmBin(s.Root, s.Platform), filepath.Join(home, ".local", "bin")}
	if s.Platform == "darwin" {
		paths = append(paths, "/opt/homebrew/bin", "/usr/local/bin", "/opt/homebrew/opt/python@3.15/bin", "/usr/local/opt/python@3.15/bin")
	}
	if s.Platform == "windows" {
		local, program, roaming := envValue(s.Env, "LOCALAPPDATA"), envValue(s.Env, "ProgramFiles"), envValue(s.Env, "APPDATA")
		if local != "" {
			paths = append(paths, filepath.Join(local, "Programs", "Python", "Python315"), filepath.Join(local, "Microsoft", "WinGet", "Links"), filepath.Join(local, "Programs", "Git", "cmd"))
		}
		if program != "" {
			paths = append(paths, filepath.Join(program, "Git", "cmd"), filepath.Join(program, "nodejs"))
		}
		if roaming != "" {
			paths = append(paths, filepath.Join(roaming, "npm"))
		}
	}
	return paths
}
func executable(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && (runtime.GOOS == "windows" || st.Mode()&0111 != 0)
}
func (s *System) Candidates(name string) []string {
	dirs := append(filepath.SplitList(envValue(s.Env, "PATH")), s.extraPaths()...)
	extensions := []string{""}
	if s.Platform == "windows" && filepath.Ext(name) == "" {
		extensions = []string{".exe", ".com", ".cmd", ".bat"}
	}
	seen := map[string]bool{}
	var found []string
	for _, dir := range dirs {
		// A new-machine bootstrap must not execute programs from the working directory.
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, extension := range extensions {
			path := filepath.Join(dir, name+extension)
			if !seen[path] && executable(path) {
				found = append(found, path)
				seen[path] = true
			}
		}
	}
	return found
}
func (s *System) OnPath(path string) bool {
	for _, dir := range filepath.SplitList(envValue(s.Env, "PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		a, b := filepath.Clean(dir), filepath.Dir(path)
		if a == b || (s.Platform == "windows" && strings.EqualFold(a, b)) {
			return true
		}
	}
	return false
}
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
func (s *System) process(ctx context.Context, c Command, extra map[string]string) (*exec.Cmd, error) {
	name := c.Name
	if !filepath.IsAbs(name) {
		paths := s.Candidates(name)
		if len(paths) == 0 {
			return nil, message("找不到安装器/命令 %s", name)
		}
		name = paths[0]
	}
	var cmd *exec.Cmd
	if s.Platform == "windows" && (strings.EqualFold(filepath.Ext(name), ".cmd") || strings.EqualFold(filepath.Ext(name), ".bat")) {
		// PowerShell quotes each argument as data, including paths with spaces.
		powershell := s.Candidates("powershell")
		if len(powershell) == 0 {
			return nil, message("运行 %s 需要 Windows PowerShell", c.Name)
		}
		script := "& " + psQuote(name)
		for _, arg := range c.Args {
			script += " " + psQuote(arg)
		}
		script += "; exit $LASTEXITCODE"
		cmd = exec.CommandContext(ctx, powershell[0], "-NoProfile", "-NonInteractive", "-Command", script)
	} else {
		cmd = exec.CommandContext(ctx, name, c.Args...)
	}
	// Preserve the user's active version manager. Managed paths are fallbacks.
	path := envValue(s.Env, "PATH") + string(os.PathListSeparator) + strings.Join(s.extraPaths(), string(os.PathListSeparator))
	values := map[string]string{"PATH": path}
	for k, v := range extra {
		values[k] = v
	}
	cmd.Env = mergeEnv(s.Env, values)
	// Leave interactive privilege prompts to the user's own terminal.
	cmd.Stdin = os.Stdin
	cmd.WaitDelay = time.Second
	return cmd, nil
}

// Bound version output even if a broken executable is excessively verbose.
type cappedBuffer struct{ bytes.Buffer }

func (b *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if b.Len() < 65536 {
		remaining := 65536 - b.Len()
		if len(p) > remaining {
			p = p[:remaining]
		}
		_, _ = b.Buffer.Write(p)
	}
	return n, nil
}
func (s *System) Capture(ctx context.Context, c Command) (string, error) {
	cmd, err := s.process(ctx, c, nil)
	if err != nil {
		return "", err
	}
	var buf cappedBuffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	cmd.Stdin = nil
	err = cmd.Run()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return strings.TrimSpace(buf.String()), err
}
func (s *System) Execute(ctx context.Context, c Command, env map[string]string) error {
	cmd, err := s.process(ctx, c, env)
	if err != nil {
		return err
	}
	cmd.Stdout = s.Out
	cmd.Stderr = s.Err
	err = cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
