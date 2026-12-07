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

func waitMountTargetsAvailable(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)
	logger := composed.LoggerFromCtx(ctx)

	actMap := util.NewDelayActIgnoreBuilder[efstypes.LifeCycleState](util.Ignore).
		Ignore(efstypes.LifeCycleStateDeleted).
		Delay(efstypes.LifeCycleStateCreating, efstypes.LifeCycleStateUpdating, efstypes.LifeCycleStateDeleting).
		Error(efstypes.LifeCycleStateError).
		Act(efstypes.LifeCycleStateAvailable).
		Build()

	var mtStates []string
	for _, mt := range state.mountTargets {
		mtStates = append(mtStates, fmt.Sprintf("{%s/%s/%s}",
			ptr.Deref(mt.MountTargetId, ""),
			ptr.Deref(mt.AvailabilityZoneName, ""),
			mt.LifeCycleState,
		))
	}
	logger.WithValues("mountTargetStates", fmt.Sprintf("%v", mtStates))

	for _, mt := range state.mountTargets {
		lll := logger.WithValues(
			"mountTargetId", mt.MountTargetId,
			"mountTargetZone", mt.AvailabilityZoneName,
			"mountTargetState", mt.LifeCycleState,
		)
		outcome := actMap.Case(mt.LifeCycleState)

		switch outcome {

		case util.Ignore:
			continue

		case util.Delay:
			return composed.StopWithRequeueDelay(util.Timing.T10000ms()), ctx

		case util.Error:
			return composed.NewStatusPatcherComposed(state.ObjAsNfsInstance()).
				MutateStatus(func(obj *cloudcontrolv1beta1.NfsInstance) {
					meta.SetStatusCondition(&obj.Status.Conditions, metav1.Condition{
						Type:               cloudcontrolv1beta1.ConditionTypeReady,
						Status:             metav1.ConditionFalse,
						ObservedGeneration: obj.Generation,
						LastTransitionTime: metav1.Time{},
						Reason:             cloudcontrolv1beta1.ReasonCloudProviderError,
						Message:            fmt.Sprintf("Mount target %s/%s in error state", ptr.Deref(mt.MountTargetId, ""), ptr.Deref(mt.AvailabilityZoneName, "")),
					})
				}).
				OnSuccess(composed.RequeueAfter(util.Timing.T300000ms())).
				OnStatusChanged(composed.Log("Mount target in error state")).
				Run(composed.LoggerIntoCtx(ctx, lll), state.Cluster().K8sClient())

		case util.Act:
			// it's available
			continue
		} // switch
	} // for

	return nil, ctx
}
