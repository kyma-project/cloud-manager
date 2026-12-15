package cloudresources

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/looper"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/registry"
)

func TestAzureRwxPvRegistrationBindsToItsFeature(t *testing.T) {
	reg := registry.New(commonscheme.SkrScheme)
	require.NoError(t, SetupAzureRwxPvReconciler(reg, nil))
	require.Len(t, reg.Builders(), 1)

	binding := looper.BindingForBuilder(reg.Builders()[0], commonscheme.SkrScheme)

	assert.Equal(t, types.FeatureAzureRwxPv, binding.Feature)
	assert.Equal(t, []string{string(cloudcontrolv1beta1.ProviderAzure)}, binding.Providers)
	assert.NoError(t, binding.Err)
}
