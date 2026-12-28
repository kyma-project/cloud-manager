package gardener

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hashicorp/go-multierror"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	alicloudclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/alicloud/client"
	awsclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/client"
	"k8s.io/utils/ptr"
)

// CredentialsResolver turns loaded Gardener credentials into the provider
// subscription identity (AWS account, Azure tenant/subscription, GCP project,
// OpenStack domain/tenant, AliCloud account). It returns plain errors and leaves
// requeue and status policy to the caller.
type CredentialsResolver interface {
	// Resolve returns SubscriptionInfo with exactly the field matching creds.Provider set.
	// The region is used only for the AWS STS call, other providers ignore it.
	Resolve(ctx context.Context, creds *CredentialsOutput, region string) (*cloudcontrolv1beta1.SubscriptionInfo, error)
}

// NewCredentialsResolver creates a resolver that holds no per-reconcile state. The STS
// providers create a new client on each call from the credentials being resolved.
func NewCredentialsResolver(
	awsStsProvider awsclient.GardenClientProvider[awsclient.AwsStsClient],
	alicloudStsProvider awsclient.GardenClientProvider[alicloudclient.AlicloudStsClient],
) CredentialsResolver {
	return &credentialsResolver{
		awsStsProvider:      awsStsProvider,
		alicloudStsProvider: alicloudStsProvider,
	}
}

type credentialsResolver struct {
	awsStsProvider      awsclient.GardenClientProvider[awsclient.AwsStsClient]
	alicloudStsProvider awsclient.GardenClientProvider[alicloudclient.AlicloudStsClient]
}

var _ CredentialsResolver = (*credentialsResolver)(nil)

func (r *credentialsResolver) Resolve(ctx context.Context, creds *CredentialsOutput, region string) (*cloudcontrolv1beta1.SubscriptionInfo, error) {
	if creds == nil {
		return nil, errors.New("credentials are required")
	}
	hasSecret := creds.Secret != nil
	hasWorkloadIdentity := creds.WorkloadIdentity != nil
	if hasSecret && hasWorkloadIdentity {
		return nil, errors.New("credentials must have either secret or workload identity, but both are set")
	}
	if !hasSecret && !hasWorkloadIdentity {
		return nil, errors.New("credentials must have either secret or workload identity, but none is set")
	}

	switch creds.Provider {
	case string(cloudcontrolv1beta1.ProviderAws):
		return r.resolveAws(ctx, creds, region)
	case string(cloudcontrolv1beta1.ProviderAzure):
		return r.resolveAzure(creds)
	case string(cloudcontrolv1beta1.ProviderGCP):
		return r.resolveGcp(creds)
	case string(cloudcontrolv1beta1.ProviderOpenStack):
		return r.resolveOpenStack(creds)
	case string(cloudcontrolv1beta1.ProviderAlicloud):
		return r.resolveAlicloud(ctx, creds)
	default:
		return nil, fmt.Errorf("unsupported credentials provider: %q", creds.Provider)
	}
}

func (r *credentialsResolver) resolveAws(ctx context.Context, creds *CredentialsOutput, region string) (*cloudcontrolv1beta1.SubscriptionInfo, error) {
	if wi := creds.WorkloadIdentity; wi != nil {
		if wi.Aws == nil {
			return nil, workloadIdentityMismatch(creds.Provider)
		}
		if err := requireValues(namedValue{"workload identity AWS account", wi.Aws.Account}); err != nil {
			return nil, err
		}
		return &cloudcontrolv1beta1.SubscriptionInfo{
			Aws: &cloudcontrolv1beta1.SubscriptionInfoAws{Account: wi.Aws.Account},
		}, nil
	}

	data := creds.Secret.CredentialsData
	if err := requireKeys(data, CredentialKeyAccessKeyID, CredentialKeyAwsSecretAccessKey); err != nil {
		return nil, err
	}
	client, err := r.awsStsProvider(ctx, region, data[CredentialKeyAccessKeyID], data[CredentialKeyAwsSecretAccessKey])
	if err != nil {
		return nil, fmt.Errorf("error creating AWS STS client: %w", err)
	}
	out, err := client.GetCallerIdentity(ctx)
	if err != nil {
		return nil, fmt.Errorf("error calling AWS STS GetCallerIdentity: %w", err)
	}
	account := ""
	if out != nil {
		account = ptr.Deref(out.Account, "")
	}
	if account == "" {
		return nil, errors.New("AWS STS GetCallerIdentity returned no account")
	}
	return &cloudcontrolv1beta1.SubscriptionInfo{
		Aws: &cloudcontrolv1beta1.SubscriptionInfoAws{Account: account},
	}, nil
}

func (r *credentialsResolver) resolveAzure(creds *CredentialsOutput) (*cloudcontrolv1beta1.SubscriptionInfo, error) {
	if wi := creds.WorkloadIdentity; wi != nil {
		if wi.Azure == nil {
			return nil, workloadIdentityMismatch(creds.Provider)
		}
		if err := requireValues(
			namedValue{"workload identity Azure subscription ID", wi.Azure.SubscriptionID},
			namedValue{"workload identity Azure tenant ID", wi.Azure.TenantID},
		); err != nil {
			return nil, err
		}
		return &cloudcontrolv1beta1.SubscriptionInfo{
			Azure: &cloudcontrolv1beta1.SubscriptionInfoAzure{
				TenantId:       wi.Azure.TenantID,
				SubscriptionId: wi.Azure.SubscriptionID,
			},
		}, nil
	}

	data := creds.Secret.CredentialsData
	if err := requireKeys(data, CredentialKeyAzureSubscriptionID, CredentialKeyAzureTenantID); err != nil {
		return nil, err
	}
	return &cloudcontrolv1beta1.SubscriptionInfo{
		Azure: &cloudcontrolv1beta1.SubscriptionInfoAzure{
			TenantId:       data[CredentialKeyAzureTenantID],
			SubscriptionId: data[CredentialKeyAzureSubscriptionID],
		},
	}, nil
}

func (r *credentialsResolver) resolveGcp(creds *CredentialsOutput) (*cloudcontrolv1beta1.SubscriptionInfo, error) {
	if wi := creds.WorkloadIdentity; wi != nil {
		if wi.Gcp == nil {
			return nil, workloadIdentityMismatch(creds.Provider)
		}
		if err := requireValues(namedValue{"workload identity GCP project", wi.Gcp.Project}); err != nil {
			return nil, err
		}
		return &cloudcontrolv1beta1.SubscriptionInfo{
			Gcp: &cloudcontrolv1beta1.SubscriptionInfoGcp{Project: wi.Gcp.Project},
		}, nil
	}

	data := creds.Secret.CredentialsData
	if err := requireKeys(data, CredentialKeyGcpServiceAccountJson); err != nil {
		return nil, err
	}
	saJson := map[string]any{}
	if err := json.Unmarshal([]byte(data[CredentialKeyGcpServiceAccountJson]), &saJson); err != nil {
		return nil, fmt.Errorf("error parsing %s: %w", CredentialKeyGcpServiceAccountJson, err)
	}
	project, _ := saJson[CredentialKeyGcpProjectID].(string)
	if project == "" {
		return nil, fmt.Errorf("%s has no %s", CredentialKeyGcpServiceAccountJson, CredentialKeyGcpProjectID)
	}
	return &cloudcontrolv1beta1.SubscriptionInfo{
		Gcp: &cloudcontrolv1beta1.SubscriptionInfoGcp{Project: project},
	}, nil
}

func (r *credentialsResolver) resolveOpenStack(creds *CredentialsOutput) (*cloudcontrolv1beta1.SubscriptionInfo, error) {
	if creds.WorkloadIdentity != nil {
		return nil, unsupportedWorkloadIdentity(creds.Provider)
	}

	data := creds.Secret.CredentialsData
	if err := requireKeys(data, CredentialKeyOpenStackDomainName, CredentialKeyOpenStackTenantName); err != nil {
		return nil, err
	}
	return &cloudcontrolv1beta1.SubscriptionInfo{
		OpenStack: &cloudcontrolv1beta1.SubscriptionInfoOpenStack{
			DomainName: data[CredentialKeyOpenStackDomainName],
			TenantName: data[CredentialKeyOpenStackTenantName],
		},
	}, nil
}

func (r *credentialsResolver) resolveAlicloud(ctx context.Context, creds *CredentialsOutput) (*cloudcontrolv1beta1.SubscriptionInfo, error) {
	if creds.WorkloadIdentity != nil {
		return nil, unsupportedWorkloadIdentity(creds.Provider)
	}

	data := creds.Secret.CredentialsData
	if err := requireKeys(data, CredentialKeyAccessKeyID, CredentialKeyAlicloudAccessKeySecret); err != nil {
		return nil, err
	}
	// AliCloud STS GetCallerIdentity is account-global and uses the central endpoint, so no region is needed.
	client, err := r.alicloudStsProvider(ctx, "", data[CredentialKeyAccessKeyID], data[CredentialKeyAlicloudAccessKeySecret])
	if err != nil {
		return nil, fmt.Errorf("error creating AliCloud STS client: %w", err)
	}
	accountId, err := client.GetCallerIdentity(ctx)
	if err != nil {
		return nil, fmt.Errorf("error calling AliCloud STS GetCallerIdentity: %w", err)
	}
	if accountId == "" {
		return nil, errors.New("AliCloud STS GetCallerIdentity returned no account id")
	}
	return &cloudcontrolv1beta1.SubscriptionInfo{
		Alicloud: &cloudcontrolv1beta1.SubscriptionInfoAlicloud{AccountId: accountId},
	}, nil
}

func workloadIdentityMismatch(provider string) error {
	return fmt.Errorf("workload identity target system type does not match credentials provider %q", provider)
}

func unsupportedWorkloadIdentity(provider string) error {
	return fmt.Errorf("workload identity is not supported for provider %q", provider)
}

// requireKeys returns a multierror with every key that is missing from data or has an empty value.
func requireKeys(data map[string]string, keys ...string) error {
	var result error
	for _, k := range keys {
		v, ok := data[k]
		if !ok {
			result = multierror.Append(result, fmt.Errorf("credentials secret key %q is missing", k))
		} else if v == "" {
			result = multierror.Append(result, fmt.Errorf("credentials secret key %q is empty", k))
		}
	}
	return result
}

type namedValue struct {
	name  string
	value string
}

// requireValues returns a multierror with every named value that is empty.
func requireValues(values ...namedValue) error {
	var result error
	for _, v := range values {
		if v.value == "" {
			result = multierror.Append(result, fmt.Errorf("%s is empty", v.name))
		}
	}
	return result
}
