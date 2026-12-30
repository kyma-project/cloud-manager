package feature

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const (
	setConstants = "the FeatureName constants"
	setRegistry  = "the feature registry"
	setGateList  = "the behavior-gate list"
	setSingleton = "the behavior-gate singletons"
)

type namedKeys struct {
	name string
	keys []string
}

// keyDiff lists the keys that are in a and not in b, then those in b and not in a, naming the sets.
func keyDiff(a, b namedKeys) []string {
	var failures []string
	for _, pair := range [][2]namedKeys{{a, b}, {b, a}} {
		for _, key := range pair[0].keys {
			if !slices.Contains(pair[1].keys, key) {
				failures = append(failures, strconv.Quote(key)+" is in "+pair[0].name+" but not in "+pair[1].name)
			}
		}
	}
	return failures
}

func bijectionFailures(constants, registryKeys, gateList, singletons []string) []string {
	reserved := []string{types.FeatureModule, types.FeaturePrerequisite, types.FeatureUnknown}
	configurable := slices.DeleteFunc(slices.Clone(constants), func(k string) bool { return slices.Contains(reserved, k) })
	return append(
		keyDiff(namedKeys{setConstants, configurable}, namedKeys{setRegistry, registryKeys}),
		keyDiff(namedKeys{setGateList, gateList}, namedKeys{setSingleton, singletons})...,
	)
}

func parseNonTestFiles(t *testing.T, dir string) []*ast.File {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var files []*ast.File
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), dir+"/"+entry.Name(), nil, 0)
		require.NoError(t, err)
		files = append(files, file)
	}
	return files
}

func stringConstants(files []*ast.File) map[string]string {
	values := map[string]string{}
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					if lit, isLit := vs.Values[i].(*ast.BasicLit); isLit && lit.Kind == token.STRING {
						value, err := strconv.Unquote(lit.Value)
						if err == nil {
							values[name.Name] = value
						}
					}
				}
			}
		}
	}
	return values
}

// gateKey returns the key a gate declaration was given: the first argument of newGate or newProviderGate,
// or the key field of a behaviorGate literal.
func gateKey(expr ast.Expr, consts map[string]string) (string, bool) {
	var keyExpr ast.Expr
	switch x := expr.(type) {
	case *ast.CallExpr:
		fn, ok := x.Fun.(*ast.Ident)
		if !ok || (fn.Name != "newGate" && fn.Name != "newProviderGate") || len(x.Args) == 0 {
			return "", false
		}
		keyExpr = x.Args[0]
	case *ast.UnaryExpr:
		lit, ok := x.X.(*ast.CompositeLit)
		if !ok {
			return "", false
		}
		if ident, isIdent := lit.Type.(*ast.Ident); !isIdent || ident.Name != "behaviorGate" {
			return "", false
		}
		for _, elt := range lit.Elts {
			kv, isKv := elt.(*ast.KeyValueExpr)
			if !isKv {
				continue
			}
			if ident, isIdent := kv.Key.(*ast.Ident); isIdent && ident.Name == "key" {
				keyExpr = kv.Value
			}
		}
	}
	switch k := keyExpr.(type) {
	case *ast.Ident:
		v, ok := consts[k.Name]
		return v, ok
	case *ast.BasicLit:
		v, err := strconv.Unquote(k.Value)
		return v, err == nil
	}
	return "", false
}

func exportedGateKeys(t *testing.T, dir string) []string {
	t.Helper()
	files := parseNonTestFiles(t, dir)
	consts := stringConstants(files)
	var keys []string
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if !name.IsExported() || i >= len(vs.Values) {
						continue
					}
					if key, isGate := gateKey(vs.Values[i], consts); isGate {
						keys = append(keys, key)
					}
				}
			}
		}
	}
	sort.Strings(keys)
	return keys
}

func featureNameConstants(t *testing.T) []string {
	t.Helper()
	files := parseNonTestFiles(t, "types")
	var names []string
	for name, value := range stringConstants(files) {
		if strings.HasPrefix(name, "Feature") {
			names = append(names, value)
		}
	}
	sort.Strings(names)
	return names
}

func TestRegistryDrift(t *testing.T) {
	constants := []string{"module", "prerequisite", "unknown", "a", "b"}
	syntheticRegistry := []string{"a", "b"}
	gateList := []string{"g1", "g2"}
	singletons := []string{"g1", "g2"}

	t.Run("the real code passes", func(t *testing.T) {
		failures := bijectionFailures(featureNameConstants(t), registryKeys(), behaviorGateKeys, exportedGateKeys(t, "."))

		assert.Empty(t, failures)
	})

	t.Run("the scans of the real code find something", func(t *testing.T) {
		assert.NotEmpty(t, featureNameConstants(t))
		assert.NotEmpty(t, exportedGateKeys(t, "."))
	})

	t.Run("reserved constants need no registry entry", func(t *testing.T) {
		assert.Empty(t, bijectionFailures(constants, syntheticRegistry, gateList, singletons))
	})

	rows := []struct {
		title                string
		constants, registry  []string
		gateList, singletons []string
		naming               []string
	}{
		{"constants have an extra key", append(slices.Clone(constants), "x"), syntheticRegistry, gateList, singletons, []string{`"x"`, setRegistry}},
		{"registry has an extra key", constants, append(slices.Clone(syntheticRegistry), "x"), gateList, singletons, []string{`"x"`, setConstants}},
		{"gate list has an extra key", constants, syntheticRegistry, append(slices.Clone(gateList), "x"), singletons, []string{`"x"`, setSingleton}},
		{"singleton missing from the gate list", constants, syntheticRegistry, gateList, append(slices.Clone(singletons), "X"), []string{`"X"`, setGateList}},
	}
	for _, row := range rows {
		t.Run(row.title, func(t *testing.T) {
			failures := bijectionFailures(row.constants, row.registry, row.gateList, row.singletons)

			require.Len(t, failures, 1)
			for _, name := range row.naming {
				assert.Contains(t, failures[0], name)
			}
		})
	}
}

func TestRegistryEntriesNameTheirKey(t *testing.T) {
	require.NotEmpty(t, registry)
	for key, entry := range registry {
		assert.Equal(t, key, entry.FeatureName())
	}
}

type describedKey struct {
	key, title, description string
}

func missingMetadata(entries []describedKey) []string {
	var failures []string
	for _, entry := range entries {
		if strings.TrimSpace(entry.title) == "" {
			failures = append(failures, strconv.Quote(entry.key)+" has no title")
		}
		if strings.TrimSpace(entry.description) == "" {
			failures = append(failures, strconv.Quote(entry.key)+" has no description")
		}
	}
	return failures
}

func registeredMetadata() []describedKey {
	var entries []describedKey
	for key, toggle := range registry {
		entries = append(entries, describedKey{key, toggle.title, toggle.description})
	}
	for _, gate := range behaviorGates {
		entries = append(entries, describedKey{gate.key, gate.title, gate.description})
	}
	return entries
}

func TestRegisteredKeysHaveTitleAndDescription(t *testing.T) {
	t.Run("the real registry passes", func(t *testing.T) {
		seen := map[string]struct{}{}
		for _, entry := range registeredMetadata() {
			_, duplicate := seen[entry.key]
			assert.False(t, duplicate, "key %s is registered twice", entry.key)
			seen[entry.key] = struct{}{}
		}
		assert.Empty(t, missingMetadata(registeredMetadata()))
	})

	t.Run("an empty or blank title or description fails", func(t *testing.T) {
		failures := missingMetadata([]describedKey{
			{"ok", "Title", "Description"},
			{"noTitle", "", "Description"},
			{"blankDescription", "Title", "  "},
		})

		assert.Equal(t, []string{`"noTitle" has no title`, `"blankDescription" has no description`}, failures)
	})
}

func TestGateKeyScan(t *testing.T) {
	src := `package p
const flag = "k1"
var A = newGate(flag, "title", "description")
var B = newProviderGate("k2", "title", "description", p)
var C = &behaviorGate{key: flag, title: "title", description: "description", evaluate: f}
var d = newGate("k3", "title", "description")
var E = somethingElse(flag)
var F = &other{key: flag}
`
	file, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	require.NoError(t, err)
	consts := stringConstants([]*ast.File{file})

	type scanned struct {
		key string
		ok  bool
	}
	var got []scanned
	for _, decl := range file.Decls[1:] {
		gen, isGen := decl.(*ast.GenDecl)
		require.True(t, isGen)
		vs, isValue := gen.Specs[0].(*ast.ValueSpec)
		require.True(t, isValue)
		key, ok := gateKey(vs.Values[0], consts)
		got = append(got, scanned{key, ok})
	}

	assert.Equal(t, []scanned{{"k1", true}, {"k2", true}, {"k1", true}, {"k3", true}, {"", false}, {"", false}}, got)
}
