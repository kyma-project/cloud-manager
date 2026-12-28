package azure

import (
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	featuretypes "github.com/kyma-project/cloud-manager/pkg/feature/types"
	azurerwxpvclient "github.com/kyma-project/cloud-manager/pkg/skr/azurerwxpv/client"
	"github.com/kyma-project/cloud-manager/pkg/testinfra"
	. "github.com/kyma-project/cloud-manager/pkg/testinfra/dsl"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

var _ = Describe("Feature: SKR AzureRwxPv", func() {

	It("Scenario: Released Delete PV loses its file share and Retain PV keeps it", func() {
		testinfra.SkipIfRegisteredFeatureDisabled(infra.Registry(), featuretypes.FeatureAzureRwxPv)

		const (
			deletePvName = "azure-rwx-pv-delete"
			retainPvName = "azure-rwx-pv-retain"
			deleteHandle = "azure-rg-01#azure-storage-account-01#share-delete###default"
			retainHandle = "azure-rg-01#azure-storage-account-01#share-retain###default"
		)

		scope := &cloudcontrolv1beta1.Scope{}
		deletePv := &corev1.PersistentVolume{}
		retainPv := &corev1.PersistentVolume{}

		createPv := func(pv *corev1.PersistentVolume, name, handle string, policy corev1.PersistentVolumeReclaimPolicy) {
			GinkgoHelper()
			pv.ObjectMeta = metav1.ObjectMeta{Name: name}
			pv.Spec = corev1.PersistentVolumeSpec{
				Capacity:                      corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")},
				AccessModes:                   []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
				PersistentVolumeReclaimPolicy: policy,
				CSI:                           &corev1.CSIPersistentVolumeSource{Driver: "file.csi.azure.com", VolumeHandle: handle},
			}
			Eventually(CreateObj).
				WithArguments(infra.Ctx(), infra.SKR().Client(), pv).
				Should(Succeed())
			DeferCleanup(func() {
				// envtest has no controller that removes PV finalizers
				Eventually(func() error {
					if err := infra.SKR().Client().Get(infra.Ctx(), types.NamespacedName{Name: pv.Name}, pv); err != nil {
						return err
					}
					pv.Finalizers = nil
					return infra.SKR().Client().Update(infra.Ctx(), pv)
				}).Should(Succeed())
				Eventually(Delete).WithArguments(infra.Ctx(), infra.SKR().Client(), pv).Should(Succeed())
				Eventually(IsDeleted).WithArguments(infra.Ctx(), infra.SKR().Client(), pv).Should(Succeed())
			})
		}

		release := func(pv *corev1.PersistentVolume) {
			GinkgoHelper()
			Eventually(func() error {
				if err := infra.SKR().Client().Get(infra.Ctx(), types.NamespacedName{Name: pv.Name}, pv); err != nil {
					return err
				}
				pv.Status.Phase = corev1.VolumeReleased
				return infra.SKR().Client().Status().Update(infra.Ctx(), pv)
			}).Should(Succeed())
		}

		var fileShares azurerwxpvclient.Client

		By("Given Azure scope exists", func() {
			kymaRef, err := infra.ScopeProvider().GetScope(infra.Ctx(), types.NamespacedName{Name: deletePvName})
			Expect(err).NotTo(HaveOccurred())
			Eventually(GivenScopeAzureExists).
				WithArguments(infra.Ctx(), infra, scope, WithName(kymaRef.Name)).
				Should(Succeed())
			DeferCleanup(func() {
				Eventually(Delete).WithArguments(infra.Ctx(), infra.KCP().Client(), scope).Should(Succeed())
				Eventually(IsDeleted).WithArguments(infra.Ctx(), infra.KCP().Client(), scope).Should(Succeed())
			})
		})

		By("And Given a file share exists for each PV", func() {
			azureScope := scope.Spec.Scope.Azure
			var err error
			fileShares, err = infra.AzureMock().RwxPvProvider()(infra.Ctx(), "", "", azureScope.SubscriptionId, azureScope.TenantId)
			Expect(err).NotTo(HaveOccurred())
			Expect(fileShares.CreateFileShare(infra.Ctx(), deleteHandle)).To(Succeed())
			Expect(fileShares.CreateFileShare(infra.Ctx(), retainHandle)).To(Succeed())
		})

		By("And Given a Delete PV and a Retain PV exist", func() {
			createPv(deletePv, deletePvName, deleteHandle, corev1.PersistentVolumeReclaimDelete)
			createPv(retainPv, retainPvName, retainHandle, corev1.PersistentVolumeReclaimRetain)
		})

		By("When both PVs are released, the Retain PV first", func() {
			// the PV controller has one worker, so the Delete PV is reconciled after the Retain PV
			release(retainPv)
			release(deletePv)
		})

		By("Then the file share of the Delete PV is deleted", func() {
			Eventually(func() (bool, error) {
				fs, err := fileShares.GetFileShare(infra.Ctx(), deleteHandle)
				return fs == nil, err
			}).Should(BeTrue())
		})

		By("And the file share of the Retain PV still exists", func() {
			Consistently(func() (bool, error) {
				fs, err := fileShares.GetFileShare(infra.Ctx(), retainHandle)
				return fs != nil, err
			}, "1s", "100ms").Should(BeTrue())
		})
	})
})
