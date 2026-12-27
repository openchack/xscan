package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

const publicBucketYAML = `apiVersion: s3.aws.upbound.io/v1beta1
kind: Bucket
metadata:
  name: assets
spec:
  forProvider:
    acl: public-read
`

// connectMCP starts the xscan MCP server on an in-memory transport and
// returns a connected client session.
func connectMCP(t *testing.T) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	rules, err := engine.LoadRules(xscan.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	server := newMCPServer(rules, nil)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// callTool calls name with args and decodes its structured result into out
// (if non-nil). It returns the raw result so callers can check IsError.
func callTool(t *testing.T, session *mcp.ClientSession, name string, args map[string]any, out any) *mcp.CallToolResult {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: protocol error: %v", name, err)
	}
	if out != nil && !res.IsError {
		data, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s: decoding structured content: %v\n%s", name, err, data)
		}
	}
	return res
}

func resultText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestMCPListsReadOnlyTools(t *testing.T) {
	session := connectMCP(t)
	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*mcp.Tool{}
	for _, tool := range res.Tools {
		got[tool.Name] = tool
	}
	for _, name := range []string{"scan_manifests", "scan_cluster", "list_rules", "explain_rule"} {
		tool, ok := got[name]
		if !ok {
			t.Errorf("tool %q not listed", name)
			continue
		}
		if tool.Description == "" {
			t.Errorf("tool %q has no description", name)
		}
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("tool %q isn't marked read-only", name)
		}
	}
	if len(got) != 4 {
		t.Errorf("expected exactly 4 tools, got %d", len(got))
	}
}

func TestMCPScanManifestsReportsFindingsWithResource(t *testing.T) {
	session := connectMCP(t)
	var out scanOutput
	res := callTool(t, session, "scan_manifests", map[string]any{"yaml": publicBucketYAML}, &out)
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", resultText(res))
	}
	if out.ResourcesScanned != 1 {
		t.Errorf("resourcesScanned = %d, want 1", out.ResourcesScanned)
	}
	var found *finding
	for i := range out.Findings {
		if out.Findings[i].RuleID == "aws/s3/Bucket/no-public-acl" {
			found = &out.Findings[i]
		}
	}
	if found == nil {
		t.Fatalf("no aws/s3/Bucket/no-public-acl finding: %+v", out.Findings)
	}
	if found.Resource.Kind != "Bucket" || found.Resource.Name != "assets" || found.Resource.APIVersion != "s3.aws.upbound.io/v1beta1" {
		t.Errorf("finding resource = %+v, want Bucket assets", found.Resource)
	}
	if found.Severity != "high" || !strings.Contains(found.Message, "public access") {
		t.Errorf("finding = %+v", found)
	}
	if len(found.Links) == 0 {
		t.Error("finding has no remediation links")
	}
	if out.Score >= 100 {
		t.Errorf("score = %d, want below 100", out.Score)
	}
}

func TestMCPScanManifestsCleanInput(t *testing.T) {
	session := connectMCP(t)
	var out scanOutput
	res := callTool(t, session, "scan_manifests", map[string]any{"yaml": strings.Replace(publicBucketYAML, "public-read", "private", 1)}, &out)
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", resultText(res))
	}
	if len(out.Findings) != 0 || out.Score != 100 {
		t.Errorf("clean bucket: findings=%+v score=%d", out.Findings, out.Score)
	}
	if out.Findings == nil {
		t.Error("findings should be an empty array, not null")
	}
}

func TestMCPScanManifestsRejectsBadInput(t *testing.T) {
	session := connectMCP(t)
	for name, yaml := range map[string]string{
		"invalid YAML": "kind: [unclosed",
		// Nothing to scan must not read as a clean result.
		"no resources": "# just a comment\n",
	} {
		t.Run(name, func(t *testing.T) {
			res := callTool(t, session, "scan_manifests", map[string]any{"yaml": yaml}, nil)
			if !res.IsError {
				t.Errorf("expected a tool error, got: %s", resultText(res))
			}
		})
	}
}

func TestMCPListRulesFilters(t *testing.T) {
	session := connectMCP(t)

	var all listRulesOutput
	callTool(t, session, "list_rules", map[string]any{}, &all)
	if all.Count == 0 || all.Count != len(all.Rules) {
		t.Fatalf("count = %d, rules = %d", all.Count, len(all.Rules))
	}

	var aws listRulesOutput
	callTool(t, session, "list_rules", map[string]any{"provider": "aws"}, &aws)
	if aws.Count == 0 || aws.Count >= all.Count {
		t.Errorf("aws filter returned %d of %d", aws.Count, all.Count)
	}
	for _, r := range aws.Rules {
		if !strings.HasPrefix(r.ID, "aws/") {
			t.Errorf("provider=aws returned %s", r.ID)
		}
	}

	var pods listRulesOutput
	callTool(t, session, "list_rules", map[string]any{"kind": "pod"}, &pods)
	if pods.Count == 0 {
		t.Fatal("kind=pod (case-insensitive) returned nothing")
	}
	for _, r := range pods.Rules {
		matched := false
		for _, target := range r.Targets {
			if target.Kind == "Pod" {
				matched = true
			}
		}
		if !matched {
			t.Errorf("kind=pod returned %s targeting %+v", r.ID, r.Targets)
		}
	}
}

func TestMCPExplainRule(t *testing.T) {
	session := connectMCP(t)

	var out explainRuleOutput
	res := callTool(t, session, "explain_rule", map[string]any{"id": "aws/s3/Bucket/no-public-acl"}, &out)
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", resultText(res))
	}
	if out.Title == "" || out.Description == "" || out.Check.Path != "spec.forProvider.acl" || len(out.Remediation.Links) == 0 {
		t.Errorf("incomplete explanation: %+v", out)
	}
	if out.DocsURL != "https://xscan.openchack.com/reference/rules/aws/s3/bucket/no-public-acl/" {
		t.Errorf("docsUrl = %q", out.DocsURL)
	}
	if !strings.HasSuffix(out.SourceURL, "/rules/aws/s3/Bucket/no-public-acl.yaml") {
		t.Errorf("sourceUrl = %q", out.SourceURL)
	}

	res = callTool(t, session, "explain_rule", map[string]any{"id": "aws/nope"}, nil)
	if !res.IsError || !strings.Contains(resultText(res), "list_rules") {
		t.Errorf("unknown rule should be a tool error pointing at list_rules, got: %s", resultText(res))
	}
}

func TestMCPScanCluster(t *testing.T) {
	cluster := &fakeCluster{
		scopes:    map[schema.GroupVersionKind]meta.RESTScope{},
		listKinds: map[schema.GroupVersionResource]string{},
	}
	if err := cluster.hasObjects(&godog.DocString{Content: publicBucketYAML}); err != nil {
		t.Fatal(err)
	}
	previous := newClusterClient
	newClusterClient = cluster.newClient
	t.Cleanup(func() { newClusterClient = previous })

	session := connectMCP(t)
	var out scanOutput
	res := callTool(t, session, "scan_cluster", map[string]any{"context": "staging"}, &out)
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", resultText(res))
	}
	if cluster.usedContext != "staging" {
		t.Errorf("kube context = %q, want staging", cluster.usedContext)
	}
	if out.ResourcesScanned != 1 || len(out.Findings) == 0 || out.Findings[0].Resource.Name != "assets" {
		t.Errorf("cluster scan = %+v", out)
	}
}

// TestMCPSubcommandServesStdio drives `xscan mcp` through run(), the way an
// MCP client launches it: JSON-RPC lines on stdin, responses on stdout.
// Like a real client it keeps stdin open until it has its answer, then
// disconnects, which must end the server cleanly (exit 0).
func TestMCPSubcommandServesStdio(t *testing.T) {
	stdinReader, stdinWriter := io.Pipe()
	stdoutReader, stdoutWriter := io.Pipe()
	var stderr bytes.Buffer
	exit := make(chan int, 1)
	go func() {
		exit <- run([]string{"mcp"}, stdinReader, stdoutWriter, &stderr)
		_ = stdoutWriter.Close()
	}()

	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"v0"}}}` + "\n"
	if _, err := io.WriteString(stdinWriter, initialize); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(stdoutReader).ReadString('\n')
	if err != nil {
		t.Fatalf("reading initialize response: %v (stderr: %s)", err, stderr.String())
	}
	if !strings.Contains(line, `"name":"xscan"`) || !strings.Contains(line, `"id":1`) {
		t.Errorf("initialize response doesn't identify xscan: %s", line)
	}

	_ = stdinWriter.Close() // the client disconnects
	go func() { _, _ = io.Copy(io.Discard, stdoutReader) }()
	select {
	case code := <-exit:
		if code != 0 {
			t.Errorf("exit code %d after the client disconnected, stderr: %s", code, stderr.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server didn't exit after the client disconnected")
	}
}

// The MCP Registry only accepts the image if its
// io.modelcontextprotocol.server.name label matches server.json's name, and
// it checks at release time, so catch a mismatch here instead.
func TestMCPRegistryNameMatchesImageLabel(t *testing.T) {
	data, err := os.ReadFile("../../server.json")
	if err != nil {
		t.Fatal(err)
	}
	var server struct {
		Name     string `json:"name"`
		Packages []struct {
			PackageArguments []struct {
				Value string `json:"value"`
			} `json:"packageArguments"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(data, &server); err != nil {
		t.Fatal(err)
	}
	dockerfile, err := os.ReadFile("../../build/xscan/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	label := `LABEL io.modelcontextprotocol.server.name="` + server.Name + `"`
	if !strings.Contains(string(dockerfile), label) {
		t.Errorf("build/xscan/Dockerfile lacks %s", label)
	}
	if len(server.Packages) != 1 || len(server.Packages[0].PackageArguments) != 1 || server.Packages[0].PackageArguments[0].Value != "mcp" {
		t.Errorf("server.json's package must run the image with the single argument \"mcp\": %s", data)
	}
}
