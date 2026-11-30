package feature

import (
	"context"
	"strings"

	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const apiDisabledFlagName = "apiDisabled"

var ApiDisabled = &apiDisabledInfo{}

type apiDisabledInfo struct{}

func (f *apiDisabledInfo) Value(ctx context.Context) bool {
	ffCtx := MustContextFromCtx(ctx)
	if strings.Contains(
		util.CastInterfaceToString(ffCtx.GetCustom()[types.KeyAllKindGroups]),
		"cloudresources.cloud-resources.kyma-project.io",
	) {
		return false
	}
	v := provider.BoolVariation(ctx, apiDisabledFlagName, false)
	return v
}

func FeatureForObjectEnabledPredicate(obj client.Object) composed.Predicate {
	return func(ctx context.Context, state composed.State) bool {
		cctx := ContextBuilderFromCtx(ctx).
			FeatureFromObject(obj, state.Cluster().Scheme()).
			Build(ctx)
		disabled := ApiDisabled.Value(cctx)
		return !disabled
	}
}
