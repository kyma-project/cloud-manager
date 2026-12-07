package awsnfsvolume

import (
	"context"

	"github.com/kyma-project/cloud-manager/api"
	"github.com/kyma-project/cloud-manager/pkg/composed"
)

func removeFinalizer(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)
	logger := composed.LoggerFromCtx(ctx)

	if !composed.MarkedForDeletionPredicate(ctx, state) {
		return nil, ctx
	}

	removed, err := state.PatchObjRemoveFinalizer(ctx, api.CommonFinalizerDeletionHook)
	if err != nil {
		return composed.LogErrorAndReturn(err, "Error patching SKR AwsNfsVolume with finalizer removed", composed.StopWithRequeue, ctx)
	}

	if removed {
		logger.Info("Finalizer removed")
	}

	return composed.StopAndForget, ctx
}
