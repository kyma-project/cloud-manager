package azurerwxpv

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	commonscope "github.com/kyma-project/cloud-manager/pkg/skr/common/scope"
)

const (
	azureFilesDriver = "file.csi.azure.com"
	azureDiskDriver  = "disk.csi.azure.com"
)

// pvState answers Obj only; the predicate reads nothing else.
type pvState struct {
	commonscope.State
	pv *corev1.PersistentVolume
}

func (s pvState) Obj() client.Object { return s.pv }

func newPV(phase corev1.PersistentVolumePhase, driver string, policy corev1.PersistentVolumeReclaimPolicy) *corev1.PersistentVolume {
	pv := &corev1.PersistentVolume{}
	pv.Name = "pv"
	pv.Status.Phase = phase
	pv.Spec.PersistentVolumeReclaimPolicy = policy
	pv.Spec.CSI = &corev1.CSIPersistentVolumeSource{Driver: driver}
	return pv
}

func TestAzureRwxPvPredicate(t *testing.T) {
	tests := []struct {
		phase  corev1.PersistentVolumePhase
		driver string
		policy corev1.PersistentVolumeReclaimPolicy
		want   bool
	}{
		{corev1.VolumeReleased, azureFilesDriver, corev1.PersistentVolumeReclaimDelete, true},
		{corev1.VolumeBound, azureFilesDriver, corev1.PersistentVolumeReclaimDelete, false},
		{corev1.VolumeFailed, azureFilesDriver, corev1.PersistentVolumeReclaimDelete, false},
		{corev1.VolumeReleased, azureDiskDriver, corev1.PersistentVolumeReclaimDelete, false},
		{corev1.VolumeReleased, azureFilesDriver, corev1.PersistentVolumeReclaimRetain, false},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s %s %s", tt.phase, tt.driver, tt.policy), func(t *testing.T) {
			state := pvState{pv: newPV(tt.phase, tt.driver, tt.policy)}

			assert.Equal(t, tt.want, AzureRwxPvPredicate()(context.Background(), &State{State: state}))
		})
	}
}

func TestAzureRwxPvPredicateWithoutCSISource(t *testing.T) {
	pv := newPV(corev1.VolumeReleased, azureFilesDriver, corev1.PersistentVolumeReclaimDelete)
	pv.Spec.CSI = nil

	assert.False(t, AzureRwxPvPredicate()(context.Background(), &State{State: pvState{pv: pv}}))
}
