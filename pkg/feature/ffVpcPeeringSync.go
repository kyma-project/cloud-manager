package feature

import cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"

const vpcPeeringSyncFlagName = "vpcPeeringSync"

var VpcPeeringSync = newGate(vpcPeeringSyncFlagName,
	"VPC peering sync",
	"Peering sync handling in VPC peering",
	cloudcontrolv1beta1.ProviderAws, cloudcontrolv1beta1.ProviderAzure,
)
