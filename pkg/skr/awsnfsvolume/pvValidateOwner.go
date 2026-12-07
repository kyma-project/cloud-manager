package awsnfsvolume

import (
	"context"
	"fmt"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func pvValidateOwner(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	if composed.MarkedForDeletionPredicate(ctx, st) {
		return nil, ctx
	}
	if state.Volume == nil {
		return nil, ctx
	}

	parentName, parentNameExists := state.Volume.Labels[cloudresourcesv1beta1.LabelNfsVolName]
	parentNamespace, parentNamespaceExists := state.Volume.Labels[cloudresourcesv1beta1.LabelNfsVolNS]
	if parentNameExists && parentNamespaceExists && parentName == state.ObjAsAwsNfsVolume().Name && parentNamespace == state.ObjAsAwsNfsVolume().Namespace {
		return nil, ctx
	}

	return composed.NewStatusPatcherComposed(state.ObjAsAwsNfsVolume()).
		MutateStatus(func(obj *cloudresourcesv1beta1.AwsNfsVolume) {
			obj.Status.State = cloudresourcesv1beta1.StateError
			meta.SetStatusCondition(&obj.Status.Conditions, metav1.Condition{
				Type:               cloudresourcesv1beta1.ConditionTypeReady,
				Status:             metav1.ConditionFalse,
				ObservedGeneration: obj.Generation,
				Reason:             cloudresourcesv1beta1.ReasonConfigurationError,
				Message:            fmt.Sprintf("Desired PV(%s) already exists with different owner", state.Volume.Name),
			})
		}).
		OnSuccess(composed.Forget).
		Run(ctx, state.Cluster().K8sClient())
}
