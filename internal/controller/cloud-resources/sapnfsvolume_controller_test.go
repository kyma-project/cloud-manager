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
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/kyma-project/cloud-manager/api"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	skriprange "github.com/kyma-project/cloud-manager/pkg/skr/iprange"
	skrsapnfsvolumesnapshot "github.com/kyma-project/cloud-manager/pkg/skr/sapnfsvolumesnapshot"
	"github.com/kyma-project/cloud-manager/pkg/testinfra"
	. "github.com/kyma-project/cloud-manager/pkg/testinfra/dsl"
	"github.com/kyma-project/cloud-manager/pkg/util"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

var _ = Describe("Feature: SKR SapNfsVolume", func() {

	BeforeEach(func() {
		testinfra.SkipIfFeatureDisabled(&cloudresourcesv1beta1.SapNfsVolume{})
	})

	newRandomMapStringString := func() map[string]string {
		return map[string]string{
			uuid.NewString(): uuid.NewString()[0:8],
		}
	}

	It("Scenario: SKR SapNfsVolume is created with empty IpRange when default IpRange does not exist", func() {
		sapNfsVolumeName := "d2859451-39ed-4cc5-bf6d-d04aa8feeb5b"
		sapNfsVolume := &cloudresourcesv1beta1.SapNfsVolume{}
		kcpNfsInstance := &cloudcontrolv1beta1.NfsInstance{}
		capacityGb := 100

		pv := &corev1.PersistentVolume{}
		pvc := &corev1.PersistentVolumeClaim{}

		pvLabels := newRandomMapStringString()
		pvAnnotations := newRandomMapStringString()
		pvcLabels := newRandomMapStringString()
		pvcAnnotations := newRandomMapStringString()

		skrIpRange := &cloudresourcesv1beta1.IpRange{}
		skrIpRangeId := "3c9d6740-d374-4b9e-9667-d48290ac4abe"

		skriprange.Ignore.AddName("default")

		By("Given default SKR IpRange does not exist", func() {
			Consistently(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange,
					NewObjActions(WithName("default"), WithNamespace("kyma-system"))).
				ShouldNot(Succeed())
		})

		By("When SapNfsVolume is created with empty IpRange", func() {
			Eventually(CreateSapNfsVolume).
				WithArguments(
					infra.Ctx(), infra.SKR().Client(), sapNfsVolume,
					WithName(sapNfsVolumeName),
					WithSapNfsVolumeCapacity(capacityGb),
					WithSapNfsVolumePvLabels(pvLabels),
					WithSapNfsVolumePvAnnotations(pvAnnotations),
					WithSapNfsVolumePvcLabels(pvcLabels),
					WithSapNfsVolumePvcAnnotations(pvcAnnotations),
				).
				Should(Succeed())
		})

		By("Then default SKR IpRange is created", func() {
			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange,
					NewObjActions(WithName("default"), WithNamespace("kyma-system"))).
				Should(Succeed())
		})

		By("And Then SapNfsVolume is not ready", func() {
			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), sapNfsVolume, NewObjActions()).
				Should(Succeed())
			Expect(meta.IsStatusConditionTrue(sapNfsVolume.Status.Conditions, cloudresourcesv1beta1.ConditionTypeReady)).
				To(BeFalse(), "expected SapNfsVolume not to have Ready condition, but it has")
		})

		By("When default SKR IpRange has Ready condition", func() {
			Eventually(UpdateStatus).
				WithArguments(
					infra.Ctx(), infra.SKR().Client(), skrIpRange,
					WithSkrIpRangeStatusId(skrIpRangeId),
					WithConditions(SkrReadyCondition()),
				).
				Should(Succeed())
		})

		By("Then KCP NfsInstance is created", func() {
			// load SKR SapNfsVolume to get ID
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					sapNfsVolume,
					NewObjActions(),
					HavingFieldSet("status", "id"),
					HavingFieldValue(cloudresourcesv1beta1.StateCreating, "status", "state"),
				).
				Should(Succeed(), "expected SKR SapNfsVolume to get status.id and status creating")

			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.KCP().Client(),
					kcpNfsInstance,
					NewObjActions(
						WithName(sapNfsVolume.Status.Id),
					),
				).
				Should(Succeed())

			Eventually(Update).
				WithArguments(infra.Ctx(), infra.KCP().Client(), kcpNfsInstance, AddFinalizer(api.CommonFinalizerDeletionHook)).
				Should(Succeed(), "failed adding finalizer on KCP NfsInstance")
		})

		By("When KCP NfsInstance has Ready condition", func() {
			Eventually(UpdateStatus).
				WithArguments(
					infra.Ctx(),
					infra.KCP().Client(),
					kcpNfsInstance,
					WithNfsInstanceStatusHost(""),
					WithNfsInstanceStatusPath(""),
					WithNfsInstanceCapacity(resource.MustParse("100Gi")),
					WithConditions(KcpReadyCondition()),
				).
				Should(Succeed())
		})

		By("Then SKR PersistentVolume is created", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					pv,
					NewObjActions(WithName(sapNfsVolume.Status.Id)),
				).
				Should(Succeed())
		})

		By("And Then SKR PersistentVolumeClaim is created", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					pvc,
					NewObjActions(
						WithName(sapNfsVolume.Name),
						WithNamespace(sapNfsVolume.Namespace),
					),
				).
				Should(Succeed())
		})

		By("And Then SKR SapNfsVolume has Ready condition", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					sapNfsVolume,
					NewObjActions(),
					HavingConditionTrue(cloudresourcesv1beta1.ConditionTypeReady),
					HavingFieldValue(cloudresourcesv1beta1.StateReady, "status", "state"),
				).
				Should(Succeed())
		})

		By("And Then SKR SapNfsVolume has status.capacity set", func() {
			Expect(sapNfsVolume.Status.Capacity).To(Equal(resource.MustParse("100Gi")))
		})

		// PV assertions ===============================================================

		By("And Then SKR PersistentVolume has storage capacity equal to SapNfsVolume capacity", func() {
			expected := resource.MustParse(fmt.Sprintf("%dG", sapNfsVolume.Spec.CapacityGb))
			Expect(expected.Equal(pv.Spec.Capacity["storage"])).To(BeTrue())
		})

		By("And Then SKR PersistentVolume ReadWriteMany access", func() {
			Expect(pv.Spec.AccessModes).To(HaveLen(1))
			Expect(pv.Spec.AccessModes[0]).To(Equal(corev1.ReadWriteMany))
		})

		By("And Then SKR PersistentVolume has well-known CloudManager labels", func() {
			Expect(pv.Labels[util.WellKnownK8sLabelComponent]).To(Equal(util.DefaultCloudManagerComponentLabelValue))
			Expect(pv.Labels[util.WellKnownK8sLabelPartOf]).To(Equal(util.DefaultCloudManagerPartOfLabelValue))
			Expect(pv.Labels[util.WellKnownK8sLabelManagedBy]).To(Equal(util.DefaultCloudManagerManagedByLabelValue))
		})

		By("And Then SKR PersistentVolume has parent NFS volume label", func() {
			Expect(pv.Labels[cloudresourcesv1beta1.LabelNfsVolName]).To(Equal(sapNfsVolume.Name))
			Expect(pv.Labels[cloudresourcesv1beta1.LabelNfsVolNS]).To(Equal(sapNfsVolume.Namespace))
		})

		By("And Then SKR PersistentVolume has user defined labels", func() {
			for k, v := range pvLabels {
				Expect(pv.Labels[k]).To(Equal(v))
			}
		})

		By("And Then SKR PersistentVolume has user defined annotations", func() {
			for k, v := range pvAnnotations {
				Expect(pv.Annotations[k]).To(Equal(v))
			}
		})

		By("And Then SKR PersistentVolume has finalizer", func() {
			Expect(controllerutil.ContainsFinalizer(pv, api.CommonFinalizerDeletionHook)).To(BeTrue())
		})

		By("And Then SKR PersistentVolume has NFS host and path equal to KCP NfsInstance values", func() {
			Expect(pv.Spec.PersistentVolumeSource.NFS).NotTo(BeNil())
			Expect(pv.Spec.PersistentVolumeSource.NFS.Server).To(Equal(kcpNfsInstance.Status.Host))
			Expect(pv.Spec.PersistentVolumeSource.NFS.Path).To(Equal(kcpNfsInstance.Status.Path))
		})

		// PVC assertions ===============================================================

		By("And Then SKR PersistentVolumeClaim has well-known CloudManager labels", func() {
			Expect(pvc.Labels[util.WellKnownK8sLabelComponent]).To(Equal(util.DefaultCloudManagerComponentLabelValue))
			Expect(pvc.Labels[util.WellKnownK8sLabelPartOf]).To(Equal(util.DefaultCloudManagerPartOfLabelValue))
			Expect(pvc.Labels[util.WellKnownK8sLabelManagedBy]).To(Equal(util.DefaultCloudManagerManagedByLabelValue))
		})

		By("And Then SKR PersistentVolumeClaim has user defined labels", func() {
			for k, v := range pvcLabels {
				Expect(pvc.Labels[k]).To(Equal(v))
			}
		})

		By("And Then SKR PersistentVolumeClaim has user defined annotations", func() {
			for k, v := range pvcAnnotations {
				Expect(pvc.Annotations[k]).To(Equal(v))
			}
		})

		By("And Then SKR PersistentVolumeClaim has finalizer", func() {
			Expect(controllerutil.ContainsFinalizer(pvc, api.CommonFinalizerDeletionHook)).To(BeTrue())
		})

		By("And Then SKR PersistentVolumeClaim references PersistentVolume", func() {
			Expect(pvc.Spec.VolumeName).To(Equal(pv.Name))
		})

		// DELETE ===============================================================

		By("When SapNfsVolume is deleted", func() {
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), sapNfsVolume).
				Should(Succeed(), "failed deleting SapNfsVolume")
		})

		By("Then SKR PersistentVolumeClaim is deleted", func() {
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), pvc).
				Should(Succeed(), "expected PVC not to exist")
		})

		By("And Then SKR PersistentVolume is deleted", func() {
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), pv).
				Should(Succeed(), "expected PV not to exist")
		})

		By("And Then KCP NfsInstance is marked for deletion", func() {
			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.KCP().Client(), kcpNfsInstance, NewObjActions(), HavingDeletionTimestamp()).
				Should(Succeed(), "expected KCP NfsInstance to be marked for deletion")
		})

		By("When KCP NfsInstance finalizer is removed and it is deleted", func() {
			Eventually(Update).
				WithArguments(infra.Ctx(), infra.KCP().Client(), kcpNfsInstance, RemoveFinalizer(api.CommonFinalizerDeletionHook)).
				Should(Succeed(), "failed removing finalizer on KCP NfsInstance")
		})

		By("Then SKR SapNfsVolume is deleted", func() {
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), sapNfsVolume).
				Should(Succeed(), "expected SapNfsVolume not to exist")
		})

		By("// cleanup: delete default SKR IpRange", func() {
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange).
				Should(Succeed())
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange).
				Should(Succeed())
		})

	})

	It("Scenario: SKR SapNfsVolume with dataSource.snapshot propagates SnapshotId to KCP NfsInstance", func() {
		sapNfsVolumeName := "22dddcba-3884-4720-acf9-15b22eabd70d"
		sapNfsVolume := &cloudresourcesv1beta1.SapNfsVolume{}
		kcpNfsInstance := &cloudcontrolv1beta1.NfsInstance{}
		capacityGb := 100
		snapshotName := uuid.NewString()
		openstackSnapshotId := "manila-snapshot-id-12345"
		snapshot := &cloudresourcesv1beta1.SapNfsVolumeSnapshot{}

		skrIpRange := &cloudresourcesv1beta1.IpRange{}
		skrIpRangeId := "e5f68641-3d05-45a8-a4d2-9169f482cf42"

		skriprange.Ignore.AddName("default")
		skrsapnfsvolumesnapshot.Ignore.AddName(snapshotName)
		defer skrsapnfsvolumesnapshot.Ignore.RemoveName(snapshotName)

		By("Given default SKR IpRange exists and is Ready", func() {
			Eventually(CreateObj).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange,
					WithName("default"), WithNamespace("kyma-system")).
				Should(Succeed())

			Eventually(UpdateStatus).
				WithArguments(
					infra.Ctx(), infra.SKR().Client(), skrIpRange,
					WithSkrIpRangeStatusId(skrIpRangeId),
					WithConditions(SkrReadyCondition()),
				).
				Should(Succeed())
		})

		By("And Given SapNfsVolumeSnapshot exists and is Ready", func() {
			snapshot.Name = snapshotName
			snapshot.Namespace = DefaultSkrNamespace
			snapshot.Spec.SourceVolume = corev1.ObjectReference{Name: sapNfsVolumeName}
			Eventually(func() error {
				return infra.SKR().Client().Create(infra.Ctx(), snapshot)
			}).Should(Succeed())

			Eventually(func() error {
				if err := infra.SKR().Client().Get(infra.Ctx(), types.NamespacedName{
					Name:      snapshotName,
					Namespace: DefaultSkrNamespace,
				}, snapshot); err != nil {
					return err
				}
				snapshot.Status.State = cloudresourcesv1beta1.StateReady
				snapshot.Status.OpenstackId = openstackSnapshotId
				snapshot.Status.Conditions = []metav1.Condition{
					{
						Type:               cloudresourcesv1beta1.ConditionTypeReady,
						Status:             metav1.ConditionTrue,
						Reason:             cloudresourcesv1beta1.ConditionReasonReady,
						Message:            "Ready",
						LastTransitionTime: metav1.Now(),
					},
				}
				return infra.SKR().Client().Status().Update(infra.Ctx(), snapshot)
			}).Should(Succeed())
		})

		By("When SapNfsVolume is created with dataSource.snapshot", func() {
			sapNfsVolume.Name = sapNfsVolumeName
			sapNfsVolume.Namespace = DefaultSkrNamespace
			sapNfsVolume.Spec.CapacityGb = capacityGb
			sapNfsVolume.Spec.DataSource = &cloudresourcesv1beta1.SapNfsVolumeDataSource{
				Snapshot: &corev1.ObjectReference{Name: snapshotName},
			}
			Eventually(func() error {
				return infra.SKR().Client().Create(infra.Ctx(), sapNfsVolume)
			}).Should(Succeed())
		})

		By("Then KCP NfsInstance is created with SnapshotId field set", func() {
			// load SKR SapNfsVolume to get ID
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					sapNfsVolume,
					NewObjActions(),
					HavingFieldSet("status", "id"),
				).
				Should(Succeed(), "expected SKR SapNfsVolume to get status.id")

			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.KCP().Client(),
					kcpNfsInstance,
					NewObjActions(
						WithName(sapNfsVolume.Status.Id),
					),
				).
				Should(Succeed(), "expected KCP NfsInstance to be created")

			Expect(kcpNfsInstance.Spec.Instance.OpenStack).NotTo(BeNil())
			Expect(kcpNfsInstance.Spec.Instance.OpenStack.SnapshotId).To(Equal(openstackSnapshotId))
		})

		By("// cleanup", func() {
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), sapNfsVolume).
				Should(Succeed())
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), snapshot).
				Should(SucceedIgnoreNotFound())
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange).
				Should(Succeed())
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange).
				Should(Succeed())
		})
	})

	It("Scenario: SKR SapNfsVolume can not be deleted if used by SapNfsVolumeSnapshot", func() {
		const (
			sapNfsVolumeName = "052e6c43-b351-4654-afe4-a21d1e0fe0c0"
			skrIpRangeId     = "9dcd3ee6-b328-45d4-8915-9a2125d919db"
		)
		snapshotName := "79e05b9e-119b-465a-994d-0490cbe931e6"

		skrIpRange := &cloudresourcesv1beta1.IpRange{}
		sapNfsVolume := &cloudresourcesv1beta1.SapNfsVolume{}
		kcpNfsInstance := &cloudcontrolv1beta1.NfsInstance{}
		snapshot := &cloudresourcesv1beta1.SapNfsVolumeSnapshot{}

		skriprange.Ignore.AddName("default")
		skrsapnfsvolumesnapshot.Ignore.AddName(snapshotName)
		defer skrsapnfsvolumesnapshot.Ignore.RemoveName(snapshotName)

		By("Given default SKR IpRange exists and is Ready", func() {
			Eventually(CreateObj).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange,
					WithName("default"), WithNamespace("kyma-system")).
				Should(Succeed())
			Eventually(UpdateStatus).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange,
					WithSkrIpRangeStatusId(skrIpRangeId),
					WithConditions(SkrReadyCondition()),
				).Should(Succeed())
		})

		By("And Given SKR SapNfsVolume is created and Ready", func() {
			Eventually(CreateSapNfsVolume).
				WithArguments(infra.Ctx(), infra.SKR().Client(), sapNfsVolume,
					WithName(sapNfsVolumeName),
					WithSapNfsVolumeCapacity(100),
				).Should(Succeed())

			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), sapNfsVolume,
					NewObjActions(), HavingFieldSet("status", "id")).
				Should(Succeed())

			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.KCP().Client(), kcpNfsInstance,
					NewObjActions(WithName(sapNfsVolume.Status.Id))).
				Should(Succeed())

			Eventually(UpdateStatus).
				WithArguments(infra.Ctx(), infra.KCP().Client(), kcpNfsInstance,
					WithNfsInstanceStatusHost(""),
					WithNfsInstanceStatusPath(""),
					WithNfsInstanceCapacity(resource.MustParse("100Gi")),
					WithConditions(KcpReadyCondition()),
				).Should(Succeed())

			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), sapNfsVolume,
					NewObjActions(), HavingConditionTrue(cloudresourcesv1beta1.ConditionTypeReady)).
				Should(Succeed())
		})

		By("And Given SapNfsVolumeSnapshot exists referencing the volume", func() {
			snapshot.Name = snapshotName
			snapshot.Namespace = DefaultSkrNamespace
			snapshot.Spec.SourceVolume = corev1.ObjectReference{Name: sapNfsVolumeName}
			Eventually(func() error {
				return infra.SKR().Client().Create(infra.Ctx(), snapshot)
			}).Should(Succeed())
			time.Sleep(50 * time.Millisecond)
		})

		By("When SKR SapNfsVolume is deleted", func() {
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), sapNfsVolume).
				Should(Succeed())
		})

		By("Then SKR SapNfsVolume has Warning condition", func() {
			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), sapNfsVolume,
					NewObjActions(), HavingConditionTrue(cloudresourcesv1beta1.ConditionTypeWarning)).
				Should(Succeed(), "expected SapNfsVolume to have Warning condition")
		})

		By("And Then SKR SapNfsVolume has DeleteWhileUsed reason", func() {
			cond := meta.FindStatusCondition(sapNfsVolume.Status.Conditions, cloudresourcesv1beta1.ConditionTypeWarning)
			Expect(cond.Reason).To(Equal(cloudresourcesv1beta1.ConditionTypeDeleteWhileUsed))
			Expect(cond.Message).To(Equal(fmt.Sprintf("Can not be deleted while used by: [%s/%s]", snapshot.Namespace, snapshot.Name)))
		})

		By("// cleanup: delete snapshot", func() {
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), snapshot).
				Should(SucceedIgnoreNotFound())
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), snapshot).
				Should(Succeed())
		})

		By("// cleanup: SapNfsVolume is deleted once snapshot is gone", func() {
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), sapNfsVolume).
				Should(Succeed(), "expected SapNfsVolume to be deleted after snapshot was removed")
		})

		By("// cleanup: delete default SKR IpRange", func() {
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange).
				Should(SucceedIgnoreNotFound())
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange).
				Should(Succeed())
		})
	})

})
