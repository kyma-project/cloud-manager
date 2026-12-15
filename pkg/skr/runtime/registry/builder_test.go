package registry

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

func TestBuilderDeclaredFeature(t *testing.T) {
	t.Run("is empty when not declared", func(t *testing.T) {
		b := New(runtime.NewScheme()).Register()

		name, providers := b.DeclaredFeature()

		assert.Empty(t, name)
		assert.Empty(t, providers)
	})

	t.Run("returns the declared name and providers", func(t *testing.T) {
		b := New(runtime.NewScheme()).Register().WithFeature(types.FeatureAzureRwxPv, "azure", "aws")

		name, providers := b.DeclaredFeature()

		assert.Equal(t, types.FeatureAzureRwxPv, name)
		assert.Equal(t, []string{"azure", "aws"}, providers)
	})

	t.Run("does not change builder identity", func(t *testing.T) {
		b := New(runtime.NewScheme()).Register()

		assert.Same(t, b, b.WithFeature(types.FeatureModule))
	})

	t.Run("stores a copy of the providers", func(t *testing.T) {
		in := []string{"azure"}
		b := New(runtime.NewScheme()).Register().WithFeature(types.FeatureAzureRwxPv, in...)
		in[0] = "changed"

		_, first := b.DeclaredFeature()
		first[0] = "mutated"
		_, second := b.DeclaredFeature()

		assert.Equal(t, []string{"azure"}, second)
	})
}
