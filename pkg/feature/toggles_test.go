package feature

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const (
	planTrial = types.BrokerPlanTrial

	strictWaf1       = "waf:\n  - title: t\n    provider: aws\n    shoots: [s1]\n"
	strictNfsBackup1 = "nfsBackup:\n  - title: t\n    provider: azure\n    shoots: [s1]\n"
	looseAllPhoenix  = "api:\n  - title: t\n    key: '*'\n    globalAccount: ga-phoenix\n"
)

func newGateEngine(t *testing.T, files map[string]string) (*engine, *testLogs) {
	t.Helper()
	logs := &testLogs{}
	e := newEngine(engineInput{
		Logger:          logs.logger(),
		ToggleKeys:      registryKeys(),
		GateKeys:        behaviorGateKeys,
		EmbeddedEnabled: []byte(testEmbeddedEnabled),
		Dir:             writeConfigDir(t, files),
		SkipPkgPath:     unusedSkipPkgPath,
	})
	return e, logs
}

func ctxWith(build func(ContextBuilder) ContextBuilder) context.Context {
	return build(ContextBuilderFromCtx(context.Background())).Build(context.Background())
}

type providerGate struct {
	key         string
	gate        *behaviorGate
	ownProvider string
}

func providerGates(t *testing.T) []providerGate {
	t.Helper()
	var gates []providerGate
	for _, g := range gateSingletons {
		if g.ownProvider == "" {
			continue
		}
		gate, ok := g.gate.(*behaviorGate)
		require.True(t, ok, g.key)
		gates = append(gates, providerGate{g.key, gate, g.ownProvider})
	}
	require.NotEmpty(t, gates)
	return gates
}

func TestProviderNamedGatesSupplyTheirOwnProvider(t *testing.T) {
	for _, g := range providerGates(t) {
		otherProvider := "aws"
		if g.ownProvider == "aws" {
			otherProvider = "gcp"
		}
		t.Run(g.key+", on for its provider, empty context", func(t *testing.T) {
			e, logs := newGateEngine(t, map[string]string{fileEnabled: g.key + ": [" + g.ownProvider + "]\n"})

			assert.True(t, g.gate.valueWith(e, context.Background()))
			assert.Empty(t, logs.withEvent(EventMissingProvider))
		})
		t.Run(g.key+", on only for another provider, empty context", func(t *testing.T) {
			e, logs := newGateEngine(t, map[string]string{fileEnabled: g.key + ": [" + otherProvider + "]\n"})

			assert.False(t, g.gate.valueWith(e, context.Background()))
			assert.Empty(t, logs.withEvent(EventMissingProvider))
		})
	}

	provider := func(p string) context.Context {
		return ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider(p) })
	}
	trial := ctxWith(func(b ContextBuilder) ContextBuilder { return b.BrokerPlan(planTrial) })

	tests := []struct {
		title    string
		gate     *behaviorGate
		provider string
		ctx      context.Context
		want     bool
	}{
		{"nukeBackupsAws, context provider gcp", FFNukeBackupsAws, "aws", provider("gcp"), true},
		{"nukeBackupsAws, trial", FFNukeBackupsAws, "aws", trial, false},
		{"runtimeSecurityGcp, trial", RuntimeSecurityGcp, "gcp", trial, false},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			e, logs := newGateEngine(t, map[string]string{fileEnabled: tt.gate.key + ": [" + tt.provider + "]\n"})

			assert.Equal(t, tt.want, tt.gate.valueWith(e, tt.ctx))
			assert.Empty(t, logs.withEvent(EventMissingProvider))
		})
	}
}

func TestBehaviorGateWithoutProviderIsOffAndReported(t *testing.T) {
	e, logs := newGateEngine(t, map[string]string{fileEnabled: "vpcPeeringSync: [aws]\n"})

	assert.False(t, VpcPeeringSync.valueWith(e, context.Background()))
	assert.Len(t, logs.withEvent(EventMissingProvider), 1)
}

func TestBehaviorGateWithProviderIsOnAndNotReported(t *testing.T) {
	e, logs := newGateEngine(t, map[string]string{fileEnabled: "vpcPeeringSync: [aws]\n"})

	assert.True(t, VpcPeeringSync.valueWith(e, ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("aws") })))
	assert.Empty(t, logs.withEvent(EventMissingProvider))
}

func TestBehaviorGateIsOffOnTrial(t *testing.T) {
	e, _ := newGateEngine(t, map[string]string{fileEnabled: "vpcPeeringSync: [aws]\n"})
	trial := ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("aws").BrokerPlan(planTrial) })

	assert.False(t, VpcPeeringSync.valueWith(e, trial))
}

func TestLooseWildcardRuleDoesNotEnableABehaviorGate(t *testing.T) {
	e, _ := newGateEngine(t, map[string]string{fileLoose: looseAllPhoenix})
	phoenix := ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("aws").GlobalAccount("ga-phoenix") })

	assert.True(t, registryEnabledFor(e, phoenix, types.FeatureNfs, "aws"), "the rule enables a registry toggle")
	assert.False(t, FFNukeBackupsAws.valueWith(e, phoenix), "the rule does not enable a behavior gate")
}

func TestNukeBackupsAzureComposite(t *testing.T) {
	const (
		nfsBackupAzure   = "nfsBackup: [azure]\n"
		ownKeyAzure      = "nukeBackupsAzure: [azure]\n"
		disableNfsBackup = "disabledFeatures: [nfsBackup]\n"
		disableOwnKey    = "disabledFeatures: [nukeBackupsAzure]\n"
	)
	azure := ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("azure") })
	azureTrial := ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("azure").BrokerPlan(planTrial) })
	azureShoot := func(shoot string) context.Context {
		return ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("azure").Shoot(shoot) })
	}
	phoenix := ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("azure").GlobalAccount("ga-phoenix") })

	tests := []struct {
		title string
		files map[string]string
		ctx   context.Context
		want  bool
	}{
		{"nfsBackup on, own key off", map[string]string{fileEnabled: nfsBackupAzure}, azure, true},
		{"nfsBackup on, own key off, empty context", map[string]string{fileEnabled: nfsBackupAzure}, context.Background(), true},
		{"own key on, nfsBackup off", map[string]string{fileEnabled: ownKeyAzure}, azure, true},
		{"own key on, nfsBackup disabled", map[string]string{fileEnabled: ownKeyAzure, fileDisabled: disableNfsBackup}, azure, true},
		{"own key off, nfsBackup on but disabled", map[string]string{fileEnabled: nfsBackupAzure, fileDisabled: disableNfsBackup}, azure, false},
		{"nfsBackup on, own key disabled", map[string]string{fileEnabled: nfsBackupAzure, fileDisabled: disableOwnKey}, azure, false},
		{"own key on and disabled", map[string]string{fileEnabled: ownKeyAzure, fileDisabled: disableOwnKey}, azure, false},
		{"nfsBackup on, trial", map[string]string{fileEnabled: nfsBackupAzure}, azureTrial, false},
		{"own key on, trial", map[string]string{fileEnabled: ownKeyAzure}, azureTrial, false},
		{"strict nfsBackup rule, matching shoot", map[string]string{fileStrict: strictNfsBackup1}, azureShoot("s1"), true},
		{"strict nfsBackup rule, other shoot", map[string]string{fileStrict: strictNfsBackup1}, azureShoot("s2"), false},
		{"loose wildcard rule, matching global account", map[string]string{fileLoose: looseAllPhoenix}, phoenix, true},
		{"loose wildcard rule, other global account", map[string]string{fileLoose: looseAllPhoenix}, azure, false},
		{"both off", map[string]string{fileEnabled: "nfs: [aws]\n"}, azure, false},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			e, logs := newGateEngine(t, tt.files)

			assert.Equal(t, tt.want, FFNukeBackupsAzure.valueWith(e, tt.ctx))
			assert.Empty(t, logs.withEvent(EventMissingProvider))
		})
	}
}

func TestNukeBackupsAzureIgnoresTheContextProvider(t *testing.T) {
	e, _ := newGateEngine(t, map[string]string{fileEnabled: "nfsBackup: [azure]\n"})
	gcp := ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("gcp") })

	assert.True(t, FFNukeBackupsAzure.valueWith(e, gcp))
}

func TestStrictRuleReachesAToggleEvaluatedThroughAnOverriddenContext(t *testing.T) {
	e, _ := newGateEngine(t, map[string]string{fileStrict: strictWaf1})
	gcpShoot := func(shoot string) context.Context {
		return ctxWith(func(b ContextBuilder) ContextBuilder { return b.Shoot(shoot).Provider("gcp") })
	}

	assert.True(t, registryEnabledFor(e, gcpShoot("s1"), types.FeatureWAF, "aws"))
	assert.False(t, registryEnabledFor(e, gcpShoot("s2"), types.FeatureWAF, "aws"))
}

func TestRegistryEnabledFor(t *testing.T) {
	e, _ := newGateEngine(t, map[string]string{fileEnabled: "nfs: [aws]\n"})
	provider := func(p string) context.Context {
		return ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider(p) })
	}

	assert.True(t, registryEnabledFor(e, provider("openstack"), types.FeatureNfs, "aws"), "the asked provider replaces the context's")
	assert.False(t, registryEnabledFor(e, provider("aws"), types.FeatureNfs, "gcp"), "the asked provider replaces the context's")
	assert.False(t, registryEnabledFor(e, provider("aws"), "azureRwxPv2", "aws"), "a feature outside the registry is off")
	assert.False(t, registryEnabledFor(e, provider("aws"), types.FeatureModule, "aws"), "module is not a registry entry")
	require.True(t, registryEnabledFor(e, context.Background(), types.FeatureNfs, "aws"), "no provider in the context")
}

func TestWithProviderReturnsTheSameContextWhenItAlreadyCarriesTheProvider(t *testing.T) {
	aws := ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("aws") })

	assert.Same(t, aws, withProvider(aws, "aws"))
	assert.NotSame(t, aws, withProvider(aws, "gcp"))
	assert.Equal(t, "gcp", NewContextReaderFromCtx(withProvider(aws, "gcp")).Provider())
}
