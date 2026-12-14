package feature

import (
	"context"
	"maps"
	"slices"

	"github.com/go-logr/logr"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

// registry holds the toggles of the CRD features, the ones the looper gates on.
var registry = map[types.FeatureName]*featureToggle{
	types.FeatureNfs:               {name: types.FeatureNfs},
	types.FeatureNfsBackup:         {name: types.FeatureNfsBackup},
	types.FeaturePeering:           {name: types.FeaturePeering},
	types.FeatureRedis:             {name: types.FeatureRedis},
	types.FeatureRedisCluster:      {name: types.FeatureRedisCluster},
	types.FeatureAzureManagedRedis: {name: types.FeatureAzureManagedRedis},
	types.FeatureVpcDnsLink:        {name: types.FeatureVpcDnsLink},
	types.FeatureWAF:               {name: types.FeatureWAF},
	types.FeatureCertificate:       {name: types.FeatureCertificate},
	types.FeatureAzureRwxPv:        {name: types.FeatureAzureRwxPv},
}

// behaviorGateKeys are the keys of the exported behavior-gate singletons.
var behaviorGateKeys = []string{
	exposeDataFlagName,
	Nfs41GcpFlagName,
	nukeBackupsAwsFlagName,
	nukeBackupsAzureFlagName,
	nukeBackupsGcpFlagName,
	runtimeSecurityAwsFlagName,
	runtimeSecurityAzureFlagName,
	runtimeSecurityGcpFlagName,
	vpcPeeringSyncFlagName,
}

func registryKeys() []types.FeatureName {
	return slices.Sorted(maps.Keys(registry))
}

var _ types.FeatureToggle = (*featureToggle)(nil)

type featureToggle struct {
	name types.FeatureName
}

func (t *featureToggle) FeatureName() types.FeatureName { return t.name }

func (t *featureToggle) Value(ctx context.Context) bool {
	return t.valueWith(currentEngine.Load(), ctx)
}

func (t *featureToggle) valueWith(e *engine, ctx context.Context) bool {
	return e.value(ctx, t.name)
}

// behaviorGate is a behavior gate: a key evaluated on the engine, in a way fixed at declaration.
type behaviorGate struct {
	key      string
	evaluate func(e *engine, ctx context.Context) bool
	// actsOn are the providers whose code reads the gate; empty means all.
	actsOn []cloudcontrolv1beta1.ProviderType
}

func newGate(key string, actsOn ...cloudcontrolv1beta1.ProviderType) *behaviorGate {
	return &behaviorGate{key: key, actsOn: actsOn, evaluate: func(e *engine, ctx context.Context) bool {
		return e.value(ctx, key)
	}}
}

// newProviderGate is a gate of one provider, which it supplies itself whatever the context says.
func newProviderGate(key string, provider cloudcontrolv1beta1.ProviderType) *behaviorGate {
	return &behaviorGate{key: key, actsOn: []cloudcontrolv1beta1.ProviderType{provider}, evaluate: func(e *engine, ctx context.Context) bool {
		return e.value(withProvider(ctx, string(provider)), key)
	}}
}

// actsOnProviders are the providers the gate has an effect on.
func (t *behaviorGate) actsOnProviders() []string {
	if len(t.actsOn) == 0 {
		return cloudcontrolv1beta1.AllProviders()
	}
	out := make([]string, 0, len(t.actsOn))
	for _, p := range t.actsOn {
		out = append(out, string(p))
	}
	return out
}

func (t *behaviorGate) Value(ctx context.Context) bool {
	return t.valueWith(currentEngine.Load(), ctx)
}

func (t *behaviorGate) valueWith(e *engine, ctx context.Context) bool {
	return t.evaluate(e, ctx)
}

func (t *behaviorGate) Predicate() composed.Predicate {
	return func(ctx context.Context, _ composed.State) bool {
		return t.Value(ctx)
	}
}

// withProvider returns ctx carrying the provider; ctx itself when it already does.
func withProvider(ctx context.Context, provider string) context.Context {
	if NewContextReaderFromCtx(ctx).Provider() == provider {
		return ctx
	}
	return ContextBuilderFromCtx(ctx).Provider(provider).Build(ctx)
}

// RegistryEnabledFunc tells whether a registry feature is on for the provider, in the context of ctx.
type RegistryEnabledFunc func(ctx context.Context, name types.FeatureName, provider string) bool

// RegistryEnabledFor reports whether the registry feature is on for the provider, in the context of ctx.
// A feature that is not in the registry is off.
func RegistryEnabledFor(ctx context.Context, name types.FeatureName, provider string) bool {
	return registryEnabledFor(currentEngine.Load(), ctx, name, provider)
}

// NewRegistryEnabledFunc is RegistryEnabledFor on an engine of its own, loaded from dir (empty for the embedded config).
// It leaves the process engine alone, so tests can compare configs.
// For tests; production code uses RegistryEnabledFor.
func NewRegistryEnabledFunc(logger logr.Logger, dir string) RegistryEnabledFunc {
	e := newEngineFromDir(logger, dir)
	return func(ctx context.Context, name types.FeatureName, provider string) bool {
		return registryEnabledFor(e, ctx, name, provider)
	}
}

func registryEnabledFor(e *engine, ctx context.Context, name types.FeatureName, provider string) bool {
	t, ok := registry[name]
	if !ok {
		return false
	}
	return t.valueWith(e, withProvider(ctx, provider))
}
