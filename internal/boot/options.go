package boot

import (
	"net/url"
	"strings"
)

type Options struct {
	Lang                        string
	Command                     string
	Names                       []string
	DryRun                      bool
	Proxy, Registry, NodeMirror string
	Help, Version               bool
}

func parseOptions(args []string) (Options, error) {
	o := Options{Lang: requestedLanguage(args), Registry: "https://registry.npmjs.org", NodeMirror: "https://nodejs.org/dist"}
	var registry, nodeMirror string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		key, value, hasValue := strings.Cut(arg, "=")
		switch key {
		case "--help", "-h":
			if hasValue {
				return o, message("%s 不接受值", key)
			}
			o.Help = true
		case "--version":
			if hasValue {
				return o, message("--version 不接受值")
			}
			o.Version = true
		case "--dry-run":
			if hasValue {
				return o, message("--dry-run 不接受值")
			}
			o.DryRun = true
		case "--proxy", "--registry", "--node-mirror", "--mirror", "--lang":
			if !hasValue {
				i++
				if i >= len(args) {
					return o, message("%s 缺少值", key)
				}
				value = args[i]
			}
			if value == "" {
				return o, message("%s 不能为空", key)
			}
			switch key {
			case "--lang":
				if value != "zh" && value != "en" {
					return o, message("--lang 仅支持 zh 或 en")
				}
			case "--proxy":
				o.Proxy = value
			case "--registry":
				registry = value
			case "--node-mirror":
				nodeMirror = value
			case "--mirror":
				switch value {
				case "official":
					o.Registry = "https://registry.npmjs.org"
					o.NodeMirror = "https://nodejs.org/dist"
				case "npmmirror":
					o.Registry = "https://registry.npmmirror.com"
					o.NodeMirror = "https://npmmirror.com/mirrors/node"
				default:
					return o, message("--mirror 仅支持 official 或 npmmirror")
				}
			}
		default:
			if strings.HasPrefix(arg, "-") {
				return o, message("未知选项 %s", arg)
			}
			if o.Command == "" {
				o.Command = arg
			} else {
				o.Names = append(o.Names, arg)
			}
		}
	}
	if registry != "" {
		o.Registry = registry
	}
	if nodeMirror != "" {
		o.NodeMirror = nodeMirror
	}
	for _, entry := range []struct{ name, value string }{{"--proxy", o.Proxy}, {"--registry", o.Registry}, {"--node-mirror", o.NodeMirror}} {
		if entry.value == "" {
			continue
		}
		u, err := url.Parse(entry.value)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Fragment != "" || u.RawQuery != "" || strings.ContainsAny(entry.value, "\r\n\x00") {
			return o, message("%s 必须是有效的 http:// 或 https:// 地址（不含查询参数或片段）", entry.name)
		}
	}
	if o.Command == "" && !o.Help && !o.Version {
		return o, message("请选择 list、doctor 或 install 命令")
	}
	if o.Command != "" && o.Command != "list" && o.Command != "doctor" && o.Command != "install" {
		return o, message("未知命令 %s", o.Command)
	}
	if o.DryRun && o.Command != "install" {
		return o, message("--dry-run 仅适用于 install")
	}
	if o.Command == "list" && len(o.Names) > 0 {
		return o, message("list 不接受工具名")
	}
	return o, nil
}

func (o Options) redact(s string) string {
	for _, raw := range []string{o.Proxy, o.Registry, o.NodeMirror} {
		u, err := url.Parse(raw)
		if err == nil && u.User != nil {
			s = strings.ReplaceAll(s, raw, u.Redacted())
			s = strings.ReplaceAll(s, u.User.String(), "***")
		}
	}
	return s
}
