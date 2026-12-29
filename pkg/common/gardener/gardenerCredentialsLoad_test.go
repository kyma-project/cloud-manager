package gardener

import (
	"testing"

	gardeneraws "github.com/gardener/gardener-extension-provider-aws/pkg/apis/aws/v1alpha1"
	gardenerazure "github.com/gardener/gardener-extension-provider-azure/pkg/apis/azure/v1alpha1"
	gardenergcp "github.com/gardener/gardener-extension-provider-gcp/pkg/apis/gcp/v1alpha1"
	gardenerapisecurity "github.com/gardener/gardener/pkg/apis/security/v1alpha1"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/json"
)

func TestCredentialsWorkloadIdentity(t *testing.T) {

	testCases := []struct {
		title    string
		provider cloudcontrolv1beta1.ProviderType
		obj      any
		verify   func(t *testing.T, cwi *CredentialsWorkloadIdentity)
	}{
		{
			"AWS",
			cloudcontrolv1beta1.ProviderAws,
			&gardeneraws.WorkloadIdentityConfig{
				RoleARN: "arn:aws:iam::1234567890:role/My-WIF",
			},
			func(t *testing.T, cwi *CredentialsWorkloadIdentity) {
				assert.NotNil(t, cwi.Aws)
				assert.Equal(t, "1234567890", cwi.Aws.Account)
			},
		},
		{
			"Azure",
			cloudcontrolv1beta1.ProviderAzure,
			&gardenerazure.WorkloadIdentityConfig{
				ClientID:       "00000000-0000-0000-0000-000000000001",
				TenantID:       "00000000-0000-0000-0000-000000000002",
				SubscriptionID: "00000000-0000-0000-0000-000000000003",
			},
			func(t *testing.T, cwi *CredentialsWorkloadIdentity) {
				assert.NotNil(t, cwi.Azure)
				assert.Equal(t, "00000000-0000-0000-0000-000000000003", cwi.Azure.SubscriptionID)
				assert.Equal(t, "00000000-0000-0000-0000-000000000002", cwi.Azure.TenantID)
			},
		},
		{
			"GCP",
			cloudcontrolv1beta1.ProviderGCP,
			&gardenergcp.WorkloadIdentityConfig{
				ProjectID: "my-project",
			},
			func(t *testing.T, cwi *CredentialsWorkloadIdentity) {
				assert.NotNil(t, cwi.Gcp)
				assert.Equal(t, "my-project", cwi.Gcp.Project)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.title, func(t *testing.T) {
			wi := &gardenerapisecurity.WorkloadIdentity{}
			wi.Spec.TargetSystem.Type = string(tc.provider)
			txt, err := json.Marshal(tc.obj)
			assert.NoError(t, err)
			wi.Spec.TargetSystem.ProviderConfig = &runtime.RawExtension{
				Raw: txt,
			}

			cwi := &CredentialsWorkloadIdentity{}
			err = cwi.Unmarshal(wi)
			assert.NoError(t, err)

		})
	}
}
