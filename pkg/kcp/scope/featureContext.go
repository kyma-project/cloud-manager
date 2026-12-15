package scope

import (
	"context"

	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/feature"
)

func featureContextLoadFromScope(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	ctx = feature.ContextBuilderFromCtx(ctx).
		LoadFromScope(state.ObjAsScope()).
		Build(ctx)

	return nil, ctx
}
