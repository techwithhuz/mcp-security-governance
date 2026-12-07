// Command mcpg scans a repository's agent skills, agent instruction files and
// MCP server configs and prints an MCP Governance score.
//
//	go install github.com/techwithhuz/mcp-security-governance/sdk/go/cmd/mcpg@latest
//	mcpg scan https://github.com/org/repo
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"

	"github.com/techwithhuz/mcp-security-governance/sdk/go/mcpg"
)

const usage = `mcpg - MCP Governance scanner for agent skills, agent files and MCP configs

Usage:
  mcpg scan <path | git-url | owner/repo> [flags]
  mcpg version

Flags:
  -f, --folder <dir>      Only scan this sub-folder of the repository
  -t, --token <token>     Token for private repos (default: $MCPG_TOKEN, $GITHUB_TOKEN or $GH_TOKEN)
  -c, --category <name>   Skill category for scope-creep/guardrail rules (e.g. data, infra, database)
  -p, --patterns <dir>    ConfigMap-style directory overriding the bundled keyword lists
      --format <fmt>      Output format: text (default) or json
      --json              Same as --format json
  -o, --output <file>     Write the report to a file instead of stdout
      --min-score <n>     Exit with code 1 when the overall score is below n (for CI)
      --no-color          Disable colored output
  -h, --help              Show this help

Exit codes: 0 ok, 1 score below --min-score, 2 usage or scan error.
`

type cliArgs struct {
	target, folder, token, category, patterns, format, output string
	minScore                                                  int
	hasMinScore, noColor                                      bool
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	if len(argv) == 0 || argv[0] == "-h" || argv[0] == "--help" || argv[0] == "help" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if argv[0] == "version" || argv[0] == "-v" || argv[0] == "--version" {
		fmt.Fprintln(stdout, mcpg.Version)
		return 0
	}
	if argv[0] == "scan" {
		argv = argv[1:]
	}

	a, err := parseArgs(argv)
	if err == errHelp {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "mcpg: %v\n\n%s", err, usage)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	res, err := mcpg.Scan(ctx, a.target, mcpg.Options{
		Folder: a.folder, Token: a.token, Category: a.category, PatternsDir: a.patterns,
	})
	if err != nil {
		fmt.Fprintf(stderr, "mcpg: %v\n", err)
		return 2
	}

	out := stdout
	color := !a.noColor && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)
	if a.output != "" {
		f, err := os.Create(a.output)
		if err != nil {
			fmt.Fprintf(stderr, "mcpg: %v\n", err)
			return 2
		}
		defer f.Close()
		out, color = f, false
	}

	if a.format == "json" {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
	} else {
		fmt.Fprint(out, FormatText(res, color))
	}

	if a.hasMinScore && res.Score < a.minScore {
		fmt.Fprintf(stderr, "mcpg: score %d is below the minimum of %d\n", res.Score, a.minScore)
		return 1
	}
	return 0
}

var errHelp = fmt.Errorf("help")

func parseArgs(argv []string) (*cliArgs, error) {
	a := &cliArgs{format: "text"}
	a.token = firstEnv("MCPG_TOKEN", "GITHUB_TOKEN", "GH_TOKEN")
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		name, val, hasVal := strings.Cut(arg, "=")
		next := func() (string, error) {
			if hasVal {
				return val, nil
			}
			if i+1 >= len(argv) {
				return "", fmt.Errorf("flag %s needs a value", name)
			}
			i++
			return argv[i], nil
		}
		var err error
		switch name {
		case "-h", "--help":
			return nil, errHelp
		case "-f", "--folder":
			a.folder, err = next()
		case "-t", "--token":
			a.token, err = next()
		case "-c", "--category":
			a.category, err = next()
		case "-p", "--patterns":
			a.patterns, err = next()
		case "-o", "--output":
			a.output, err = next()
		case "--format":
			a.format, err = next()
		case "--json":
			a.format = "json"
		case "--no-color":
			a.noColor = true
		case "--min-score":
			var s string
			if s, err = next(); err == nil {
				a.minScore, err = strconv.Atoi(s)
				if err != nil {
					err = fmt.Errorf("--min-score must be a number, got %q", s)
				}
				a.hasMinScore = true
			}
		default:
			if strings.HasPrefix(arg, "-") {
				return nil, fmt.Errorf("unknown flag %s", arg)
			}
			if a.target != "" {
				return nil, fmt.Errorf("only one target can be scanned at a time (got %q and %q)", a.target, arg)
			}
			a.target = arg
		}
		if err != nil {
			return nil, err
		}
	}
	if a.target == "" {
		return nil, fmt.Errorf("missing target: a local path, git URL, or owner/repo")
	}
	if a.format != "text" && a.format != "json" {
		return nil, fmt.Errorf("--format must be text or json")
	}
	return a, nil
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
