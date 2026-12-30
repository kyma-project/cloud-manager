package feature

import cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"

const nukeBackupsAwsFlagName = "nukeBackupsAws"

var FFNukeBackupsAws = newProviderGate(nukeBackupsAwsFlagName,
	"Backup cleanup on AWS",
	"Deleting the AWS backups left behind when a Kyma cluster is deleted",
	cloudcontrolv1beta1.ProviderAws,
)
