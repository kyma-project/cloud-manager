package feature

import cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"

const Nfs41GcpFlagName = "nfs41Gcp"

var Nfs41Gcp = newGate(Nfs41GcpFlagName, cloudcontrolv1beta1.ProviderGCP)
