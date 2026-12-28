package scope

import (
	"context"

	"github.com/elliotchance/pie/v2"
	gardenerapicore "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/common"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"k8s.io/utils/ptr"
)

func scopeCreateGcp(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	// just create the scope with GCP specifics, the ensureScopeCommonFields will set common values
	scope := &cloudcontrolv1beta1.Scope{
		Spec: cloudcontrolv1beta1.ScopeSpec{
			Scope: cloudcontrolv1beta1.ScopeInfo{
				Gcp: &cloudcontrolv1beta1.GcpScope{
					Project:    state.subscriptionInfo.Gcp.Project,
					VpcNetwork: common.GardenerVpcName(state.shootNamespace, state.shootName),
					Network: cloudcontrolv1beta1.GcpNetwork{
						Nodes:    ptr.Deref(state.shoot.Spec.Networking.Nodes, ""),
						Pods:     ptr.Deref(state.shoot.Spec.Networking.Pods, ""),
						Services: ptr.Deref(state.shoot.Spec.Networking.Services, ""),
					},
					Workers: pie.Map(state.shoot.Spec.Provider.Workers, func(w gardenerapicore.Worker) cloudcontrolv1beta1.GcpWorkers {
						return cloudcontrolv1beta1.GcpWorkers{
							Zones: w.Zones,
						}
					}),
				},
			},
		},
	}

	// Preserve loaded obj resource version before getting overwritten by newly created scope
	if st.Obj() != nil && st.Obj().GetName() != "" {
		scope.ResourceVersion = st.Obj().GetResourceVersion()
	}
	state.SetObj(scope)

	return nil, ctx
}
