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

package cloudresources

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/kyma-project/cloud-manager/pkg/util"

	iprangeallocate "github.com/kyma-project/cloud-manager/pkg/kcp/iprange/allocate"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	clocktesting "k8s.io/utils/clock/testing"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/common/abstractions"
	"github.com/kyma-project/cloud-manager/pkg/common/rate"
	"github.com/kyma-project/cloud-manager/pkg/quota"
	"github.com/kyma-project/cloud-manager/pkg/testinfra"

	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	//+kubebuilder:scaffold:imports
)

// These tests use Ginkgo (BDD-style Go testing framework). Refer to
// http://onsi.github.io/ginkgo/ to learn more about Ginkgo.

var infra testinfra.Infra

var addressSpace = util.Must(iprangeallocate.NewAddressSpace("10.0.0.0/8"))

// testFakeClock is a fake clock shared across controller tests.
// v2 backup schedule tests use it to advance time deterministically.
var testFakeClock = clocktesting.NewFakeClock(time.Now())

func TestControllers(t *testing.T) {
	if len(os.Getenv("PROJECTROOT")) == 0 {
		t.Skip("Skipping TestControllers since PROJECTROOT env var is not set. It should point to dir where Makefile is. Check `make test` for details.")
		return
	}
	RegisterFailHandler(Fail)

	RunSpecs(t, "SKR Controller Suite")
}

var _ = BeforeSuite(func() {
	logf.SetLogger(zap.New(zap.WriteTo(GinkgoWriter), zap.UseDevMode(true)))

	By("bootstrapping SKR test environment")
	var err error
	infra, err = testinfra.Start()
	Expect(err).
		NotTo(HaveOccurred(), "failed starting infra clusters")

	rate.SetValuesForTests()

	Expect(infra.KCP().GivenNamespaceExists(infra.KCP().Namespace())).
		NotTo(HaveOccurred(), "failed creating namespace %s in KCP", infra.KCP().Namespace())
	Expect(infra.SKR().GivenNamespaceExists(infra.SKR().Namespace())).
		NotTo(HaveOccurred(), "failed creating namespace %s in SKR", infra.SKR().Namespace())
	Expect(infra.SKR().GivenNamespaceExists("kyma-system")).
		NotTo(HaveOccurred(), "failed creating namespace kyma-system in SKR")
	Expect(infra.Garden().GivenNamespaceExists(infra.Garden().Namespace())).
		NotTo(HaveOccurred(), "failed creating namespace %s in Garden", infra.Garden().Namespace())

	// Quota override
	quota.SkrQuota.Override(&cloudresourcesv1beta1.IpRange{}, infra.SKR().Scheme(), "", 1000)

	// Setup environment variables
	env := abstractions.NewMockedEnvironment(map[string]string{})

	// Setup controllers
	// Test Only PV Controller
	Expect(testinfra.SetupPvController(infra.Registry())).
		NotTo(HaveOccurred())
	// Test Only PVC Controller
	Expect(testinfra.SetupPVCController(infra.Registry())).
		NotTo(HaveOccurred())
	// CloudResources
	Expect(SetupCloudResourcesReconciler(infra.Registry(), infra.AwsMock().CloudResourcesProvider())).
		NotTo(HaveOccurred())
	// IpRange
	Expect(SetupIpRangeReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// AwsNfsVolume
	Expect(SetupAwsNfsVolumeReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// AlicloudNfsVolume
	Expect(SetupAlicloudNfsVolumeReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// SapNfsVolume
	Expect(SetupSapNfsVolumeReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// GcpNfsVolume
	Expect(SetupGcpNfsVolumeReconciler(infra.Registry(), infra.GcpMock2().NfsBackupV2Provider())).
		NotTo(HaveOccurred())
	// GcpNfsVolumeRestore (v2 providers)
	Expect(SetupGcpNfsVolumeRestoreReconciler(infra.Registry(), infra.GcpMock2().NfsRestoreV2Provider(), infra.GcpMock2().NfsBackupV2Provider())).
		NotTo(HaveOccurred())
	// GcpNfsVolumeBackup (v2 provider)
	Expect(SetupGcpNfsVolumeBackupReconciler(infra.Registry(), infra.GcpMock2().NfsBackupV2Provider())).
		NotTo(HaveOccurred())
	// GcpNfsVolumeBackupDiscovery
	Expect(SetupGcpNfsVolumeBackupDiscoveryReconciler(infra.Registry(), infra.GcpMock2().NfsBackupV2Provider())).
		NotTo(HaveOccurred())
	// GcpRedisInstance
	Expect(SetupGcpRedisInstanceReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// GcpRedisCluster
	Expect(SetupGcpRedisClusterReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// AwsRedisInstance
	Expect(SetupAwsRedisInstanceReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// AwsRedisCluster
	Expect(SetupAwsRedisClusterReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// AzureRedisInstance
	Expect(SetupAzureRedisInstanceReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// AzureRedisCluster
	Expect(SetupAzureRedisClusterReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// AzureManagedRedis
	Expect(SetupAzureManagedRedisReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// AlicloudRedisInstance
	Expect(SetupAlicloudRedisInstanceReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// AlicloudRedisCluster
	Expect(SetupAlicloudRedisClusterReconciler(infra.Registry())).
		NotTo(HaveOccurred())
	// NfsBackupSchedule
	Expect(SetupGcpNfsBackupScheduleReconciler(infra.Registry(), env, testFakeClock)).NotTo(HaveOccurred())

	// AzureVpcPeering
	Expect(SetupAzureVpcPeeringReconciler(infra.Registry()))

	// AwsVpcPeering
	Expect(SetupAwsVpcPeeringReconciler(infra.Registry()))

	// AzureVNetLink
	Expect(SetupAzureVpcDnsLinkReconciler(infra.Registry()))

	Expect(addressSpace.Reserve("10.128.0.0/10")).NotTo(HaveOccurred())

	//GCP Vpc Peering
	Expect(SetupGcpVpcPeeringReconciler(infra.Registry())).NotTo(HaveOccurred())

	//AzureRwxBackup Schedule
	Expect(SetupAzureRwxBackupScheduleReconciler(infra.Registry(), env, testFakeClock)).NotTo(HaveOccurred())

	// SapNfsVolumeSnapshot
	Expect(SetupSapNfsVolumeSnapshotReconciler(infra.Registry(), infra.SapMock().SnapshotClientProvider(), testFakeClock)).
		NotTo(HaveOccurred())

	// SapNfsVolumeSnapshotRestore
	Expect(SetupSapNfsVolumeSnapshotRestoreReconciler(infra.Registry(), infra.SapMock().SnapshotClientProvider(), infra.SapMock().ShareClientProvider())).
		NotTo(HaveOccurred())

	// SapNfsVolumeSnapshotSchedule
	Expect(SetupSapNfsVolumeSnapshotScheduleReconciler(infra.Registry(), env, testFakeClock)).
		NotTo(HaveOccurred())

	// GcpSubnet
	Expect(SetupGcpSubnetReconciler(infra.Registry())).
		NotTo(HaveOccurred())

	// WafPolicy
	Expect(SetupWafPolicyReconciler(infra.Registry(), infra.AwsMock().WebAclProvider(), env)).
		NotTo(HaveOccurred())

	// Certificate
	Expect(SetupCertificateReconciler(infra.Registry(), infra.AwsMock().CertificateProvider(), env)).
		NotTo(HaveOccurred())

	// Start controllers
	testinfra.ExpectRegistryFeatures(infra.Registry(), infra.SKR().Scheme())
	infra.StartSkrControllers(context.Background())
})

var _ = AfterSuite(func() {
	By("tearing down the test environment")

	err := testinfra.PrintMetrics()
	Expect(err).NotTo(HaveOccurred())

	err = infra.Stop()
	Expect(err).NotTo(HaveOccurred())
})

var _ = ReportAfterSuite("gherkin report", testinfra.ReportAfterSuite)
