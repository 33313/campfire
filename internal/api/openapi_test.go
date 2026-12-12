package api

import (
	"os"
	"sort"
	"strings"
	"testing"
)

func TestEveryRouteHasAnOperationAndViceVersa(t *testing.T) {
	doc, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	documented := parseOperations(t, string(doc))

	s := New(nil, nil)
	routed := map[string]bool{}
	for _, p := range s.Patterns() {
		routed[p] = true
	}

	for op := range documented {
		if !routed[op] {
			t.Errorf("api/openapi.yaml describes %s, which no route serves", op)
		}
	}
	for op := range routed {
		if !documented[op] {
			t.Errorf("%s is served but not described in api/openapi.yaml", op)
		}
	}
	if t.Failed() {
		var have []string
		for op := range routed {
			have = append(have, op)
		}
		sort.Strings(have)
		t.Logf("routes: %s", strings.Join(have, "\n        "))
	}
}

func TestEveryOperationDeclaresAgentExposure(t *testing.T) {
	doc, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var operation string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(doc), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "operationId:") {
			operation = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "operationId:"))
			if seen[operation] {
				t.Errorf("operationId %q appears twice", operation)
			}
			seen[operation] = true
		}
		if strings.HasPrefix(strings.TrimSpace(line), "x-agent:") && operation != "" {
			delete(seen, operation)
			seen["ok:"+operation] = true
			operation = ""
		}
	}
	for k := range seen {
		if !strings.HasPrefix(k, "ok:") {
			t.Errorf("operation %q does not declare x-agent", k)
		}
	}
}

func parseOperations(t *testing.T, doc string) map[string]bool {
	t.Helper()
	methods := map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true}
	out := map[string]bool{}
	inPaths := false
	path := ""
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "paths:") {
			inPaths = true
			continue
		}
		if inPaths && len(line) > 0 && line[0] != ' ' && line[0] != '#' {
			break
		}
		if !inPaths {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		switch indent(line) {
		case 2:
			path = strings.TrimSuffix(trimmed, ":")
		case 4:
			verb := strings.TrimSuffix(trimmed, ":")
			if methods[verb] && path != "" {
				out[strings.ToUpper(verb)+" "+path] = true
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("no operations were parsed out of api/openapi.yaml")
	}
	return out
}

func indent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}
