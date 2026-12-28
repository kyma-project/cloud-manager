package runtime

import (
	"context"
	"testing"

	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/external/infrastructuremanagerv1"
	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
)

func newFeatureContextTestState(providerType string, labels map[string]string) *State {
	rt := &infrastructuremanagerv1.Runtime{}
	rt.Name = "rt"
	rt.Labels = labels
	rt.Spec.Shoot.Provider.Type = providerType
	cluster := composed.NewStateCluster(nil, nil, nil, runtime.NewScheme())
	return newState(composed.NewStateFactory(cluster).NewState(types.NamespacedName{Name: "rt"}, rt))
}

func TestFeatureContextLoadFromRuntime(t *testing.T) {
	testCases := []struct {
		title            string
		providerType     string
		labels           map[string]string
		expectedProvider string
		expectedPlan     string
	}{
		{
			title:            "azure provider and azure plan",
			providerType:     "azure",
			labels:           map[string]string{infrastructuremanagerv1.LabelKymaBrokerPlanName: "azure"},
			expectedProvider: "azure",
			expectedPlan:     "azure",
		},
		{
			title:            "gcp provider and trial plan",
			providerType:     "gcp",
			labels:           map[string]string{infrastructuremanagerv1.LabelKymaBrokerPlanName: "trial"},
			expectedProvider: "gcp",
			expectedPlan:     "trial",
		},
		{
			title:            "aws provider and no plan label",
			providerType:     "aws",
			labels:           map[string]string{},
			expectedProvider: "aws",
			expectedPlan:     "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.title, func(t *testing.T) {
			state := newFeatureContextTestState(tc.providerType, tc.labels)

			err, ctx := featureContextLoadFromRuntime(context.Background(), state)

			require.NoError(t, err)
			reader := feature.NewContextReaderFromCtx(ctx)
			assert.Equal(t, tc.expectedProvider, reader.Provider())
			assert.Equal(t, tc.expectedPlan, reader.BrokerPlan())
		})
	}

	t.Run("loads shoot, global account, subaccount, region and kyma", func(t *testing.T) {
		state := newFeatureContextTestState("aws", map[string]string{
			infrastructuremanagerv1.LabelKymaShootName:       "shoot-1",
			infrastructuremanagerv1.LabelKymaGlobalAccountID: "ga-1",
			infrastructuremanagerv1.LabelKymaSubaccountID:    "sa-1",
			infrastructuremanagerv1.LabelKymaRegion:          "eu-west-1",
		})

		err, ctx := featureContextLoadFromRuntime(context.Background(), state)

		require.NoError(t, err)
		reader := feature.NewContextReaderFromCtx(ctx)
		assert.Equal(t, "shoot-1", reader.Shoot())
		assert.Equal(t, "ga-1", reader.GlobalAccount())
		assert.Equal(t, "sa-1", reader.SubAccount())
		assert.Equal(t, "eu-west-1", reader.Region())
		assert.Equal(t, "rt", reader.Kyma())
	})

	t.Run("replaces provider already in the context", func(t *testing.T) {
		state := newFeatureContextTestState("aws", nil)
		ctx := feature.ContextBuilderFromCtx(context.Background()).Provider("gcp").BrokerPlan("trial").Build(context.Background())

		err, ctx := featureContextLoadFromRuntime(ctx, state)

		require.NoError(t, err)
		reader := feature.NewContextReaderFromCtx(ctx)
		assert.Equal(t, "aws", reader.Provider())
		assert.Equal(t, "", reader.BrokerPlan())
	})
}
