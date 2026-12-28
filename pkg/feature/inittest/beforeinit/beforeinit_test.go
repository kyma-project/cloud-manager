package beforeinit_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kyma-project/cloud-manager/pkg/feature"
)

func TestValueWorksBeforeInitialization(t *testing.T) {
	ctx := feature.ContextBuilderFromCtx(context.Background()).Provider("aws").Build(context.Background())

	assert.True(t, feature.KeyEnabled(ctx, "nfs"))
	assert.False(t, feature.KeyEnabled(ctx, "waf"))
}
