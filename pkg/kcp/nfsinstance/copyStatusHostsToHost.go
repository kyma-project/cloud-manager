package nfsinstance

import (
	"context"

	"github.com/elliotchance/pie/v2"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	nfsinstancetypes "github.com/kyma-project/cloud-manager/pkg/kcp/nfsinstance/types"
)

func copyStatusHostsToHost(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(nfsinstancetypes.State)

	if state.ObjAsNfsInstance().Status.Host != "" && state.ObjAsNfsInstance().Status.Path != "" {
		return nil, ctx
	}

	return composed.NewStatusPatcherComposed(state.ObjAsNfsInstance()).
		MutateStatus(func(obj *cloudcontrolv1beta1.NfsInstance) {
			if state.Scope().Spec.Provider == cloudcontrolv1beta1.ProviderAws && len(obj.Status.Hosts) > 0 {
				obj.Status.Host = pie.First(obj.Status.Hosts)
				obj.Status.Path = "/"
			} else if state.Scope().Spec.Provider == cloudcontrolv1beta1.ProviderGCP && len(obj.Status.Hosts) > 0 {
				obj.Status.Host = pie.First(obj.Status.Hosts)
				obj.Status.Path = obj.Spec.Instance.Gcp.FileShareName
			}

		}).
		OnFailure(composed.Log("Error patching NfsInstance status after copying hosts to host")).
		OnSuccess(composed.Continue).
		Run(ctx, state.Cluster().K8sClient())
}
