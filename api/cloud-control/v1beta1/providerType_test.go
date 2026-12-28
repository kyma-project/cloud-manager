package v1beta1

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAllProviders(t *testing.T) {
	assert.Equal(t, []string{"aws", "azure", "gcp", "openstack", "alicloud"}, AllProviders())
	all := AllProviders()
	for i, p := range AllProviderTypes() {
		assert.Equal(t, string(p), all[i])
		parsed, err := ParseProviderType(string(p))
		require.NoError(t, err)
		assert.Equal(t, p, parsed)
	}
}

func TestAllProvidersReturnsCopy(t *testing.T) {
	first := AllProviders()
	first[0] = "tampered"

	assert.NotContains(t, AllProviders(), "tampered")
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

// providerTypeConstants returns the values of the constants of type ProviderType, declared either
// as `X ProviderType = "x"` or as `X = ProviderType("x")`.
func providerTypeConstants(files []*ast.File) []ProviderType {
	var values []ProviderType
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs := spec.(*ast.ValueSpec)
				for i := range vs.Names {
					if i < len(vs.Values) {
						if v, ok := providerTypeValue(vs.Type, vs.Values[i]); ok {
							values = append(values, v)
						}
					}
				}
			}
		}
	}
	return values
}

func providerTypeValue(declared ast.Expr, value ast.Expr) (ProviderType, bool) {
	if call, ok := value.(*ast.CallExpr); ok && len(call.Args) == 1 && isProviderTypeIdent(call.Fun) {
		return stringLiteral(call.Args[0])
	}
	if isProviderTypeIdent(declared) {
		return stringLiteral(value)
	}
	return "", false
}

func isProviderTypeIdent(expr ast.Expr) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == "ProviderType"
}

func stringLiteral(expr ast.Expr) (ProviderType, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	return ProviderType(value), err == nil
}

// providerDriftFailures lists the constants that AllProviderTypes lacks, the listed types that no constant declares,
// and the constants that parse does not accept.
func providerDriftFailures(constants, all []ProviderType, parse func(string) (ProviderType, error)) []string {
	var failures []string
	for _, c := range constants {
		if !slices.Contains(all, c) {
			failures = append(failures, fmt.Sprintf("%q is a ProviderType constant but not in AllProviderTypes", c))
		}
		if parsed, err := parse(string(c)); err != nil || parsed != c {
			failures = append(failures, fmt.Sprintf("ParseProviderType does not accept the constant %q", c))
		}
	}
	for _, a := range all {
		if !slices.Contains(constants, a) {
			failures = append(failures, fmt.Sprintf("%q is in AllProviderTypes but is not a ProviderType constant", a))
		}
	}
	return failures
}

func TestProviderTypeConstantsDrift(t *testing.T) {
	declared := providerTypeConstants(parseNonTestFiles(t, "."))
	acceptAll := func(s string) (ProviderType, error) { return ProviderType(s), nil }

	t.Run("the real code passes", func(t *testing.T) {
		assert.Empty(t, providerDriftFailures(declared, AllProviderTypes(), ParseProviderType))
	})

	t.Run("the scan of the real code finds the constants", func(t *testing.T) {
		assert.ElementsMatch(t, []ProviderType{ProviderGCP, ProviderAzure, ProviderAws, ProviderOpenStack, ProviderAlicloud}, declared)
	})

	t.Run("a constant missing from AllProviderTypes fails", func(t *testing.T) {
		withExtra := append(slices.Clone(declared), "newcloud")

		failures := providerDriftFailures(withExtra, AllProviderTypes(), acceptAll)

		require.Len(t, failures, 1)
		assert.Contains(t, failures[0], `"newcloud" is a ProviderType constant but not in AllProviderTypes`)
	})

	t.Run("a listed type with no constant fails", func(t *testing.T) {
		withExtra := append(AllProviderTypes(), "newcloud")

		failures := providerDriftFailures(declared, withExtra, acceptAll)

		require.Len(t, failures, 1)
		assert.Contains(t, failures[0], `"newcloud" is in AllProviderTypes but is not a ProviderType constant`)
	})

	t.Run("a constant the parser rejects fails", func(t *testing.T) {
		rejectGCP := func(s string) (ProviderType, error) {
			if s == string(ProviderGCP) {
				return "", fmt.Errorf("invalid provider: %s", s)
			}
			return ProviderType(s), nil
		}

		failures := providerDriftFailures(declared, AllProviderTypes(), rejectGCP)

		require.Len(t, failures, 1)
		assert.Contains(t, failures[0], `ParseProviderType does not accept the constant "gcp"`)
	})

	t.Run("the scan reads both declaration forms and ignores other types", func(t *testing.T) {
		src := `package p
const (
	A = ProviderType("a")
	B ProviderType = "b"
	C = "c"
	D = OtherType("d")
	E OtherType = "e"
)
`
		file, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
		require.NoError(t, err)

		assert.Equal(t, []ProviderType{"a", "b"}, providerTypeConstants([]*ast.File{file}))
	})
}
