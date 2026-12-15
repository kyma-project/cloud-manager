package v1beta1

import (
	"fmt"
	"strings"
)

type ProviderType string

const (
	ProviderGCP       = ProviderType("gcp")
	ProviderAzure     = ProviderType("azure")
	ProviderAws       = ProviderType("aws")
	ProviderOpenStack = ProviderType("openstack")
	ProviderAlicloud  = ProviderType("alicloud")
)

func ParseProviderType(provider string) (ProviderType, error) {
	switch strings.ToLower(provider) {
	case string(ProviderGCP):
		return ProviderGCP, nil
	case string(ProviderAzure):
		return ProviderAzure, nil
	case string(ProviderAws):
		return ProviderAws, nil
	case string(ProviderOpenStack):
		return ProviderOpenStack, nil
	case string(ProviderAlicloud):
		return ProviderAlicloud, nil
	default:
		return "", fmt.Errorf("invalid provider: %s", provider)
	}
}

func AllProviderTypes() []ProviderType {
	return []ProviderType{ProviderAws, ProviderAzure, ProviderGCP, ProviderOpenStack, ProviderAlicloud}
}

func AllProviders() []string {
	types := AllProviderTypes()
	providers := make([]string, len(types))
	for i, p := range types {
		providers[i] = string(p)
	}
	return providers
}
