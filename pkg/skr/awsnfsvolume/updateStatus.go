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

func updateStatus(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	if state.KcpNfsInstance == nil {
		// it's deleted
		return nil, ctx
	}

	kcpCondReady := meta.FindStatusCondition(state.KcpNfsInstance.Status.Conditions, cloudcontrolv1beta1.ConditionTypeReady)

	p := composed.NewStatusPatcherComposed(state.ObjAsAwsNfsVolume())
	p.MutateStatus(func(obj *cloudresourcesv1beta1.AwsNfsVolume) {
		if kcpCondReady.Status == metav1.ConditionTrue {
			obj.Status.State = cloudresourcesv1beta1.StateReady
		} else {
			obj.Status.State = cloudresourcesv1beta1.StateError
		}
		meta.SetStatusCondition(&obj.Status.Conditions, metav1.Condition{
			Type:               kcpCondReady.Type,
			Status:             kcpCondReady.Status,
			ObservedGeneration: obj.Generation,
			Reason:             kcpCondReady.Reason,
			Message:            kcpCondReady.Message,
		})
	})

	if kcpCondReady.Status == metav1.ConditionTrue {
		p.OnSuccess(composed.Forget)
		p.OnStatusChanged(composed.Log("AwsNfsVolume is ready"))
	} else {
		p.OnSuccess(composed.RequeueAfter(util.Timing.T1000ms()))
	}

	return p.Run(ctx, state.Cluster().K8sClient())
}
