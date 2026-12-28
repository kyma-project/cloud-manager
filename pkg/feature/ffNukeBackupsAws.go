package feature

import cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"

const nukeBackupsAwsFlagName = "nukeBackupsAws"

var FFNukeBackupsAws = newProviderGate(nukeBackupsAwsFlagName, cloudcontrolv1beta1.ProviderAws)
