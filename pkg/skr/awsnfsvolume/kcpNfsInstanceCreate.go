package awsnfsvolume

import (
	"context"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/common"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func kcpNfsInstanceCreate(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)
	logger := composed.LoggerFromCtx(ctx)

	if composed.MarkedForDeletionPredicate(ctx, st) {
		// SKR IpRange is marked for deletion, do not create mirror in KCP
		return nil, ctx
	}

	if state.KcpNfsInstance != nil {
		// mirror IpRange in KCP is already created
		return nil, ctx
	}

	state.KcpNfsInstance = &cloudcontrolv1beta1.NfsInstance{
		Name:      state.ObjAsAwsNfsVolume().Status.Id,
		Namespace: state.KymaRef.Namespace,
		Labels: map[string]string{
			cloudcontrolv1beta1.LabelKymaName:        state.KymaRef.Name,
			cloudcontrolv1beta1.LabelRemoteName:      state.ObjAsAwsNfsVolume().Name,
			cloudcontrolv1beta1.LabelRemoteNamespace: state.ObjAsAwsNfsVolume().Namespace,
			common.LabelKymaModule:                   common.FieldOwner,
		},
		Spec: cloudcontrolv1beta1.NfsInstanceSpec{
			RemoteRef: cloudcontrolv1beta1.RemoteRef{
				Namespace: state.ObjAsAwsNfsVolume().Namespace,
				Name:      state.ObjAsAwsNfsVolume().Name,
			},
			IpRange: cloudcontrolv1beta1.IpRangeRef{
				Name: state.SkrIpRange.Status.Id,
			},
			Scope: cloudcontrolv1beta1.ScopeRef{
				Name: state.KymaRef.Name,
			},
			Instance: cloudcontrolv1beta1.NfsInstanceInfo{
				Aws: &cloudcontrolv1beta1.NfsInstanceAws{
					PerformanceMode: cloudcontrolv1beta1.AwsPerformanceMode(state.ObjAsAwsNfsVolume().Spec.PerformanceMode),
					Throughput:      cloudcontrolv1beta1.AwsThroughputMode(state.ObjAsAwsNfsVolume().Spec.Throughput),
				},
			},
		},
	}

	err := state.KcpCluster.K8sClient().Create(ctx, state.KcpNfsInstance)
	if err != nil {
		logger.Error(err, "Error creating KCP NfsInstance for AwsNfsVolume")
		return composed.NewStatusPatcherComposed(state.ObjAsAwsNfsVolume()).
			MutateStatus(func(obj *cloudresourcesv1beta1.AwsNfsVolume) {
				obj.Status.State = cloudresourcesv1beta1.StateError
				meta.SetStatusCondition(&obj.Status.Conditions, metav1.Condition{
					Type:               cloudresourcesv1beta1.ConditionTypeReady,
					Status:             metav1.ConditionFalse,
					ObservedGeneration: obj.Generation,
					Reason:             cloudresourcesv1beta1.ReasonError,
					Message:            "Error creating NFS instance",
				})
			}).
			OnSuccess(composed.RequeueAfter(util.Timing.T1000ms())).
			Run(ctx, state.Cluster().K8sClient())
	}

	return nil, ctx
}
