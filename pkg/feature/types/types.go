package types

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	// EnvConfigDir is the environment variable naming the config directory.
	EnvConfigDir = "CONFIG_DIR"
	// DefaultConfigDir is the config directory when no variable names one.
	DefaultConfigDir = "./config/config"
)

// BrokerPlanTrial is the broker plan name of trial accounts.
const BrokerPlanTrial = "trial"

type LandscapeName = string

const (
	LandscapeDev   LandscapeName = "dev"
	LandscapeStage LandscapeName = "stage"
	LandscapeProd  LandscapeName = "prod"
)

type FeatureName = string

const (
	FeatureUnknown      FeatureName = "unknown"
	FeatureModule       FeatureName = "module"
	FeaturePrerequisite FeatureName = "prerequisite"

	FeatureCertificate       FeatureName = "certificate"
	FeatureNfs               FeatureName = "nfs"
	FeatureNfsBackup         FeatureName = "nfsBackup"
	FeaturePeering           FeatureName = "peering"
	FeatureRedis             FeatureName = "redis"
	FeatureRedisCluster      FeatureName = "rediscluster"
	FeatureAzureManagedRedis FeatureName = "azureManagedRedis"
	FeatureVpcDnsLink        FeatureName = "vpcdnslink"
	FeatureWAF               FeatureName = "waf"
	FeatureAzureRwxPv        FeatureName = "azureRwxPv"
)

type PlaneName = string

const (
	PlaneSkr PlaneName = "skr"
	PlaneKcp PlaneName = "kcp"
)

type Key = string

const (
	KeyLandscape       Key = "landscape"
	KeyFeature         Key = "feature"
	KeyPlane           Key = "plane"
	KeyProvider        Key = "provider"
	KeyBrokerPlan      Key = "brokerPlan"
	KeyGlobalAccount   Key = "globalAccount"
	KeySubAccount      Key = "subAccount"
	KeyKyma            Key = "kyma"
	KeyShoot           Key = "shoot"
	KeyRegion          Key = "region"
	KeyAllKindGroups   Key = "allKindGroups"
	KeyObjKindGroup    Key = "objKindGroup"
	KeyCrdKindGroup    Key = "crdKindGroup"
	KeyBusolaKindGroup Key = "busolaKindGroup"
)

type Feature[T any] interface {
	Value(ctx context.Context) T
}

type FeatureToggle interface {
	Feature[bool]
	FeatureName() FeatureName
}

type FeatureAwareObject interface {
	client.Object
	// SpecificToFeature returns the FeatureName this resource belongs to, or FeatureModule or
	// FeaturePrerequisite for resources that are not part of a single feature.
	SpecificToFeature() FeatureName
}

type ProviderAwareObject interface {
	client.Object
	// SpecificToProviders returns slice of supported providers as defined in the Shoot resource
	// if not specific to certain providers and can work with all providers it should return nil
	SpecificToProviders() []string
}
