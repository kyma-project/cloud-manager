package feature

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/kyma-project/cloud-manager/pkg/composed"
)

func TestFeatureForObjectEnabledTruthTable(t *testing.T) {
	const (
		wafOnAws         = "waf: [aws]\n"
		wafOffAws        = "nfs: [aws]\n"
		certificateOnAws = "certificate: [aws]\n"
	)
	waf := &cloudresourcesv1beta1.WafPolicy{}

	tests := []struct {
		name        string
		obj         client.Object
		enabled     string
		provider    string
		plan        string
		want        bool
		gateDefects int
	}{
		{"feature on for the provider", waf, wafOnAws, "aws", "aws", true, 0},
		{"feature off for the provider", waf, wafOffAws, "aws", "aws", false, 0},
		{"feature on, trial", waf, wafOnAws, "aws", planTrial, false, 0},
		{"feature on, no provider", waf, wafOnAws, "", "aws", true, 0},
		{"feature off, no provider", waf, wafOffAws, "", "aws", false, 0},
		{"provider the object does not support", waf, wafOnAws, "gcp", "aws", false, 0},
		{"certificate on for the provider", &cloudresourcesv1beta1.Certificate{}, certificateOnAws, "aws", "aws", true, 0},
		{"prerequisite, any config", &cloudresourcesv1beta1.IpRange{}, wafOffAws, "aws", "aws", true, 0},
		{"prerequisite, trial", &cloudresourcesv1beta1.IpRange{}, wafOffAws, "aws", planTrial, false, 0},
		{"module has no toggle", &cloudresourcesv1beta1.CloudResources{}, wafOnAws, "aws", "aws", false, 1},
		{"module, trial", &cloudresourcesv1beta1.CloudResources{}, wafOnAws, "aws", planTrial, false, 0},
		{"object with no registered feature", &corev1.ConfigMap{}, wafOnAws, "aws", "aws", false, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, logs := newGateEngine(t, map[string]string{fileEnabled: tt.enabled})
			ctx := ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider(tt.provider).BrokerPlan(tt.plan) })

			assert.Equal(t, tt.want, objectPredicate(e, tt.obj)(ctx, newTestState(t)), fmt.Sprintf("%T", tt.obj))
			assert.Empty(t, logs.withEvent(EventMissingProvider))
			assert.Len(t, logs.withEvent(EventGateDefect), tt.gateDefects)
		})
	}
}

func TestFeatureForObjectEnabledReportsAGateDefectOncePerCaller(t *testing.T) {
	e, logs := newGateEngine(t, map[string]string{fileEnabled: "waf: [aws]\n"})
	ctx := ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("aws") })
	predicate := objectPredicate(e, &corev1.ConfigMap{})
	state := newTestState(t)

	for range 3 {
		predicate(ctx, state)
	}

	reported := logs.withEvent(EventGateDefect)
	require.Len(t, reported, 1)
	assert.Equal(t, "unknown", reported[0]["key"])
}

func newTestState(t *testing.T) composed.State {
	t.Helper()
	c := fake.NewClientBuilder().WithScheme(commonscheme.SkrScheme).Build()
	cluster := composed.NewStateCluster(c, c, nil, commonscheme.SkrScheme)
	return composed.NewStateFactory(cluster).NewState(types.NamespacedName{}, &cloudresourcesv1beta1.WafPolicy{})
}

func TestExportedFeatureForObjectEnabledPredicateUnderTheDefaultEngine(t *testing.T) {
	require.Nil(t, firstEngineSet.Load(), "the package must not have been initialized")
	ctx := ctxWith(func(b ContextBuilder) ContextBuilder { return b.Provider("aws") })
	state := newTestState(t)

	for _, obj := range []client.Object{&cloudresourcesv1beta1.WafPolicy{}, &cloudresourcesv1beta1.Certificate{}, &cloudresourcesv1beta1.CloudResources{}} {
		assert.False(t, FeatureForObjectEnabledPredicate(obj)(ctx, state), "%T", obj)
	}
	assert.True(t, FeatureForObjectEnabledPredicate(&cloudresourcesv1beta1.IpRange{})(ctx, state))
}
