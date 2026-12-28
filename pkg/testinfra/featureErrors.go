package testinfra

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/go-logr/logr"

	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/looper"
)

// featureErrors collects the feature errors logged through the logger from newFeatureErrors:
// a feature evaluated without a provider, an object whose feature has no toggle, and every code defect the looper gate reports.
// Events are matched by their "event" field, not by message text. A gate defect needs a non-empty "reason" field.
type featureErrors struct {
	mu      sync.Mutex
	defects []string
}

// newFeatureErrors returns the collector and a logger that records into it and forwards everything to base.
func newFeatureErrors(base logr.Logger) (*featureErrors, logr.Logger) {
	collector := &featureErrors{}
	next := base.GetSink()
	if depthSink, ok := next.(logr.CallDepthLogSink); ok {
		next = depthSink.WithCallDepth(1)
	}
	return collector, logr.New(&featureErrorSink{collector: collector, next: next})
}

// Err is nil when no feature error was logged.
func (f *featureErrors) Err() error {
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.defects) == 0 {
		return nil
	}
	return errors.New("feature errors were logged during the suite:\n  - " + strings.Join(f.defects, "\n  - "))
}

func (f *featureErrors) inspect(kv []any) {
	fields := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		if name, ok := kv[i].(string); ok {
			fields[name] = fmt.Sprint(kv[i+1])
		}
	}

	var defect string
	switch fields[feature.LogKeyEvent] {
	case feature.EventMissingProvider:
		defect = fmt.Sprintf("feature %q was evaluated without a provider, called from %s", fields[feature.LogKeyKey], fields[feature.LogKeyCaller])
	case feature.EventGateDefect:
		defect = fmt.Sprintf("feature %q of an object has no toggle, called from %s", fields[feature.LogKeyKey], fields[feature.LogKeyCaller])
	case looper.FeatureGateDefectEvent:
		if fields[feature.LogKeyReason] == "" {
			return
		}
		defect = fmt.Sprintf("feature gate defect %s: %s %s has feature %q, see %s",
			fields[feature.LogKeyReason], fields[feature.LogKeyKind], fields[feature.LogKeySubject], fields[feature.LogKeyFeature], fields[feature.LogKeySee])
	default:
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.defects = append(f.defects, defect)
}

// featureErrorSink inspects the errors it is given and passes every call on to next, which is nil when the base logger discards.
type featureErrorSink struct {
	collector *featureErrors
	next      logr.LogSink
	values    []any
}

func (s *featureErrorSink) Init(logr.RuntimeInfo) {}

func (s *featureErrorSink) Enabled(level int) bool {
	return s.next != nil && s.next.Enabled(level)
}

func (s *featureErrorSink) Info(level int, msg string, keysAndValues ...any) {
	if s.next != nil {
		s.next.Info(level, msg, keysAndValues...)
	}
}

func (s *featureErrorSink) Error(err error, msg string, keysAndValues ...any) {
	s.collector.inspect(slices.Concat(s.values, keysAndValues))
	if s.next != nil {
		s.next.Error(err, msg, keysAndValues...)
	}
}

func (s *featureErrorSink) WithValues(keysAndValues ...any) logr.LogSink {
	derived := &featureErrorSink{collector: s.collector, next: s.next, values: slices.Concat(s.values, keysAndValues)}
	if s.next != nil {
		derived.next = s.next.WithValues(keysAndValues...)
	}
	return derived
}

func (s *featureErrorSink) WithName(name string) logr.LogSink {
	derived := &featureErrorSink{collector: s.collector, next: s.next, values: s.values}
	if s.next != nil {
		derived.next = s.next.WithName(name)
	}
	return derived
}
