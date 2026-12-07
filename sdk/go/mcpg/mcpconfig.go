package mcpg

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

var (
	secretKeyRe   = regexp.MustCompile(`(?i)(token|secret|password|passwd|api[_-]?key|apikey|auth|credential|private[_-]?key|access[_-]?key)`)
	placeholderRe = regexp.MustCompile(`(?i)(your[_-]|xxx|changeme|placeholder|replace[_-]?me|^<.*>$)`)
)

// scanMCPConfig runs the keyword checks plus MCP-specific config checks on an
// MCP client config (Claude Desktop, Claude Code .mcp.json, Cursor, VS Code).
func (s *scanner) scanMCPConfig(rel, content string) []Finding {
	findings := s.scanText(rel, content, KindMCP)

	mk := func(id, title, pattern, needle string) Finding {
		def := checkDefs[id]
		f := Finding{CheckID: id, Severity: def.Severity, Category: def.Category, Title: title, Remediation: def.Remediation, FilePath: rel, MatchedPattern: pattern}
		if needle != "" {
			if idx := strings.Index(content, needle); idx >= 0 {
				f.Line = strings.Count(content[:idx], "\n") + 1
			}
		}
		return f
	}

	var root any
	if err := json.Unmarshal([]byte(stripJSONC(content)), &root); err != nil {
		return append(findings, mk("MCP-CFG-005", fmt.Sprintf("MCP config %s is not valid JSON", rel), "", ""))
	}

	for _, srv := range mcpServers(root) {
		name, cfg := srv.name, srv.cfg
		quoted := `"` + name + `"`

		// MCP-CFG-001: literal credentials in env / headers.
		for _, field := range []string{"env", "headers"} {
			m, _ := cfg[field].(map[string]any)
			for _, k := range sortedKeys(m) {
				v, ok := m[k].(string)
				if ok && secretKeyRe.MatchString(k) && looksLiteral(v) {
					findings = append(findings, mk("MCP-CFG-001",
						fmt.Sprintf("Server \"%s\" sets %s.%s to a literal value", name, field, k), k, `"`+k+`"`))
				}
			}
		}

		// MCP-CFG-002: plain-HTTP remote transport.
		for _, key := range []string{"url", "serverUrl"} {
			u, _ := cfg[key].(string)
			if host, insecure := insecureHost(u); insecure {
				findings = append(findings, mk("MCP-CFG-002",
					fmt.Sprintf("Server \"%s\" connects over plain HTTP (%s)", name, host), "http://", quoted))
			}
		}

		cmd, _ := cfg["command"].(string)
		args := stringArgs(cfg["args"])
		base := strings.ToLower(path.Base(strings.ReplaceAll(cmd, `\`, "/")))
		base = strings.TrimSuffix(strings.TrimSuffix(base, ".cmd"), ".exe")

		// MCP-CFG-003: unpinned package runners.
		if pkg, runner := runnerPackage(base, args); pkg != "" && !isPinned(runner, pkg) {
			findings = append(findings, mk("MCP-CFG-003",
				fmt.Sprintf("Server \"%s\" runs unpinned package \"%s\" via %s", name, pkg, base), pkg, quoted))
		}

		// MCP-CFG-004: over-privileged containers.
		if base == "docker" || base == "podman" {
			joined := " " + strings.Join(args, " ") + " "
			for _, flag := range []string{" --privileged ", "docker.sock", "--network=host", "--net=host", " --network host ", " --net host ", "--pid=host", " --pid host "} {
				if strings.Contains(joined, flag) {
					findings = append(findings, mk("MCP-CFG-004",
						fmt.Sprintf("Server \"%s\" runs a container with host-level access (%s)", name, strings.TrimSpace(flag)), strings.TrimSpace(flag), quoted))
					break
				}
			}
		}
	}
	return findings
}

type namedServer struct {
	name string
	cfg  map[string]any
}

// mcpServers returns server entries from "mcpServers", "servers" and
// "mcp.servers" (VS Code settings), each section sorted by name.
func mcpServers(root any) []namedServer {
	obj, _ := root.(map[string]any)
	var sections []map[string]any
	if m, ok := obj["mcpServers"].(map[string]any); ok {
		sections = append(sections, m)
	}
	if m, ok := obj["servers"].(map[string]any); ok {
		sections = append(sections, m)
	}
	if mcp, ok := obj["mcp"].(map[string]any); ok {
		if m, ok := mcp["servers"].(map[string]any); ok {
			sections = append(sections, m)
		}
	}
	var out []namedServer
	for _, sec := range sections {
		for _, name := range sortedKeys(sec) {
			if cfg, ok := sec[name].(map[string]any); ok {
				out = append(out, namedServer{name, cfg})
			}
		}
	}
	return out
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func stringArgs(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, a := range list {
		if s, ok := a.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func looksLiteral(v string) bool {
	v = strings.TrimSpace(v)
	return v != "" && !strings.Contains(v, "${") && !strings.HasPrefix(v, "$") &&
		!strings.HasPrefix(v, "{{") && !placeholderRe.MatchString(v)
}

func insecureHost(u string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(u))
	if !strings.HasPrefix(lower, "http://") {
		return "", false
	}
	host := strings.TrimPrefix(lower, "http://")
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	for _, local := range []string{"localhost", "127.", "[::1]", "0.0.0.0", "host.docker.internal"} {
		if strings.HasPrefix(host, local) {
			return host, false
		}
	}
	return host, true
}

// runnerPackage returns the package a package-runner command would fetch.
func runnerPackage(base string, args []string) (pkg, runner string) {
	firstPositional := func(a []string) string {
		for i := 0; i < len(a); i++ {
			if a[i] == "--from" && i+1 < len(a) {
				return a[i+1]
			}
			if !strings.HasPrefix(a[i], "-") {
				return a[i]
			}
		}
		return ""
	}
	switch base {
	case "npx", "bunx", "pnpx":
		pkg, runner = firstPositional(args), "npm"
	case "pnpm", "yarn":
		if len(args) > 0 && args[0] == "dlx" {
			pkg, runner = firstPositional(args[1:]), "npm"
		}
	case "uvx":
		pkg, runner = firstPositional(args), "pypi"
	}
	if pkg == "" || strings.HasPrefix(pkg, ".") || strings.HasPrefix(pkg, "/") || strings.Contains(pkg, "://") || strings.HasPrefix(pkg, "git+") {
		return "", ""
	}
	return pkg, runner
}

func isPinned(runner, pkg string) bool {
	if runner == "pypi" && strings.Contains(pkg, "==") {
		return true
	}
	at := strings.LastIndex(pkg, "@")
	if at <= 0 {
		return false
	}
	v := strings.ToLower(pkg[at+1:])
	return v != "" && v != "latest" && v != "next"
}

// stripJSONC removes // and /* */ comments and trailing commas (VS Code's
// mcp.json allows both) while leaving string contents untouched.
func stripJSONC(src string) string {
	var b strings.Builder
	inStr, esc := false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inStr {
			b.WriteByte(c)
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch {
		case c == '"':
			inStr = true
			b.WriteByte(c)
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				b.WriteByte('\n')
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			i += 2
			for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
				if src[i] == '\n' {
					b.WriteByte('\n')
				}
				i++
			}
			i++
		case c == ',':
			j := i + 1
			for j < len(src) && strings.ContainsRune(" \t\r\n", rune(src[j])) {
				j++
			}
			if j < len(src) && (src[j] == '}' || src[j] == ']') {
				continue
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
