package nfsinstance

import (
	"context"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func validateIpRangeSubnets(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	if len(state.IpRange().Status.Subnets) > 0 {
		return nil, ctx
	}

	return composed.NewStatusPatcherComposed(state.ObjAsNfsInstance()).
		MutateStatus(func(obj *cloudcontrolv1beta1.NfsInstance) {
			obj.Status.State = cloudcontrolv1beta1.StateError
			meta.SetStatusCondition(&obj.Status.Conditions, metav1.Condition{
				Type:               cloudcontrolv1beta1.ConditionTypeReady,
				Status:             metav1.ConditionFalse,
				ObservedGeneration: obj.Generation,
				Reason:             cloudcontrolv1beta1.ReasonValidationFailed,
				Message:            "IpRange has zero subnets, and at least one is needed",
			})
		}).
		OnSuccess(composed.RequeueAfter(util.Timing.T60000ms())).
		OnStatusChanged(composed.Log("IpRange has zero subnets, and at least one is needed")).
		Run(ctx, state.Cluster().K8sClient())
}
