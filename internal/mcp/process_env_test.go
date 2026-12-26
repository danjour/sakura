package mcp

import (
	"strings"
	"testing"
)

func TestMergeProcessEnvDropsInheritedSakuraKeyButKeepsExplicitEnv(t *testing.T) {
	t.Setenv("SAKURA_API_KEY", "sakura-sk-primary")
	t.Setenv("SAKURA_API_KEY", "sakura-sk-catalog")
	t.Setenv("SAKURA_MCP_TEST_KEEP", "kept")

	env := mergeProcessEnv(map[string]string{"SERVER_TOKEN": "configured"})

	got := map[string]string{}
	for _, kv := range env {
		key, value, _ := strings.Cut(kv, "=")
		got[key] = value
	}
	if _, ok := got["SAKURA_API_KEY"]; ok {
		t.Fatal("MCP server inherited SAKURA_API_KEY")
	}
	if _, ok := got["SAKURA_API_KEY"]; ok {
		t.Fatal("MCP server inherited SAKURA_API_KEY")
	}
	if got["SAKURA_MCP_TEST_KEEP"] != "kept" {
		t.Fatal("MCP server lost an unrelated inherited variable")
	}
	if got["SERVER_TOKEN"] != "configured" {
		t.Fatal("MCP server lost its configured env")
	}
}

func TestMergeProcessEnvHonoursExplicitSakuraKeyInServerConfig(t *testing.T) {
	t.Setenv("SAKURA_API_KEY", "sakura-sk-ambient")
	env := mergeProcessEnv(map[string]string{"SAKURA_API_KEY": "sakura-sk-explicit"})

	var values []string
	for _, kv := range env {
		if value, ok := strings.CutPrefix(kv, "SAKURA_API_KEY="); ok {
			values = append(values, value)
		}
	}
	if len(values) != 1 || values[0] != "sakura-sk-explicit" {
		t.Fatalf("SAKURA_API_KEY entries = %v, want only the explicitly configured one", values)
	}
}
