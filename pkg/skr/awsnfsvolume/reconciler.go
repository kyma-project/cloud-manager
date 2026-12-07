package awsnfsvolume

import (
	"context"
	"fmt"

	"github.com/kyma-project/cloud-manager/pkg/util"
	ctrl "sigs.k8s.io/controller-runtime"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/skr/common/defaultiprange"
	skrruntime "github.com/kyma-project/cloud-manager/pkg/skr/runtime/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

func NewReconcilerFactory() skrruntime.ReconcilerFactory {
	return &reconcilerFactory{}
}

type reconcilerFactory struct {
}

func (f *reconcilerFactory) New(args skrruntime.ReconcilerArguments) reconcile.Reconciler {
	return &reconciler{
		factory: newStateFactory(
			composed.NewStateFactory(composed.NewStateClusterFromCluster(args.SkrCluster)),
			args.ScopeProvider,
			composed.NewStateClusterFromCluster(args.KcpCluster),
		),
	}
}

type reconciler struct {
	factory *stateFactory
}

func (r *reconciler) Reconcile(ctx context.Context, request reconcile.Request) (reconcile.Result, error) {
	if Ignore.ShouldIgnoreKey(request) {
		return ctrl.Result{}, nil
	}

	state, err := r.factory.NewState(ctx, request)
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("error creating AwsNfsVolume state: %w", err)
	}
	action := r.newAction()

	return composed.Handling().
		WithMetrics("awsnfsvolume", util.RequestObjToString(request)).
		WithNoLog().
		Handle(action(ctx, state))
}

func (r *reconciler) newAction() composed.Action {
	return composed.ComposeActions(
		"crAwsNfsVolumeMain",
		feature.LoadFeatureContextFromObj(&cloudresourcesv1beta1.AwsNfsVolume{}),
		composed.LoadObj,

		statusProcessingOrDeleting,

		defaultiprange.New(),

		pvLoad,
		pvValidateOwner,

		pvcLoad,
		pvcValidateOwner,

		updateId,
		kcpNfsInstanceLoad,

		sanitizeReleasedVolume,

		composed.If(
			composed.NotMarkedForDeletionPredicate,
			addFinalizer,
			kcpNfsInstanceCreate,
			kcpNfsInstanceWaitReady,
			pvCreate,
			pvcCreate,
			requeueWaitKcpStatus,
			updateStatus,
			composed.StopAndForgetAction,
		),

		composed.If(
			composed.MarkedForDeletionPredicate,
			removePersistenceVolumeClaimFinalizer,
			pvcDelete,
			waitPVCDeleted,

			removePersistenceVolumeFinalizer,
			pvDelete,
			waitPvDeleted,

			kcpNfsInstanceDelete,
			waitKcpNfsInstanceDeleted,

			removeFinalizer,

			composed.StopAndForgetAction,
		),
	)
}
