package nfsinstance

import (
	"context"
	"fmt"

	nfsinstancetypes "github.com/kyma-project/cloud-manager/pkg/kcp/nfsinstance/types"
	"github.com/kyma-project/cloud-manager/pkg/util"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func ipRangeLoad(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(nfsinstancetypes.State)
	logger := composed.LoggerFromCtx(ctx)

	logger = composed.LoggerFromCtx(ctx).WithValues(
		"ipRange", fmt.Sprintf("%s/%s", state.Obj().GetNamespace(), state.ObjAsNfsInstance().Spec.IpRange.Name),
	)
	ctx = composed.LoggerIntoCtx(ctx, logger)

	ipRange := &cloudcontrolv1beta1.IpRange{}
	err := state.Cluster().K8sClient().Get(ctx, types.NamespacedName{
		Namespace: state.Obj().GetNamespace(),
		Name:      state.ObjAsNfsInstance().Spec.IpRange.Name,
	}, ipRange)

	if client.IgnoreNotFound(err) != nil {
		return composed.LogErrorAndReturn(err, "Error loading referred IpRange", composed.StopWithRequeue, ctx)
	}

	// IpRange does not exist
	if apierrors.IsNotFound(err) {
		return composed.NewStatusPatcherComposed(state.ObjAsNfsInstance()).
			MutateStatus(func(obj *cloudcontrolv1beta1.NfsInstance) {
				obj.Status.State = cloudcontrolv1beta1.StateError
				meta.SetStatusCondition(obj.Conditions(), metav1.Condition{
					Type:    cloudcontrolv1beta1.ConditionTypeReady,
					Status:  metav1.ConditionFalse,
					Reason:  cloudcontrolv1beta1.ReasonMissingDependency,
					Message: fmt.Sprintf("Referred IpRange %s/%s does not exist", state.Obj().GetNamespace(), state.ObjAsNfsInstance().Spec.IpRange.Name),
				})
			}).
			OnSuccess(composed.RequeueAfter(util.Timing.T60000ms())).
			OnStatusChanged(composed.Log("Referred IpRange does not exist")).
			Run(ctx, state.Cluster().K8sClient())
	}

	// wait IpRange is ready
	readyCond := meta.FindStatusCondition(ipRange.Status.Conditions, cloudcontrolv1beta1.ConditionTypeReady)
	if readyCond == nil || readyCond.Status != metav1.ConditionTrue {
		return composed.NewStatusPatcherComposed(state.ObjAsNfsInstance()).
			MutateStatus(func(obj *cloudcontrolv1beta1.NfsInstance) {
				meta.SetStatusCondition(obj.Conditions(), metav1.Condition{
					Type:               cloudcontrolv1beta1.ConditionTypeReady,
					Status:             metav1.ConditionFalse,
					ObservedGeneration: obj.Generation,
					Reason:             cloudcontrolv1beta1.ReasonWaitingDependency,
					Message:            fmt.Sprintf("IpRange %s/%s is not ready", state.Obj().GetNamespace(), state.ObjAsNfsInstance().Spec.IpRange.Name),
				})
			}).
			OnStatusChanged(composed.Log("Waiting IpRange to become ready")).
			OnSuccess(composed.RequeueAfter(util.Timing.T10000ms())).
			Run(ctx, state.Cluster().K8sClient())
	}

	//Store ready IPRange into the state object.
	state.SetIpRange(ipRange)

	return nil, ctx
}
