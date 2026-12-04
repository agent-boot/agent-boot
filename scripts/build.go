// Build single-file executables and their checksums using only the Go toolchain.
// Run from the repository root: go run ./scripts/build.go -version 0.1.0
package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
)

func main() {
	if err := build(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func build() error {
	version := flag.String("version", "dev", "version embedded in each executable")
	out := flag.String("out", "dist", "output directory")
	flag.Parse()
	if flag.NArg() != 0 || !regexp.MustCompile(`^[A-Za-z0-9._+-]+$`).MatchString(*version) {
		return fmt.Errorf("version must contain only letters, digits, dot, underscore, plus, or hyphen")
	}
	if err := os.MkdirAll(*out, 0755); err != nil {
		return err
	}
	goexe := filepath.Join(runtime.GOROOT(), "bin", "go")
	if runtime.GOOS == "windows" {
		goexe += ".exe"
	}
	checksums := ""
	for _, platform := range []string{"windows", "darwin", "linux"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := "agent-boot-" + platform + "-" + arch
			if platform == "windows" {
				name += ".exe"
			}
			target := filepath.Join(*out, name)
			fmt.Println("Building", name)
			cmd := exec.Command(goexe, "build", "-trimpath", "-ldflags=-s -w -X main.version="+*version, "-o", target, "./cmd/agent-boot")
			for _, entry := range os.Environ() {
				key := entry
				for i := range entry {
					if entry[i] == '=' {
						key = entry[:i]
						break
					}
				}
				if key != "GOOS" && key != "GOARCH" && key != "CGO_ENABLED" {
					cmd.Env = append(cmd.Env, entry)
				}
			}
			cmd.Env = append(cmd.Env, "GOOS="+platform, "GOARCH="+arch, "CGO_ENABLED=0")
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return err
			}
			f, err := os.Open(target)
			if err != nil {
				return err
			}
			hash := sha256.New()
			_, copyErr := io.Copy(hash, f)
			closeErr := f.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			checksums += fmt.Sprintf("%x  %s\n", hash.Sum(nil), name)
		}
	}
	return os.WriteFile(filepath.Join(*out, "SHA256SUMS"), []byte(checksums), 0644)
}
