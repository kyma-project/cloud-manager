package awsnfsvolume

import (
	"context"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func kcpNfsInstanceWaitReady(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	if state.KcpNfsInstance == nil {
		// this should not happen, logical error, requeue just in case
		return composed.StopWithRequeueDelay(util.Timing.T10000ms()), ctx
	}

	readyCond := meta.FindStatusCondition(state.KcpNfsInstance.Status.Conditions, cloudcontrolv1beta1.ConditionTypeReady)

	if readyCond == nil {
		return composed.StopWithRequeueDelay(util.Timing.T1000ms()), ctx
	}

	if readyCond.Status == metav1.ConditionFalse {
		return composed.NewStatusPatcherComposed(state.ObjAsAwsNfsVolume()).
			MutateStatus(func(obj *cloudresourcesv1beta1.AwsNfsVolume) {
				meta.SetStatusCondition(&obj.Status.Conditions, metav1.Condition{
					Type:               cloudcontrolv1beta1.ConditionTypeReady,
					Status:             metav1.ConditionFalse,
					ObservedGeneration: obj.Generation,
					Reason:             cloudcontrolv1beta1.ReasonError,
					Message:            readyCond.Message,
				})
			}).
			OnSuccess(composed.RequeueAfter(util.Timing.T1000ms())).
			OnStatusChanged(composed.Log("KCP NfsInstance in error state")).
			Run(ctx, state.Cluster().K8sClient())
	}

	if readyCond.Status == metav1.ConditionTrue {
		return composed.NewStatusPatcherComposed(state.ObjAsAwsNfsVolume()).
			MutateStatus(func(obj *cloudresourcesv1beta1.AwsNfsVolume) {
				if len(state.KcpNfsInstance.Status.Hosts) > 0 {
					obj.Status.Server = state.KcpNfsInstance.Status.Hosts[0]
				}
				obj.Status.Capacity = state.KcpNfsInstance.Status.Capacity
			}).
			OnStatusChanged(composed.Log("KCP NfsInstance is ready")).
			OnSuccess(composed.Continue).
			Run(ctx, state.Cluster().K8sClient())
	}

	return composed.StopWithRequeueDelay(util.Timing.T1000ms()), ctx
}
