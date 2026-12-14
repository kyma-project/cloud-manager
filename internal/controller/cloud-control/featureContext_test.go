package cloudcontrol

import (
	"context"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature"
	. "github.com/onsi/gomega"
)

func featureCtxWithProvider(provider cloudcontrolv1beta1.ProviderType) context.Context {
	ctx := feature.ContextBuilderFromCtx(infra.Ctx()).Provider(string(provider)).Build(infra.Ctx())
	Expect(feature.NewContextReaderFromCtx(ctx).Provider()).To(Equal(string(provider)))
	return ctx
}
