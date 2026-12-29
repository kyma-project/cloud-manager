package gardener

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws/arn"
	gardeneraws "github.com/gardener/gardener-extension-provider-aws/pkg/apis/aws/v1alpha1"
	gardenerazure "github.com/gardener/gardener-extension-provider-azure/pkg/apis/azure/v1alpha1"
	gardenergcp "github.com/gardener/gardener-extension-provider-gcp/pkg/apis/gcp/v1alpha1"
	gardenerapisecurity "github.com/gardener/gardener/pkg/apis/security/v1alpha1"
	"github.com/hashicorp/go-multierror"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/json"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type LoadGardenerCloudProviderCredentialsInput struct {
	Client      client.Client
	Namespace   string
	BindingName string
}

func (in LoadGardenerCloudProviderCredentialsInput) Validate() error {
	var result error
	if len(in.BindingName) == 0 {
		result = multierror.Append(result, errors.New("binding name is required"))
	}
	if len(in.Namespace) == 0 {
		result = multierror.Append(result, errors.New("namespace is required"))
	}
	if in.Client == nil {
		result = multierror.Append(result, errors.New("garden client is required"))
	}
	return result
}

type CredentialsOutput struct {
	Provider         string
	Secret           *CredentialsSecret
	WorkloadIdentity *CredentialsWorkloadIdentity
}

type CredentialsSecret struct {
	SecretName      string
	SecretNamespace string
	CredentialsData map[string]string
}

type CredentialsWorkloadIdentity struct {
	WorkloadIdentityName      string
	WorkloadIdentityNamespace string
	Aws                       *CredentialsWorkloadIdentityAws
	Azure                     *CredentialsWorkloadIdentityAzure
	Gcp                       *CredentialsWorkloadIdentityGcp
}

func (in *CredentialsWorkloadIdentity) Unmarshal(wi *gardenerapisecurity.WorkloadIdentity) error {
	switch wi.Spec.TargetSystem.Type {
	case string(cloudcontrolv1beta1.ProviderAws):
		in.Aws = &CredentialsWorkloadIdentityAws{
			Obj: &gardeneraws.WorkloadIdentityConfig{},
		}
		if err := json.Unmarshal(wi.Spec.TargetSystem.ProviderConfig.Raw, in.Aws.Obj); err != nil {
			return fmt.Errorf("unable to unmarshal AWS provider config: %w", err)
		}
		a, err := arn.Parse(in.Aws.Obj.RoleARN)
		if err != nil {
			return fmt.Errorf("AWS RoleARN parse error '%s': %w", in.Aws.Obj.RoleARN, err)
		}
		in.Aws.Account = a.AccountID

	case string(cloudcontrolv1beta1.ProviderAzure):
		in.Azure = &CredentialsWorkloadIdentityAzure{
			Obj: &gardenerazure.WorkloadIdentityConfig{},
		}
		if err := json.Unmarshal(wi.Spec.TargetSystem.ProviderConfig.Raw, in.Azure.Obj); err != nil {
			return fmt.Errorf("unable to unmarshal Azure provider config: %w", err)
		}
		in.Azure.SubscriptionID = in.Azure.Obj.SubscriptionID
		in.Azure.TenantID = in.Azure.Obj.TenantID

	case string(cloudcontrolv1beta1.ProviderGCP):
		in.Gcp = &CredentialsWorkloadIdentityGcp{
			Obj: &gardenergcp.WorkloadIdentityConfig{},
		}
		if err := json.Unmarshal(wi.Spec.TargetSystem.ProviderConfig.Raw, in.Gcp.Obj); err != nil {
			return fmt.Errorf("unable to unmarshal GCP provider config: %w", err)
		}
		in.Gcp.Project = in.Gcp.Obj.ProjectID

	default:
		return fmt.Errorf("unsupported target system type: %s", wi.Spec.TargetSystem.Type)
	}

	return nil
}

type CredentialsWorkloadIdentityAws struct {
	Obj     *gardeneraws.WorkloadIdentityConfig
	Account string
}

type CredentialsWorkloadIdentityAzure struct {
	Obj            *gardenerazure.WorkloadIdentityConfig
	TenantID       string
	SubscriptionID string
}

type CredentialsWorkloadIdentityGcp struct {
	Obj     *gardenergcp.WorkloadIdentityConfig
	Project string
}

func LoadGardenerCloudProviderCredentials(ctx context.Context, in LoadGardenerCloudProviderCredentialsInput) (*CredentialsOutput, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}

	credentialBinding := &gardenerapisecurity.CredentialsBinding{}
	err := in.Client.Get(ctx, types.NamespacedName{Namespace: in.Namespace, Name: in.BindingName}, credentialBinding)
	if err != nil {
		return nil, fmt.Errorf("error loading credential binding: %w", err)
	}
	out := &CredentialsOutput{
		Provider: credentialBinding.Provider.Type,
	}

	switch credentialBinding.CredentialsRef.Kind {
	case "Secret":
		out.Secret = &CredentialsSecret{
			SecretName:      credentialBinding.CredentialsRef.Name,
			SecretNamespace: credentialBinding.CredentialsRef.Namespace,
			CredentialsData: map[string]string{},
		}
		if out.Secret.SecretNamespace == "" {
			out.Secret.SecretNamespace = in.Namespace
		}
		secret := &corev1.Secret{}
		err = in.Client.Get(ctx, types.NamespacedName{Namespace: out.Secret.SecretNamespace, Name: out.Secret.SecretName}, secret)
		if err != nil {
			return nil, fmt.Errorf("error loading shoot secret: %w", err)
		}

		for k, v := range secret.Data {
			out.Secret.CredentialsData[k] = string(v)
		}

	case "WorkloadIdentity":
		out.WorkloadIdentity = &CredentialsWorkloadIdentity{
			WorkloadIdentityName:      credentialBinding.CredentialsRef.Name,
			WorkloadIdentityNamespace: credentialBinding.CredentialsRef.Namespace,
		}
		if out.WorkloadIdentity.WorkloadIdentityNamespace == "" {
			out.WorkloadIdentity.WorkloadIdentityNamespace = in.Namespace
		}
		wi := &gardenerapisecurity.WorkloadIdentity{}
		err = in.Client.Get(ctx, types.NamespacedName{Namespace: out.WorkloadIdentity.WorkloadIdentityNamespace, Name: out.WorkloadIdentity.WorkloadIdentityName}, wi)
		if err != nil {
			return nil, fmt.Errorf("error loading workload identity %s: %w", out.WorkloadIdentity.WorkloadIdentityName, err)
		}

		if err := out.WorkloadIdentity.Unmarshal(wi); err != nil {
			return nil, fmt.Errorf("error unmarshaling workload identity %s: %w", out.WorkloadIdentity.WorkloadIdentityName, err)
		}
	default:
		return nil, fmt.Errorf("unsupported CredentialsBinding credentialsRef kind: %s/%s", credentialBinding.CredentialsRef.APIVersion, credentialBinding.CredentialsRef.Kind)
	}

	return out, nil
}
