package client

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// AwsStsClient exposes the single STS operation Cloud Manager needs to resolve
// the AWS account id of Gardener credentials.
type AwsStsClient interface {
	GetCallerIdentity(ctx context.Context) (*sts.GetCallerIdentityOutput, error)
}

// NewAwsStsGardenClientProvider returns a provider that constructs an AwsStsClient
// authenticated with the given (Gardener binding) access key and secret in the given region.
func NewAwsStsGardenClientProvider() GardenClientProvider[AwsStsClient] {
	return func(ctx context.Context, region, key, secret string) (AwsStsClient, error) {
		cfg, err := NewGardenConfig(ctx, region, key, secret)
		if err != nil {
			return nil, err
		}
		return &awsStsClient{svc: sts.NewFromConfig(cfg)}, nil
	}
}

type awsStsClient struct {
	svc *sts.Client
}

func (c *awsStsClient) GetCallerIdentity(ctx context.Context) (*sts.GetCallerIdentityOutput, error) {
	return c.svc.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
}
