package feature

import cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"

const (
	runtimeSecurityAwsFlagName   = "runtimeSecurityAws"
	runtimeSecurityAzureFlagName = "runtimeSecurityAzure"
	runtimeSecurityGcpFlagName   = "runtimeSecurityGcp"
)

var RuntimeSecurityAws = newProviderGate(runtimeSecurityAwsFlagName,
	"Runtime security on AWS",
	"Runtime security for AWS runtimes",
	cloudcontrolv1beta1.ProviderAws,
)
var RuntimeSecurityAzure = newProviderGate(runtimeSecurityAzureFlagName,
	"Runtime security on Azure",
	"Runtime security for Azure runtimes",
	cloudcontrolv1beta1.ProviderAzure,
)
var RuntimeSecurityGcp = newProviderGate(runtimeSecurityGcpFlagName,
	"Runtime security on GCP",
	"Runtime security for GCP runtimes",
	cloudcontrolv1beta1.ProviderGCP,
)
