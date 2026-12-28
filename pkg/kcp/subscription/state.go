package subscription

import (
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	commongardener "github.com/kyma-project/cloud-manager/pkg/common/gardener"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type StateFactory interface {
	NewState(req ctrl.Request) *State
}

func NewStateFactory(
	baseStateFactory composed.StateFactory,
	credentialsResolver commongardener.CredentialsResolver,
) StateFactory {
	return &stateFactory{
		baseStateFactory:    baseStateFactory,
		credentialsResolver: credentialsResolver,
	}
}

type stateFactory struct {
	baseStateFactory    composed.StateFactory
	credentialsResolver commongardener.CredentialsResolver
}

func (f *stateFactory) NewState(req ctrl.Request) *State {
	baseState := f.baseStateFactory.NewState(req.NamespacedName, &cloudcontrolv1beta1.Subscription{})

	return newState(
		baseState,
		f.credentialsResolver,
	)
}

// State ==================================

type State struct {
	composed.State

	credentialsResolver commongardener.CredentialsResolver

	gardenNamespace string
	gardenerClient  client.Client
	provider        cloudcontrolv1beta1.ProviderType
	credentials     *commongardener.CredentialsOutput

	resources map[schema.GroupVersionKind][]metav1.PartialObjectMetadata
}

func newState(
	baseState composed.State,
	credentialsResolver commongardener.CredentialsResolver,
) *State {
	return &State{
		State:               baseState,
		credentialsResolver: credentialsResolver,
	}
}

func (s *State) ObjAsSubscription() *cloudcontrolv1beta1.Subscription {
	return s.Obj().(*cloudcontrolv1beta1.Subscription)
}
