/*
Copyright 2023.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/kyma-project/cloud-manager/pkg/common/cloudmanager"
	alicloudvpcnetwork "github.com/kyma-project/cloud-manager/pkg/kcp/provider/alicloud/vpcnetwork"
	alicloudvpcnetworkclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/alicloud/vpcnetwork/client"
	awsconfig "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/config"
	awsefsrecovery "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/efsrecovery"
	awsvpcnetwork "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/vpcnetwork"
	awsvpcnetworkclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/vpcnetwork/client"
	azuresecurityclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/security/client"
	azurevpcnetwork "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/vpcnetwork"
	azurevpcnetworkclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/vpcnetwork/client"
	"github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/config"
	gcpsecurityclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/security/client"
	gcpvpcnetwork "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/vpcnetwork"
	gcpvpcnetworkclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/vpcnetwork/client"
	sapvpcnetwork "github.com/kyma-project/cloud-manager/pkg/kcp/provider/sap/vpcnetwork"
	sapvpcnetworkclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/sap/vpcnetwork/client"
	awscloudresourcesclient "github.com/kyma-project/cloud-manager/pkg/skr/provider/aws/cloudresources/client"

	commonconfig "github.com/kyma-project/cloud-manager/pkg/common/config"
	commongardener "github.com/kyma-project/cloud-manager/pkg/common/gardener"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	alicloudclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/alicloud/client"
	alicloudiprangeclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/alicloud/iprange/client"
	alicloudnfsinstanceclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/alicloud/nfsinstance/client"
	alicloudredisclusterclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/alicloud/rediscluster/client"
	alicloudredisinstanceclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/alicloud/redisinstance/client"
	sapexposeddataclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/sap/exposedData/client"
	sapiprangeclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/sap/iprange/client"

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.)
	// to ensure that exec-entrypoint and run can make use of them.
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	"github.com/elliotchance/pie/v2"
	"github.com/fsnotify/fsnotify"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"k8s.io/utils/clock"

	"github.com/kyma-project/cloud-manager/pkg/common/abstractions"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	"github.com/kyma-project/cloud-manager/pkg/feature"
	featuretypes "github.com/kyma-project/cloud-manager/pkg/feature/types"
	awsclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/client"
	awsexposeddataclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/exposedData/client"
	awsiprangeclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/iprange/client"
	awsnfsinstanceclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/nfsinstance/client"
	awsnukeclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/nuke/client"
	awsvpcpeeringclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/vpcpeering/client"
	azureexposeddataclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/exposedData/client"
	azureiprangeclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/iprange/client"
	azuremanagedredisclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/managedredis/client"
	azurenetworkclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/network/client"
	azurenukeclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/nuke/client"
	azureredisclusterclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/rediscluster/client"
	azureredisinstanceclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/redisinstance/client"
	azurevnetlinkdnsresolverclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/vnetlink/dnsresolver/client"
	azurevnetlinkdnszoneclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/vnetlink/dnszone/client"
	azurevpcpeeringclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/azure/vpcpeering/client"
	gcpclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/client"
	gcpexposeddataclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/exposedData/client"
	gcpiprangeclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/iprange/client"
	gcpnfsbackupclientv2 "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/nfsbackup/client/v2"
	gcpnfsinstancev2client "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/nfsinstance/v2/client"
	gcpnfsrestoreclientv2 "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/nfsrestore/client/v2"
	gcpredisclusterclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/rediscluster/client"
	gcpredisinstanceclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/redisinstance/client"
	gcpsubnetclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/subnet/client"
	gcpvpcpeeringclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/gcp/vpcpeering/client"
	sapnfsinstanceclient "github.com/kyma-project/cloud-manager/pkg/kcp/provider/sap/nfsinstance/client"
	awsnfsvolumebackupclient "github.com/kyma-project/cloud-manager/pkg/skr/awsnfsvolumebackup/client"
	awsnfsvolumerestoreclient "github.com/kyma-project/cloud-manager/pkg/skr/awsnfsvolumerestore/client"
	azurerwxpvclient "github.com/kyma-project/cloud-manager/pkg/skr/azurerwxpv/client"
	azurerwxvolumebackupclient "github.com/kyma-project/cloud-manager/pkg/skr/azurerwxvolumebackup/client"
	certificateclient "github.com/kyma-project/cloud-manager/pkg/skr/provider/aws/certificate/client"
	wafpolicyclient "github.com/kyma-project/cloud-manager/pkg/skr/provider/aws/wafpolicy/client"
	skrruntime "github.com/kyma-project/cloud-manager/pkg/skr/runtime"
	skrruntimeconfig "github.com/kyma-project/cloud-manager/pkg/skr/runtime/config"
	"github.com/kyma-project/cloud-manager/pkg/skr/sapnfsvolumesnapshot"
	"github.com/kyma-project/cloud-manager/pkg/skr/sapnfsvolumesnapshotrestore"
	"github.com/kyma-project/cloud-manager/pkg/util"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	cloudcontrolcontroller "github.com/kyma-project/cloud-manager/internal/controller/cloud-control"
	cloudresourcescontroller "github.com/kyma-project/cloud-manager/internal/controller/cloud-resources"
	//+kubebuilder:scaffold:imports
)

var (
	kcpScheme = commonscheme.KcpScheme
	skrScheme = commonscheme.SkrScheme
	setupLog  = ctrl.Log.WithName("setup")
)

func init() {
	// if any added here by kubeconfig, sync them with the github.com/kyma-project/cloud-manager/pkg/common/bootstrap package
	//+kubebuilder:scaffold:scheme
}

func main() {
	var metricsAddr string
	var enableLeaderElection bool
	var probeAddr string
	var gcpStructuredLogging bool
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	flag.BoolVar(&gcpStructuredLogging, "gcp-structured-logging", false, "Enable GCP structured logging")
	flag.Parse()

	cfg := commonconfig.CreateNewConfigAndLoad()
	cfg.Read()

	opts := zap.Options{}
	if gcpStructuredLogging {
		opts.EncoderConfigOptions = []zap.EncoderConfigOption{
			util.GcpZapEncoderConfigOption(),
		}
	} else {
		opts.Development = true
	}

	baseCtx := context.Background()
	baseCtx = feature.ContextBuilderFromCtx(baseCtx).
		Landscape(os.Getenv("LANDSCAPE")).
		Plane(featuretypes.PlaneKcp).
		Build(baseCtx)

	rootLogger := zap.New(zap.UseFlagOptions(&opts))
	rootLogger = rootLogger.WithSink(util.NewLogFilterSink(rootLogger.GetSink()))
	baseCtx = composed.LoggerIntoCtx(baseCtx, rootLogger)
	ctrl.SetLogger(rootLogger)

	setupLog.WithValues(
		"scheme", "KCP",
		"kinds", pie.Keys(kcpScheme.KnownTypes(cloudcontrolv1beta1.GroupVersion)),
	).Info("Schema dump")
	setupLog.WithValues(
		"scheme", "SKR",
		"kinds", pie.Keys(skrScheme.KnownTypes(cloudresourcesv1beta1.GroupVersion)),
	).Info("Schema dump")
	setupLog.WithValues("config", cfg.PrintJson()).
		Info("Config dump")

	skrRegistry := skrruntime.NewRegistry(skrScheme)
	activeSkrCollection := skrruntime.NewActiveSkrCollection()

	restConfig := ctrl.GetConfigOrDie()
	cloudmanager.Config.ApplyToRestConfig(restConfig)

	mgr, err := ctrl.NewManager(restConfig, ctrl.Options{
		BaseContext: func() context.Context {
			return baseCtx
		},
		Controller:             cloudmanager.Config.GetManagerControllerConfig(),
		Scheme:                 kcpScheme,
		Metrics:                metricsserver.Options{BindAddress: metricsAddr},
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "445827a5.kyma-project.io",
		Logger:                 rootLogger,
		// LeaderElectionReleaseOnCancel defines if the leader should step down voluntarily
		// when the Manager ends. This requires the binary to immediately end when the
		// Manager is stopped, otherwise, this setting is unsafe. Setting this significantly
		// speeds up voluntary leader transitions as the new leader don't have to wait
		// LeaseDuration time first.
		//
		// In the default scaffold provided, the program ends immediately after
		// the manager stops, so would be fine to enable this option. However,
		// if you are doing or is intended to do any operation such as perform cleanups
		// after the manager stops then its usage might be unsafe.
		// LeaderElectionReleaseOnCancel: true,
		Client: client.Options{
			Cache: &client.CacheOptions{
				Unstructured: true,
			},
		},
		PprofBindAddress: cloudmanager.Config.GetManagerPprofBindAddress(),
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	ctx := ctrl.SetupSignalHandler()

	ctx = feature.ContextBuilderFromCtx(ctx).
		Landscape(os.Getenv("LANDSCAPE")).
		Plane(featuretypes.PlaneKcp).
		Build(ctx)

	skrLoop := skrruntime.NewLooper(activeSkrCollection, mgr, skrRegistry, mgr.GetLogger())

	// runtime-watcher notification listener: SKR resource change -> HTTP POST ->
	// extract runtime-id (== kymaName) -> activeSkrCollection.Notify (fast sleeve).
	notifListener := skrruntime.NewNotificationListener(
		skrruntimeconfig.SkrRuntimeConfig.NotificationListenerAddr,
		skrruntime.NotificationComponentName,
		activeSkrCollection.Notify,
		mgr.GetLogger(),
	)

	//Get env
	env := abstractions.NewOSEnvironment()

	gcpClients, err := gcpclient.NewGcpClients(ctx, config.GcpConfig.CredentialsFile, config.GcpConfig.PeeringCredentialsFile, rootLogger.WithName("gcp-clients"))
	if err != nil {
		setupLog.Error(err, fmt.Sprintf("Failed to create gcp clients with sa json key path: %s and vpc peering key path: %s",
			config.GcpConfig.CredentialsFile, config.GcpConfig.CredentialsFile))
		os.Exit(1)
	}
	defer func() {
		util.MustVoid(gcpClients.Close())
	}()

	// SKR Controllers
	if err = cloudresourcescontroller.SetupCloudResourcesReconciler(skrRegistry, awscloudresourcesclient.NewClientProvider()); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "CloudResources")
		os.Exit(1)
	}
	if err = cloudresourcescontroller.SetupIpRangeReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "IpRange")
		os.Exit(1)
	}
	if err = cloudresourcescontroller.SetupAwsNfsVolumeReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AwsNfsVolume")
		os.Exit(1)
	}
	if err = cloudresourcescontroller.SetupAlicloudNfsVolumeReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AlicloudNfsVolume")
		os.Exit(1)
	}
	if err = cloudresourcescontroller.SetupGcpNfsVolumeReconciler(skrRegistry, gcpnfsbackupclientv2.NewFileBackupClientProvider(gcpClients)); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpNfsVolume")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupGcpNfsVolumeBackupReconciler(
		skrRegistry,
		gcpnfsbackupclientv2.NewFileBackupClientProvider(gcpClients),
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpNfsVolumeBackup")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupGcpNfsVolumeBackupDiscoveryReconciler(skrRegistry, gcpnfsbackupclientv2.NewFileBackupClientProvider(gcpClients)); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpNfsVolumeBackupDiscovery")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupGcpNfsVolumeRestoreReconciler(
		skrRegistry,
		gcpnfsrestoreclientv2.NewFileRestoreClientProvider(gcpClients),
		gcpnfsbackupclientv2.NewFileBackupClientProvider(gcpClients),
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpNfsVolumeRestore")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAzureVpcPeeringReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AzureVpcPeering")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupGcpRedisInstanceReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpRedisInstance")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupGcpRedisClusterReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpRedisCluster")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAzureRedisInstanceReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AzureRedisInstance")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAzureManagedRedisReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AzureManagedRedis")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAwsRedisInstanceReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AwsRedisInstance")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAwsRedisClusterReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AwsRedisCluster")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAzureRedisClusterReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AzureRedisCluster")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAlicloudRedisInstanceReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AlicloudRedisInstance")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAlicloudRedisClusterReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AlicloudRedisCluster")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAwsVpcPeeringReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AwsVpcPeering")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupWafPolicyReconciler(skrRegistry, wafpolicyclient.NewClientProvider(), abstractions.NewOSEnvironment()); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "WafPolicy")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupCertificateReconciler(skrRegistry, certificateclient.NewClientProvider(), abstractions.NewOSEnvironment()); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Certificate")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupGcpVpcPeeringReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpVpcPeering")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupGcpNfsBackupScheduleReconciler(skrRegistry, env, clock.RealClock{}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpNfsBackupSchedule")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupSapNfsVolumeReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "SapNfsVolume")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupSapNfsVolumeSnapshotReconciler(skrRegistry, sapnfsvolumesnapshot.NewSnapshotClientProvider(), clock.RealClock{}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "SapNfsVolumeSnapshot")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupSapNfsVolumeSnapshotRestoreReconciler(skrRegistry, sapnfsvolumesnapshotrestore.NewSnapshotClientProvider(), sapnfsvolumesnapshotrestore.NewShareClientProvider()); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "SapNfsVolumeSnapshotRestore")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupSapNfsVolumeSnapshotScheduleReconciler(skrRegistry, env, clock.RealClock{}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "SapNfsVolumeSnapshotSchedule")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAwsNfsVolumeBackupReconciler(skrRegistry, awsnfsvolumebackupclient.NewClientProvider(), env); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AwsNfsVolumeBackup")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAwsNfsBackupScheduleReconciler(skrRegistry, env, clock.RealClock{}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AwsNfsBackupSchedule")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAwsNfsVolumeRestoreReconciler(skrRegistry, awsnfsvolumerestoreclient.NewClientProvider(), env); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AwsNfsVolumeRestore")
		os.Exit(1)
	}

	//if err = cloudresourcescontroller.SetupAzureRwxBackupReconciler(skrRegistry, azurerwxvolumebackupclient.NewClientProvider()); err != nil {
	//	setupLog.Error(err, "unable to create controller", "controller", "AzureRwxVolumeBackup")
	//	os.Exit(1)
	//}

	if err = cloudresourcescontroller.SetupAzureRwxRestoreReconciler(skrRegistry, azurerwxvolumebackupclient.NewClientProvider()); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AzureRwxVolumeRestore")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAzureRwxBackupScheduleReconciler(skrRegistry, env, clock.RealClock{}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AzureRwxBackupSchedule")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAzureRwxPvReconciler(skrRegistry, azurerwxpvclient.NewClientProvider()); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AzureRwxPV")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupGcpSubnetReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpSubnet")
		os.Exit(1)
	}

	if err = cloudresourcescontroller.SetupAzureVpcDnsLinkReconciler(skrRegistry); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AzureVpcDnsLink")
		os.Exit(1)
	}

	// KCP Controllers

	// credentials resolver is stateless and shared by Scope and Subscription reconcilers
	credentialsResolver := commongardener.NewCredentialsResolver(
		awsclient.NewAwsStsGardenClientProvider(),
		alicloudclient.NewAlicloudStsGardenClientProvider(),
	)
	if err = cloudcontrolcontroller.SetupScopeReconciler(
		ctx,
		mgr,
		credentialsResolver,
		activeSkrCollection,
		gcpclient.NewServiceUsageClientProvider(),
		awsexposeddataclient.NewClientProvider(),
		azureexposeddataclient.NewClientProvider(),
		gcpexposeddataclient.NewClientProvider(gcpClients),
		sapexposeddataclient.NewClientProvider(),
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Scope")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupKymaReconciler(mgr, activeSkrCollection); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Kyma")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupNfsInstanceReconciler(
		mgr,
		awsnfsinstanceclient.NewClientProvider(),
		gcpnfsinstancev2client.NewFilestoreClientProvider(gcpClients),
		sapnfsinstanceclient.NewClientProvider(),
		alicloudnfsinstanceclient.NewClientProvider(),
		env,
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "NfsInstance")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupVpcPeeringReconciler(
		mgr,
		awsvpcpeeringclient.NewClientProvider(),
		azurevpcpeeringclient.NewClientProvider(),
		gcpvpcpeeringclient.NewClientProvider(gcpClients),
		env,
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "VpcPeering")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupIpRangeReconciler(
		ctx,
		mgr,
		awsiprangeclient.NewClientProvider(),
		azureiprangeclient.NewClientProvider(),
		gcpiprangeclient.NewServiceNetworkingClientProvider(gcpClients),
		gcpiprangeclient.NewComputeClientProvider(gcpClients),
		sapiprangeclient.NewClientProvider(),
		alicloudiprangeclient.NewClientProvider(),
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "IpRange")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupRedisInstanceReconciler(
		mgr,
		gcpredisinstanceclient.NewMemorystoreClientProvider(gcpClients),
		azureredisinstanceclient.NewClientProvider(),
		awsclient.NewElastiCacheClientProvider(),
		alicloudredisinstanceclient.NewClientProvider(),
		env,
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "RedisInstance")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupNetworkReconciler(
		ctx,
		mgr,
		azurenetworkclient.NewClientProvider(),
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Network")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupNukeReconciler(
		mgr,
		activeSkrCollection,
		gcpnfsbackupclientv2.NewFileBackupClientProvider(gcpClients),
		awsnukeclient.NewClientProvider(),
		azurenukeclient.NewClientProvider(),
		env,
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Nuke")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupRedisClusterReconciler(
		mgr,
		awsclient.NewElastiCacheClientProvider(),
		azureredisclusterclient.NewClientProvider(),
		alicloudredisclusterclient.NewClientProvider(),
		env,
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "RedisCluster")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupAzureManagedRedisReconciler(
		mgr,
		azuremanagedredisclient.NewClientProvider(),
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AzureManagedRedis")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupGcpRedisClusterReconciler(
		mgr,
		gcpredisclusterclient.NewMemorystoreClientProvider(gcpClients),
		env,
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpRedisCluster")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupGcpSubnetReconciler(
		ctx,
		mgr,
		gcpsubnetclient.NewComputeClientProvider(gcpClients),
		gcpsubnetclient.NewNetworkConnectivityClientProvider(gcpClients),
		gcpsubnetclient.NewRegionOperationsClientProvider(gcpClients),
		env,
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GcpSubnet")
		os.Exit(1)
	}

	if err = cloudcontrolcontroller.SetupAzureVNetLinkReconciler(
		mgr,
		azurevnetlinkdnszoneclient.NewClientProvider(),
		azurevnetlinkdnsresolverclient.NewClientProvider(),
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AzureVNetLink")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupVpcNetworkReconciler(
		mgr,
		awsvpcnetwork.NewStateFactory(awsvpcnetworkclient.NewClientProvider()),
		azurevpcnetwork.NewStateFactory(azurevpcnetworkclient.NewClientProvider()),
		gcpvpcnetwork.NewStateFactory(gcpvpcnetworkclient.NewClientProvider(gcpClients)),
		sapvpcnetwork.NewStateFactory(sapvpcnetworkclient.NewClientProvider()),
		alicloudvpcnetwork.NewStateFactory(alicloudvpcnetworkclient.NewClientProvider()),
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "VpcNetwork")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupSubscriptionReconciler(
		mgr,
		credentialsResolver,
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Subscription")
		os.Exit(1)
	}
	if err = cloudcontrolcontroller.SetupRuntimeReconciler(
		ctx,
		mgr,
		azuresecurityclient.NewClientProvider(),
		gcpsecurityclient.NewClientProvider(gcpClients),
	); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Runtime")
		os.Exit(1)
	}
	//+kubebuilder:scaffold:builder

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	err = mgr.Add(skrLoop)
	if err != nil {
		setupLog.Error(err, "error adding SkrLooper to KCP manager")
		os.Exit(1)
	}

	err = mgr.Add(notifListener)
	if err != nil {
		setupLog.Error(err, "error adding SKR notification listener to KCP manager")
		os.Exit(1)
	}

	// Disposable EFS orphan-recovery garbage collector. Registered only when enabled in config
	// (mode != off); an unregistered Runnable cannot classify, hold a goroutine, or delete.
	// Leader-gated (NeedLeaderElection). Remove after incident close-out.
	if awsconfig.AwsConfig.EfsOrphanRecovery.Mode != awsconfig.EfsOrphanRecoveryModeOff {
		efsRecovery := awsefsrecovery.New(mgr.GetClient(), &awsconfig.AwsConfig.EfsOrphanRecovery)
		if err = mgr.Add(efsRecovery); err != nil {
			setupLog.Error(err, "error adding EFS orphan recovery runnable to KCP manager")
			os.Exit(1)
		}
	}

	setupLog.Info("starting manager")

	if err := feature.Initialize(ctx, rootLogger.WithName("ff")); err != nil {
		setupLog.Error(err, "problem initializing feature flags")
	}

	go func() {
		err := cfg.Watch(ctx.Done(), func(_ fsnotify.Event) {
			rootLogger.Info("Reloading config")
			cfg.Read()
			rootLogger.WithValues("config", cfg.PrintJson()).
				Info("Config reload dump")
		})
		if err != nil {
			rootLogger.Error(err, "Error from config watcher")
		}
	}()

	if err := mgr.Start(ctx); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
