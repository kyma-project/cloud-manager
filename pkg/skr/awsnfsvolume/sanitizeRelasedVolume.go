package awsnfsvolume

import (
	"context"

	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/util"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// sanitizeReleasedVolume resets ClaimRef when PV phase is VolumeReleased.
// If PV is in status.Phase RELEASED, spec.claimRef has to be removed
// so the PV can transfer to status.Phase AVAILABLE
// and become ready to be attached to PVC
func sanitizeReleasedVolume(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	if composed.MarkedForDeletionPredicate(ctx, state) {
		return nil, ctx
	}

	if state.Volume == nil {
		return nil, ctx
	}

	if state.Volume.Status.Phase != corev1.VolumeReleased {
		return nil, ctx
	}

	if state.Volume.Spec.ClaimRef == nil {
		return nil, ctx
	}

	patch := client.MergeFrom(state.Volume.DeepCopy())
	state.Volume.Spec.ClaimRef = nil

	err := state.Cluster().K8sClient().Patch(ctx, state.Volume, patch)

	if err != nil {
		return composed.LogErrorAndReturn(err, "Error removing claimRef from PV", composed.StopWithRequeueDelay(util.Timing.T1000ms()), ctx)
	}

	return composed.StopWithRequeueDelay(util.Timing.T1000ms()), ctx
}
