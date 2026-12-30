package feature

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"gopkg.in/yaml.v3"
)

func TestNodeRoot(t *testing.T) {
	mapping := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	null := func() *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"} }
	tests := []struct {
		name        string
		node        *yaml.Node
		wantOutcome fileOutcome
		wantRoot    *yaml.Node
	}{
		{name: "nil is absent", node: nil, wantOutcome: outcomeAbsent},
		{name: "zero node is blank", node: &yaml.Node{}, wantOutcome: outcomeBlank},
		{name: "document wrapping null is blank", node: &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{null()}}, wantOutcome: outcomeBlank},
		{name: "document without content is blank", node: &yaml.Node{Kind: yaml.DocumentNode}, wantOutcome: outcomeBlank},
		{name: "document wrapping a mapping is loaded", node: &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{mapping}}, wantOutcome: outcomeLoaded, wantRoot: mapping},
		{name: "bare mapping is loaded", node: mapping, wantOutcome: outcomeLoaded, wantRoot: mapping},
		{name: "bare null scalar is blank", node: null(), wantOutcome: outcomeBlank},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, outcome := nodeRoot(tt.node)

			assert.Equal(t, tt.wantOutcome, outcome)
			assert.Same(t, tt.wantRoot, root)
		})
	}
}
