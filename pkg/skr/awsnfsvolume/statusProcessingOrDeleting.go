package awsnfsvolume

import (
	"context"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func statusProcessingOrDeleting(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	p := composed.NewStatusPatcherComposed(state.ObjAsAwsNfsVolume())
	if !p.IsStale() {
		return nil, ctx
	}

	return p.
		MutateStatus(func(obj *cloudresourcesv1beta1.AwsNfsVolume) {
			if composed.IsMarkedForDeletion(obj) {
				obj.Status.State = cloudresourcesv1beta1.StateDeleting
				meta.SetStatusCondition(obj.Conditions(), metav1.Condition{
					Type:               cloudresourcesv1beta1.ConditionTypeReady,
					Status:             metav1.ConditionFalse,
					ObservedGeneration: obj.Generation,
					Reason:             cloudresourcesv1beta1.ReasonDeleting,
					Message:            cloudresourcesv1beta1.ReasonDeleting,
				})
			} else {
				obj.Status.State = cloudresourcesv1beta1.StateProcessing
				meta.SetStatusCondition(obj.Conditions(), metav1.Condition{
					Type:               cloudresourcesv1beta1.ConditionTypeReady,
					Status:             metav1.ConditionUnknown,
					ObservedGeneration: obj.Generation,
					Reason:             cloudresourcesv1beta1.ReasonProcessing,
					Message:            cloudresourcesv1beta1.ReasonProcessing,
				})
			}
		}).
		OnSuccess(composed.Continue).
		Run(ctx, state.Cluster().K8sClient())
}
