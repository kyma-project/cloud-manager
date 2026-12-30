package mock

import (
	"context"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/network/armnetwork/v5"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/redisenterprise/armredisenterprise/v4"
	azuresecurityclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/security/client"
	dnsresolverclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/vnetlink/dnsresolver/client"
	azurevnetlinkclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/vnetlink/dnszone/client"
	azurevpcnetworkclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/vpcnetwork/client"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/redis/armredis"
	azureclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/client"
	azureexposeddataclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/exposedData/client"
	azureiprangeclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/iprange/client"
	azuremanagedredisclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/managedredis/client"
	azurenetworkclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/network/client"
	azureredisclusterclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/rediscluster/client"
	azureredisinstanceclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/redisinstance/client"
	azurevpcpeeringclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/vpcpeering/client"
	azurerwxpvclient "github.com/kyma-project/cloud-manager/pkg/skr/azurerwxpv/client"
	azurerwxvolumebackupclient "github.com/kyma-project/cloud-manager/pkg/skr/azurerwxvolumebackup/client"
)

type ResourceGroupsClient interface {
	azureclient.ResourceGroupClient
}

type NetworkClient interface {
	azureclient.NetworkClient
}

type SubnetsClient interface {
	azureclient.SubnetsClient
}

type SecurityGroupsClient interface {
	azureclient.SecurityGroupsClient
}

type VirtualNetworkLinkClient interface {
	azureclient.VirtualNetworkLinkClient
}

type PrivateEndPointsClient interface {
	azureclient.PrivateEndPointsClient
}

type PrivateDnsZoneGroupClient interface {
	azureclient.PrivateDnsZoneGroupClient
}

type PrivateDnsZoneClient interface {
	azureclient.PrivateDnsZoneClient
}

type DnsResolverVNetLinkClient interface {
	azureclient.DnsResolverVNetLinkClient
}

type DnsForwardingRulesetClient interface {
	azureclient.DnsForwardingRulesetsClient
}

type VpcPeeringClient interface {
	azureclient.VirtualNetworkPeeringClient
}

type RedisInstanceClient interface {
	azureclient.RedisClient
}

type NatGatewayClient interface {
	azureclient.NatGatewayClient
}

type PublicIpAddressesClient interface {
	azureclient.PublicIPAddressesClient
}

type SecurityClient interface {
	azureclient.SecurityClient
}

type NetworkFlowLogsClient interface {
	azureclient.NetworkFlowLogsClient
}

type StorageAccountClient interface {
	azureclient.StorageAccountClient
}

type Clients interface {
	ResourceGroupsClient
	NetworkClient
	SecurityGroupsClient
	SubnetsClient
	VpcPeeringClient
	RedisInstanceClient
	VirtualNetworkLinkClient
	PrivateDnsZoneClient
	PrivateEndPointsClient
	PrivateDnsZoneGroupClient
	NatGatewayClient
	PublicIpAddressesClient
	DnsResolverVNetLinkClient
	DnsForwardingRulesetClient
	SecurityClient
	NetworkFlowLogsClient
	StorageAccountClient
}

type Providers interface {
	VpcPeeringProvider() azureclient.ClientProvider[azurevpcpeeringclient.Client]
	VpcNetworkProvider() azureclient.ClientProvider[azurevpcnetworkclient.Client]
	IpRangeProvider() azureclient.ClientProvider[azureiprangeclient.Client]
	RedisClientProvider() azureclient.ClientProvider[azureredisinstanceclient.Client]
	RedisClusterClientProvider() azureclient.ClientProvider[azureredisclusterclient.Client]
	ManagedRedisClientProvider() azureclient.ClientProvider[azuremanagedredisclient.Client]
	NetworkProvider() azureclient.ClientProvider[azurenetworkclient.Client]
	StorageProvider() azureclient.ClientProvider[azurerwxvolumebackupclient.Client]
	ExposeDataProvider() azureclient.ClientProvider[azureexposeddataclient.Client]
	RwxPvProvider() azureclient.ClientProvider[azurerwxpvclient.Client]
	DnsZoneVNetLinkProvider() azureclient.ClientProvider[azurevnetlinkclient.Client]
	DnsResolverVNetLinkProvider() azureclient.ClientProvider[dnsresolverclient.Client]
	SecurityProvider() azureclient.ClientProvider[azuresecurityclient.Client]
}

type NetworkConfig interface {
	SetPeeringConnectedFullInSync(ctx context.Context, resourceGroup, virtualNetworkName, virtualNetworkPeeringName string) error
	SetPeeringError(ctx context.Context, resourceGroup, virtualNetworkName, virtualNetworkPeeringName string, err error)
	SetPeeringSyncLevel(ctx context.Context, resourceGroup, virtualNetworkName, virtualNetworkPeeringName string, peeringLevel armnetwork.VirtualNetworkPeeringLevel) error
	SetNetworkAddressSpace(ctx context.Context, resourceGroup, virtualNetworkName, addressSpace string) error
	AddRemoteSubscription(ctx context.Context, remoteSubscription *TenantSubscription)
}

type DnsForwardingRulesetConfig interface {
	CreateDnsForwardingRuleset(ctx context.Context, resourceGroup, dnsForwardingRulesetName string, tags map[string]string) error
}

type DnsResolverVNetLinkConfig interface {
	SetDnsResolverVNetLinkProvisioned(ctx context.Context, resourceGroup, dnsForwardingRulesetName, vNetLinkName string) error
}

type RedisConfig interface {
	AzureRemoveRedisInstance(ctx context.Context, resourceGroupName, redisInstanceName string) error
	AzureSetRedisInstanceState(ctx context.Context, resourceGroupName, redisInstanceName string, state armredis.ProvisioningState) error
}

type ManagedRedisConfig interface {
	GetManagedRedisCluster(ctx context.Context, resourceGroupName, clusterName string) (*armredisenterprise.Cluster, error)
	GetDatabase(ctx context.Context, resourceGroupName, clusterName, databaseName string) (*armredisenterprise.Database, error)
}

type Configs interface {
	NetworkConfig
	RedisConfig
	ManagedRedisConfig
	DnsForwardingRulesetConfig
	DnsResolverVNetLinkConfig
}

type TenantSubscription interface {
	Clients
	Configs
	TenantId() string
	SubscriptionId() string
	Equals(other TenantSubscription) bool
	Delete()
}

type Server interface {
	Providers

	MockConfigs(subscription, tenant string) TenantSubscription
	NewSubscription() TenantSubscription
	DeleteSubscription(sub TenantSubscription)
}
