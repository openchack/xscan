# Use xscan with AI assistants (MCP)

<!-- description: Connect xscan to Claude Code, Cursor, VS Code or Claude Desktop over MCP, so your AI assistant checks the Crossplane and Kubernetes YAML it writes. -->

`xscan mcp` serves xscan's checks to AI coding assistants over the [Model Context Protocol](https://modelcontextprotocol.io) (MCP). Once it's connected, the assistant can scan the YAML it writes or reviews, explain a finding and fix it, without you running anything by hand.

It's built into the `xscan` binary, so there's nothing else to install. See [Getting started](../getting-started.md#1-get-the-cli) to install xscan.

## Connect your assistant

The assistant starts `xscan mcp` itself and talks to it over standard input and output. Every client needs the same two things: the command `xscan` and the argument `mcp`.

**Claude Code:**

```sh
claude mcp add xscan -- xscan mcp
```

Add `--scope project` to save it in the repository's `.mcp.json`, so everyone working on the repository gets it.

**Cursor** (`.cursor/mcp.json` in the repository, or `~/.cursor/mcp.json` for every project) and **Claude Desktop** (`claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "xscan": { "command": "xscan", "args": ["mcp"] }
  }
}
```

**VS Code** (`.vscode/mcp.json`):

```json
{
  "servers": {
    "xscan": { "type": "stdio", "command": "xscan", "args": ["mcp"] }
  }
}
```

To add your own rules or accept known findings, add the same flags the other modes take: `["mcp", "--rules-dir", "policies/", "--exceptions", "xscan-exceptions.yaml"]`. `--rules-dir` adds to the built-in rules and can be repeated; add `--no-builtin-rules` to serve only your own. See [Writing your own rules](custom-rules.md). `xscan mcp -h` lists every flag it takes.

## What the assistant can do

| Tool | What it does |
|---|---|
| `scan_manifests` | Scans YAML the assistant passes in. Returns each finding with the resource it's about, its severity, what's wrong and links to the fix, plus the score. |
| `scan_cluster` | Scans live objects in your current kubectl context, like [`xscan cluster`](../reference/cli.md#scanning-a-live-cluster). Takes an optional namespace and context. |
| `list_rules` | Lists the rules, optionally for one provider (`aws`, `azure`, `gcp`, `kubernetes`, `helm`, `vault`) or one kind (`Bucket`, `Pod`). The same list as `xscan rules`. |
| `explain_rule` | Explains one rule: why it matters, the exact field it checks, and how to fix it. The same answer as `xscan rules <id>`. |

All four only read. `scan_cluster` uses your kubeconfig and makes the same read-only `list` requests as `xscan cluster`, so it sees whatever your current context can see. Most assistants ask before running a tool; keep that on for `scan_cluster` if your context points at production.

## Try it

Ask your assistant something like:

- "Write a Crossplane Composition for an S3 bucket and check it with xscan."
- "Scan the manifests in `infra/` with xscan and fix what it finds."
- "Which xscan rules apply to Azure storage accounts?"
- "Check the `payments` namespace in my cluster with xscan."

## From the MCP Registry

xscan is listed in the [MCP Registry](https://registry.modelcontextprotocol.io/), the public catalog of MCP servers, as `io.github.openchack/xscan`. Clients and tools that browse the registry can find it there and install it without the setup above. The listing points to the container image, `ghcr.io/openchack/xscan`, run with the `mcp` argument, so the notes in [In a container](#in-a-container) apply.

A new version is listed with each release. To see the current entry:

```sh
curl -s "https://registry.modelcontextprotocol.io/v0/servers?search=io.github.openchack/xscan"
```

## In a container

If you use the container image instead of a local binary, have the assistant run it with standard input attached:

```json
{
  "mcpServers": {
    "xscan": {
      "command": "docker",
      "args": ["run", "-i", "--rm", "ghcr.io/openchack/xscan:<version>", "mcp"]
    }
  }
}
```

The container can't see your kubeconfig, so `scan_cluster` won't work there unless you mount it. The other three tools work as normal.
