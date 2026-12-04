package boot

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Pin the LTS release so a plan always names the same artifact on each platform.
const nodeVersion = "v26.13.1"
const archiveLimit int64 = 256 << 20
const expandedLimit int64 = 1 << 30

type NodeConfig struct{ Root, Platform, Arch, Mirror, Proxy string }

func (c NodeConfig) archiveName() string {
	platform, arch := c.Platform, c.Arch
	if arch == "amd64" {
		arch = "x64"
	}
	if platform == "windows" {
		return "node-" + nodeVersion + "-win-" + arch + ".zip"
	}
	return "node-" + nodeVersion + "-" + platform + "-" + arch + ".tar.gz"
}
func (c NodeConfig) archiveURL() string {
	return strings.TrimRight(c.Mirror, "/") + "/" + nodeVersion + "/" + c.archiveName()
}
func (c NodeConfig) checksumsURL() string {
	return strings.TrimRight(c.Mirror, "/") + "/" + nodeVersion + "/SHASUMS256.txt"
}

func installNode(ctx context.Context, c NodeConfig) error {
	if _, err := os.Lstat(filepath.Join(c.Root, "node")); err == nil {
		return message("%s 已存在但 node 不可用；请先检查/重命名此目录再重试，不会覆盖已有 npm", filepath.Join(c.Root, "node"))
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(c.Root, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(c.Root, ".node-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if c.Proxy != "" {
		proxy, err := url.Parse(c.Proxy)
		if err != nil {
			return err
		}
		transport.Proxy = http.ProxyURL(proxy)
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Minute}
	fetch := func(address string, dst io.Writer, limit int64) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return err
		}
		response, err := client.Do(req)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return message("下载 %s: HTTP %d", address, response.StatusCode)
		}
		n, err := io.Copy(dst, io.LimitReader(response.Body, limit+1))
		if err != nil {
			return err
		}
		if n > limit {
			return message("下载 %s 超出大小限制", address)
		}
		return nil
	}
	var sums strings.Builder
	if err := fetch(c.checksumsURL(), &sums, 1<<20); err != nil {
		return err
	}
	var expected string
	for _, line := range strings.Split(sums.String(), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == c.archiveName() {
			expected = strings.ToLower(fields[0])
			break
		}
	}
	decoded, err := hex.DecodeString(expected)
	if err != nil || len(decoded) != sha256.Size {
		return message("SHASUMS256.txt 中缺少有效的 %s 校验和", c.archiveName())
	}
	archivePath := filepath.Join(stage, "download")
	archive, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	hash := sha256.New()
	fetchErr := fetch(c.archiveURL(), io.MultiWriter(archive, hash), archiveLimit)
	closeErr := archive.Close()
	if fetchErr != nil {
		return fetchErr
	}
	if closeErr != nil {
		return closeErr
	}
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return message("%s SHA256 校验失败，拒绝安装；请重试官方源或检查镜像同步", c.archiveName())
	}
	unpack := filepath.Join(stage, "unpack")
	if err := os.Mkdir(unpack, 0755); err != nil {
		return err
	}
	prefix := strings.TrimSuffix(strings.TrimSuffix(c.archiveName(), ".tar.gz"), ".zip")
	if c.Platform == "windows" {
		err = extractZip(ctx, archivePath, unpack, prefix)
	} else {
		err = extractTar(ctx, archivePath, unpack, prefix)
	}
	if err != nil {
		return err
	}
	executableName := "node"
	if c.Platform == "windows" {
		executableName = "node.exe"
	}
	var binary string
	if c.Platform == "windows" {
		binary = filepath.Join(unpack, executableName)
	} else {
		binary = filepath.Join(unpack, "bin", executableName)
	}
	if st, err := os.Stat(binary); err != nil || st.IsDir() {
		return message("发行包缺少 %s", executableName)
	}
	npmCLI := filepath.Join(unpack, "lib", "node_modules", "npm", "bin", "npm-cli.js")
	if c.Platform == "windows" {
		npmCLI = filepath.Join(unpack, "node_modules", "npm", "bin", "npm-cli.js")
	}
	if st, err := os.Stat(npmCLI); err != nil || st.IsDir() {
		return message("发行包缺少 npm-cli.js")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return os.Rename(unpack, filepath.Join(c.Root, "node"))
}

func archiveTarget(root, prefix, name string) (string, error) {
	name = strings.TrimSuffix(name, "/")
	if name == prefix {
		return root, nil
	}
	if !strings.HasPrefix(name, prefix+"/") || strings.Contains(name, "\\") {
		return "", message("非法归档路径 %q", name)
	}
	relative := strings.TrimPrefix(name, prefix+"/")
	if !filepath.IsLocal(relative) || path.Clean(relative) != relative {
		return "", message("非法归档路径 %q", name)
	}
	return filepath.Join(root, filepath.FromSlash(relative)), nil
}
func writeArchiveFile(ctx context.Context, dst string, src io.Reader, size int64, mode os.FileMode) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm()&0755)
	if err != nil {
		return err
	}
	_, copyErr := io.CopyN(f, src, size)
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
func extractTar(ctx context.Context, archivePath, root, prefix string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	type link struct{ destination, target string }
	var links []link
	var total int64
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		dst, err := archiveTarget(root, prefix, header.Name)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, 0755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if header.Size < 0 || header.Size > archiveLimit || total > expandedLimit-header.Size {
				return message("解压内容超出限制")
			}
			total += header.Size
			if err := writeArchiveFile(ctx, dst, tr, header.Size, os.FileMode(header.Mode)); err != nil {
				return err
			}
		case tar.TypeSymlink:
			target := header.Linkname
			if filepath.IsAbs(target) || strings.Contains(target, "\\") {
				return message("非法符号链接 %q", header.Name)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(dst), filepath.FromSlash(target)))
			rel, err := filepath.Rel(root, resolved)
			if err != nil || !filepath.IsLocal(rel) {
				return message("符号链接超出安装目录 %q", header.Name)
			}
			links = append(links, link{dst, target})
		default:
			return message("不支持的归档条目 %q", header.Name)
		}
	}
	// Create links only after all files, so archive entries cannot write through links.
	for _, l := range links {
		for _, other := range links {
			if strings.HasPrefix(l.destination, other.destination+string(os.PathSeparator)) {
				return message("符号链接目录不可写入")
			}
		}
		target := filepath.Join(filepath.Dir(l.destination), filepath.FromSlash(l.target))
		resolved, err := filepath.EvalSymlinks(target)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, resolved)
		if err != nil || !filepath.IsLocal(rel) {
			return message("非法符号链接目标")
		}
		if err := os.MkdirAll(filepath.Dir(l.destination), 0755); err != nil {
			return err
		}
		if err := os.Symlink(filepath.FromSlash(l.target), l.destination); err != nil {
			return err
		}
	}
	return nil
}
func extractZip(ctx context.Context, archivePath, root, prefix string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer zr.Close()
	var total uint64
	for _, entry := range zr.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		dst, err := archiveTarget(root, prefix, entry.Name)
		if err != nil {
			return err
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			return message("zip 不允许符号链接")
		}
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0755); err != nil {
				return err
			}
			continue
		}
		if entry.UncompressedSize64 > uint64(archiveLimit) || total > uint64(expandedLimit)-entry.UncompressedSize64 {
			return message("解压内容超出限制")
		}
		total += entry.UncompressedSize64
		r, err := entry.Open()
		if err != nil {
			return err
		}
		copyErr := writeArchiveFile(ctx, dst, r, int64(entry.UncompressedSize64), entry.Mode())
		closeErr := r.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
