package config

import (
	"github.com/kyma-project/cloud-manager/pkg/common/abstractions"
	"github.com/kyma-project/cloud-manager/pkg/common/cloudmanager"
	"github.com/kyma-project/cloud-manager/pkg/config"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	alicloudconfig "github.com/kyma-project/cloud-manager/pkg/kcp/provider/alicloud/config"
	awsconfig "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/config"
	azureconfig "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/config"
	gcpconfig "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/config"
	sapconfig "github.com/kyma-project/cloud-manager/pkg/kcp/provider/sap/config"
	scopeconfig "github.com/kyma-project/cloud-manager/pkg/kcp/scope/config"
	vpcnetworkconfig "github.com/kyma-project/cloud-manager/pkg/kcp/vpcnetwork/config"
	vpcpeeringconfig "github.com/kyma-project/cloud-manager/pkg/kcp/vpcpeering/config"
	"github.com/kyma-project/cloud-manager/pkg/quota"
	skrruntimeconfig "github.com/kyma-project/cloud-manager/pkg/skr/runtime/config"
)

func CreateNewConfigAndLoad() config.Config {
	env := abstractions.NewOSEnvironment()
	configDir := env.Get(types.EnvConfigDir)
	if len(configDir) < 1 {
		configDir = types.DefaultConfigDir
	}
	cfg := config.NewConfig(env)
	cfg.BaseDir(configDir)

	LoadConfigInstance(cfg)

	return cfg
}

func LoadConfigInstance(cfg config.Config) {
	cloudmanager.InitConfig(cfg, nil)
	awsconfig.InitConfig(cfg)
	azureconfig.InitConfig(cfg)
	alicloudconfig.InitConfig(cfg)
	sapconfig.InitConfig(cfg)
	quota.InitConfig(cfg)
	skrruntimeconfig.InitConfig(cfg)
	scopeconfig.InitConfig(cfg)
	gcpconfig.InitConfig(cfg)
	vpcpeeringconfig.InitConfig(cfg)
	vpcnetworkconfig.InitConfig(cfg)

	cfg.Read()
}
