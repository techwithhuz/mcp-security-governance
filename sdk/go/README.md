# mcpg (Go)

This is the Go version of the standalone MCP Governance scanner. It scores a repository's agent skills, agent instruction files and MCP server configs. It has no dependencies beyond the standard library.

```bash
go install github.com/techwithhuz/mcp-security-governance/sdk/go/cmd/mcpg@latest
mcpg scan https://github.com/anthropics/skills
```

```go
import "github.com/techwithhuz/mcp-security-governance/sdk/go/mcpg"

res, err := mcpg.Scan(ctx, "owner/repo", mcpg.Options{Folder: "skills", Token: os.Getenv("GITHUB_TOKEN")})
if err != nil { log.Fatal(err) }
fmt.Println(res.Score, res.Status)
```

Prebuilt binaries are attached to each `mcpg-v*` GitHub release. The [mcpg README](../README.md) covers the checks, scoring and CLI flags.
