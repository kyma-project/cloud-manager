package manager

import (
	"context"
	"fmt"
	"os"

	gardenerapicore "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	"github.com/go-logr/logr"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	commongardener "github.com/kyma-project/cloud-manager/pkg/common/gardener"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/kyma-project/cloud-manager/pkg/external/infrastructuremanagerv1"
	scopeconfig "github.com/kyma-project/cloud-manager/pkg/kcp/scope/config"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ Factory = &skrManagerFactory{}

func NewScopeNotFoundError(err error) *ScopeNotFoundError {
	return &ScopeNotFoundError{err: err}
}

var _ error = &ScopeNotFoundError{}

type ScopeNotFoundError struct {
	err error
}

func (e *ScopeNotFoundError) Unwrap() error {
	return e.err
}

func (e *ScopeNotFoundError) Error() string {
	return fmt.Sprintf("Scope not found: %s", e.err.Error())
}

// RestConfigFactory builds a *rest.Config for a given SKR scope.
type RestConfigFactory interface {
	RestConfig(ctx context.Context, runtimeId string) (*rest.Config, error)
}

type Factory interface {
	CreateManager(ctx context.Context, kymaName string, logger logr.Logger, restConfigFactory RestConfigFactory) (SkrManager, *cloudcontrolv1beta1.Scope, error)
}

func NewFactory(kcpClient client.Reader, namespace string) Factory {
	return &skrManagerFactory{
		kcpClient: kcpClient,
		namespace: namespace,
	}
}

type skrManagerFactory struct {
	kcpClient client.Reader
	namespace string
}

func (f *skrManagerFactory) CreateManager(ctx context.Context, kymaName string, logger logr.Logger, restConfigFactory RestConfigFactory) (SkrManager, *cloudcontrolv1beta1.Scope, error) {
	nn := types.NamespacedName{
		Namespace: f.namespace,
		Name:      kymaName,
	}
	scope := &cloudcontrolv1beta1.Scope{}
	err := f.kcpClient.Get(ctx, nn, scope)
	if apierrors.IsNotFound(err) {
		return nil, nil, NewScopeNotFoundError(err)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("error loading Scope for kyma %s: %w", nn, err)
	}

	restConfig, err := restConfigFactory.RestConfig(ctx, scope.Name)
	if err != nil {
		return nil, nil, fmt.Errorf("error building rest config for kyma %s: %w", kymaName, err)
	}

	mngr, err := New(restConfig, commonscheme.SkrScheme, klog.ObjectRef{
		Name:      kymaName,
		Namespace: f.namespace,
	}, logger)

	return mngr, scope, err
}

// NewKubeconfigRestConfigFactory returns a RestConfigFactory that reads a kubeconfig secret from KCP.
func NewKubeconfigRestConfigFactory(kcpClient client.Reader, namespace string) RestConfigFactory {
	return &kubeconfigRestConfigFactory{kcpClient: kcpClient, namespace: namespace}
}

// kubeconfigRestConfigFactory builds a *rest.Config from a kubeconfig secret on KCP.
type kubeconfigRestConfigFactory struct {
	kcpClient client.Reader
	namespace string
}

func (f *kubeconfigRestConfigFactory) RestConfig(ctx context.Context, runtimeId string) (*rest.Config, error) {
	// ideally secret name and key should come from the GardenerCluster using util.ExtractGardenerClusterSummary
	// but as legacy and since it's fixed so far we can keep it hard-coded like this
	secretName := fmt.Sprintf("kubeconfig-%s", runtimeId)
	key := "config"

	secret := &corev1.Secret{}
	if err := f.kcpClient.Get(ctx, types.NamespacedName{
		Namespace: f.namespace,
		Name:      secretName,
	}, secret); err != nil {
		return nil, fmt.Errorf("error getting kubeconfig secret: %w", err)
	}
	b, ok := secret.Data[key]
	if !ok {
		return nil, fmt.Errorf("the kubeconfig secret %s does not have the 'config' key", secretName)
	}
	cc, err := clientcmd.NewClientConfigFromBytes(b)
	if err != nil {
		return nil, fmt.Errorf("error loading kubeconfig: %w", err)
	}
	restConfig, err := cc.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("error getting rest config from kubeconfig: %w", err)
	}
	return restConfig, nil
}

// NewOIDCRestConfigFactory returns a RestConfigFactory that builds a *rest.Config from
// Gardener Shoot metadata and a projected OIDC token file.
func NewOIDCRestConfigFactory(kcpClient client.Reader, namespace, tokenPath string) RestConfigFactory {
	return &oidcRestConfigFactory{kcpClient: kcpClient, tokenPath: tokenPath, namespace: namespace}
}

// oidcRestConfigFactory builds a *rest.Config from Gardener Shoot metadata and a projected OIDC token.
type oidcRestConfigFactory struct {
	kcpClient client.Reader
	tokenPath string
	namespace string
}

func (f *oidcRestConfigFactory) RestConfig(ctx context.Context, runtimeId string) (*rest.Config, error) {
	gc := &infrastructuremanagerv1.GardenerCluster{}
	if err := f.kcpClient.Get(ctx, types.NamespacedName{
		Namespace: f.namespace,
		Name:      runtimeId,
	}, gc); err != nil {
		return nil, fmt.Errorf("error getting kubeconfig secret: %w", err)
	}

	shootName := gc.Spec.Shoot.Name

	gardenOut, err := commongardener.CreateGardenerClient(ctx, commongardener.CreateGardenerClientInput{
		KcpClient:                 f.kcpClient,
		GardenerFallbackNamespace: scopeconfig.ScopeConfig.GardenerNamespace,
	})
	if err != nil {
		return nil, fmt.Errorf("error creating Gardener client: %w", err)
	}

	shoot := &gardenerapicore.Shoot{}
	if err := gardenOut.Client.Get(ctx, types.NamespacedName{
		Namespace: gardenOut.Namespace,
		Name:      shootName,
	}, shoot); err != nil {
		return nil, fmt.Errorf("error getting Shoot %s/%s: %w", gardenOut.Namespace, shootName, err)
	}

	apiServerURL := ""
	for _, addr := range shoot.Status.AdvertisedAddresses {
		if addr.Name == "external" {
			apiServerURL = addr.URL
			break
		}
	}
	if apiServerURL == "" {
		return nil, fmt.Errorf("shoot %s/%s has no external advertised address", gardenOut.Namespace, shootName)
	}

	cmName := shootName + ".ca-cluster"
	cm := &corev1.ConfigMap{}
	if err := gardenOut.Client.Get(ctx, types.NamespacedName{
		Namespace: gardenOut.Namespace,
		Name:      cmName,
	}, cm); err != nil {
		return nil, fmt.Errorf("error getting CA ConfigMap %s/%s: %w", gardenOut.Namespace, cmName, err)
	}
	caData := []byte(cm.Data["ca.crt"])
	if len(caData) == 0 {
		return nil, fmt.Errorf("CA ConfigMap %s/%s has no ca.crt", gardenOut.Namespace, cmName)
	}

	tokenBytes, err := os.ReadFile(f.tokenPath)
	if err != nil {
		return nil, fmt.Errorf("error reading OIDC token from %s: %w", f.tokenPath, err)
	}

	return &rest.Config{
		Host:        apiServerURL,
		BearerToken: string(tokenBytes),
		CAData:      caData,
	}, nil
}
