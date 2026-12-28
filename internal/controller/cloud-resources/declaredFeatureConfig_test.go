package cloudresources

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/registry"
)

const (
	embeddedEnabledPath = "../../../pkg/feature/features_enabled.yaml"
	edgeEnabledPath     = "../../../pkg/feature/edge/features_enabled.yaml"
)

// declaredFeatures returns feature to providers for the builders the production setup functions register WithFeature.
func declaredFeatures(t *testing.T) map[string][]string {
	t.Helper()
	reg := registry.New(commonscheme.SkrScheme)
	require.NoError(t, SetupAzureRwxPvReconciler(reg, nil))

	declared := map[string][]string{}
	for _, b := range reg.Builders() {
		if name, providers := b.DeclaredFeature(); name != "" {
			declared[name] = providers
		}
	}
	return declared
}

func readEnabled(t *testing.T, path string) map[string][]string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	var enabled map[string][]string
	require.NoError(t, yaml.Unmarshal(content, &enabled))
	return enabled
}

func outsideDeclaration(enabled, declared map[string][]string) []string {
	var failures []string
	for name, providers := range declared {
		for _, p := range enabled[name] {
			if !slices.Contains(providers, p) {
				failures = append(failures, fmt.Sprintf("%q is enabled for %q, outside its declaration %v", name, p, providers))
			}
		}
	}
	return failures
}

func missingDeclared(edge, declared map[string][]string) []string {
	var failures []string
	for name, providers := range declared {
		for _, p := range providers {
			if !slices.Contains(edge[name], p) {
				failures = append(failures, fmt.Sprintf("edge lacks %q for declared provider %q", name, p))
			}
		}
	}
	return failures
}

func TestDeclaredFeaturesInTheShippedConfigs(t *testing.T) {
	declared := declaredFeatures(t)
	require.NotEmpty(t, declared)
	embedded := readEnabled(t, embeddedEnabledPath)
	edge := readEnabled(t, edgeEnabledPath)

	assert.Empty(t, outsideDeclaration(embedded, declared), "embedded config")
	assert.Empty(t, outsideDeclaration(edge, declared), "edge config")
	assert.Empty(t, missingDeclared(edge, declared), "edge config")
}

func TestDeclaredFeatureConfigChecksFail(t *testing.T) {
	declared := map[string][]string{"azureRwxPv": {"azure"}}

	assert.Equal(t,
		[]string{`"azureRwxPv" is enabled for "aws", outside its declaration [azure]`},
		outsideDeclaration(map[string][]string{"azureRwxPv": {"azure", "aws"}}, declared))
	assert.Equal(t,
		[]string{`edge lacks "azureRwxPv" for declared provider "azure"`},
		missingDeclared(map[string][]string{"azureRwxPv": {"aws"}}, declared))
}
