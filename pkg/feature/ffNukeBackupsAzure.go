package feature

import (
	"context"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const nukeBackupsAzureFlagName = "nukeBackupsAzure"

// FFNukeBackupsAzure is on where nfsBackup is on for azure, or where its own key is.
// Listing its own key in the disabled features turns it off; listing nfsBackup turns off only that arm.
var FFNukeBackupsAzure = &behaviorGate{
	key:         nukeBackupsAzureFlagName,
	title:       "Backup cleanup on Azure",
	description: "Deleting the Azure backups left behind when a Kyma cluster is deleted. Also on wherever nfsBackup is on for azure.",
	evaluate:    nukeBackupsAzureValue,
	actsOn:      []cloudcontrolv1beta1.ProviderType{cloudcontrolv1beta1.ProviderAzure},
}

func nukeBackupsAzureValue(e *engine, ctx context.Context) bool {
	azureCtx := withProvider(ctx, string(cloudcontrolv1beta1.ProviderAzure))
	if e.value(azureCtx, nukeBackupsAzureFlagName) {
		return true
	}
	if e.isDisabled(nukeBackupsAzureFlagName) {
		return false
	}
	return e.value(azureCtx, types.FeatureNfsBackup)
}
