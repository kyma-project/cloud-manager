package looper

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const (
	gateAws   = string(cloudcontrolv1beta1.ProviderAws)
	gateGcp   = string(cloudcontrolv1beta1.ProviderGCP)
	gateAzure = string(cloudcontrolv1beta1.ProviderAzure)
	gateNone  = ""

	gatePvSubject = "*v1.PersistentVolume"
)

// Substrings of the reasons the gate returns.
const (
	reasonModule              = "module feature is always on"
	reasonPrerequisite        = "prerequisite feature is on unless trial"
	reasonPrerequisiteTrial   = "prerequisite feature is off on trial"
	reasonNoFeature           = "object has no feature"
	reasonUnknownKey          = "feature key is unknown"
	reasonRunnerEnabled       = "feature is enabled for the runner provider"
	reasonRunnerDisabled      = "feature is not enabled for the runner provider"
	reasonObjProviderEnabled  = "feature is enabled for a provider of the object"
	reasonNoProviderEnabled   = "feature is not enabled for any provider of the object"
	reasonProviderUnsupported = featureGateReasonProviderNotSupported
)

// onFor is on for any feature, for the given provider only, and off on trial like the engine. No provider is on for none.
func onFor(provider string) feature.RegistryEnabledFunc {
	return func(ctx context.Context, _ types.FeatureName, p string) bool {
		return provider != gateNone && !feature.IsTrial(ctx) && p == provider
	}
}

func allOn(context.Context, types.FeatureName, string) bool { return true }

// newAllOnGate is a gate with the production registry and every feature on.
func newAllOnGate() *featureGate {
	g := newFeatureGate(logr.Discard)
	g.enabled = allOn
	return g
}

// testFeatureGate is a fresh gate with the registered set {nfs, waf, azureRwxPv} plus module and prerequisite,
// an injected evaluator and a reporter that records the reported defects.
type testFeatureGate struct {
	*featureGate
	mu      sync.Mutex
	defects []featureGateDefect
}

func newTestFeatureGate(enabled feature.RegistryEnabledFunc) *testFeatureGate {
	g := &testFeatureGate{featureGate: newFeatureGate(logr.Discard)}
	g.enabled = enabled
	g.known = func(f types.FeatureName) bool {
		return slices.Contains([]types.FeatureName{types.FeatureModule, types.FeaturePrerequisite, types.FeatureNfs, types.FeatureWAF, types.FeatureAzureRwxPv}, f)
	}
	g.report = func(d featureGateDefect) {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.defects = append(g.defects, d)
	}
	return g
}

func (g *testFeatureGate) Defects() []featureGateDefect {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.defects)
}

func gateCtx(isTrial bool) context.Context {
	plan := "provider"
	if isTrial {
		plan = types.BrokerPlanTrial
	}
	return feature.ContextBuilderFromCtx(context.Background()).BrokerPlan(plan).Build(context.Background())
}

func controllerBinding(subject string, f types.FeatureName, providers []string, err error) FeatureBinding {
	return FeatureBinding{Kind: BindingKindController, Subject: subject, Feature: f, Providers: providers, Err: err}
}

func TestFeatureGateDecision(t *testing.T) {
	const (
		trial    = true
		notTrial = false
	)
	nilP := []string(nil)
	testData := []struct {
		feature   types.FeatureName
		providers []string
		on        string
		runner    string
		trial     bool
		expected  FeatureGateOutcome
		reason    string
	}{
		{types.FeatureModule, nilP, gateNone, gateAws, trial, FeatureGateEnabled, reasonModule},
		{types.FeatureModule, []string{gateGcp}, gateNone, gateAws, trial, FeatureGateNotSupportedByProvider, reasonProviderUnsupported},
		{types.FeatureModule, nilP, gateNone, gateNone, trial, FeatureGateEnabled, reasonModule},
		{types.FeaturePrerequisite, nilP, gateAws, gateAws, trial, FeatureGateDisabled, reasonPrerequisiteTrial},
		{types.FeaturePrerequisite, nilP, gateNone, gateAws, notTrial, FeatureGateEnabled, reasonPrerequisite},
		{types.FeaturePrerequisite, []string{gateGcp}, gateNone, gateAws, trial, FeatureGateNotSupportedByProvider, reasonProviderUnsupported},
		{types.FeaturePrerequisite, []string{gateAws}, gateNone, gateNone, notTrial, FeatureGateEnabled, reasonPrerequisite},
		{types.FeatureUnknown, nilP, gateAws, gateAws, notTrial, FeatureGateDisabled, reasonNoFeature},
		{"azureRwxPv2", []string{gateAzure}, gateAzure, gateAzure, notTrial, FeatureGateDisabled, reasonUnknownKey},
		{types.FeatureNfs, []string{gateAws, gateGcp}, gateAws, gateAws, notTrial, FeatureGateEnabled, reasonRunnerEnabled},
		{types.FeatureNfs, []string{gateAws, gateGcp}, gateGcp, gateAws, notTrial, FeatureGateDisabled, reasonRunnerDisabled},
		{types.FeatureNfs, nilP, gateAws, gateAws, notTrial, FeatureGateEnabled, reasonRunnerEnabled},
		{types.FeatureNfs, []string{gateGcp}, gateGcp, gateAws, notTrial, FeatureGateNotSupportedByProvider, reasonProviderUnsupported},
		{types.FeatureNfs, []string{gateAws, gateGcp}, gateGcp, gateNone, notTrial, FeatureGateEnabled, reasonObjProviderEnabled},
		{types.FeatureNfs, nilP, gateGcp, gateNone, notTrial, FeatureGateEnabled, reasonObjProviderEnabled},
		{types.FeatureNfs, []string{gateAws}, gateAws, gateNone, notTrial, FeatureGateEnabled, reasonObjProviderEnabled},
		{types.FeatureNfs, []string{gateAws}, gateGcp, gateNone, notTrial, FeatureGateDisabled, reasonNoProviderEnabled},
		{types.FeatureNfs, []string{gateGcp}, gateNone, gateNone, notTrial, FeatureGateDisabled, reasonNoProviderEnabled},
		{types.FeatureNfs, nilP, gateNone, gateNone, notTrial, FeatureGateDisabled, reasonNoProviderEnabled},
		{types.FeatureAzureRwxPv, []string{gateAzure}, gateNone, gateAzure, notTrial, FeatureGateDisabled, reasonRunnerDisabled},
		{types.FeatureAzureRwxPv, []string{gateAzure}, gateAzure, gateAzure, notTrial, FeatureGateEnabled, reasonRunnerEnabled},
		{types.FeatureAzureRwxPv, []string{gateAzure}, gateAzure, gateAws, notTrial, FeatureGateNotSupportedByProvider, reasonProviderUnsupported},
		{types.FeatureAzureRwxPv, []string{gateAzure}, gateAzure, gateAzure, trial, FeatureGateDisabled, reasonRunnerDisabled},
		{types.FeatureAzureRwxPv, []string{gateAzure}, gateAzure, gateNone, notTrial, FeatureGateEnabled, reasonObjProviderEnabled},
	}

	for _, data := range testData {
		title := fmt.Sprintf("%s %v on %q runner %q trial %v", data.feature, data.providers, data.on, data.runner, data.trial)
		t.Run(title, func(t *testing.T) {
			gate := newTestFeatureGate(onFor(data.on))

			outcome, reason := gate.Decide(gateCtx(data.trial), controllerBinding(gatePvSubject, data.feature, data.providers, nil), data.runner)

			assert.Equal(t, data.expected, outcome)
			assert.NotEmpty(t, reason)
			assert.Contains(t, reason, data.reason)
		})
	}
}

func TestFeatureGateReportsCodeDefectsOncePerSubject(t *testing.T) {
	testData := []struct {
		title   string
		feature types.FeatureName
		err     error
		reason  string
	}{
		{"unknown feature", types.FeatureUnknown, nil, "unknownFeature"},
		{"feature not in the registry", "azureRwxPv2", nil, "unknownKey"},
		{"declared without providers", types.FeatureAzureRwxPv, ErrDeclaredWithoutProviders, "declaredWithoutProviders"},
		{"unknown declared provider", types.FeatureAzureRwxPv, ErrUnknownDeclaredProvider, "unknownDeclaredProvider"},
		{"declared on feature-aware object", types.FeatureAzureRwxPv, ErrDeclaredOnFeatureAwareObject, "declaredOnFeatureAwareObject"},
		{"wrapped sentinel maps to its reason", types.FeatureAzureRwxPv, fmt.Errorf("x: %w", ErrDeclaredWithoutProviders), "declaredWithoutProviders"},
		{"other error is an invalid declaration", types.FeatureAzureRwxPv, errors.New("boom"), "invalidDeclaration"},
	}

	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			gate := newTestFeatureGate(onFor(gateAws))
			binding := controllerBinding(gatePvSubject, data.feature, nil, data.err)

			first, _ := gate.Decide(gateCtx(false), binding, gateAws)
			second, _ := gate.Decide(gateCtx(false), binding, gateAws)

			assert.Equal(t, FeatureGateDisabled, first)
			assert.Equal(t, FeatureGateDisabled, second)
			assert.Equal(t, []featureGateDefect{{kind: BindingKindController, subject: gatePvSubject, feature: data.feature, reason: data.reason}}, gate.Defects())
		})
	}
}

func TestFeatureGateReportsDefectsToTheLoggerResolvedPerDecision(t *testing.T) {
	var lines []string
	var logger logr.Logger
	resolved := 0
	gate := newFeatureGate(func() logr.Logger { resolved++; return logger })
	gate.enabled = onFor(gateAws)
	binding := controllerBinding(gatePvSubject, types.FeatureUnknown, nil, nil)
	assert.Zero(t, resolved)

	logger = funcr.New(func(_, args string) { lines = append(lines, args) }, funcr.Options{})
	gate.Decide(gateCtx(false), binding, gateAws)

	assert.Positive(t, resolved)
	assert.Len(t, lines, 1)
	assert.Contains(t, lines[0], `"msg"="featureGateDefect"`)
	for _, kv := range []string{`"event"="featureGateDefect"`, `"kind"="Controller"`, `"subject"="` + gatePvSubject + `"`, `"feature"="unknown"`, `"reason"="unknownFeature"`, feature.GuardDocPath} {
		assert.Contains(t, lines[0], kv)
	}
}

func TestFeatureGateLogsTheReasonAtDebugLevelOnly(t *testing.T) {
	decideWithVerbosity := func(verbosity int) (lines []string, reason string) {
		logger := funcr.New(func(_, args string) { lines = append(lines, args) }, funcr.Options{Verbosity: verbosity})
		gate := newFeatureGate(func() logr.Logger { return logger })
		gate.enabled = onFor(gateAws)
		_, reason = gate.Decide(gateCtx(false), controllerBinding(gatePvSubject, types.FeatureModule, nil, nil), gateAws)
		return lines, reason
	}

	t.Run("debug level carries the reason", func(t *testing.T) {
		lines, reason := decideWithVerbosity(1)

		assert.Len(t, lines, 1)
		assert.Contains(t, lines[0], reason)
	})

	t.Run("info level logs nothing", func(t *testing.T) {
		lines, _ := decideWithVerbosity(0)

		assert.Empty(t, lines)
	})
}

func TestFeatureGateDisabledAndUnsupportedItemsAreNotDefects(t *testing.T) {
	testData := []struct {
		providers []string
		on        string
		expected  FeatureGateOutcome
	}{
		{[]string{gateAws}, gateNone, FeatureGateDisabled},
		{[]string{gateGcp}, gateGcp, FeatureGateNotSupportedByProvider},
	}

	for _, data := range testData {
		t.Run(fmt.Sprintf("%v on %q", data.providers, data.on), func(t *testing.T) {
			gate := newTestFeatureGate(onFor(data.on))
			binding := controllerBinding(gatePvSubject, types.FeatureNfs, data.providers, nil)

			first, _ := gate.Decide(gateCtx(false), binding, gateAws)
			second, _ := gate.Decide(gateCtx(false), binding, gateAws)

			assert.Equal(t, data.expected, first)
			assert.Equal(t, data.expected, second)
			assert.Empty(t, gate.Defects())
		})
	}
}

func TestFeatureGateOrdering(t *testing.T) {
	t.Run("an invalid declaration is disabled and reported before the provider check", func(t *testing.T) {
		gate := newTestFeatureGate(onFor(gateAws))
		binding := controllerBinding(gatePvSubject, types.FeatureAzureRwxPv, []string{"azur"}, &UnknownProviderError{Provider: "azur"})

		outcome, _ := gate.Decide(gateCtx(false), binding, gateAws)

		assert.Equal(t, FeatureGateDisabled, outcome)
		assert.Equal(t, []featureGateDefect{{kind: BindingKindController, subject: gatePvSubject, feature: types.FeatureAzureRwxPv, reason: featureGateDefectUnknownDeclaredProvider}}, gate.Defects())
	})

	t.Run("a provider mismatch is not supported and not reported even for an unknown feature", func(t *testing.T) {
		gate := newTestFeatureGate(onFor(gateAws))
		binding := controllerBinding(gatePvSubject, types.FeatureUnknown, []string{gateGcp}, nil)

		outcome, _ := gate.Decide(gateCtx(false), binding, gateAws)

		assert.Equal(t, FeatureGateNotSupportedByProvider, outcome)
		assert.Empty(t, gate.Defects())
	})
}

func TestFeatureGateReportsDifferentItemsSeparately(t *testing.T) {
	gate := newTestFeatureGate(onFor(gateAws))
	crdSubject := func(name string) string {
		return "apiextensions.k8s.io/v1, Kind=CustomResourceDefinition " + name
	}
	bindings := []FeatureBinding{
		{Kind: BindingKindInstallerManifest, Subject: crdSubject("a.example.com"), Feature: types.FeatureUnknown},
		{Kind: BindingKindInstallerManifest, Subject: crdSubject("b.example.com"), Feature: types.FeatureUnknown},
		{Kind: BindingKindController, Subject: gatePvSubject, Feature: types.FeatureUnknown},
		{Kind: BindingKindIndexer, Subject: gatePvSubject, Feature: types.FeatureUnknown},
	}

	for range 2 {
		for _, b := range bindings {
			gate.Decide(gateCtx(false), b, gateAws)
		}
	}

	assert.Len(t, gate.Defects(), 4)
}

func TestFeatureGateReportsOnceWhenDecidingConcurrently(t *testing.T) {
	const (
		goroutines = 8
		decisions  = 100
	)
	gate := newTestFeatureGate(onFor(gateAws))
	binding := controllerBinding(gatePvSubject, types.FeatureUnknown, nil, nil)
	start := make(chan struct{})

	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			<-start
			for range decisions {
				gate.Decide(gateCtx(false), binding, gateAws)
			}
		})
	}
	close(start)
	wg.Wait()

	assert.Len(t, gate.Defects(), 1)
}

func TestFeatureGateEnablementSeesTheRuntimeShoot(t *testing.T) {
	testData := []struct {
		shoot    string
		expected bool
	}{
		{"s1", true},
		{"s2", false},
	}

	for _, data := range testData {
		t.Run("shoot "+data.shoot, func(t *testing.T) {
			ctx := feature.ContextBuilderFromCtx(context.Background()).
				Provider(gateGcp).
				Shoot(data.shoot).
				Build(context.Background())
			gate := newTestFeatureGate(func(ctx context.Context, f types.FeatureName, provider string) bool {
				return f == types.FeatureWAF && provider == gateAws && feature.NewContextReaderFromCtx(ctx).Shoot() == "s1"
			})

			assert.Equal(t, data.expected, gate.providerEnabledFunc(ctx, types.FeatureWAF)(gateAws))
		})
	}
}

func TestNewFeatureGateDefaultsToTheRegistryAndTheEngine(t *testing.T) {
	gate := NewFeatureGate(logr.Discard)
	nfsOnAws := controllerBinding(gatePvSubject, types.FeatureNfs, []string{gateAws}, nil)

	testData := []struct {
		title    string
		ctx      context.Context
		binding  FeatureBinding
		expected FeatureGateOutcome
	}{
		{"registered and enabled", gateCtx(false), nfsOnAws, FeatureGateEnabled},
		{"registered and off on trial", gateCtx(true), nfsOnAws, FeatureGateDisabled},
		{"registered and off by the engine", gateCtx(false), controllerBinding(gatePvSubject, types.FeatureNfsBackup, []string{gateAws}, nil), FeatureGateDisabled},
		{"not registered", gateCtx(false), controllerBinding(gatePvSubject, "azureRwxPv2", []string{gateAws}, nil), FeatureGateDisabled},
	}
	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			outcome, _ := gate.Decide(data.ctx, data.binding, gateAws)

			assert.Equal(t, data.expected, outcome)
		})
	}
}

const (
	embeddedConfig = "embedded"
	edgeConfig     = "edge"
	edgeWithoutRwx = "edge with azureRwxPv disabled"
)

// engineEnabledFunc evaluates an engine of its own, loaded from the named config.
func engineEnabledFunc(t *testing.T, config string) feature.RegistryEnabledFunc {
	t.Helper()
	dir := ""
	if config != embeddedConfig {
		dir = filepath.Join("..", "..", "..", "feature", "edge")
	}
	if config == edgeWithoutRwx {
		edge, err := os.ReadFile(filepath.Join(dir, "features_enabled.yaml"))
		require.NoError(t, err)
		dir = t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "features_enabled.yaml"), edge, 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "features_disabled.yaml"), []byte("disabledFeatures: [azureRwxPv]\n"), 0o600))
	}
	var issues []string
	logger := funcr.New(func(_, args string) {
		if strings.Contains(args, `"event"="featureConfigIssue"`) && strings.Contains(args, `"severity"="error"`) {
			issues = append(issues, args)
		}
	}, funcr.Options{})
	enabled := feature.NewRegistryEnabledFunc(logger, dir)
	require.Empty(t, issues, "the config under test has no errors")
	return enabled
}

func TestProductionGateFollowsTheEngine(t *testing.T) {
	const (
		notTrial = false
		trial    = true
	)
	testData := []struct {
		config   string
		runner   string
		trial    bool
		expected FeatureGateOutcome
	}{
		{embeddedConfig, gateAzure, notTrial, FeatureGateDisabled},
		{edgeConfig, gateAzure, notTrial, FeatureGateEnabled},
		{edgeConfig, gateAzure, trial, FeatureGateDisabled},
		{edgeConfig, gateAws, notTrial, FeatureGateNotSupportedByProvider},
		{edgeConfig, gateNone, notTrial, FeatureGateEnabled},
		{edgeWithoutRwx, gateAzure, notTrial, FeatureGateDisabled},
	}
	for _, data := range testData {
		t.Run(fmt.Sprintf("%s, runner %q, trial %v", data.config, data.runner, data.trial), func(t *testing.T) {
			gate := newFeatureGate(logr.Discard)
			gate.enabled = engineEnabledFunc(t, data.config)
			binding := controllerBinding(gatePvSubject, types.FeatureAzureRwxPv, []string{gateAzure}, nil)

			outcome, _ := gate.Decide(gateCtx(data.trial), binding, data.runner)

			assert.Equal(t, data.expected, outcome)
		})
	}
}

func TestAFeatureOutsideTheRegistryIsADefectOnTheEngine(t *testing.T) {
	gate := newTestFeatureGate(engineEnabledFunc(t, edgeConfig))
	gate.known = feature.IsKnownFeature
	binding := controllerBinding(gatePvSubject, "azureRwxPv2", []string{gateAzure}, nil)

	outcome, _ := gate.Decide(gateCtx(false), binding, gateAzure)

	assert.Equal(t, FeatureGateDisabled, outcome)
	assert.Equal(t, []featureGateDefect{{kind: BindingKindController, subject: gatePvSubject, feature: "azureRwxPv2", reason: featureGateDefectUnknownKey}}, gate.Defects())
}

func TestFeatureGateAsksWhetherTheFeatureIsKnownOncePerDecision(t *testing.T) {
	testData := []struct {
		title    string
		feature  types.FeatureName
		expected FeatureGateOutcome
		defect   string
	}{
		{"known feature", types.FeatureNfs, FeatureGateEnabled, ""},
		{"feature not in the registry", "azureRwxPv2", FeatureGateDisabled, featureGateDefectUnknownKey},
		{"unknown feature", types.FeatureUnknown, FeatureGateDisabled, featureGateDefectUnknownFeature},
	}

	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			gate := newTestFeatureGate(onFor(gateAws))
			asked := 0
			known := gate.known
			gate.known = func(f types.FeatureName) bool { asked++; return known(f) }
			binding := controllerBinding(gatePvSubject, data.feature, nil, nil)

			outcome, _ := gate.Decide(gateCtx(false), binding, gateAws)

			assert.Equal(t, 1, asked)
			assert.Equal(t, data.expected, outcome)
			if data.defect == "" {
				assert.Empty(t, gate.Defects())
				return
			}
			assert.Equal(t, []featureGateDefect{{kind: BindingKindController, subject: gatePvSubject, feature: data.feature, reason: data.defect}}, gate.Defects())
		})
	}
}
