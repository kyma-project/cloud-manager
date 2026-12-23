# Cloud Manager Resources

Learn about Cloud Manager's custom resources.

The API of the Cloud Manager module is based on Kubernetes Custom Resource Definitions (CRD), which extend the Kubernetes API with custom additions. To inspect the specification of the Cloud Manager module API, see the following custom resources (CRs):

## IP Range

### IpRange CR

The `iprange.cloud-resources.kyma-project.io` CRD describes the Virtual Private Cloud (VPC) network IP range used for IP address allocation for cloud resources that require an IP address. For more information, see [IpRange Custom Resource](./04-10-iprange.md).

## NFS Resources

### AwsNfsVolume CR

The `awsnfsvolume.cloud-resources.kyma-project.io` CRD describes the Amazon Web Services Elastic File System (Amazon EFS) instance that can be used as a ReadWriteMany (RWX) volume in the cluster. For more information, see [AwsNfsVolume Custom Resource](./04-20-10-aws-nfs-volume.md).

### AwsNfsVolumeBackup CR [**Beta feature**]

The `awsnfsvolumebackup.cloud-resources.kyma-project.io` CRD describes the backup of Amazon EFS. For more information, see [AwsNfsVolumeBackup Custom Resource](./04-20-11-aws-nfs-volume-backup.md).

### AwsNfsBackupSchedule CR [**Beta feature**]

The `awsnfsbackupschedule.cloud-resources.kyma-project.io` CRD describes the user-defined schedule for creating a backup of AwsNfsVolume instances at regular intervals. For more information, see [AwsNfsBackupSchedule Custom Resource](./04-20-12-aws-nfs-backup-schedule.md).

### AwsNfsVolumeRestore CR [**Beta feature**]

The `awsnfsvolumerestore.cloud-resources.kyma-project.io` CRD describes the Amazon EFS full restore operation on the existing EFS. For more information, see [AwsNfsVolumeRestore Custom Resource](./04-20-13-aws-nfs-volume-restore.md).

### GcpNfsVolume CR

The `gcpnfsvolume.cloud-resources.kyma-project.io` CRD describes the Google Cloud Filestore instance that can be used as an RWX volume in the cluster. For more information, see [GcpNfsVolume Custom Resource](./04-20-20-gcp-nfs-volume.md).

### GcpNfsVolumeBackup CR [**Beta feature**]

The `gcpnfsvolumebackup.cloud-resources.kyma-project.io` CRD describes the backup of a Google Cloud Filestore instance. For more information, see [GcpNfsVolumeBackup Custom Resource](./04-20-21-gcp-nfs-volume-backup.md).

### GcpNfsBackupSchedule CR [**Beta feature**]

The `gcpnfsbackupschedule.cloud-resources.kyma-project.io` CRD describes the backup of Google Cloud Filestore instances. For more information, see [GcpNfsBackupSchedule Custom Resource](./04-20-22-gcp-nfs-backup-schedule.md).

### GcpNfsVolumeRestore CR [**Beta feature**]

The `gcpnfsvolumerestore.cloud-resources.kyma-project.io` CRD describes the Google Cloud Filestore restore operation. For more information, see [GcpNfsVolumeRestore Custom Resource](./04-20-23-gcp-nfs-volume-restore.md).

### GcpNfsVolumeBackupDiscovery CR [**Beta feature**]

The `gcpnfsvolumebackupdiscovery.cloud-resources.kyma-project.io` CRD describes the Google Cloud Filestore backup discovery operation. For more information, see [GcpNfsVolumeBackupDiscovery Custom Resource](./04-20-24-gcp-nfs-volume-backup-discovery.md).

### SapNfsVolume [**Beta feature**]

The `sapnfsvolume.cloud-resources.kyma-project.io` custom resource (CR) describes an NFS volume that can be provisioned and used as a ReadWriteMany (RWX) volume in OpenStack environments. see [SapNfsVolume Custom Resource](./04-20-50-sap-nfs-volume.md).

### SapNfsVolumeSnapshot CR [**Beta feature**]

The `sapnfsvolumesnapshot.cloud-resources.kyma-project.io` CRD describes a point-in-time, read-only snapshot of an SapNfsVolume. For more information, see [SapNfsVolumeSnapshot Custom Resource](./04-20-51-sap-nfs-volume-snapshot.md).

### SapNfsVolumeSnapshotSchedule CR [**Beta feature**]

The `sapnfsvolumesnapshotschedule.cloud-resources.kyma-project.io` CRD describes the user-defined schedule for creating SapNfsVolumeSnapshot resources at regular intervals. For more information, see [SapNfsVolumeSnapshotSchedule Custom Resource](./04-20-52-sap-nfs-volume-snapshot-schedule.md).

### SapNfsVolumeSnapshotRestore CR [**Beta feature**]

The `sapnfsvolumesnapshotrestore.cloud-resources.kyma-project.io` CRD describes the restore of an SapNfsVolumeSnapshot to either an existing or a new SapNfsVolume. For more information, see [SapNfsVolumeSnapshotRestore Custom Resource](./04-20-53-sap-nfs-volume-snapshot-restore.md).

## VPC Peering Resources

### AwsVpcPeering CR

The `awsvpcpeering.cloud-resources.kyma-project.io` CRD describes the AWS peering connection between Kyma and the remote AWS Virtual Network. For more information, see [AwsVpcPeering Custom Resource](./04-30-10-aws-vpc-peering.md).

### GcpVpcPeering CR

The `gcpvpcpeering.cloud-resources.kyma-project.io` CRD describes the VPC peering that you can use to peer your Kyma cluster with your Google Cloud project VPC. For more information, see [GcpVpcPeering Custom Resource](./04-30-20-gcp-vpc-peering.md).

### AzureVpcPeering CR

The `azurevpcpeering.cloud-resources.kyma-project.io` CRD describes the Azure peering connection between Kyma and the remote Azure Virtual Network. For more information, see [AzureVpcPeering Custom Resource](./04-30-30-azure-vpc-peering.md).

## Redis Resources

### AwsRedisInstance CR

The `awsredisinstance.cloud-resources.kyma-project.io` CRD describes the Amazon ElastiCache Redis instance. For more information, see [AwsRedisInstance Custom Resource](./04-40-10-aws-redis-instance.md).

### GcpRedisInstance CR

The `gcpredisinstance.cloud-resources.kyma-project.io` CRD describes the Google Cloud Memorystore for Redis instance. For more information, see [GcpRedisInstance Custom Resource](./04-40-20-gcp-redis-instance.md).

### AzureRedisInstance CR

The `azureredisinstance.cloud-resources.kyma-project.io` CRD describes the Microsoft Azure Cache for Redis instance. For more information, see [AzureRedisInstance Custom Resource](./04-40-30-azure-redis-instance.md).

### AzureManagedRedis CR [**Beta feature**]

The `azuremanagedredis.cloud-resources.kyma-project.io` CRD describes the Azure Managed Redis (Microsoft.Cache/redisEnterprise) cluster. For more information, see [AzureManagedRedis Custom Resource](./04-40-32-azure-managed-redis.md).

### AlicloudRedisInstance CR [**Beta feature**]

The `alicloudredisinstance.cloud-resources.kyma-project.io` CRD describes the Alibaba Cloud ApsaraDB for Redis (Tair) instance. For more information, see [AlicloudRedisInstance Custom Resource](./04-40-50-alicloud-redis-instance.md).

## Redis Cluster Resources

### AwsRedisCluster CR [**Beta feature**]

The `awsrediscluster.cloud-resources.kyma-project.io` CRD describes the Amazon ElastiCache Redis instance with cluster mode enabled. For more information, see [AwsRedisCluster Custom Resource](./04-50-10-aws-redis-cluster.md).

### GcpRedisCluster CR [**Beta feature**]

The `gcprediscluster.cloud-resources.kyma-project.io` CRD describes the [Google Memorystore Redis Cluster](https://cloud.google.com/memorystore/docs/cluster/memorystore-for-redis-cluster-overview) instance. For more information, see [GcpRedisCluster Custom Resource](./04-50-20-gcp-redis-cluster.md).

#### GcpSubnet CR [**Beta feature**]

The `gcpsubnet.cloud-resources.kyma-project.io` CRD  specifies the VPC Network Subnet. This resource is related to the Redis cluster feature and is only available when the cluster cloud provider is Google Cloud Platform. For more information, see [GcpSubnet Custom Resource](./04-50-21-gcp-subnet.md).

### AzureRedisCluster CR [**Beta feature**]

The `azurerediscluster.cloud-resources.kyma-project.io` CRD describes the Microsoft Azure Cache for Redis cluster. For more information, see [AzureRedisCluster Custom Resource](./04-50-30-azure-redis-cluster.md).

### AlicloudRedisCluster CR [**Beta feature**]

The `alicloudrediscluster.cloud-resources.kyma-project.io` CRD describes the Alibaba Cloud ApsaraDB for Redis cloud-native cluster (CE) instance. For more information, see [AlicloudRedisCluster Custom Resource](./04-50-40-alicloud-redis-cluster.md).


## VPC DNS Link Resources

### AzureVpcDnsLink CR [**Beta feature**]

The `azurevpcdnslink.cloud-resources.kyma-project.io` CRD describes the Azure VPC DNS link between Kyma network and the remote Azure Private DNS. For more information, see [AzureVpcDnsLink Custom Resource](./04-40-40-azure-vpc-dns-link.md).

## Certificate Resources

### Certificate CR

The `certificate.cloud-resources.kyma-project.io` CRD describes the import of SSL/TLS certificates into the cloud provider's certificate management service. Currently, only AWS Certificate Manager (ACM) is supported. For more information, see [Certificate Custom Resource](./04-70-10-certificate.md).

## WAF Policy Resources

### WafPolicy CR

The `wafpolicy.cloud-resources.kyma-project.io` CRD describes an AWS WAF v2 WebACL managed as a Kubernetes resource. The WebACL ARN is exposed in the status for use in ALB Ingress annotations. Currently, only AWS is supported. For more information, see [WafPolicy Custom Resource](./04-70-20-waf-policy.md).
