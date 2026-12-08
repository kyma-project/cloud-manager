package nfsinstance

import (
	"context"

	efstypes "github.com/aws/aws-sdk-go-v2/service/efs/types"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func waitEfsDeleted(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)
	logger := composed.LoggerFromCtx(ctx)

	if state.efs == nil {
		return nil, ctx
	}
	if state.efs.LifeCycleState == efstypes.LifeCycleStateDeleted {
		logger.Info("The EFS is in the deleted state")
		return nil, ctx
	}

	if state.efs.LifeCycleState == efstypes.LifeCycleStateError {
		return composed.NewStatusPatcherComposed(state.ObjAsNfsInstance()).
			MutateStatus(func(obj *cloudcontrolv1beta1.NfsInstance) {
				meta.SetStatusCondition(&obj.Status.Conditions, metav1.Condition{
					Type:               cloudcontrolv1beta1.ConditionTypeReady,
					Status:             metav1.ConditionFalse,
					ObservedGeneration: obj.Generation,
					Reason:             cloudcontrolv1beta1.ReasonCloudProviderError,
					Message:            "EFS in error state",
				})
			}).
			OnSuccess(composed.RequeueAfter(util.Timing.T300000ms())).
			OnStatusChanged(composed.Log("EFS in error state while deleting")).
			Run(ctx, state.Cluster().K8sClient())
	}

	return composed.StopWithRequeueDelay(util.Timing.T10000ms()), ctx
}
