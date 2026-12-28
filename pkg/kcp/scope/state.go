package scope

import (
	gardenertypes "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	commongardener "github.com/kyma-project/cloud-manager/pkg/common/gardener"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	gcpclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/client"
	scopetypes "github.com/kyma-project/cloud-manager/pkg/kcp/scope/types"
	skrruntime "github.com/kyma-project/cloud-manager/pkg/skr/runtime"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type StateFactory interface {
	NewState(req ctrl.Request) *State
}

func NewStateFactory(
	baseStateFactory composed.StateFactory,
	activeSkrCollection skrruntime.ActiveSkrCollection,
	credentialsResolver commongardener.CredentialsResolver,
	gcpServiceUsageClientProvider gcpclient.ClientProvider[gcpclient.ServiceUsageClient],
) StateFactory {
	return &stateFactory{
		baseStateFactory:              baseStateFactory,
		activeSkrCollection:           activeSkrCollection,
		credentialsResolver:           credentialsResolver,
		gcpServiceUsageClientProvider: gcpServiceUsageClientProvider,
	}
}

type stateFactory struct {
	baseStateFactory              composed.StateFactory
	activeSkrCollection           skrruntime.ActiveSkrCollection
	credentialsResolver           commongardener.CredentialsResolver
	gcpServiceUsageClientProvider gcpclient.ClientProvider[gcpclient.ServiceUsageClient]
}

func (f *stateFactory) NewState(req ctrl.Request) *State {
	baseState := f.baseStateFactory.NewState(req.NamespacedName, &cloudcontrolv1beta1.Scope{})

	return newState(
		baseState,
		f.activeSkrCollection,
		f.credentialsResolver,
		f.gcpServiceUsageClientProvider,
	)
}

// =====================================================================

func newState(
	baseState composed.State,
	activeSkrCollection skrruntime.ActiveSkrCollection,
	credentialsResolver commongardener.CredentialsResolver,
	gcpServiceUsageClientProvider gcpclient.ClientProvider[gcpclient.ServiceUsageClient],
) *State {
	return &State{
		State:                         baseState,
		activeSkrCollection:           activeSkrCollection,
		credentialsResolver:           credentialsResolver,
		gcpServiceUsageClientProvider: gcpServiceUsageClientProvider,
	}
}

var _ scopetypes.State = &State{}

type State struct {
	composed.State

	activeSkrCollection skrruntime.ActiveSkrCollection

	gardenerCluster        *unstructured.Unstructured
	gardenerClusterSummary *util.GardenerClusterSummary

	shootName      string
	shootNamespace string

	gardenerClient client.Client

	provider cloudcontrolv1beta1.ProviderType
	shoot    *gardenertypes.Shoot

	credentials      *commongardener.CredentialsOutput
	subscriptionInfo *cloudcontrolv1beta1.SubscriptionInfo

	kcpNetworkKyma *cloudcontrolv1beta1.Network

	credentialsResolver           commongardener.CredentialsResolver
	gcpServiceUsageClientProvider gcpclient.ClientProvider[gcpclient.ServiceUsageClient]

	nuke *cloudcontrolv1beta1.Nuke
}

func (s *State) ObjAsScope() *cloudcontrolv1beta1.Scope {
	return s.Obj().(*cloudcontrolv1beta1.Scope)
}

func (s *State) KcpNetworkKyma() *cloudcontrolv1beta1.Network {
	return s.kcpNetworkKyma
}
