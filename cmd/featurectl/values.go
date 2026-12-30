package main

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/edge"
)

const (
	managerKey     = "manager"
	configFilesKey = "configFiles"
	legacyKey      = "featureFlags"
	yamlExt        = ".yaml"

	nullTag  = "!!null"
	mergeTag = "!!merge"

	// maxNodes and maxDepth bound the work of resolving aliases and merge keys, which can multiply a small file.
	maxNodes = 100_000
	maxDepth = 256
)

var (
	errTooManyNodes = fmt.Errorf("aliases and merge keys expand to more than %d nodes", maxNodes)
	errTooDeep      = fmt.Errorf("aliases and merge keys nest deeper than %d levels", maxDepth)
)

// budget counts the work of one values file: every node, entry and merge source visited, and the current nesting.
type budget struct{ nodes, depth int }

func (b *budget) spend(n int) error {
	b.nodes += n
	if b.nodes > maxNodes {
		return errTooManyNodes
	}
	return nil
}

// enter descends one level; the caller must call the returned leave, also when err is set.
func (b *budget) enter() (leave func(), err error) {
	b.depth++
	leave = func() { b.depth-- }
	if b.depth > maxDepth {
		return leave, errTooDeep
	}
	return leave, nil
}

func valuesInput(path string) (feature.ReportInput, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return feature.ReportInput{}, fmt.Errorf("reading values file: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return feature.ReportInput{}, fmt.Errorf("%s: %w", path, err)
	}
	files, err := configFileNodes(&doc)
	if err != nil {
		return feature.ReportInput{}, fmt.Errorf("%s: %w", path, err)
	}
	return feature.ReportInput{Files: files, EdgeEnabled: edge.FeaturesEnabled()}, nil
}

func configFileNodes(doc *yaml.Node) (map[string]*yaml.Node, error) {
	files := map[string]*yaml.Node{}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		return files, nil
	}
	b := &budget{}
	configFiles, err := descend(doc.Content[0], b, managerKey, configFilesKey)
	if err != nil {
		return nil, err
	}
	if configFiles == nil {
		return files, nil
	}
	entries, err := mapEntries(configFiles, map[*yaml.Node]bool{configFiles: true}, b)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.key.Value == legacyKey {
			continue
		}
		value, err := expand(e.value, map[*yaml.Node]bool{}, b)
		if err != nil {
			return nil, fmt.Errorf("manager.configFiles.%s: %w", e.key.Value, err)
		}
		files[e.key.Value+yamlExt] = value
	}
	return files, nil
}

type entry struct{ key, value *yaml.Node }

func resolveAlias(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == nullTag
}

// mapEntries returns the effective entries of a mapping: its own, then those merged in by "<<", explicit keys first.
// The caller marks m in active; merge sources are marked while they are read.
func mapEntries(m *yaml.Node, active map[*yaml.Node]bool, b *budget) ([]entry, error) {
	leave, err := b.enter()
	defer leave()
	if err != nil {
		return nil, err
	}
	if err := b.spend(1 + len(m.Content)/2); err != nil {
		return nil, err
	}
	var own, merged []entry
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, value := m.Content[i], m.Content[i+1]
		if key.Tag != mergeTag {
			own = append(own, entry{key, value})
			continue
		}
		sources, err := mergeSources(value)
		if err != nil {
			return nil, err
		}
		for _, source := range sources {
			if active[source] {
				return nil, errors.New("merge key refers to its own mapping")
			}
			active[source] = true
			es, err := mapEntries(source, active, b)
			delete(active, source)
			if err != nil {
				return nil, err
			}
			if err := b.spend(len(es)); err != nil {
				return nil, err
			}
			merged = append(merged, es...)
		}
	}
	return mergeEntries(own, merged), nil
}

func mergeSources(value *yaml.Node) ([]*yaml.Node, error) {
	value = resolveAlias(value)
	items := []*yaml.Node{value}
	if value.Kind == yaml.SequenceNode {
		items = nil
		for _, item := range value.Content {
			items = append(items, resolveAlias(item))
		}
	}
	for _, item := range items {
		if item.Kind != yaml.MappingNode {
			return nil, errors.New("merge key value is not a map or a list of maps")
		}
	}
	return items, nil
}

// mergeEntries keeps the last of the own duplicates, then the first merged entry of each key that is not own.
func mergeEntries(own, merged []entry) []entry {
	last := map[string]int{}
	for i, e := range own {
		last[e.key.Value] = i
	}
	var out []entry
	seen := map[string]bool{}
	for i, e := range own {
		if last[e.key.Value] == i {
			out = append(out, e)
			seen[e.key.Value] = true
		}
	}
	for _, e := range merged {
		if !seen[e.key.Value] {
			out = append(out, e)
			seen[e.key.Value] = true
		}
	}
	return out
}

// expand deep-copies a node with aliases and merge keys resolved, as Helm renders them.
// Comments on alias nodes and on merge keys are dropped.
func expand(n *yaml.Node, active map[*yaml.Node]bool, b *budget) (*yaml.Node, error) {
	n = resolveAlias(n)
	if active[n] {
		return nil, errors.New("alias refers to its own anchor")
	}
	leave, err := b.enter()
	defer leave()
	if err != nil {
		return nil, err
	}
	if err := b.spend(1); err != nil {
		return nil, err
	}
	active[n] = true
	defer delete(active, n)

	out := *n
	out.Anchor, out.Alias, out.Content = "", nil, nil
	children := n.Content
	if n.Kind == yaml.MappingNode {
		entries, err := mapEntries(n, active, b)
		if err != nil {
			return nil, err
		}
		children = nil
		for _, e := range entries {
			children = append(children, e.key, e.value)
		}
	}
	for _, child := range children {
		c, err := expand(child, active, b)
		if err != nil {
			return nil, err
		}
		out.Content = append(out.Content, c)
	}
	return &out, nil
}

// descend follows the keys from a mapping node; nil without error means a key is missing or null.
func descend(node *yaml.Node, b *budget, keys ...string) (*yaml.Node, error) {
	walked := "document"
	node = resolveAlias(node)
	for _, key := range keys {
		if isNull(node) {
			return nil, nil
		}
		if node.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s is not a map", walked)
		}
		walked += "." + key
		entries, err := mapEntries(node, map[*yaml.Node]bool{node: true}, b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", walked, err)
		}
		next := slices.IndexFunc(entries, func(e entry) bool { return e.key.Value == key })
		if next < 0 {
			return nil, nil
		}
		node = resolveAlias(entries[next].value)
	}
	switch {
	case isNull(node):
		return nil, nil
	case node.Kind != yaml.MappingNode:
		return nil, fmt.Errorf("%s is not a map", walked)
	}
	return node, nil
}
