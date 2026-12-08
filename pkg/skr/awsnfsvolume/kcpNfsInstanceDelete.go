package awsnfsvolume

import (
	"context"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func kcpNfsInstanceDelete(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	if !composed.MarkedForDeletionPredicate(ctx, st) {
		return nil, ctx
	}

	if state.KcpNfsInstance == nil || composed.IsMarkedForDeletion(state.KcpNfsInstance) {
		// already marked for deletion
		return nil, ctx
	}

	err := state.KcpCluster.K8sClient().Delete(ctx, state.KcpNfsInstance)
	if err != nil {
		logger := composed.LoggerFromCtx(ctx)
		logger.Error(err, "Error deleting KCP NfsInstance for AwsNfsVolume")

		return composed.NewStatusPatcherComposed(state.ObjAsAwsNfsVolume()).
			MutateStatus(func(obj *cloudresourcesv1beta1.AwsNfsVolume) {
				obj.Status.State = cloudresourcesv1beta1.StateError
				meta.SetStatusCondition(obj.Conditions(), metav1.Condition{
					Type:               cloudresourcesv1beta1.ConditionTypeReady,
					Status:             metav1.ConditionFalse,
					ObservedGeneration: obj.Generation,
					Reason:             cloudresourcesv1beta1.ReasonError,
					Message:            "Error deleting KcpNfsInstance",
				})
			}).
			OnSuccess(composed.RequeueAfter(util.Timing.T1000ms())).
			Run(ctx, state.Cluster().K8sClient())
	}

	return nil, ctx
}
