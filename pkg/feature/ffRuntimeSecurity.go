package feature

import cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"

const (
	runtimeSecurityAwsFlagName   = "runtimeSecurityAws"
	runtimeSecurityAzureFlagName = "runtimeSecurityAzure"
	runtimeSecurityGcpFlagName   = "runtimeSecurityGcp"
)

var RuntimeSecurityAws = newProviderGate(runtimeSecurityAwsFlagName, cloudcontrolv1beta1.ProviderAws)
var RuntimeSecurityAzure = newProviderGate(runtimeSecurityAzureFlagName, cloudcontrolv1beta1.ProviderAzure)
var RuntimeSecurityGcp = newProviderGate(runtimeSecurityGcpFlagName, cloudcontrolv1beta1.ProviderGCP)
