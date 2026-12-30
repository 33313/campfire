package api

import (
	_ "embed"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

//go:embed openapi.yaml
var document []byte

var TokenPatterns = sync.OnceValue(func() map[string]bool {
	var doc struct {
		Paths map[string]map[string]yaml.Node
	}
	if err := yaml.Unmarshal(document, &doc); err != nil {
		panic(err)
	}
	patterns := map[string]bool{}
	for path, entry := range doc.Paths {
		for method, node := range entry {
			var op struct {
				Agent bool `yaml:"x-agent"`
			}
			if node.Kind == yaml.MappingNode && node.Decode(&op) == nil && op.Agent {
				patterns[strings.ToUpper(method)+" "+path] = true
			}
		}
	}
	return patterns
})
