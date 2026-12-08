package nfsinstance

import (
	"context"
	"fmt"

	efstypes "github.com/aws/aws-sdk-go-v2/service/efs/types"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func waitMountTargetsDeleted(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)
	logger := composed.LoggerFromCtx(ctx)

	for _, mt := range state.mountTargets {
		if mt.LifeCycleState == efstypes.LifeCycleStateDeleting {
			logger.Info("Waiting mount targets get deleted")
			return composed.StopWithRequeueDelay(util.Timing.T10000ms()), ctx
		}
	}

	// if any mount target left in error state, set error condition and stopAndForget
	for _, mt := range state.mountTargets {
		if mt.LifeCycleState == efstypes.LifeCycleStateError {
			return composed.NewStatusPatcherComposed(state.ObjAsNfsInstance()).
				MutateStatus(func(obj *cloudcontrolv1beta1.NfsInstance) {
					meta.SetStatusCondition(&obj.Status.Conditions, metav1.Condition{
						Type:               cloudcontrolv1beta1.ConditionTypeReady,
						Status:             metav1.ConditionFalse,
						ObservedGeneration: obj.Generation,
						Reason:             cloudcontrolv1beta1.ReasonCloudProviderError,
						Message:            fmt.Sprintf("Mount target %s in error state", ptr.Deref(mt.MountTargetId, "")),
					})
				}).
				OnSuccess(composed.RequeueAfter(util.Timing.T300000ms())).
				OnStatusChanged(composed.Log("AWS NfsInstance mount target in error state after delete")).
				Run(ctx, state.Cluster().K8sClient())
		}
	}

	return nil, ctx
}
