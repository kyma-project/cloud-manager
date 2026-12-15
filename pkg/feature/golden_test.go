package feature

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/runtime"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const edgeConfigPath = "edge/features_enabled.yaml"

// syntheticDeclared stands in for a feature without a CRD that a registration declares with WithFeature.
// The checks of the real declarations are in internal/controller/cloud-resources, where the real builders are reachable.
var syntheticDeclared = map[string][]string{
	types.FeatureAzureRwxPv: {string(cloudcontrolv1beta1.ProviderAzure)},
}

// goldenGA is the hand-written expected embedded GA config: the providers each key is on for.
// A key that is missing is on for no provider. Changing GA means editing this and features_enabled.yaml.
var goldenGA = map[string][]string{
	types.FeatureNfs:     {"aws", "gcp"},
	types.FeatureRedis:   {"aws", "azure", "gcp"},
	types.FeaturePeering: {"aws", "azure", "gcp"},
	exposeDataFlagName:   {"aws", "azure", "gcp", "openstack"},

	nukeBackupsAwsFlagName: {"aws"},
	nukeBackupsGcpFlagName: {"gcp"},
}

// gateSingletons are the exported behavior gates; ownProvider is set for those that supply their own.
var gateSingletons = []struct {
	key         string
	gate        types.Feature[bool]
	ownProvider string
}{
	{exposeDataFlagName, ExposeData, ""},
	{Nfs41GcpFlagName, Nfs41Gcp, ""},
	{vpcPeeringSyncFlagName, VpcPeeringSync, ""},
	{nukeBackupsAwsFlagName, FFNukeBackupsAws, "aws"},
	{nukeBackupsAzureFlagName, FFNukeBackupsAzure, "azure"},
	{nukeBackupsGcpFlagName, FFNukeBackupsGcp, "gcp"},
	{runtimeSecurityAwsFlagName, RuntimeSecurityAws, "aws"},
	{runtimeSecurityAzureFlagName, RuntimeSecurityAzure, "azure"},
	{runtimeSecurityGcpFlagName, RuntimeSecurityGcp, "gcp"},
}

type goldenCell struct{ key, provider string }

// goldenMismatches lists each cell whose actual value differs from the table.
func goldenMismatches(expectedOn map[string][]string, cells []goldenCell, actual func(goldenCell) bool) []string {
	var mismatches []string
	for _, cell := range cells {
		expected := slices.Contains(expectedOn[cell.key], cell.provider)
		if got := actual(cell); got != expected {
			mismatches = append(mismatches, fmt.Sprintf("%s/%s: expected %t, actual %t", cell.key, cell.provider, expected, got))
		}
	}
	return mismatches
}

func goldenFailure(mismatches []string) string {
	if len(mismatches) == 0 {
		return ""
	}
	return strings.Join(mismatches, "\n") + "\nGA changed: edit the embedded features_enabled.yaml and the golden table together, see " + GuardDocPath
}

func plainRuntimeCtx(provider string) context.Context {
	return ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider(provider) })
}

func goldenCells() []goldenCell {
	var cells []goldenCell
	for _, key := range registryKeys() {
		for _, provider := range cloudcontrolv1beta1.AllProviders() {
			cells = append(cells, goldenCell{key, provider})
		}
	}
	for _, g := range gateSingletons {
		for _, provider := range cloudcontrolv1beta1.AllProviders() {
			if g.ownProvider == "" || g.ownProvider == provider {
				cells = append(cells, goldenCell{g.key, provider})
			}
		}
	}
	return cells
}

func singletonValue(cell goldenCell) bool {
	ctx := plainRuntimeCtx(cell.provider)
	if registryToggle, ok := registry[cell.key]; ok {
		return registryToggle.Value(ctx)
	}
	for _, g := range gateSingletons {
		if g.key == cell.key {
			return g.gate.Value(ctx)
		}
	}
	panic("no singleton for " + cell.key)
}

func TestEmbeddedGAMatchesTheGoldenTable(t *testing.T) {
	require.Nil(t, firstEngineSet.Load(), "the package must not have been initialized")

	t.Run("every gate singleton is in the behavior-gate list", func(t *testing.T) {
		var keys []string
		for _, g := range gateSingletons {
			keys = append(keys, g.key)
		}
		assert.ElementsMatch(t, behaviorGateKeys, keys)
	})

	t.Run("the golden table names known keys only", func(t *testing.T) {
		known := append(registryKeys(), behaviorGateKeys...)
		for key := range goldenGA {
			assert.Contains(t, known, key)
		}
	})

	t.Run("the exported singletons agree with the golden table", func(t *testing.T) {
		assert.Empty(t, goldenFailure(goldenMismatches(goldenGA, goldenCells(), singletonValue)))
	})
}

func TestGoldenMismatchReport(t *testing.T) {
	cells := []goldenCell{{"nfs", "aws"}, {"nfs", "azure"}, {"redis", "gcp"}}
	expected := map[string][]string{"nfs": {"aws"}, "redis": {"gcp"}}
	actualOn := func(c goldenCell) bool { return c == goldenCell{"nfs", "azure"} || c == goldenCell{"nfs", "aws"} }

	mismatches := goldenMismatches(expected, cells, actualOn)

	assert.Equal(t, []string{"nfs/azure: expected false, actual true", "redis/gcp: expected true, actual false"}, mismatches)
	failure := goldenFailure(mismatches)
	assert.Contains(t, failure, "nfs/azure: expected false, actual true")
	assert.Contains(t, failure, "redis/gcp: expected true, actual false")
	assert.Contains(t, failure, GuardDocPath)
	assert.Empty(t, goldenFailure(nil))
}

func parseEnabled(t *testing.T, content []byte) map[string][]string {
	t.Helper()
	var enabled map[string][]string
	require.NoError(t, yaml.Unmarshal(content, &enabled))
	return enabled
}

func readEdge(t *testing.T) map[string][]string {
	t.Helper()
	content, err := os.ReadFile(edgeConfigPath)
	require.NoError(t, err)
	return parseEnabled(t, content)
}

// crdProviders returns, for each feature with CRDs in the scheme, the providers of those CRDs.
func crdProviders(t *testing.T, scheme *runtime.Scheme) map[string][]string {
	t.Helper()
	result := map[string][]string{}
	for gvk := range scheme.AllKnownTypes() {
		if gvk.Group != cloudresourcesv1beta1.GroupVersion.Group || guardSkipKinds.MatchString(gvk.Kind) {
			continue
		}
		obj, err := scheme.New(gvk)
		require.NoError(t, err)
		fa, isFeatureAware := obj.(types.FeatureAwareObject)
		pa, isProviderAware := obj.(types.ProviderAwareObject)
		if !isFeatureAware || !isProviderAware {
			continue
		}
		name := fa.SpecificToFeature()
		if name == types.FeatureModule || name == types.FeaturePrerequisite {
			continue
		}
		result[name] = unionInProviderOrder(result[name], ProvidersOrAll(pa.SpecificToProviders()))
	}
	return result
}

func unionInProviderOrder(a, b []string) []string {
	var union []string
	for _, p := range cloudcontrolv1beta1.AllProviders() {
		if slices.Contains(a, p) || slices.Contains(b, p) {
			union = append(union, p)
		}
	}
	return union
}

func realCrdProviders(t *testing.T) map[string][]string {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, cloudresourcesv1beta1.AddToScheme(scheme))
	return crdProviders(t, scheme)
}

// providerValidityFailures names each listed provider of a feature that no CRD (or declaration) of that feature supports.
// Behavior gates and unknown keys are not checked.
func providerValidityFailures(enabled, crds, declared map[string][]string) []string {
	var failures []string
	for _, key := range sortedKeys(enabled) {
		allowed, hasCrd := crds[key]
		if !hasCrd {
			allowed = declared[key]
			if _, isDeclared := declared[key]; !isDeclared {
				continue
			}
		}
		for _, provider := range enabled[key] {
			if !slices.Contains(allowed, provider) {
				failures = append(failures, fmt.Sprintf("%q is enabled for %q, which none of its CRDs or declarations supports", key, provider))
			}
		}
	}
	return failures
}

func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestProviderValidity(t *testing.T) {
	crds := realCrdProviders(t)
	tests := []struct {
		title    string
		enabled  map[string][]string
		declared map[string][]string
		naming   []string
	}{
		{"the embedded config", parseEnabled(t, embeddedEnabled), nil, nil},
		{"the edge config", readEdge(t), nil, nil},
		{"nfs for azure", map[string][]string{"nfs": {"azure"}}, nil, []string{`"nfs"`, `"azure"`}},
		{"azureRwxPv for aws", map[string][]string{"azureRwxPv": {"aws"}}, syntheticDeclared, []string{`"azureRwxPv"`, `"aws"`}},
		{"a behavior gate for any provider", map[string][]string{"exposeData": {"alicloud"}, "nukeBackupsAws": {"azure"}}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			failures := providerValidityFailures(tt.enabled, crds, tt.declared)

			if tt.naming == nil {
				assert.Empty(t, failures)
				return
			}
			require.Len(t, failures, 1)
			for _, name := range tt.naming {
				assert.Contains(t, failures[0], name)
			}
		})
	}
}

// gateActsOn maps each behavior gate to the providers it acts on.
func gateActsOn() map[string][]string {
	out := map[string][]string{}
	for _, g := range gateSingletons {
		out[g.key] = g.gate.(*behaviorGate).actsOnProviders()
	}
	return out
}

// edgeCompletenessFailures lists what the edge config lacks: every CRD feature for the providers of its CRDs,
// every declared feature for its declared providers and every behavior gate for the providers it acts on.
// It also lists a behavior gate set for a provider it does not act on.
func edgeCompletenessFailures(edge, crds, declared map[string][]string) []string {
	expected := map[string][]string{}
	maps.Copy(expected, crds)
	for key, providers := range declared {
		expected[key] = unionInProviderOrder(expected[key], providers)
	}
	actsOn := gateActsOn()
	maps.Copy(expected, actsOn)

	var failures []string
	for _, key := range sortedKeys(expected) {
		var missing []string
		for _, provider := range expected[key] {
			if !slices.Contains(edge[key], provider) {
				missing = append(missing, provider)
			}
		}
		if len(missing) > 0 {
			failures = append(failures, fmt.Sprintf("edge lacks %q for %s; set the line in pkg/feature/edge/features_enabled.yaml to: %s: [%s]",
				key, strings.Join(missing, ", "), key, strings.Join(unionInProviderOrder(edge[key], expected[key]), ", ")))
		}
	}
	for _, key := range sortedKeys(actsOn) {
		var extra []string
		for _, provider := range edge[key] {
			if !slices.Contains(actsOn[key], provider) {
				extra = append(extra, provider)
			}
		}
		if len(extra) > 0 {
			failures = append(failures, fmt.Sprintf("edge sets behavior gate %q for %s, where it has no effect; set the line in pkg/feature/edge/features_enabled.yaml to: %s: [%s]",
				key, strings.Join(extra, ", "), key, strings.Join(actsOn[key], ", ")))
		}
	}
	return failures
}

func TestEdgeCompleteness(t *testing.T) {
	realEdge := readEdge(t)
	crds := realCrdProviders(t)

	without := func(key, provider string) map[string][]string {
		edge := map[string][]string{}
		for k, v := range realEdge {
			edge[k] = slices.Clone(v)
		}
		edge[key] = slices.DeleteFunc(edge[key], func(p string) bool { return p == provider })
		return edge
	}
	with := func(key, provider string) map[string][]string {
		edge := map[string][]string{}
		for k, v := range realEdge {
			edge[k] = slices.Clone(v)
		}
		edge[key] = append(edge[key], provider)
		return edge
	}
	withNfsOpenstackCrd := map[string][]string{}
	maps.Copy(withNfsOpenstackCrd, crds)
	withNfsOpenstackCrd["nfs"] = unionInProviderOrder(crds["nfs"], []string{"openstack"})

	tests := []struct {
		title    string
		edge     map[string][]string
		crds     map[string][]string
		declared map[string][]string
		naming   []string
	}{
		{"the committed edge config and the real scheme", realEdge, crds, nil, nil},
		{"a CRD of nfs for openstack that edge lacks", without("nfs", "openstack"), withNfsOpenstackCrd, nil, []string{`"nfs"`, "openstack", "nfs: [aws, gcp, openstack"}},
		{"edge lacking azureRwxPv for azure", without("azureRwxPv", "azure"), crds, syntheticDeclared, []string{`"azureRwxPv"`, "azure"}},
		{"edge lacking behavior gate vpcPeeringSync for azure", without("vpcPeeringSync", "azure"), crds, nil, []string{`"vpcPeeringSync"`, "azure"}},
		{"edge setting behavior gate nfs41Gcp for aws", with("nfs41Gcp", "aws"), crds, nil, []string{`"nfs41Gcp"`, "aws", "no effect", "nfs41Gcp: [gcp]"}},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			failures := edgeCompletenessFailures(tt.edge, tt.crds, tt.declared)

			if tt.naming == nil {
				assert.Empty(t, failures)
				return
			}
			require.Len(t, failures, 1)
			for _, name := range tt.naming {
				assert.Contains(t, failures[0], name)
			}
		})
	}
}
