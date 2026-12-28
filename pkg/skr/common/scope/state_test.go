package scope

import (
	"context"
	"errors"
	"testing"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	scopeprovider "github.com/kyma-project/cloud-manager/pkg/skr/common/scope/provider"
	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestStateFactoryNewState(t *testing.T) {
	name := types.NamespacedName{Namespace: "ns", Name: "obj"}
	baseFactory := composed.NewStateFactory(composed.NewStateCluster(nil, nil, nil, nil))
	factory := NewStateFactory(nil, scopeprovider.Always("kcp-ns", "scope-name"))

	newState := func(t *testing.T, obj client.Object) State {
		t.Helper()
		st, err := factory.NewState(context.Background(), name, baseFactory.NewState(name, obj))
		assert.NoError(t, err)
		if st == nil {
			t.FailNow()
		}
		return st
	}

	t.Run("object without status", func(t *testing.T) {
		st := newState(t, &corev1.PersistentVolume{})

		assert.Nil(t, st.ObjWithStatus())
		assert.Nil(t, st.ObjWithConditionsAndState())
		assert.Equal(t, "scope-name", st.KymaRef().Name)
		assert.Equal(t, "kcp-ns", st.KymaRef().Namespace)
	})

	t.Run("object with status", func(t *testing.T) {
		st := newState(t, &cloudresourcesv1beta1.WafPolicy{})

		assert.NotNil(t, st.ObjWithStatus())
	})

	t.Run("object with legacy conditions and state", func(t *testing.T) {
		st := newState(t, &cloudresourcesv1beta1.GcpRedisInstance{})

		assert.Nil(t, st.ObjWithStatus())
		assert.NotNil(t, st.ObjWithConditionsAndState())
	})

	t.Run("scope provider error", func(t *testing.T) {
		scopeErr := errors.New("no scope")
		failing := NewStateFactory(nil, scopeprovider.ScopeProviderFunc(func(_ context.Context, _ types.NamespacedName) (klog.ObjectRef, error) {
			return klog.ObjectRef{}, scopeErr
		}))

		st, err := failing.NewState(context.Background(), name, baseFactory.NewState(name, &corev1.PersistentVolume{}))

		assert.ErrorIs(t, err, scopeErr)
		assert.Nil(t, st)
	})
}
