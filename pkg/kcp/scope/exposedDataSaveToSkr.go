package scope

import (
	"context"

	"github.com/elliotchance/pie/v2"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	skrruntimeconfig "github.com/kyma-project/cloud-manager/pkg/skr/runtime/config"
	skrmanager "github.com/kyma-project/cloud-manager/pkg/skr/runtime/manager"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	ctrlclient "sigs.k8s.io/controller-runtime/pkg/client"
)

func exposedDataSaveToSkr(ctx context.Context, st composed.State) (error, context.Context) {
	state := st.(*State)

	var restCfgFactory skrmanager.RestConfigFactory
	namespace := state.gardenerClusterSummary.Namespace // "kcp-system"
	if skrruntimeconfig.IsOIDC() {
		restCfgFactory = skrmanager.NewOIDCRestConfigFactory(state.Cluster().ApiReader(), namespace, skrruntimeconfig.SkrRuntimeConfig.OidcTokenPath)
	} else {
		restCfgFactory = skrmanager.NewKubeconfigRestConfigFactory(state.Cluster().ApiReader(), namespace)
	}

	restConfig, err := restCfgFactory.RestConfig(ctx, state.gardenerCluster.GetName())
	if err != nil {
		return composed.LogErrorAndReturn(err, "Error creating rest config", composed.StopWithRequeue, ctx)
	}

	skrClient, err := ctrlclient.New(restConfig, ctrlclient.Options{Scheme: commonscheme.SkrScheme})
	if err != nil {
		return composed.LogErrorAndReturn(err, "Error creating k8s skr client", composed.StopWithRequeue, ctx)
	}

	// create the kyma-system namespace if it doesn't exist
	ns := &corev1.Namespace{}
	err = skrClient.Get(ctx, types.NamespacedName{
		Name: "kyma-system",
	}, ns)
	if ctrlclient.IgnoreNotFound(err) != nil {
		return composed.LogErrorAndReturn(err, "Error getting kyma-system namespace", composed.StopWithRequeue, ctx)
	}
	if err != nil {
		ns = &corev1.Namespace{
			Name: "kyma-system",
		}
		err = skrClient.Create(ctx, ns)
		if ctrlclient.IgnoreAlreadyExists(err) != nil {
			return composed.LogErrorAndReturn(err, "Error creating kyma-system namespace", composed.StopWithRequeue, ctx)
		}
	}

	cmName := types.NamespacedName{
		Namespace: "kyma-system",
		Name:      "kyma-info",
	}

	cm := &corev1.ConfigMap{}
	err = skrClient.Get(ctx, cmName, cm)
	if apierrors.IsNotFound(err) {
		cm = &corev1.ConfigMap{
			Namespace: cmName.Namespace,
			Name:      cmName.Name,
		}
	} else if err != nil {
		return composed.LogErrorAndReturn(err, "Error loading SKR ConfigMap", composed.StopWithRequeue, ctx)
	}

	if cm.Data == nil {
		cm.Data = make(map[string]string)
	}
	cm.Data["cloud.natGatewayIps"] = pie.Join(state.ObjAsScope().Status.ExposedData.NatGatewayIps, ", ")

	if cm.ResourceVersion == "" {
		err := skrClient.Create(ctx, cm)
		if err != nil {
			return composed.LogErrorAndReturn(err, "Error creating SKR ConfigMap", composed.StopWithRequeue, ctx)
		}
	} else {
		err := skrClient.Update(ctx, cm)
		if err != nil {
			return composed.LogErrorAndReturn(err, "Error updating SKR ConfigMap", composed.StopWithRequeue, ctx)
		}
	}

	return nil, ctx
}
