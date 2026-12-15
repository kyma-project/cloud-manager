package cloudresources

import (
	"fmt"

	"github.com/kyma-project/cloud-manager/api"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	skriprange "github.com/kyma-project/cloud-manager/pkg/skr/iprange"
	"github.com/kyma-project/cloud-manager/pkg/testinfra"
	. "github.com/kyma-project/cloud-manager/pkg/testinfra/dsl"
	"github.com/kyma-project/cloud-manager/pkg/util"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
)

var _ = Describe("Feature: SKR AwsNfsVolume", func() {

	BeforeEach(func() {
		testinfra.SkipIfFeatureDisabled(&cloudresourcesv1beta1.AwsNfsVolume{})
	})

	It("Scenario: SKR AwsNfsVolume is created with specified IpRange", func() {

		skrIpRangeName := "3ef3cbbc-b347-4762-b63a-c1ec9555be65"
		skrIpRange := &cloudresourcesv1beta1.IpRange{}
		skrIpRangeId := "db018167-dd48-4d8c-aa3c-ea9e2ed05307"

		By("And Given SKR IpRange exists", func() {
			// tell skriprange reconciler to ignore this SKR IpRange
			skriprange.Ignore.AddName(skrIpRangeName)

			Eventually(CreateSkrIpRange).
				WithArguments(
					infra.Ctx(), infra.SKR().Client(), skrIpRange,
					WithName(skrIpRangeName),
				).
				Should(Succeed())
		})
		By("And Given SKR IpRange has Ready condition", func() {
			Eventually(UpdateStatus).
				WithArguments(
					infra.Ctx(), infra.SKR().Client(), skrIpRange,
					WithSkrIpRangeStatusCidr(skrIpRange.Spec.Cidr),
					WithSkrIpRangeStatusId(skrIpRangeId),
					WithConditions(SkrReadyCondition()),
				).
				Should(Succeed())
		})

		awsNfsVolumeName := "b0fe166e-917c-4dd0-8bb3-978190b6661d"
		awsNfsVolume := &cloudresourcesv1beta1.AwsNfsVolume{}
		awsNfsVolumeCapacity := "100G"

		skrKymaRef := util.Must(infra.ScopeProvider().GetScope(infra.Ctx(), types.NamespacedName{Name: awsNfsVolumeName}))

		const (
			pvName = "4e0a550e-a247-44b1-8232-cb973ba053b3"
		)
		pvLabels := map[string]string{
			"foo": "1",
		}
		pvAnnotations := map[string]string{
			"bar": "2",
		}

		const (
			pvcName = "some-pvc-custom-name"
		)

		pvcLabels := map[string]string{
			"buz": "3",
		}
		pvcAnnotations := map[string]string{
			"qux": "4",
		}

		By("When AwsNfsVolume is created", func() {
			Eventually(CreateAwsNfsVolume).
				WithArguments(
					infra.Ctx(), infra.SKR().Client(), awsNfsVolume,
					WithName(awsNfsVolumeName),
					WithIpRange(skrIpRange.Name),
					WithAwsNfsVolumeCapacity(awsNfsVolumeCapacity),
					WithAwsNfsVolumePvName(pvName),
					WithAwsNfsVolumePvLabels(pvLabels),
					WithAwsNfsVolumePvAnnotations(pvAnnotations),
					WithAwsNfsVolumePvcName(pvcName),
					WithAwsNfsVolumePvcLabels(pvcLabels),
					WithAwsNfsVolumePvcAnnotations(pvcAnnotations),
				).
				Should(Succeed())
		})

		kcpNfsInstance := &cloudcontrolv1beta1.NfsInstance{}

		By("Then KCP NfsInstance is created", func() {
			// load SKR AwsNfsVolume to get ID
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					awsNfsVolume,
					NewObjActions(),
					HavingFieldSet("status", "id"),
					HavingFieldValue(cloudresourcesv1beta1.StateProcessing, "status", "state"),
				).
				Should(Succeed(), "expected SKR AwsNfsVolume to get status.id")

			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.KCP().Client(),
					kcpNfsInstance,
					NewObjActions(
						WithName(awsNfsVolume.Status.Id),
					),
				).
				Should(Succeed())

			Eventually(Update).
				WithArguments(infra.Ctx(), infra.KCP().Client(), kcpNfsInstance, AddFinalizer(api.CommonFinalizerDeletionHook)).
				Should(Succeed(), "failed adding finalizer on KCP NfsInstance")
		})

		By("And has label cloud-manager.kyma-project.io/kymaName", func() {
			Expect(kcpNfsInstance.Labels[cloudcontrolv1beta1.LabelKymaName]).To(Equal(skrKymaRef.Name))
		})

		By("And has label cloud-manager.kyma-project.io/remoteName", func() {
			Expect(kcpNfsInstance.Labels[cloudcontrolv1beta1.LabelRemoteName]).To(Equal(awsNfsVolume.Name))
		})

		By("And has label cloud-manager.kyma-project.io/remoteNamespace", func() {
			Expect(kcpNfsInstance.Labels[cloudcontrolv1beta1.LabelRemoteNamespace]).To(Equal(awsNfsVolume.Namespace))
		})

		By("And has spec.scope.name equal to SKR Cluster kyma name", func() {
			Expect(kcpNfsInstance.Spec.Scope.Name).To(Equal(skrKymaRef.Name))
		})

		By("And has spec.remoteRef matching to to SKR IpRange", func() {
			Expect(kcpNfsInstance.Spec.RemoteRef.Namespace).To(Equal(awsNfsVolume.Namespace))
			Expect(kcpNfsInstance.Spec.RemoteRef.Name).To(Equal(awsNfsVolume.Name))
		})

		By("And has spec.instance.aws equal to SKR AwsNfsVolume.spec values", func() {
			Expect(string(kcpNfsInstance.Spec.Instance.Aws.Throughput)).To(Equal(string(awsNfsVolume.Spec.Throughput)))
			Expect(string(kcpNfsInstance.Spec.Instance.Aws.PerformanceMode)).To(Equal(string(awsNfsVolume.Spec.PerformanceMode)))
		})

		By("And has spec.ipRange.name equal to SKR IpRange.status.id", func() {
			Expect(kcpNfsInstance.Spec.IpRange.Name).To(Equal(skrIpRange.Status.Id))
		})

		// KCP Error

		By("When KCP NfsInstance has Error condition", func() {
			Eventually(UpdateStatus).
				WithArguments(
					infra.Ctx(),
					infra.KCP().Client(),
					kcpNfsInstance,
					WithConditions(metav1.Condition{
						Type:               cloudcontrolv1beta1.ConditionTypeReady,
						Status:             metav1.ConditionFalse,
						ObservedGeneration: kcpNfsInstance.Generation,
						Reason:             cloudcontrolv1beta1.ReasonError,
						Message:            "some error message",
					}),
					WithNfsInstanceStatusCapacity(resource.MustParse("12Ki")),
				).
				Should(Succeed())
		})

		By("Then SKR AwsNfsVolume has Error condition", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					awsNfsVolume,
					NewObjActions(),
					HavingConditionFalse(cloudresourcesv1beta1.ConditionTypeReady),
				).
				Should(Succeed())
			readyCond := meta.FindStatusCondition(awsNfsVolume.Status.Conditions, cloudresourcesv1beta1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(cloudcontrolv1beta1.ReasonError))
			Expect(readyCond.Message).To(Equal("some error message"))
		})

		// KCP Ready

		By("When KCP NfsInstance has Ready condition", func() {
			kcpNfsInstance.Status.Conditions = nil
			Eventually(UpdateStatus).
				WithArguments(
					infra.Ctx(),
					infra.KCP().Client(),
					kcpNfsInstance,
					WithNfsInstanceStatusHost(""),
					WithConditions(KcpReadyCondition()),
					WithNfsInstanceStatusCapacity(resource.MustParse("12Ki")),
				).
				Should(Succeed())
		})

		By("Then SKR AwsNfsVolume has Ready condition", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					awsNfsVolume,
					NewObjActions(),
					HavingConditionTrue(cloudresourcesv1beta1.ConditionTypeReady),
					NotHavingConditionTrue(cloudresourcesv1beta1.ConditionTypeError),
					HavingFieldValue(cloudresourcesv1beta1.StateReady, "status", "state"),
				).
				Should(Succeed())
		})

		By("And Then SKR AwsNfsVolume status.capacity match nfsInstance status.capacity", func() {
			Expect(awsNfsVolume.Status.Capacity.Equal(kcpNfsInstance.Status.Capacity)).To(BeTrue(), "Expected AwsNfsVolume capacity %s to match NfsInstance capacity %s", awsNfsVolume.Status.Capacity.String(), kcpNfsInstance.Status.Capacity.String())
			Expect(awsNfsVolume.Status.Capacity).To(BeComparableTo(kcpNfsInstance.Status.Capacity),
				"expected AwsNfsVolume to have capacity %s, but got %s", kcpNfsInstance.Status.Capacity.String(),
				awsNfsVolume.Status.Capacity.String())
		})

		pv := &corev1.PersistentVolume{}

		By("And Then SKR PersistentVolume is created", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					pv,
					NewObjActions(
						WithName(pvName),
					),
				).
				Should(Succeed())
		})

		By("And it has defined cloud-manager default labels", func() {
			Expect(pv.Labels[util.WellKnownK8sLabelComponent]).ToNot(BeNil())
			Expect(pv.Labels[util.WellKnownK8sLabelPartOf]).ToNot(BeNil())
			Expect(pv.Labels[util.WellKnownK8sLabelManagedBy]).ToNot(BeNil())
		})

		By("And it has user defined custom labels", func() {
			for k, v := range pvLabels {
				Expect(pv.Labels).To(HaveKeyWithValue(k, v), fmt.Sprintf("expected PV to have label %s=%s", k, v))
			}
		})

		By("And it has user defined custom annotations", func() {
			for k, v := range pvAnnotations {
				Expect(pv.Annotations).To(HaveKeyWithValue(k, v), fmt.Sprintf("expected PV to have annotation %s=%s", k, v))
			}
		})

		By("And it has defined cloud-manager finalizer", func() {
			Expect(pv.Finalizers).To(ContainElement(api.CommonFinalizerDeletionHook))
		})

		pvc := &corev1.PersistentVolumeClaim{}

		By("And Then SKR PersistentVolumeClaim is created", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					pvc,
					NewObjActions(
						WithName(pvcName),
						WithNamespace(awsNfsVolume.Namespace),
					),
				).
				Should(Succeed())
		})

		By("And its .spec.volumeName is PV name", func() {
			Expect(pvc.Spec.VolumeName).To(Equal(pvName))
		})

		By("And it has defined cloud-manager default labels", func() {
			Expect(pv.Labels[util.WellKnownK8sLabelComponent]).ToNot(BeNil())
			Expect(pv.Labels[util.WellKnownK8sLabelPartOf]).ToNot(BeNil())
			Expect(pv.Labels[util.WellKnownK8sLabelManagedBy]).ToNot(BeNil())
		})

		By("And it has defined custom label for capacity", func() {
			Expect(pvc.Labels[cloudresourcesv1beta1.LabelStorageCapacity]).To(Equal(awsNfsVolumeCapacity))
		})

		By("And it has user defined custom labels", func() {
			for k, v := range pvcLabels {
				Expect(pvc.Labels).To(HaveKeyWithValue(k, v), fmt.Sprintf("expected PVC to have label %s=%s", k, v))
			}
		})

		By("And it has user defined custom annotations", func() {
			for k, v := range pvcAnnotations {
				Expect(pvc.Annotations).To(HaveKeyWithValue(k, v), fmt.Sprintf("expected PVC to have annotation %s=%s", k, v))
			}
		})

		By("And it has defined cloud-manager finalizer", func() {
			Expect(pv.Finalizers).To(ContainElement(api.CommonFinalizerDeletionHook))
		})

		// DELETE -----------------------------------------

		By("When AwsNfsVolume is deleted", func() {
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), awsNfsVolume).
				Should(Succeed(), "failed deleting AwsNfsVolume")
		})

		By("Then SKR AwsNfsVolume has Deleting state", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					awsNfsVolume,
					NewObjActions(),
					HavingFieldValue(cloudresourcesv1beta1.StateDeleting, "status", "state"),
				).
				Should(Succeed(), "expected AwsNfsVolume to have Deleting state")

			readyCond := meta.FindStatusCondition(awsNfsVolume.Status.Conditions, cloudresourcesv1beta1.ConditionTypeReady)
			Expect(readyCond).ToNot(BeNil())
			Expect(readyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(readyCond.Reason).To(Equal(cloudresourcesv1beta1.ReasonDeleting))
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

		By("Then SKR AwsNfsVolume is deleted", func() {
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), awsNfsVolume).
				Should(Succeed(), "expected AwsNfsVolume not to exist")
		})

		// CleanUp -----------------------

		By("// cleanup: Delete IpRange", func() {
			Expect(Delete(infra.Ctx(), infra.SKR().Client(), skrIpRange)).To(Succeed())
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange).
				Should(Succeed())
		})
	})

	It("Scenario: SKR AwsNfsVolume is created with empty IpRange when default IpRange does not exist", func() {

		awsNfsVolumeName := "10359994-aed2-4454-bb5f-7c246fa4d9e2"
		skrIpRangeId := "ca4a3f9a-5539-4383-8e0a-3e7c86577a09"
		awsNfsVolume := &cloudresourcesv1beta1.AwsNfsVolume{}
		kcpNfsInstance := &cloudcontrolv1beta1.NfsInstance{}
		skrIpRange := &cloudresourcesv1beta1.IpRange{}

		skriprange.Ignore.AddName("default")

		By("Given default SKR IpRange does not exist", func() {
			Consistently(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange,
					NewObjActions(WithName("default"), WithNamespace("kyma-system"))).
				ShouldNot(Succeed())
		})

		By("When AwsNfsVolume is created with empty IpRange", func() {
			Eventually(CreateAwsNfsVolume).
				WithArguments(
					infra.Ctx(), infra.SKR().Client(), awsNfsVolume,
					WithName(awsNfsVolumeName),
					WithAwsNfsVolumeCapacity("100G"),
				).
				Should(Succeed())
		})

		By("Then default SKR IpRange is created", func() {
			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange,
					NewObjActions(WithName("default"), WithNamespace("kyma-system"))).
				Should(Succeed())
		})

		By("And Then default SKR IpRange has label app.kubernetes.io/managed-by: cloud-manager", func() {
			Expect(skrIpRange.Labels["app.kubernetes.io/managed-by"]).To(Equal("cloud-manager"))
		})

		By("And Then default SKR IpRange has label app.kubernetes.io/part-of: kyma", func() {
			Expect(skrIpRange.Labels["app.kubernetes.io/part-of"]).To(Equal("kyma"))
		})

		By("And Then AwsNfsVolume is not ready", func() {
			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), awsNfsVolume, NewObjActions()).
				Should(Succeed())
			Expect(meta.IsStatusConditionTrue(awsNfsVolume.Status.Conditions, cloudresourcesv1beta1.ConditionTypeReady)).
				To(BeFalse(), "expected AwsNfsVolume not to have Ready condition, but it has")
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
			// load SKR AwsNfsVolume to get ID
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					awsNfsVolume,
					NewObjActions(),
					HavingFieldSet("status", "id"),
					HavingFieldValue(cloudresourcesv1beta1.StateProcessing, "status", "state"),
				).
				Should(Succeed(), "expected SKR AwsNfsVolume to get status.id and status creating")

			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.KCP().Client(),
					kcpNfsInstance,
					NewObjActions(
						WithName(awsNfsVolume.Status.Id),
					),
				).
				Should(Succeed())
		})

		By("When KCP NfsInstance has Ready condition", func() {
			Eventually(UpdateStatus).
				WithArguments(
					infra.Ctx(),
					infra.KCP().Client(),
					kcpNfsInstance,
					WithNfsInstanceStatusHost(""),
					WithConditions(KcpReadyCondition()),
					WithNfsInstanceStatusCapacity(resource.MustParse("12Ki")),
				).
				Should(Succeed())
		})

		By("Then SKR AwsNfsVolume has Ready condition", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					awsNfsVolume,
					NewObjActions(),
					HavingConditionTrue(cloudresourcesv1beta1.ConditionTypeReady),
					HavingFieldValue(cloudresourcesv1beta1.StateReady, "status", "state"),
				).
				Should(Succeed())
		})

		By("And Then SKR AwsNfsVolume status.capacity match nfsInstance status.capacity", func() {
			Expect(awsNfsVolume.Status.Capacity).To(BeComparableTo(kcpNfsInstance.Status.Capacity),
				"expected AwsNfsVolume to have capacity %s, but got %s", kcpNfsInstance.Status.Capacity.String(),
				awsNfsVolume.Status.Capacity.String())
		})

		pv := &corev1.PersistentVolume{}
		By("And Then SKR PersistentVolume is created", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					pv,
					NewObjActions(WithName(awsNfsVolume.Status.Id)),
				).
				Should(Succeed())
		})

		By("When AwsNfsVolume is deleted", func() {
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), awsNfsVolume).
				Should(Succeed())
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), awsNfsVolume).
				Should(Succeed(), "expected AwsNfsVolume not to exist, but it still does")
		})

		By("Then PersistentVolume does not exist", func() {
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), pv).
				Should(Succeed(), "expected PersistentVolume not to exist, but it still does")
		})

		By("And Then KCP NfsInstance does not exist", func() {
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.KCP().Client(), kcpNfsInstance).
				Should(Succeed(), "expected KCP NfsInstance not to exist, but it still does")
		})

		By("And Then SKR default IpRange exists", func() {
			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange, NewObjActions()).
				Should(Succeed())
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

	It("Scenario: SKR AwsNfsVolume is created with empty IpRangeRef when default IpRange already exist", func() {

		awsNfsVolumeName := "50c9827a-76b7-4790-9343-d4ed457a3d25"
		skrIpRangeId := "b42613aa-ece1-4c3d-84fc-a2467fc38cc6"
		awsNfsVolume := &cloudresourcesv1beta1.AwsNfsVolume{}
		kcpNfsInstance := &cloudcontrolv1beta1.NfsInstance{}
		skrIpRange := &cloudresourcesv1beta1.IpRange{}

		skriprange.Ignore.AddName("default")

		By("Given default SKR IpRange exists", func() {
			Eventually(CreateSkrIpRange).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange, WithName("default"), WithNamespace("kyma-system")).
				Should(Succeed())
		})

		By("And Given default SKR IpRange has Ready condition", func() {
			Eventually(UpdateStatus).
				WithArguments(
					infra.Ctx(), infra.SKR().Client(), skrIpRange,
					WithSkrIpRangeStatusId(skrIpRangeId),
					WithConditions(SkrReadyCondition()),
				).
				Should(Succeed())
		})

		By("When AwsNfsVolume is created with empty IpRangeRef", func() {
			Eventually(CreateAwsNfsVolume).
				WithArguments(
					infra.Ctx(), infra.SKR().Client(), awsNfsVolume,
					WithName(awsNfsVolumeName),
					WithAwsNfsVolumeCapacity("100G"),
				).
				Should(Succeed())
		})

		By("Then KCP NfsInstance is created", func() {
			// load SKR AwsNfsVolume to get ID
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					awsNfsVolume,
					NewObjActions(),
					HavingFieldSet("status", "id"),
					HavingFieldValue(cloudresourcesv1beta1.StateProcessing, "status", "state"),
				).
				Should(Succeed(), "expected SKR AwsNfsVolume to get status.id and status creating")

			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.KCP().Client(),
					kcpNfsInstance,
					NewObjActions(
						WithName(awsNfsVolume.Status.Id),
					),
				).
				Should(Succeed())
		})

		By("When KCP NfsInstance has Ready condition", func() {
			Eventually(UpdateStatus).
				WithArguments(
					infra.Ctx(),
					infra.KCP().Client(),
					kcpNfsInstance,
					WithNfsInstanceStatusHost(""),
					WithConditions(KcpReadyCondition()),
					WithNfsInstanceStatusCapacity(resource.MustParse("12Ki")),
				).
				Should(Succeed())
		})

		By("Then SKR AwsNfsVolume has Ready condition", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					awsNfsVolume,
					NewObjActions(),
					HavingConditionTrue(cloudresourcesv1beta1.ConditionTypeReady),
					HavingFieldValue(cloudresourcesv1beta1.StateReady, "status", "state"),
				).
				Should(Succeed())
		})

		By("And Then SKR AwsNfsVolume status.capacity match nfsInstance status.capacity", func() {
			Expect(awsNfsVolume.Status.Capacity).To(BeComparableTo(kcpNfsInstance.Status.Capacity),
				"expected AwsNfsVolume to have capacity %s, but got %s", kcpNfsInstance.Status.Capacity.String(),
				awsNfsVolume.Status.Capacity.String())
		})

		pv := &corev1.PersistentVolume{}
		By("And Then SKR PersistentVolume is created", func() {
			Eventually(LoadAndCheck).
				WithArguments(
					infra.Ctx(),
					infra.SKR().Client(),
					pv,
					NewObjActions(WithName(awsNfsVolume.Status.Id)),
				).
				Should(Succeed())
		})

		By("When AwsNfsVolume is deleted", func() {
			Eventually(Delete).
				WithArguments(infra.Ctx(), infra.SKR().Client(), awsNfsVolume).
				Should(Succeed())
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), awsNfsVolume).
				Should(Succeed(), "expected AwsNfsVolume not to exist, but it still does")
		})

		By("Then PersistentVolume does not exist", func() {
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.SKR().Client(), pv).
				Should(Succeed(), "expected PersistentVolume not to exist, but it still does")
		})

		By("And Then KCP NfsInstance does not exist", func() {
			Eventually(IsDeleted).
				WithArguments(infra.Ctx(), infra.KCP().Client(), kcpNfsInstance).
				Should(Succeed(), "expected KCP NfsInstance not to exist, but it still does")
		})

		By("And Then SKR default IpRange exists", func() {
			Eventually(LoadAndCheck).
				WithArguments(infra.Ctx(), infra.SKR().Client(), skrIpRange, NewObjActions()).
				Should(Succeed())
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

})
