package quotaIpRange

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	cloudresourcescontroller "github.com/kyma-project/cloud-manager/internal/controller/cloud-resources"
	"github.com/kyma-project/cloud-manager/pkg/common/rate"
	"github.com/kyma-project/cloud-manager/pkg/common/watcher"
	"github.com/kyma-project/cloud-manager/pkg/quota"

	"github.com/kyma-project/cloud-manager/pkg/testinfra"
	"github.com/kyma-project/cloud-manager/pkg/testinfra/dsl"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	//+kubebuilder:scaffold:imports
)

// These tests use Ginkgo (BDD-style Go testing framework). Refer to
// http://onsi.github.io/ginkgo/ to learn more about Ginkgo.

var infra testinfra.Infra
var w watcher.Watcher

var _ = BeforeEach(func() {
	w.Emit(infra.Ctx(), reconcile.Request{}, dsl.NewWatcherGinkgoTestStart())
})

var _ = AfterEach(func() {
	w.Emit(infra.Ctx(), reconcile.Request{}, dsl.NewWatcherGinkgoTestEnd())
})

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
	quota.SkrQuota.Override(&cloudresourcesv1beta1.IpRange{}, infra.SKR().Scheme(), "", 1)

	// Setup controllers
	// IpRange
	Expect(cloudresourcescontroller.SetupIpRangeReconciler(infra.Registry())).
		NotTo(HaveOccurred())

	// Start controllers
	infra.StartSkrControllers(context.Background())

	logFilePath := filepath.Join(os.Getenv("PROJECTROOT"), "tmp", "ctrl-watcher-log-quotaIpRange.yaml")
	_ = os.MkdirAll(filepath.Join(os.Getenv("PROJECTROOT"), "tmp"), os.ModePerm)
	_ = os.Remove(logFilePath)
	w = watcher.New(infra.SkrManager(), watcher.NewDefaultObjectHandler(logFilePath))
	Expect(w.ForSKR()).To(Succeed())
	toCtx, toCancel := context.WithTimeout(infra.Ctx(), 10*time.Second)
	defer toCancel()
	Expect(infra.SkrManager().GetCache().WaitForCacheSync(toCtx)).To(BeTrue())
	Expect(toCtx.Err()).NotTo(HaveOccurred())
})

var _ = AfterSuite(func() {
	By("tearing down the test environment")

	err := testinfra.PrintMetrics()
	Expect(err).NotTo(HaveOccurred())

	err = infra.Stop()
	Expect(err).NotTo(HaveOccurred())
})

var _ = ReportAfterSuite("gherkin report", testinfra.ReportAfterSuite)
