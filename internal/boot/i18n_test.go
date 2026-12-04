package boot

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"unicode"
)

func hasChinese(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}

func TestEnglishCommandOutput(t *testing.T) {
	for _, args := range [][]string{
		{"list"},
		{"doctor"},
		{"install", "codex", "claude", "git", "python", "--dry-run", "--mirror", "npmmirror"},
		{"install", "unknown"},
		{"install"},
		{"install", "git"}, // failed post-install verification
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			a, _, out, errOut := testApp(t, "linux", map[string]string{"apt-get": ""})
			a.Execute(context.Background(), options(t, append(args, "--lang=en")...))
			if got := out.String() + errOut.String(); hasChinese(got) || strings.Contains(got, "%!") {
				t.Fatalf("untranslated or malformed English output: %s", got)
			}
		})
	}
}

func TestLanguageDoesNotChangeInstallation(t *testing.T) {
	var plans [][]Command
	for _, lang := range []string{"zh", "en"} {
		a, h, out, errOut := testApp(t, "linux", map[string]string{"node": "v26.13.1", "npm": "11.20.0", "apt-get": ""})
		// Fix the path so the two plans can be compared exactly.
		a.Root = "/test/agent-boot"
		h.onRun = func(c Command) error {
			if c.Name == "npm" {
				h.versions["codex"] = "codex-cli 1.0"
			} else if c.Args[0] == "install" {
				h.versions["git"] = "git version 2.50"
			}
			return nil
		}
		if code := a.Execute(context.Background(), options(t, "install", "codex", "git", "--lang", lang)); code != 0 {
			t.Fatalf("lang=%s code=%d err=%s", lang, code, errOut)
		}
		plans = append(plans, h.commands)
		if lang == "en" && hasChinese(out.String()+errOut.String()) {
			t.Fatal(out.String(), errOut.String())
		}
		if lang == "zh" && !strings.Contains(out.String(), "复用 npm") {
			t.Fatal(out.String())
		}
	}
	if !reflect.DeepEqual(plans[0], plans[1]) {
		t.Fatalf("language changed commands: %v", plans)
	}
}

func TestEnglishFailureMessages(t *testing.T) {
	for _, tc := range []struct {
		name     string
		versions map[string]string
		broken   bool
	}{
		{"missing installer", map[string]string{"node": "v26.13.1", "npm": "11"}, false},
		{"old node", map[string]string{"node": "v12.0.0", "npm": "6"}, false},
		{"missing node", map[string]string{"npm": "11"}, false},
		{"broken npm", map[string]string{"node": "v26.13.1", "npm": "11"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, h, out, errOut := testApp(t, "windows", tc.versions)
			h.broken["npm"] = tc.broken
			h.versions["powershell"] = ""
			if code := a.Execute(context.Background(), options(t, "install", "codex", "git", "--lang", "en")); code != 1 {
				t.Fatal(code)
			}
			if hasChinese(out.String() + errOut.String()) {
				t.Fatal(out.String(), errOut.String())
			}
		})
	}
	o := Options{Lang: "en"}
	err := message("%s SHA256 校验失败，拒绝安装；请重试官方源或检查镜像同步", "node.zip")
	if got := o.errorText(err); hasChinese(got) || !strings.Contains(got, "SHA256 verification failed") {
		t.Fatal(got)
	}
}

func TestLanguageSelectionAndArgumentErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--lang", "en", "--help"},
		{"--help", "--lang=en"},
		{"--bad", "--lang", "en"},
		{"install", "git", "--mirror", "bad", "--lang=en"},
		{"install", "git", "--proxy", "bad", "--lang=en"},
		{"unknown", "--lang=en"},
		{"list", "git", "--lang=en"},
		{"doctor", "--dry-run", "--lang=en"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var out, errOut bytes.Buffer
			Run(context.Background(), args, &out, &errOut, "0.1.0")
			got := out.String() + errOut.String()
			if hasChinese(got) || !strings.Contains(got, "Usage:") {
				t.Fatal(got)
			}
		})
	}
	for _, args := range [][]string{{"list", "--lang=fr"}, {"list", "--lang"}, {"list", "--lang="}} {
		if _, err := parseOptions(args); err == nil {
			t.Fatalf("accepted invalid language: %v", args)
		}
	}
	if got := options(t, "list").Lang; got != "zh" {
		t.Fatal(got)
	}
	if got := options(t, "--lang=en", "list", "--lang=zh").Lang; got != "zh" {
		t.Fatal(got)
	}
	var out, errOut bytes.Buffer
	if code := Run(context.Background(), []string{"list", "--lang=fr"}, &out, &errOut, "dev"); code != 2 {
		t.Fatal(code)
	}
}

func TestCatalogTranslations(t *testing.T) {
	o := Options{Lang: "en"}
	for _, tool := range Catalog() {
		for _, text := range []string{tool.Description, tool.Help, tool.Login} {
			if got := o.text(text); hasChinese(got) {
				t.Fatalf("%s: untranslated %q", tool.Name, got)
			}
		}
		for _, spec := range tool.Install {
			if got := o.text(spec.Source); hasChinese(got) {
				t.Fatal(got)
			}
			for _, r := range spec.Requirements {
				if got := o.text(r.Help); hasChinese(got) {
					t.Fatal(got)
				}
			}
		}
	}
}
