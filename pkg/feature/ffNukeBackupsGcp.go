package feature

import cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"

const nukeBackupsGcpFlagName = "nukeBackupsGcp"

var FFNukeBackupsGcp = newProviderGate(nukeBackupsGcpFlagName,
	"Backup cleanup on GCP",
	"Deleting the GCP backups left behind when a Kyma cluster is deleted",
	cloudcontrolv1beta1.ProviderGCP,
)
