package gardener

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/sts"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	alicloudclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/alicloud/client"
	awsclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stsCall struct {
	region string
	key    string
	secret string
}

type fakeAwsSts struct {
	account string
	err     error
}

func (f *fakeAwsSts) GetCallerIdentity(ctx context.Context) (*sts.GetCallerIdentityOutput, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.account == "" {
		return &sts.GetCallerIdentityOutput{}, nil
	}
	return &sts.GetCallerIdentityOutput{Account: &f.account}, nil
}

type fakeAlicloudSts struct {
	account string
	err     error
}

func (f *fakeAlicloudSts) GetCallerIdentity(ctx context.Context) (string, error) {
	return f.account, f.err
}

type resolverFixture struct {
	awsAccount     string
	awsProviderErr error
	awsCallErr     error
	aliAccount     string
	aliProviderErr error
	aliCallErr     error
	awsCalls       []stsCall
	alicloudCalls  []stsCall
}

func (f *resolverFixture) resolver() CredentialsResolver {
	return NewCredentialsResolver(
		func(ctx context.Context, region, key, secret string) (awsclient.AwsStsClient, error) {
			f.awsCalls = append(f.awsCalls, stsCall{region, key, secret})
			if f.awsProviderErr != nil {
				return nil, f.awsProviderErr
			}
			return &fakeAwsSts{account: f.awsAccount, err: f.awsCallErr}, nil
		},
		func(ctx context.Context, region, key, secret string) (alicloudclient.AlicloudStsClient, error) {
			f.alicloudCalls = append(f.alicloudCalls, stsCall{region, key, secret})
			if f.aliProviderErr != nil {
				return nil, f.aliProviderErr
			}
			return &fakeAlicloudSts{account: f.aliAccount, err: f.aliCallErr}, nil
		},
	)
}

func secretCreds(provider string, data map[string]string) *CredentialsOutput {
	return &CredentialsOutput{
		Provider: provider,
		Secret:   &CredentialsSecret{SecretName: "s", SecretNamespace: "ns", CredentialsData: data},
	}
}

func wiCreds(provider string, wi *CredentialsWorkloadIdentity) *CredentialsOutput {
	return &CredentialsOutput{Provider: provider, WorkloadIdentity: wi}
}

const (
	pAws       = string(cloudcontrolv1beta1.ProviderAws)
	pAzure     = string(cloudcontrolv1beta1.ProviderAzure)
	pGcp       = string(cloudcontrolv1beta1.ProviderGCP)
	pOpenStack = string(cloudcontrolv1beta1.ProviderOpenStack)
	pAlicloud  = string(cloudcontrolv1beta1.ProviderAlicloud)
)

func TestCredentialsResolverResolve(t *testing.T) {
	tests := []struct {
		name    string
		fixture resolverFixture
		creds   *CredentialsOutput
		region  string

		want        *cloudcontrolv1beta1.SubscriptionInfo
		wantErrs    []string // all must be contained in the error message
		wantAwsCall []stsCall
		wantAliCall []stsCall
	}{
		// success - secret
		{
			name:    "aws secret",
			fixture: resolverFixture{awsAccount: "111122223333"},
			creds: secretCreds(pAws, map[string]string{
				CredentialKeyAccessKeyID:        "ak",
				CredentialKeyAwsSecretAccessKey: "sk",
			}),
			region:      "eu-west-1",
			want:        &cloudcontrolv1beta1.SubscriptionInfo{Aws: &cloudcontrolv1beta1.SubscriptionInfoAws{Account: "111122223333"}},
			wantAwsCall: []stsCall{{"eu-west-1", "ak", "sk"}},
		},
		{
			name: "azure secret",
			creds: secretCreds(pAzure, map[string]string{
				CredentialKeyAzureSubscriptionID: "sub",
				CredentialKeyAzureTenantID:       "ten",
			}),
			want: &cloudcontrolv1beta1.SubscriptionInfo{Azure: &cloudcontrolv1beta1.SubscriptionInfoAzure{SubscriptionId: "sub", TenantId: "ten"}},
		},
		{
			name: "gcp secret",
			creds: secretCreds(pGcp, map[string]string{
				CredentialKeyGcpServiceAccountJson: `{"type":"service_account","project_id":"my-project"}`,
			}),
			want: &cloudcontrolv1beta1.SubscriptionInfo{Gcp: &cloudcontrolv1beta1.SubscriptionInfoGcp{Project: "my-project"}},
		},
		{
			name: "openstack secret",
			creds: secretCreds(pOpenStack, map[string]string{
				CredentialKeyOpenStackDomainName: "dom",
				CredentialKeyOpenStackTenantName: "ten",
			}),
			want: &cloudcontrolv1beta1.SubscriptionInfo{OpenStack: &cloudcontrolv1beta1.SubscriptionInfoOpenStack{DomainName: "dom", TenantName: "ten"}},
		},
		{
			name:    "alicloud secret",
			fixture: resolverFixture{aliAccount: "196813200012"},
			creds: secretCreds(pAlicloud, map[string]string{
				CredentialKeyAccessKeyID:             "ak",
				CredentialKeyAlicloudAccessKeySecret: "sk",
			}),
			region:      "cn-hangzhou",
			want:        &cloudcontrolv1beta1.SubscriptionInfo{Alicloud: &cloudcontrolv1beta1.SubscriptionInfoAlicloud{AccountId: "196813200012"}},
			wantAliCall: []stsCall{{"", "ak", "sk"}},
		},
		{
			name:    "alicloud does not depend on region",
			fixture: resolverFixture{aliAccount: "196813200012"},
			creds: secretCreds(pAlicloud, map[string]string{
				CredentialKeyAccessKeyID:             "ak",
				CredentialKeyAlicloudAccessKeySecret: "sk",
			}),
			region:      "",
			want:        &cloudcontrolv1beta1.SubscriptionInfo{Alicloud: &cloudcontrolv1beta1.SubscriptionInfoAlicloud{AccountId: "196813200012"}},
			wantAliCall: []stsCall{{"", "ak", "sk"}},
		},

		// success - workload identity
		{
			name: "aws workload identity does not call sts",
			creds: wiCreds(pAws, &CredentialsWorkloadIdentity{
				Aws: &CredentialsWorkloadIdentityAws{Account: "444455556666"},
			}),
			region: "eu-west-1",
			want:   &cloudcontrolv1beta1.SubscriptionInfo{Aws: &cloudcontrolv1beta1.SubscriptionInfoAws{Account: "444455556666"}},
		},
		{
			name: "azure workload identity",
			creds: wiCreds(pAzure, &CredentialsWorkloadIdentity{
				Azure: &CredentialsWorkloadIdentityAzure{SubscriptionID: "sub", TenantID: "ten"},
			}),
			want: &cloudcontrolv1beta1.SubscriptionInfo{Azure: &cloudcontrolv1beta1.SubscriptionInfoAzure{SubscriptionId: "sub", TenantId: "ten"}},
		},
		{
			name: "gcp workload identity",
			creds: wiCreds(pGcp, &CredentialsWorkloadIdentity{
				Gcp: &CredentialsWorkloadIdentityGcp{Project: "wi-project"},
			}),
			want: &cloudcontrolv1beta1.SubscriptionInfo{Gcp: &cloudcontrolv1beta1.SubscriptionInfoGcp{Project: "wi-project"}},
		},

		// missing keys
		{
			name:     "aws secret keys missing are all collected",
			creds:    secretCreds(pAws, map[string]string{}),
			wantErrs: []string{CredentialKeyAccessKeyID, CredentialKeyAwsSecretAccessKey, "missing"},
		},
		{
			name: "aws secret keys empty are all collected",
			creds: secretCreds(pAws, map[string]string{
				CredentialKeyAccessKeyID:        "",
				CredentialKeyAwsSecretAccessKey: "",
			}),
			wantErrs: []string{CredentialKeyAccessKeyID, CredentialKeyAwsSecretAccessKey, "empty"},
		},
		{
			name: "aws secret swapped alicloud key name is missing",
			creds: secretCreds(pAws, map[string]string{
				CredentialKeyAccessKeyID:             "ak",
				CredentialKeyAlicloudAccessKeySecret: "sk",
			}),
			wantErrs: []string{CredentialKeyAwsSecretAccessKey},
		},
		{
			name:     "azure secret keys missing",
			creds:    secretCreds(pAzure, map[string]string{}),
			wantErrs: []string{CredentialKeyAzureSubscriptionID, CredentialKeyAzureTenantID},
		},
		{
			name: "azure secret one key empty",
			creds: secretCreds(pAzure, map[string]string{
				CredentialKeyAzureSubscriptionID: "sub",
				CredentialKeyAzureTenantID:       "",
			}),
			wantErrs: []string{CredentialKeyAzureTenantID, "empty"},
		},
		{
			name:     "gcp secret key missing",
			creds:    secretCreds(pGcp, map[string]string{}),
			wantErrs: []string{CredentialKeyGcpServiceAccountJson},
		},
		{
			name:     "gcp secret key empty",
			creds:    secretCreds(pGcp, map[string]string{CredentialKeyGcpServiceAccountJson: ""}),
			wantErrs: []string{CredentialKeyGcpServiceAccountJson, "empty"},
		},
		{
			name:     "gcp secret invalid json",
			creds:    secretCreds(pGcp, map[string]string{CredentialKeyGcpServiceAccountJson: "{not json"}),
			wantErrs: []string{"error parsing", CredentialKeyGcpServiceAccountJson},
		},
		{
			name:     "gcp secret json without project_id",
			creds:    secretCreds(pGcp, map[string]string{CredentialKeyGcpServiceAccountJson: `{"type":"service_account"}`}),
			wantErrs: []string{CredentialKeyGcpProjectID},
		},
		{
			name:     "gcp secret json with non-string project_id",
			creds:    secretCreds(pGcp, map[string]string{CredentialKeyGcpServiceAccountJson: `{"project_id":123}`}),
			wantErrs: []string{CredentialKeyGcpProjectID},
		},
		{
			name:     "gcp secret json with empty project_id",
			creds:    secretCreds(pGcp, map[string]string{CredentialKeyGcpServiceAccountJson: `{"project_id":""}`}),
			wantErrs: []string{CredentialKeyGcpProjectID},
		},
		{
			name:     "openstack secret keys missing",
			creds:    secretCreds(pOpenStack, map[string]string{}),
			wantErrs: []string{CredentialKeyOpenStackDomainName, CredentialKeyOpenStackTenantName},
		},
		{
			name: "openstack secret keys empty",
			creds: secretCreds(pOpenStack, map[string]string{
				CredentialKeyOpenStackDomainName: "",
				CredentialKeyOpenStackTenantName: "",
			}),
			wantErrs: []string{CredentialKeyOpenStackDomainName, CredentialKeyOpenStackTenantName, "empty"},
		},
		{
			name:     "alicloud secret keys missing",
			creds:    secretCreds(pAlicloud, map[string]string{}),
			wantErrs: []string{CredentialKeyAccessKeyID, CredentialKeyAlicloudAccessKeySecret},
		},
		{
			name: "alicloud secret key empty",
			creds: secretCreds(pAlicloud, map[string]string{
				CredentialKeyAccessKeyID:             "ak",
				CredentialKeyAlicloudAccessKeySecret: "",
			}),
			wantErrs: []string{CredentialKeyAlicloudAccessKeySecret, "empty"},
		},

		// empty workload identity values
		{
			name:     "aws workload identity empty account",
			creds:    wiCreds(pAws, &CredentialsWorkloadIdentity{Aws: &CredentialsWorkloadIdentityAws{}}),
			wantErrs: []string{"AWS account", "empty"},
		},
		{
			name:     "azure workload identity empty values are all collected",
			creds:    wiCreds(pAzure, &CredentialsWorkloadIdentity{Azure: &CredentialsWorkloadIdentityAzure{}}),
			wantErrs: []string{"subscription ID", "tenant ID"},
		},
		{
			name:     "gcp workload identity empty project",
			creds:    wiCreds(pGcp, &CredentialsWorkloadIdentity{Gcp: &CredentialsWorkloadIdentityGcp{}}),
			wantErrs: []string{"GCP project", "empty"},
		},

		// structural validation
		{
			name:     "nil credentials",
			creds:    nil,
			wantErrs: []string{"credentials are required"},
		},
		{
			name:     "neither secret nor workload identity",
			creds:    &CredentialsOutput{Provider: pAws},
			wantErrs: []string{"none is set"},
		},
		{
			name: "both secret and workload identity",
			creds: &CredentialsOutput{
				Provider:         pAws,
				Secret:           &CredentialsSecret{CredentialsData: map[string]string{}},
				WorkloadIdentity: &CredentialsWorkloadIdentity{Aws: &CredentialsWorkloadIdentityAws{Account: "1"}},
			},
			wantErrs: []string{"both are set"},
		},
		{
			name:     "unsupported provider",
			creds:    secretCreds("unknown", map[string]string{}),
			wantErrs: []string{"unsupported credentials provider", "unknown"},
		},
		{
			name:     "workload identity type mismatch aws provider with azure config",
			creds:    wiCreds(pAws, &CredentialsWorkloadIdentity{Azure: &CredentialsWorkloadIdentityAzure{SubscriptionID: "s", TenantID: "t"}}),
			wantErrs: []string{"does not match", pAws},
		},
		{
			name:     "workload identity type mismatch azure provider with aws config",
			creds:    wiCreds(pAzure, &CredentialsWorkloadIdentity{Aws: &CredentialsWorkloadIdentityAws{Account: "1"}}),
			wantErrs: []string{"does not match", pAzure},
		},
		{
			name:     "workload identity type mismatch gcp provider with no config",
			creds:    wiCreds(pGcp, &CredentialsWorkloadIdentity{}),
			wantErrs: []string{"does not match", pGcp},
		},
		{
			name:     "workload identity not supported for openstack",
			creds:    wiCreds(pOpenStack, &CredentialsWorkloadIdentity{}),
			wantErrs: []string{"not supported", pOpenStack},
		},
		{
			name:     "workload identity not supported for alicloud",
			creds:    wiCreds(pAlicloud, &CredentialsWorkloadIdentity{}),
			wantErrs: []string{"not supported", pAlicloud},
		},

		// STS failures
		{
			name:    "aws sts provider error",
			fixture: resolverFixture{awsProviderErr: errors.New("boom-provider")},
			creds: secretCreds(pAws, map[string]string{
				CredentialKeyAccessKeyID:        "ak",
				CredentialKeyAwsSecretAccessKey: "sk",
			}),
			region:      "r",
			wantErrs:    []string{"error creating AWS STS client", "boom-provider"},
			wantAwsCall: []stsCall{{"r", "ak", "sk"}},
		},
		{
			name:    "aws sts call error",
			fixture: resolverFixture{awsCallErr: errors.New("boom-call")},
			creds: secretCreds(pAws, map[string]string{
				CredentialKeyAccessKeyID:        "ak",
				CredentialKeyAwsSecretAccessKey: "sk",
			}),
			region:      "r",
			wantErrs:    []string{"GetCallerIdentity", "boom-call"},
			wantAwsCall: []stsCall{{"r", "ak", "sk"}},
		},
		{
			name:    "aws sts returns no account",
			fixture: resolverFixture{awsAccount: ""},
			creds: secretCreds(pAws, map[string]string{
				CredentialKeyAccessKeyID:        "ak",
				CredentialKeyAwsSecretAccessKey: "sk",
			}),
			region:      "r",
			wantErrs:    []string{"returned no account"},
			wantAwsCall: []stsCall{{"r", "ak", "sk"}},
		},
		{
			name:    "alicloud sts provider error",
			fixture: resolverFixture{aliProviderErr: errors.New("boom-provider")},
			creds: secretCreds(pAlicloud, map[string]string{
				CredentialKeyAccessKeyID:             "ak",
				CredentialKeyAlicloudAccessKeySecret: "sk",
			}),
			wantErrs:    []string{"error creating AliCloud STS client", "boom-provider"},
			wantAliCall: []stsCall{{"", "ak", "sk"}},
		},
		{
			name:    "alicloud sts call error",
			fixture: resolverFixture{aliCallErr: errors.New("boom-call")},
			creds: secretCreds(pAlicloud, map[string]string{
				CredentialKeyAccessKeyID:             "ak",
				CredentialKeyAlicloudAccessKeySecret: "sk",
			}),
			wantErrs:    []string{"GetCallerIdentity", "boom-call"},
			wantAliCall: []stsCall{{"", "ak", "sk"}},
		},
		{
			name:    "alicloud sts returns no account",
			fixture: resolverFixture{aliAccount: ""},
			creds: secretCreds(pAlicloud, map[string]string{
				CredentialKeyAccessKeyID:             "ak",
				CredentialKeyAlicloudAccessKeySecret: "sk",
			}),
			wantErrs:    []string{"returned no account id"},
			wantAliCall: []stsCall{{"", "ak", "sk"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := tt.fixture
			r := f.resolver()

			got, err := r.Resolve(context.Background(), tt.creds, tt.region)

			if len(tt.wantErrs) > 0 {
				require.Error(t, err)
				assert.Nil(t, got)
				for _, e := range tt.wantErrs {
					assert.Contains(t, err.Error(), e)
				}
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
			}
			assert.Equal(t, tt.wantAwsCall, f.awsCalls, "aws sts provider calls")
			assert.Equal(t, tt.wantAliCall, f.alicloudCalls, "alicloud sts provider calls")
		})
	}
}

func TestCredentialsResolverIsStateless(t *testing.T) {
	f := &resolverFixture{awsAccount: "111122223333"}
	r := f.resolver()

	for _, region := range []string{"eu-west-1", "us-gov-west-1"} {
		got, err := r.Resolve(context.Background(), secretCreds(pAws, map[string]string{
			CredentialKeyAccessKeyID:        "ak",
			CredentialKeyAwsSecretAccessKey: "sk",
		}), region)
		require.NoError(t, err)
		assert.Equal(t, "111122223333", got.Aws.Account)
	}

	assert.Equal(t, []stsCall{{"eu-west-1", "ak", "sk"}, {"us-gov-west-1", "ak", "sk"}}, f.awsCalls)
}
