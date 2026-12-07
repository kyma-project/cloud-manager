package awsnfsvolume

import (
	"context"

	"github.com/kyma-project/cloud-manager/api"
	"github.com/kyma-project/cloud-manager/pkg/composed"
)

func addFinalizer(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)
	logger := composed.LoggerFromCtx(ctx)

	if composed.MarkedForDeletionPredicate(ctx, state) {
		return nil, ctx
	}

	added, err := state.PatchObjAddFinalizer(ctx, api.CommonFinalizerDeletionHook)
	if err != nil {
		return composed.LogErrorAndReturn(err, "Error patching AwsNfsVolume with finalizer added", composed.StopWithRequeue, ctx)
	}

	if added {
		logger.Info("Added finalizer to SKR IpRange, requeue")
	}

	return nil, ctx
}
