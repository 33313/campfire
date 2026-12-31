package api_test

import (
	"os"
	"strings"
	"testing"

	"github.com/33313/campfire/internal/api"
	"github.com/33313/campfire/internal/mcp"
	"github.com/33313/campfire/internal/require"
	"gopkg.in/yaml.v3"
)

func TestOpenAPIMatchesHTTPAndMCP(t *testing.T) {
	raw, err := os.ReadFile("openapi.yaml")
	require.NoError(t, err)
	var doc struct {
		Paths map[string]map[string]yaml.Node
	}
	require.NoError(t, yaml.Unmarshal(raw, &doc))

	routes := map[string]bool{}
	for _, pattern := range api.New(nil, nil).Patterns() {
		routes[pattern] = true
	}
	tools := map[string]bool{}
	for _, id := range mcp.New(nil, "test").Operations() {
		if tools[id] {
			t.Errorf("two tools claim operation %s", id)
		}
		tools[id] = true
	}

	seen := map[string]string{}
	for path, entry := range doc.Paths {
		for method, node := range entry {
			switch method {
			case "get", "put", "post", "delete", "patch", "head", "options", "trace":
			default:
				continue
			}
			pattern := strings.ToUpper(method) + " " + path
			if !routes[pattern] {
				t.Errorf("%s is documented but no route serves it", pattern)
			}
			delete(routes, pattern)

			var op struct {
				ID    string `yaml:"operationId"`
				Agent *bool  `yaml:"x-agent"`
			}
			if err := node.Decode(&op); err != nil {
				t.Errorf("%s: %v", pattern, err)
				continue
			}
			if op.ID == "" {
				t.Errorf("%s has no operationId", pattern)
				continue
			}
			if prev := seen[op.ID]; prev != "" {
				t.Errorf("%s and %s share operationId %s", prev, pattern, op.ID)
			}
			seen[op.ID] = pattern
			if op.Agent == nil {
				t.Errorf("%s has no x-agent declaration", op.ID)
			} else if *op.Agent != tools[op.ID] {
				t.Errorf("%s declares x-agent: %t but MCP exposure is %t", op.ID, *op.Agent, tools[op.ID])
			}
			delete(tools, op.ID)
		}
	}
	for pattern := range routes {
		t.Errorf("%s is served but missing from openapi.yaml", pattern)
	}
	for id := range tools {
		t.Errorf("MCP operation %s is missing from openapi.yaml", id)
	}
}
