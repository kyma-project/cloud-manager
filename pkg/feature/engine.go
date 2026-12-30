package feature

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/go-logr/logr"
	"gopkg.in/yaml.v3"
)

const (
	eventConfigIssue = "featureConfigIssue"
	// EventMissingProvider is the "event" field of the error log of a feature evaluated without a provider.
	EventMissingProvider = "featureConfigMissingProvider"
	// EventGateDefect is the "event" field of the error log of an object whose feature has no toggle.
	EventGateDefect      = "featureConfigGateDefect"
	eventAbsentAttribute = "featureConfigRuleAttributeAbsent"
	hintAbsentAttribute  = "this call site's context never carries %s; the rule cannot match here"
	reasonNoEntries      = "no entries found"
	reasonNoValidEntries = "no valid entries found"
	unknownCaller        = "unknown"
	callerSearchDepth    = 32
	defaultSkipPkgPath   = "github.com/kyma-project/cloud-manager/pkg/feature"
)

// Log field names used by more than one feature log; one-off fields stay literal.
const (
	LogKeyEvent    = "event"
	LogKeyKey      = "key"
	LogKeyCaller   = "caller"
	LogKeyReason   = "reason"
	LogKeyKind     = "kind"
	LogKeySubject  = "subject"
	LogKeyFeature  = "feature"
	LogKeySee      = "see"
	LogKeySeverity = "severity"
)

type engineInput struct {
	Logger          logr.Logger
	ToggleKeys      []string
	GateKeys        []string
	EmbeddedEnabled []byte
	Dir             string
	Files           map[string]*yaml.Node
	SkipPkgPath     string
	Info            map[string]featureInfo
}

type engine struct {
	logger      logr.Logger
	skipPkgPath string
	matrix      matrixConfig
	sources     map[string]configSource
	reported    []configIssue
	known       []string
	decoded     decodedConfig

	dedup   sync.Map
	callers sync.Map
}

// decodedConfig is what the engine decoded from the config, kept for the report.
type decodedConfig struct {
	set      *configSet
	embedded enableConfig
	info     map[string]featureInfo
}

type dedupKey struct {
	event     string
	key       string
	rule      string
	attribute string
	caller    string
}

type dedupEntry struct {
	suppressed atomic.Int64
}

func newEngine(in engineInput) *engine {
	catalog := newKeyCatalog(in.ToggleKeys, in.GateKeys)
	e := &engine{
		logger:      in.Logger,
		skipPkgPath: in.SkipPkgPath,
		sources:     map[string]configSource{},
		known:       catalog.known,
	}
	if e.skipPkgPath == "" {
		e.skipPkgPath = defaultSkipPkgPath
	}

	set := loadConfigSet(in, catalog)
	embedded, embeddedErr := parseEnableConfig(in.EmbeddedEnabled)
	enabled, enabledSource, enabledIssues := resolveEnabled(set, embedded, embeddedErr)

	e.decoded = decodedConfig{set: set, embedded: embedded, info: in.Info}
	e.matrix = matrixConfig{
		enabled:  enabled,
		strict:   compileStrictRules(set.strict),
		loose:    compileLooseRules(set.loose),
		disabled: toSet(set.disabled),
		toggles:  toSet(in.ToggleKeys),
	}
	for _, name := range []string{fileStrict, fileLoose, fileDisabled} {
		e.sources[name] = sourceOf(set.outcomes[name])
	}
	e.sources[fileEnabled] = enabledSource

	for _, issue := range slices.Concat(set.issues, enabledIssues) {
		e.report(issue)
	}
	e.logStartup(embedded)
	return e
}

func loadConfigSet(in engineInput, keys keyCatalog) *configSet {
	if in.Files != nil {
		return loadConfigNodes(in.Files, keys)
	}
	return loadConfigDir(in.Dir, keys)
}

func sourceOf(outcome fileOutcome) configSource {
	switch outcome {
	case outcomeLoaded, outcomeBlank:
		return sourceExternal
	case outcomeIgnored:
		return sourceIgnored
	default:
		return sourceAbsent
	}
}

func resolveEnabled(set *configSet, embedded enableConfig, embeddedErr error) (enableConfig, configSource, []configIssue) {
	var issues []configIssue
	source := sourceEmbedded
	switch set.outcomes[fileEnabled] {
	case outcomeLoaded:
		if len(set.enabled) > 0 {
			if embeddedErr != nil {
				issues = append(issues, embeddedIssue(embeddedErr, effectDriftSkipped))
			}
			return set.enabled, sourceExternal, issues
		}
		issues = append(issues, noEnableEntriesIssue(severityError, reasonNoValidEntries))
		source = sourceIgnored
	case outcomeBlank:
		issues = append(issues, noEnableEntriesIssue(severityWarning, reasonNoEntries))
	case outcomeIgnored:
		source = sourceIgnored
	}
	if embeddedErr != nil {
		return nil, source, append(issues, embeddedIssue(embeddedErr, effectNothingEnabled))
	}
	return embedded, source, issues
}

func noEnableEntriesIssue(severity issueSeverity, reason string) configIssue {
	return configIssue{
		Severity: severity,
		File:     fileEnabled,
		Path:     pathRoot,
		Reason:   reason,
		Effect:   effectNoEntries,
	}
}

func embeddedIssue(err error, effect string) configIssue {
	return configIssue{
		Severity: severityError,
		File:     "embedded " + fileEnabled,
		Path:     pathRoot,
		Reason:   err.Error(),
		Effect:   effect,
	}
}

func (e *engine) report(issue configIssue) {
	e.reported = append(e.reported, issue)
	kv := []any{
		LogKeyEvent, eventConfigIssue,
		LogKeySeverity, string(issue.Severity),
		"file", issue.File,
		"path", issue.Path,
		LogKeyReason, issue.Reason,
		"effect", issue.Effect,
		"hint", issue.Hint,
	}
	if issue.Severity == severityError {
		e.logger.Error(nil, issue.String(), kv...)
		return
	}
	e.logger.Info(issue.String(), kv...)
}

func (e *engine) value(ctx context.Context, key string) bool {
	ffCtx := MustContextFromCtx(ctx)
	reader := NewContextReaderFromFFCtx(ffCtx)
	if reader.IsTrial() {
		return false
	}
	provider := reader.Provider()
	if provider == "" {
		e.reportMissingProvider(key)
		return false
	}
	if e.isDisabled(key) {
		return false
	}
	attrs := ffCtx.attributes()
	state := e.matrix.enabledState(key, provider, func(rules []compiledRule) bool { return anyRuleMatches(rules, attrs) })
	if state != cellOff {
		return true
	}
	e.reportAbsentAttributes(key, attrs)
	return false
}

func (e *engine) isDisabled(key string) bool {
	_, disabled := e.matrix.disabled[key]
	return disabled
}

func (e *engine) reportMissingProvider(key string) {
	caller := e.callerOutsideSkipPkg()
	if !e.claimFirstOccurrence(dedupKey{event: EventMissingProvider, key: key, caller: caller}) {
		return
	}
	e.logger.Error(nil, "feature evaluated without provider, treated as off",
		LogKeyEvent, EventMissingProvider,
		LogKeyKey, key,
		LogKeyCaller, caller,
	)
}

func (e *engine) claimFirstOccurrence(id dedupKey) bool {
	if entry, seen := e.dedup.Load(id); seen {
		entry.(*dedupEntry).suppressed.Add(1)
		return false
	}
	entry, seen := e.dedup.LoadOrStore(id, &dedupEntry{})
	if seen {
		entry.(*dedupEntry).suppressed.Add(1)
		return false
	}
	return true
}

type absentAttribute struct {
	rule      string
	path      string
	attribute string
}

func (e *engine) absentAttributes(key string, attrs map[string]any) []absentAttribute {
	candidates := [][]compiledRule{e.matrix.strict[key], e.matrix.loose[key]}
	if _, toggle := e.matrix.toggles[key]; toggle {
		candidates = append(candidates, e.matrix.loose[wildcardKey])
	}
	var found []absentAttribute
	for _, rules := range candidates {
		for _, rule := range rules {
			for _, name := range rule.absentAttributes(attrs) {
				a := absentAttribute{rule: rule.label, path: rule.path, attribute: name}
				if !slices.Contains(found, a) {
					found = append(found, a)
				}
			}
		}
	}
	return found
}

func (e *engine) reportAbsentAttributes(key string, attrs map[string]any) {
	absent := e.absentAttributes(key, attrs)
	if len(absent) == 0 {
		return
	}
	caller := e.callerOutsideSkipPkg()
	for _, a := range absent {
		if !e.claimFirstOccurrence(dedupKey{event: eventAbsentAttribute, key: key, rule: a.path, attribute: a.attribute, caller: caller}) {
			continue
		}
		e.warn("feature rule cannot match, context lacks attribute",
			LogKeyEvent, eventAbsentAttribute,
			LogKeyKey, key,
			"rule", a.rule,
			"attribute", a.attribute,
			LogKeyCaller, caller,
			"hint", fmt.Sprintf(hintAbsentAttribute, a.attribute),
		)
	}
}

func (e *engine) callerOutsideSkipPkg() string {
	const framesUpToValueCaller = 4
	var pcs [callerSearchDepth]uintptr
	n := runtime.Callers(framesUpToValueCaller, pcs[:])
	for _, pc := range pcs[:n] {
		if caller := e.callerOfPC(pc); caller != "" {
			return caller
		}
	}
	return unknownCaller
}

// callerOfPC returns "file:line" for pc, or "" when pc lies inside the skipped package.
func (e *engine) callerOfPC(pc uintptr) string {
	if cached, ok := e.callers.Load(pc); ok {
		return cached.(string)
	}
	caller := ""
	frames := runtime.CallersFrames([]uintptr{pc})
	for {
		frame, more := frames.Next()
		if frame.Function != "" && !strings.HasPrefix(frame.Function, e.skipPkgPath+".") {
			caller = fmt.Sprintf("%s:%d", frame.File, frame.Line)
			break
		}
		if !more {
			break
		}
	}
	e.callers.Store(pc, caller)
	return caller
}

func (e *engine) issues() []configIssue {
	return slices.Clone(e.reported)
}
