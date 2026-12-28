package scope

import (
	"context"
	"testing"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
)

func newFeatureContextTestState(scope *cloudcontrolv1beta1.Scope) *State {
	cluster := composed.NewStateCluster(nil, nil, nil, runtime.NewScheme())
	base := composed.NewStateFactory(cluster).NewState(types.NamespacedName{Name: "kyma"}, scope)
	return newState(base, nil, nil, nil, nil)
}

func newLoadedScope(provider cloudcontrolv1beta1.ProviderType, brokerPlan string) *cloudcontrolv1beta1.Scope {
	scope := cloudcontrolv1beta1.NewScopeBuilder().
		WithProvider(provider).
		WithBrokerPlan(brokerPlan).
		Build()
	scope.Name = "kyma"
	scope.ResourceVersion = "1"
	return scope
}

func TestFeatureContextLoadFromScope(t *testing.T) {
	t.Run("loads provider and broker plan of the Scope", func(t *testing.T) {
		state := newFeatureContextTestState(newLoadedScope(cloudcontrolv1beta1.ProviderGCP, "trial"))

		err, ctx := featureContextLoadFromScope(context.Background(), state)

		require.NoError(t, err)
		reader := feature.NewContextReaderFromCtx(ctx)
		assert.Equal(t, "gcp", reader.Provider())
		assert.Equal(t, "trial", reader.BrokerPlan())
	})

	t.Run("replaces provider already in the context", func(t *testing.T) {
		state := newFeatureContextTestState(newLoadedScope(cloudcontrolv1beta1.ProviderAws, "aws"))
		ctx := feature.ContextBuilderFromCtx(context.Background()).Provider("gcp").BrokerPlan("trial").Build(context.Background())

		err, ctx := featureContextLoadFromScope(ctx, state)

		require.NoError(t, err)
		reader := feature.NewContextReaderFromCtx(ctx)
		assert.Equal(t, "aws", reader.Provider())
		assert.Equal(t, "aws", reader.BrokerPlan())
	})
}

func TestIsExposedDataReadNeeded(t *testing.T) {
	t.Run("evaluates exposeData after a newly set Scope is loaded into the context", func(t *testing.T) {
		state := newFeatureContextTestState(&cloudcontrolv1beta1.Scope{})
		state.SetObj(newLoadedScope(cloudcontrolv1beta1.ProviderAws, "aws"))

		assert.False(t, isExposedDataReadNeeded(context.Background(), state), "provider is unknown before the Scope is loaded into the context")

		err, ctx := featureContextLoadFromScope(context.Background(), state)
		require.NoError(t, err)

		assert.True(t, isExposedDataReadNeeded(ctx, state))
	})

	t.Run("does not read exposed data on a trial Scope", func(t *testing.T) {
		state := newFeatureContextTestState(&cloudcontrolv1beta1.Scope{})
		state.SetObj(newLoadedScope(cloudcontrolv1beta1.ProviderAws, "trial"))

		err, ctx := featureContextLoadFromScope(context.Background(), state)
		require.NoError(t, err)

		assert.False(t, isExposedDataReadNeeded(ctx, state))
	})

	t.Run("does not read exposed data before the Scope exists", func(t *testing.T) {
		state := newFeatureContextTestState(&cloudcontrolv1beta1.Scope{})
		ctx := feature.ContextBuilderFromCtx(context.Background()).Provider("aws").Build(context.Background())

		assert.False(t, isExposedDataReadNeeded(ctx, state))
	})
}
