package subscription

import (
	"context"

	"github.com/kyma-project/cloud-manager/pkg/composed"
	awsconfig "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/config"
	"github.com/kyma-project/cloud-manager/pkg/util"
)

func statusSaveOnCreate(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	sp := composed.NewStatusPatcherComposed(state.ObjAsSubscription())

	// Subscription has no shoot, so no region is known. The anchor region of the configured
	// AWS partition is used for the AWS STS call, the other providers ignore it.
	info, err := state.credentialsResolver.Resolve(ctx, state.credentials, awsconfig.AwsConfig.AnchorRegion())
	if err != nil {
		composed.LoggerFromCtx(ctx).Error(err, "Error resolving gardener cloud credentials")

		state.ObjAsSubscription().SetStatusInvalidBinding(err.Error())
		state.ObjAsSubscription().Status.Provider = state.provider

		// retry after a fixed delay so a fixed binding or a recovered STS endpoint heals without manual action
		return sp.
			OnFailure(
				composed.Log("Error patching status for Subscription with error processing credentials"),
				composed.Requeue,
			).
			OnSuccess(composed.RequeueAfter(util.Timing.T300000ms())).
			Run(ctx, state.Cluster().K8sClient())
	}

	state.ObjAsSubscription().Status.Provider = state.provider
	state.ObjAsSubscription().Status.SubscriptionInfo = info
	state.ObjAsSubscription().SetStatusReady()

	return sp.
		OnFailure(composed.Log("Error patching status for Subscription with ready status")).
		Run(ctx, state.Cluster().K8sClient())
}
