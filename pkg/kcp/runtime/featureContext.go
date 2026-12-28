package runtime

import (
	"context"

	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/external/infrastructuremanagerv1"
	"github.com/kyma-project/cloud-manager/pkg/feature"
)

func featureContextLoadFromRuntime(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)
	rt := state.ObjAsRuntime()

	ctx = feature.ContextBuilderFromCtx(ctx).
		Provider(rt.Spec.Shoot.Provider.Type).
		BrokerPlan(rt.Labels[infrastructuremanagerv1.LabelKymaBrokerPlanName]).
		Shoot(rt.Labels[infrastructuremanagerv1.LabelKymaShootName]).
		GlobalAccount(rt.Labels[infrastructuremanagerv1.LabelKymaGlobalAccountID]).
		SubAccount(rt.Labels[infrastructuremanagerv1.LabelKymaSubaccountID]).
		Region(rt.Labels[infrastructuremanagerv1.LabelKymaRegion]).
		Kyma(rt.Name).
		Build(ctx)

	return nil, ctx
}
