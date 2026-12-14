package feature

import cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"

const nukeBackupsGcpFlagName = "nukeBackupsGcp"

var FFNukeBackupsGcp = newProviderGate(nukeBackupsGcpFlagName, cloudcontrolv1beta1.ProviderGCP)
