package awsnfsvolume

import (
	"context"

	"github.com/kyma-project/cloud-manager/api"
	"github.com/kyma-project/cloud-manager/pkg/util"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
)

func pvCreate(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)
	logger := composed.LoggerFromCtx(ctx)

	if composed.MarkedForDeletionPredicate(ctx, state) {
		return nil, ctx
	}
	if state.Volume != nil {
		return nil, ctx
	}

	kcpCondReady := meta.FindStatusCondition(state.KcpNfsInstance.Status.Conditions, cloudcontrolv1beta1.ConditionTypeReady)
	if kcpCondReady == nil {
		// not yet ready, PV will be created only once KCP NfsInstance is ready
		return nil, ctx
	}

	pv := &corev1.PersistentVolume{
		Namespace:   state.Obj().GetNamespace(),
		Name:        getVolumeName(state.ObjAsAwsNfsVolume()),
		Labels:      getVolumeLabels(state.ObjAsAwsNfsVolume()),
		Annotations: getVolumeAnnotations(state.ObjAsAwsNfsVolume()),
		Finalizers: []string{
			api.CommonFinalizerDeletionHook,
		},
		Spec: corev1.PersistentVolumeSpec{
			Capacity: corev1.ResourceList{
				"storage": state.ObjAsAwsNfsVolume().Spec.Capacity,
			},
			PersistentVolumeSource: corev1.PersistentVolumeSource{
				NFS: &corev1.NFSVolumeSource{
					Server:   state.ObjAsAwsNfsVolume().Status.Server,
					Path:     "/",
					ReadOnly: false,
				},
			},
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
		},
	}
	err := state.Cluster().K8sClient().Create(ctx, pv)

	if apierrors.IsAlreadyExists(err) {
		return composed.StopWithRequeueDelay(util.Timing.T100ms()), ctx
	}
	if err != nil {
		return composed.LogErrorAndReturn(err, "Error creating PV for AwsNfsVolume", composed.StopWithRequeueDelay(util.Timing.T100ms()), ctx)
	}

	logger.Info("PV for AwsNfsVolume created")

	return nil, ctx
}
