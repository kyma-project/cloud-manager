package awsnfsvolume

import (
	"context"

	"github.com/google/uuid"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/util"
)

func updateId(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	if composed.MarkedForDeletionPredicate(ctx, state) {
		return nil, ctx
	}

	if state.ObjAsAwsNfsVolume().Status.Id != "" {
		return nil, ctx
	}

	id := uuid.NewString()

	if state.ObjAsAwsNfsVolume().Labels == nil {
		state.ObjAsAwsNfsVolume().Labels = map[string]string{}
	}
	state.ObjAsAwsNfsVolume().Labels[cloudresourcesv1beta1.LabelId] = id

	_, err := composed.PatchObjMergeLabels(ctx, state.ObjAsAwsNfsVolume(), state.Cluster().K8sClient(), map[string]string{cloudresourcesv1beta1.LabelId: id})
	if err != nil {
		return composed.LogErrorAndReturn(err, "Error updating SKR AwsNfsVolume with ID label", composed.StopWithRequeue, ctx)
	}

	return composed.NewStatusPatcherComposed(state.ObjAsAwsNfsVolume()).
		MutateStatus(func(obj *cloudresourcesv1beta1.AwsNfsVolume) {
			obj.Status.Id = id
		}).
		OnFailure(
			composed.Log("Error updating SKR AwsNfsVolume status with ID label"),
			composed.RequeueAfter(util.Timing.T100ms()),
		).
		OnStatusChanged(composed.Log("SKR AwsNfsVolume updated with ID status")).
		OnSuccess(composed.Continue).
		Run(ctx, state.Cluster().K8sClient())
}
