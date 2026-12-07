package awsnfsvolume

import (
	"context"
	"fmt"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func pvDelete(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	if !composed.MarkedForDeletionPredicate(ctx, st) {
		return nil, ctx
	}

	if state.Volume == nil {
		return nil, ctx
	}

	if !state.Volume.DeletionTimestamp.IsZero() {
		return nil, ctx
	}

	err := state.Cluster().K8sClient().Delete(ctx, state.Volume)
	if err != nil {
		return composed.NewStatusPatcherComposed(state.ObjAsAwsNfsVolume()).
			MutateStatus(func(obj *cloudresourcesv1beta1.AwsNfsVolume) {
				obj.Status.State = cloudresourcesv1beta1.StateError
				meta.SetStatusCondition(&obj.Status.Conditions, metav1.Condition{
					Type:               cloudresourcesv1beta1.ConditionTypeReady,
					Status:             metav1.ConditionFalse,
					ObservedGeneration: obj.Generation,
					Reason:             cloudresourcesv1beta1.ReasonError,
					Message:            fmt.Sprintf("Error deleting PersistentVolume: %s", err.Error()),
				})
			}).
			OnSuccess(composed.RequeueAfter(util.Timing.T1000ms())).
			Run(ctx, state.Cluster().K8sClient())
	}

	return composed.StopWithRequeue, ctx
}
