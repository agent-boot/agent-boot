package boot

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type tarEntry struct{ name, content, target string }

func tarFixture(t *testing.T, prefix string, entries []tarEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		header := &tar.Header{Name: prefix + "/" + entry.name, Size: int64(len(entry.content)), Mode: 0755, Typeflag: tar.TypeReg}
		if entry.target != "" {
			header.Typeflag, header.Linkname, header.Size = tar.TypeSymlink, entry.target, 0
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(entry.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func nodeFixture(t *testing.T, c NodeConfig) []byte {
	t.Helper()
	prefix := strings.TrimSuffix(strings.TrimSuffix(c.archiveName(), ".tar.gz"), ".zip")
	if c.Platform != "windows" {
		return tarFixture(t, prefix, []tarEntry{
			{"bin/node", "fake binary", ""},
			{"lib/node_modules/npm/bin/npm-cli.js", "fake npm", ""},
			{"bin/npm", "", "../lib/node_modules/npm/bin/npm-cli.js"},
		})
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, name := range []string{"node.exe", "npm.cmd", "node_modules/npm/bin/npm-cli.js"} {
		w, err := zw.Create(prefix + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("fake binary")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func nodeServer(t *testing.T, c NodeConfig, data []byte, wrongChecksum bool) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + nodeVersion + "/SHASUMS256.txt":
			hash := sha256.Sum256(data)
			if wrongChecksum {
				hash = sha256.Sum256([]byte("different"))
			}
			fmt.Fprintf(w, "%x  %s\n", hash, c.archiveName())
		case "/" + nodeVersion + "/" + c.archiveName():
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestNodeDownloadVerifyExtractAndRefuseOverwrite(t *testing.T) {
	for _, platform := range []string{"windows", "darwin", "linux"} {
		for _, arch := range []string{"amd64", "arm64"} {
			t.Run(platform+"/"+arch, func(t *testing.T) {
				if runtime.GOOS == "windows" && platform != "windows" {
					t.Skip("POSIX symlink fixture requires symlink privilege on Windows")
				}
				c := NodeConfig{Root: filepath.Join(t.TempDir(), "install"), Platform: platform, Arch: arch}
				data := nodeFixture(t, c)
				c.Mirror = nodeServer(t, c, data, false).URL
				if err := installNode(context.Background(), c); err != nil {
					t.Fatal(err)
				}
				binary := filepath.Join(c.Root, "node", "bin", "node")
				if platform == "windows" {
					binary = filepath.Join(c.Root, "node", "node.exe")
				}
				if _, err := os.Stat(binary); err != nil {
					t.Fatal(err)
				}
				if platform != "windows" {
					if _, err := os.Stat(filepath.Join(c.Root, "node", "bin", "npm")); err != nil {
						t.Fatal("npm symlink not functional:", err)
					}
				}
				if err := installNode(context.Background(), c); err == nil || !strings.Contains(err.Error(), "已存在") {
					t.Fatalf("must not overwrite existing npm: %v", err)
				}
				entries, _ := os.ReadDir(c.Root)
				if len(entries) != 1 || entries[0].Name() != "node" {
					t.Fatalf("staging directory left behind: %v", entries)
				}
			})
		}
	}
}

func TestNodeFailuresCleanUpWithoutPublishing(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"checksum", "SHA256 校验失败"}, {"http", "HTTP 503"}, {"missing binary", "缺少 node"}, {"missing npm", "缺少 npm"}, {"cancelled", "context canceled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := NodeConfig{Root: filepath.Join(t.TempDir(), "install"), Platform: "linux", Arch: "amd64"}
			data := nodeFixture(t, c)
			if tc.name == "missing binary" || tc.name == "missing npm" {
				entries := []tarEntry{{"file", "test", ""}}
				if tc.name == "missing npm" {
					entries = []tarEntry{{"bin/node", "test", ""}}
				}
				data = tarFixture(t, strings.TrimSuffix(c.archiveName(), ".tar.gz"), entries)
			}
			if tc.name == "http" {
				s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
				defer s.Close()
				c.Mirror = s.URL
			} else {
				c.Mirror = nodeServer(t, c, data, tc.name == "checksum").URL
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.name == "cancelled" {
				cancel()
			}
			if err := installNode(ctx, c); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q got %v", tc.want, err)
			}
			entries, _ := os.ReadDir(c.Root)
			if len(entries) != 0 {
				t.Fatalf("failed install left files: %v", entries)
			}
		})
	}
}

func TestArchivesRejectTraversalAndLinks(t *testing.T) {
	for _, name := range []string{"node/../escape", "node/bin/../../escape", "node/bin\\escape", "/absolute", "different/file"} {
		if _, err := archiveTarget(t.TempDir(), "node", name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, entry := range []tarEntry{
		{"../escape", "test", ""},
		{"bin/npm", "", "../../../escape"},
		{"bin/npm", "", "/etc/passwd"},
	} {
		dir := t.TempDir()
		archive := filepath.Join(dir, "bad.tar.gz")
		if err := os.WriteFile(archive, tarFixture(t, "node", []tarEntry{entry}), 0600); err != nil {
			t.Fatal(err)
		}
		if err := extractTar(context.Background(), archive, filepath.Join(dir, "out"), "node"); err == nil {
			t.Fatalf("accepted unsafe entry: %+v", entry)
		}
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create("node/../../escape")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("test"))
	_ = zw.Close()
	dir := t.TempDir()
	archive := filepath.Join(dir, "bad.zip")
	if err := os.WriteFile(archive, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := extractZip(context.Background(), archive, filepath.Join(dir, "out"), "node"); err == nil {
		t.Fatal("accepted unsafe ZIP")
	}
}
