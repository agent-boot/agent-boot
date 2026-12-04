package boot

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func script(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+contents+"\n"), 0755); err != nil {
		t.Fatal(err)
	}
}

func TestSystemUsesExistingRuntimeBeforeManagedPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX executable fixture")
	}
	dir := t.TempDir()
	bin, root := filepath.Join(dir, "existing"), filepath.Join(dir, "managed")
	script(t, filepath.Join(bin, "node"), "echo existing")
	script(t, filepath.Join(root, "node", "bin", "node"), "echo managed")
	script(t, filepath.Join(bin, "npm"), "exec node --version")
	sys := &System{Platform: runtime.GOOS, Root: root, Env: []string{"PATH=" + bin}, Out: &bytes.Buffer{}, Err: &bytes.Buffer{}}
	got, err := sys.Capture(context.Background(), Command{"npm", []string{"--version"}})
	if err != nil || got != "existing" || sys.Candidates("node")[0] != filepath.Join(bin, "node") {
		t.Fatalf("got=%q err=%v", got, err)
	}
	if !sys.OnPath(filepath.Join(bin, "node")) || sys.OnPath(filepath.Join(root, "node", "bin", "node")) {
		t.Fatal("bad PATH visibility")
	}
	// Relative search directories are never executable candidates.
	sys.Env = []string{"PATH=.:relative"}
	if got := sys.Candidates("npm"); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestExecutableInstallerIntegration(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX installer fixture; Windows plans are tested separately")
	}
	// Real process execution with fake installers: no network or system package writes.
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "partial failure"}[fail], func(t *testing.T) {
			dir := t.TempDir()
			bin, state, root := filepath.Join(dir, "bin with spaces"), filepath.Join(dir, "state"), filepath.Join(dir, "root")
			if err := os.Mkdir(state, 0755); err != nil {
				t.Fatal(err)
			}
			script(t, filepath.Join(bin, "node"), "echo v26.13.1")
			npm := "if [ \"$1\" = --version ]; then echo 11.20.0; exit 0; fi\n"
			if fail {
				npm += "echo simulated-network-failure >&2; exit 7"
			} else {
				npm += ": > \"$BOOT_FIXTURE_STATE/codex\""
			}
			script(t, filepath.Join(bin, "npm"), npm)
			script(t, filepath.Join(bin, "codex"), "[ -f \"$BOOT_FIXTURE_STATE/codex\" ] || exit 1\necho 'codex-cli 1.0'")
			script(t, filepath.Join(bin, "git"), "[ -f \"$BOOT_FIXTURE_STATE/git\" ] || exit 1\necho 'git version 2.50'")
			script(t, filepath.Join(bin, "apt-get"), "if [ \"$1\" = install ]; then : > \"$BOOT_FIXTURE_STATE/git\"; fi")
			out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
			sys := &System{Platform: runtime.GOOS, Root: root, Env: []string{"PATH=" + bin, "BOOT_FIXTURE_STATE=" + state}, Out: out, Err: errOut}
			a := &App{Host: sys, Platform: "linux", Arch: "amd64", Root: root, IsRoot: true, Tools: Catalog(), Out: out, Err: errOut}
			if code := a.Execute(context.Background(), options(t, "install", "codex", "git", "--dry-run")); code != 0 {
				t.Fatalf("dry-run code=%d err=%s", code, errOut)
			}
			entries, err := os.ReadDir(state)
			if err != nil || len(entries) != 0 {
				t.Fatalf("dry-run changed state: %v %v", entries, err)
			}
			want := 0
			if fail {
				want = 1
			}
			if code := a.Execute(context.Background(), options(t, "install", "codex", "git")); code != want || !strings.Contains(out.String(), "OK git") {
				t.Fatalf("code=%d want=%d out=%s err=%s", code, want, out, errOut)
			}
			if !fail {
				out.Reset()
				if code := a.Execute(context.Background(), options(t, "install", "codex", "git")); code != 0 || strings.Count(out.String(), "SKIP") != 2 {
					t.Fatalf("second run code=%d out=%s err=%s", code, out, errOut)
				}
			}
		})
	}
}

func TestEnvironmentAndOutputBounds(t *testing.T) {
	merged := mergeEnv([]string{"Path=old", "KEEP=yes", "HTTPS_PROXY=old"}, map[string]string{"PATH": "new", "HTTPS_PROXY": "new-proxy"})
	if envValue(merged, "path") != "new" || envValue(merged, "KEEP") != "yes" || len(merged) != 3 {
		t.Fatal(merged)
	}
	var b cappedBuffer
	input := []byte(strings.Repeat("x", 100000))
	if n, err := b.Write(input); err != nil || n != len(input) || b.Len() != 65536 {
		t.Fatalf("n=%d len=%d err=%v", n, b.Len(), err)
	}
	if psQuote("C:\\User's data") != "'C:\\User''s data'" {
		t.Fatal("PowerShell quote")
	}
}
