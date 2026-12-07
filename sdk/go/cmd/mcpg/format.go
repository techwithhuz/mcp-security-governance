package main

import (
	"fmt"
	"strings"

	"github.com/techwithhuz/mcp-security-governance/sdk/go/mcpg"
)

// FormatText renders a human-readable report. The npm CLI prints the same layout.
func FormatText(res *mcpg.Result, color bool) string {
	paint := func(code, s string) string {
		if !color {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	statusColor := map[string]string{"pass": "32", "warning": "33", "fail": "31"}
	sevColor := map[string]string{"Critical": "31;1", "High": "31", "Medium": "33", "Low": "36"}
	kindLabel := map[string]string{"skill": "SKILL", "agent": "AGENT", "mcp": "MCP  "}

	var b strings.Builder
	fmt.Fprintf(&b, "%s v%s - MCP security governance scan\n", paint("1", "mcpg"), res.Version)
	fmt.Fprintf(&b, "Target: %s", res.Target)
	if res.Folder != "" {
		fmt.Fprintf(&b, " (folder: %s)", res.Folder)
	}
	b.WriteString("\n\n")

	s := res.Summary
	fmt.Fprintf(&b, "Score: %s  %s\n",
		paint("1;"+statusColor[res.Status], fmt.Sprintf("%d/100", res.Score)),
		paint(statusColor[res.Status], strings.ToUpper(res.Status)))
	fmt.Fprintf(&b, "Scanned %d target(s): %d skill folder(s), %d agent file(s), %d MCP config(s) - %d file(s)\n",
		s.Targets, s.ByKind.Skill, s.ByKind.Agent, s.ByKind.MCP, s.FilesScanned)
	fmt.Fprintf(&b, "Findings: %d (Critical %d, High %d, Medium %d, Low %d)\n",
		s.Findings, s.BySeverity.Critical, s.BySeverity.High, s.BySeverity.Medium, s.BySeverity.Low)

	if s.Targets == 0 {
		b.WriteString("\nNo SKILL.md, agent instruction files or MCP configs were found to scan.\n")
		return b.String()
	}

	for _, t := range res.Results {
		fmt.Fprintf(&b, "\n%s %s  %s %s\n", paint("1", kindLabel[t.Kind]), t.Path,
			paint("1;"+statusColor[t.Status], fmt.Sprintf("%d", t.Score)), paint(statusColor[t.Status], strings.ToUpper(t.Status)))
		if len(t.Findings) == 0 {
			b.WriteString("  " + paint("32", "✓ all checks passed") + "\n")
			continue
		}
		for _, f := range t.Findings {
			loc := f.FilePath
			if f.Line > 0 {
				loc = fmt.Sprintf("%s:%d", loc, f.Line)
			}
			fmt.Fprintf(&b, "  %s %s %s  %s\n", paint(sevColor[f.Severity], fmt.Sprintf("%-8s", f.Severity)), f.CheckID, f.Title, paint("2", loc))
		}
	}
	return b.String()
}
