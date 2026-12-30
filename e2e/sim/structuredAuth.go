package sim

// Local types for the AuthenticationConfiguration ConfigMap written into the Gardener garden
// namespace before Shoot creation. The ConfigMap is referenced by the Shoot via
// spec.kubernetes.kubeAPIServer.structuredAuthentication.configMapName and consumed by
// the SKR's kube-apiserver to trust OIDC issuers.
//
// The struct layout mirrors what KIM writes in
// pkg/gardener/structuredauth/configmap.go so the sim stays in sync with prod behaviour.
// Using local types (like shootExtensions.go does for DNS/cert configs) avoids importing
// the KIM repo.
//
// config.yaml is serialised as YAML (not JSON) to match KIM's output format, as observed
// in structured-auth-config-* ConfigMaps on kyma-dev garden.

import (
	"context"
	"fmt"

	e2econfig "github.com/kyma-project/cloud-manager/e2e/config"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
)

// authenticationConfiguration is the top-level object serialised into config.yaml inside
// the structured-auth-config-{shootName} ConfigMap.
type authenticationConfiguration struct {
	APIVersion string             `json:"apiVersion"`
	Kind       string             `json:"kind"`
	JWT        []jwtAuthenticator `json:"jwt"`
}

type jwtAuthenticator struct {
	Issuer               jwtIssuer             `json:"issuer"`
	ClaimMappings        jwtClaimMappings      `json:"claimMappings"`
	ClaimValidationRules []claimValidationRule `json:"claimValidationRules,omitempty"`
}

type jwtIssuer struct {
	URL       string   `json:"url"`
	Audiences []string `json:"audiences"`
}

type jwtClaimMappings struct {
	Username prefixedClaim `json:"username"`
	Groups   prefixedClaim `json:"groups"`
}

// prefixedClaim supports either a plain claim+prefix mapping or a CEL expression.
type prefixedClaim struct {
	Claim      string  `json:"claim,omitempty"`
	Prefix     *string `json:"prefix,omitempty"`
	Expression string  `json:"expression,omitempty"`
}

type claimValidationRule struct {
	Expression string `json:"expression"`
	Message    string `json:"message"`
}

// structuredAuthConfigMapName returns the name KIM uses for the per-Shoot ConfigMap.
func structuredAuthConfigMapName(shootName string) string {
	return fmt.Sprintf("structured-auth-config-%s", shootName)
}

// createOrUpdateStructuredAuthConfigMap writes the AuthenticationConfiguration ConfigMap into
// the garden namespace, mirroring what KIM does in CreateOrUpdateStructuredAuthConfigMap.
// Two JWT entries are written:
//   - Entry 1: customer-facing OIDC authenticator (config.OidcIssuerUrl / OidcClientId)
//   - Entry 2: KCP IDP authenticator (config.KcpOidcIssuerUrl / KcpOidcAudience) — omitted
//     when KcpOidcIssuerUrl is empty so the sim works even without a configured KCP issuer.
func createOrUpdateStructuredAuthConfigMap(ctx context.Context, gardenClient client.Client, shootName, gardenNamespace string, cfg *e2econfig.ConfigType) error {
	emptyPrefix := ""
	jwt := []jwtAuthenticator{
		{
			Issuer: jwtIssuer{
				URL:       cfg.OidcIssuerUrl,
				Audiences: []string{cfg.OidcClientId},
			},
			ClaimMappings: jwtClaimMappings{
				Username: prefixedClaim{Claim: "sub", Prefix: &emptyPrefix},
				Groups:   prefixedClaim{Claim: "groups", Prefix: &emptyPrefix},
			},
		},
	}

	if cfg.KcpOidcIssuerUrl != "" {
		jwt = append(jwt, jwtAuthenticator{
			Issuer: jwtIssuer{
				URL:       cfg.KcpOidcIssuerUrl,
				Audiences: []string{cfg.KcpOidcAudience},
			},
			ClaimMappings: jwtClaimMappings{
				Username: prefixedClaim{Expression: `"system:kcp:" + claims.sub.split(":")[3]`},
				Groups:   prefixedClaim{Expression: `has(claims.groups) ? claims.groups : []`},
			},
			ClaimValidationRules: []claimValidationRule{
				{
					Expression: fmt.Sprintf(`claims.iss == "%s"`, cfg.KcpOidcIssuerUrl),
					Message:    "token must be issued by KCP",
				},
			},
		})
	}

	authCfg := authenticationConfiguration{
		APIVersion: "apiserver.config.k8s.io/v1beta1",
		Kind:       "AuthenticationConfiguration",
		JWT:        jwt,
	}

	data, err := yaml.Marshal(authCfg)
	if err != nil {
		return fmt.Errorf("marshalling AuthenticationConfiguration: %w", err)
	}

	cmName := structuredAuthConfigMapName(shootName)
	cm := &corev1.ConfigMap{}
	err = gardenClient.Get(ctx, types.NamespacedName{Namespace: gardenNamespace, Name: cmName}, cm)
	if apierrors.IsNotFound(err) {
		cm = &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Namespace: gardenNamespace,
				Name:      cmName,
			},
			Data: map[string]string{"config.yaml": string(data)},
		}
		return gardenClient.Create(ctx, cm)
	}
	if err != nil {
		return fmt.Errorf("getting structured auth ConfigMap: %w", err)
	}

	if cm.Data == nil {
		cm.Data = map[string]string{}
	}
	cm.Data["config.yaml"] = string(data)
	return gardenClient.Update(ctx, cm)
}

// deleteStructuredAuthConfigMap removes the per-Shoot AuthenticationConfiguration ConfigMap
// from the garden namespace. Called when the Shoot is being deleted, mirroring KIM's cleanup.
func deleteStructuredAuthConfigMap(ctx context.Context, gardenClient client.Client, shootName, gardenNamespace string) error {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: gardenNamespace,
			Name:      structuredAuthConfigMapName(shootName),
		},
	}
	return client.IgnoreNotFound(gardenClient.Delete(ctx, cm))
}
