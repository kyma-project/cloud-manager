package feature

import (
	"testing"

	"github.com/stretchr/testify/assert"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

func TestObjectGate(t *testing.T) {
	const (
		aws    = string(cloudcontrolv1beta1.ProviderAws)
		gcp    = string(cloudcontrolv1beta1.ProviderGCP)
		azure  = string(cloudcontrolv1beta1.ProviderAzure)
		none   = ""
		known  = true
		unkn   = false
		trial  = true
		nTrial = false
	)

	testData := []struct {
		title          string
		feature        types.FeatureName
		objProviders   []string
		known          bool
		onFor          string
		runner         string
		trial          bool
		expected       bool
		expectedReason string
	}{
		{"module on trial", types.FeatureModule, nil, known, none, aws, trial, true, gateReasonModule},
		{"module not registered", types.FeatureModule, nil, unkn, none, aws, nTrial, true, gateReasonModule},
		{"prerequisite not trial", types.FeaturePrerequisite, nil, known, none, aws, nTrial, true, gateReasonPrerequisite},
		{"prerequisite not registered", types.FeaturePrerequisite, nil, unkn, none, aws, nTrial, true, gateReasonPrerequisite},
		{"prerequisite on trial", types.FeaturePrerequisite, nil, known, none, aws, trial, false, gateReasonPrerequisiteTrial},
		{"prerequisite not registered on trial", types.FeaturePrerequisite, nil, unkn, none, aws, trial, false, gateReasonPrerequisiteTrial},
		{"unknown feature", types.FeatureUnknown, nil, unkn, aws, aws, nTrial, false, gateReasonUnknownFeature},
		{"unknown feature even if registered", types.FeatureUnknown, nil, known, aws, aws, nTrial, false, gateReasonUnknownFeature},
		{"feature missing from registry", "nfss", nil, unkn, aws, aws, nTrial, false, gateReasonUnknownKey},
		{"runner provider enabled", types.FeatureNfs, []string{aws, gcp}, known, aws, aws, nTrial, true, gateReasonRunnerEnabled},
		{"runner provider not enabled", types.FeatureNfs, []string{aws, gcp}, known, gcp, aws, nTrial, false, gateReasonRunnerDisabled},
		{"runner provider not in object providers", types.FeatureNfs, []string{aws, gcp}, known, azure, azure, nTrial, false, gateReasonRunnerUnsupported},
		{"no runner, object provider enabled", types.FeatureWAF, []string{aws}, known, aws, none, nTrial, true, gateReasonObjProviderEnabled},
		{"no runner, object provider not enabled", types.FeatureWAF, []string{aws}, known, none, none, nTrial, false, gateReasonNoProviderEnabled},
		{"no runner, any of object providers enabled", types.FeatureNfs, []string{aws, gcp}, known, gcp, none, nTrial, true, gateReasonObjProviderEnabled},
		{"no runner, nil object providers means all", types.FeatureRedis, nil, known, azure, none, nTrial, true, gateReasonObjProviderEnabled},
		{"no runner, empty object providers means all", types.FeatureRedis, []string{}, known, azure, none, nTrial, true, gateReasonObjProviderEnabled},
		{"no runner, nil object providers, none enabled", types.FeatureRedis, nil, known, none, none, nTrial, false, gateReasonNoProviderEnabled},
		{"runner, nil object providers means all", types.FeatureRedis, nil, known, azure, azure, nTrial, true, gateReasonRunnerEnabled},
		{"runner outside all providers, nil object providers", types.FeatureRedis, nil, known, "foo", "foo", nTrial, false, gateReasonRunnerUnsupported},
	}

	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			enabled := func(provider string) bool { return data.onFor != none && provider == data.onFor }
			decision := ObjectGate(GateInput{
				Feature:        data.feature,
				ObjProviders:   data.objProviders,
				RunnerProvider: data.runner,
				Trial:          data.trial,
				Known:          data.known,
				Enabled:        enabled,
			})
			assert.Equal(t, data.expected, decision.On)
			assert.Equal(t, data.expectedReason, decision.Reason)
		})
	}
}

func TestGateDecisionDefect(t *testing.T) {
	enabled := func(string) bool { return true }
	tests := []struct {
		title  string
		in     GateInput
		defect bool
	}{
		{"unknown feature", GateInput{Feature: types.FeatureUnknown, Enabled: enabled}, true},
		{"key without toggle", GateInput{Feature: "nfss", Enabled: enabled}, true},
		{"module", GateInput{Feature: types.FeatureModule}, false},
		{"prerequisite on trial", GateInput{Feature: types.FeaturePrerequisite, Trial: true}, false},
		{"known feature enabled", GateInput{Feature: types.FeatureNfs, Known: true, Enabled: enabled}, false},
		{"known feature disabled", GateInput{Feature: types.FeatureNfs, Known: true, Enabled: func(string) bool { return false }}, false},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			assert.Equal(t, tt.defect, ObjectGate(tt.in).IsDefect())
		})
	}
}
