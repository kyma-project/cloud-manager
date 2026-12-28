package looper

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kyma-project/cloud-manager/pkg/feature"
)

// failureRecorder is a TestingT that records whether the checker failed.
type failureRecorder struct{ failures []string }

func (r *failureRecorder) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func TestSkrStatusCheckerIsStrict(t *testing.T) {
	const kindGroup = "wafpolicy.cloud-resources.kyma-project.io"
	enabledStarting := []string{"FeatureEnabled: true", "Starting"}

	testData := []struct {
		title      string
		recFeature string
		recorded   []string
		expFeature string
		expected   []string
		passes     bool
	}{
		{"same feature and outcomes", "waf", enabledStarting, "waf", enabledStarting, true},
		{"an outcome is missing from the status", "waf", []string{"FeatureEnabled: true"}, "waf", enabledStarting, false},
		{"an outcome is missing from the expectation", "waf", enabledStarting, "waf", []string{"FeatureEnabled: true"}, false},
		{"another feature", "nfs", enabledStarting, "waf", enabledStarting, false},
		{"nothing recorded", "waf", nil, "waf", []string{"FeatureEnabled: false"}, false},
	}

	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			ctx := feature.ContextBuilderFromCtx(context.Background()).
				Feature(data.recFeature).
				ObjKindGroup(kindGroup).
				Build(context.Background())
			status := NewSkrStatus(ctx)
			status.Handle(ctx, "Controller").outcomes = data.recorded
			recorder := &failureRecorder{}

			NewSkrStatusChecker(status).Controller().CheckAll(recorder, []SkrStatusTestCase{
				{Kind: kindGroup, Title: "Controller", Type: KindFormObj, Outcomes: data.expected, Feature: data.expFeature},
			})

			assert.Equal(t, data.passes, len(recorder.failures) == 0, "%v", recorder.failures)
		})
	}
}

func TestKindHandleRecordsFeatureEnabled(t *testing.T) {
	ctx := feature.ContextBuilderFromCtx(context.Background()).Feature("waf").Build(context.Background())
	status := NewSkrStatus(ctx)

	h := status.Handle(ctx, "Controller")
	h.RecordFeatureDecision(true)
	h.RecordFeatureDecision(false)

	assert.Equal(t, "waf", h.feature)
	assert.Equal(t, []string{"FeatureEnabled: true", "FeatureEnabled: false"}, h.outcomes)
}
