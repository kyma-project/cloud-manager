package feature

import (
	"cmp"
	"slices"
	"strings"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const (
	eventSource           = "featureConfigSource"
	eventUnusedKeys       = "featureConfigUnusedKeys"
	eventDrift            = "featureConfigDrift"
	eventMatrix           = "featureConfigMatrix"
	eventLooseRules       = "featureConfigLooseRules"
	eventUnknownAttribute = "featureConfigUnknownAttribute"
	eventSummary          = "featureConfigSummary"

	driftRemedy  = "add to " + fileEnabled + ", or list in " + fileDisabled
	looseHint    = "use " + fileStrict + " for routine per-shoot enablement"
	matrixLegend = "on=enabled, off=not enabled, conditional=enabled only where a rule matches, disabled-by-list=suppressed by " + fileDisabled
)

var contextAttributes = []string{
	types.KeyLandscape, types.KeyFeature, types.KeyPlane, types.KeyProvider, types.KeyBrokerPlan,
	types.KeyGlobalAccount, types.KeySubAccount, types.KeyKyma, types.KeyShoot, types.KeyRegion,
	types.KeyAllKindGroups, types.KeyObjKindGroup, types.KeyCrdKindGroup, types.KeyBusolaKindGroup,
}

type cellState string

const (
	cellOn             cellState = "on"
	cellOff            cellState = "off"
	cellConditional    cellState = "conditional"
	cellDisabledByList cellState = "disabled-by-list"
)

type matrixConfig struct {
	enabled  enableConfig
	strict   map[string][]compiledRule
	loose    map[string][]compiledRule
	disabled map[string]struct{}
	toggles  map[string]struct{}
}

func effectiveMatrix(cfg matrixConfig, keys, providers []string) map[string]map[string]cellState {
	matrix := make(map[string]map[string]cellState, len(keys))
	for _, key := range keys {
		cells := make(map[string]cellState, len(providers))
		for _, provider := range providers {
			cells[provider] = cfg.cell(key, provider)
		}
		matrix[key] = cells
	}
	return matrix
}

func (c matrixConfig) cell(key, provider string) cellState {
	state := c.enabledState(key, provider, func(rules []compiledRule) bool { return rulesMayApply(rules, provider) })
	if _, disabled := c.disabled[key]; disabled && state != cellOff {
		return cellDisabledByList
	}
	return state
}

func (c matrixConfig) enabledState(key, provider string, applies func([]compiledRule) bool) cellState {
	if slices.Contains(c.enabled[key], provider) {
		return cellOn
	}
	if applies(c.strict[key]) || applies(c.loose[key]) {
		return cellConditional
	}
	if _, isToggle := c.toggles[key]; isToggle && applies(c.loose[wildcardKey]) {
		return cellConditional
	}
	return cellOff
}

func rulesMayApply(rules []compiledRule, provider string) bool {
	return slices.ContainsFunc(rules, func(rule compiledRule) bool {
		want, constrained := rule.attrs[types.KeyProvider]
		return !constrained || want == provider
	})
}

func (e *engine) logStartup(embedded enableConfig) {
	e.logSources()
	e.logUnusedKeys()
	e.logDrift(embedded)
	e.logMatrix()
	e.logLooseRules()
	e.logSummary()
}

func (e *engine) warn(msg string, kv ...any) {
	e.logger.Info(msg, append(kv, LogKeySeverity, string(severityWarning))...)
}

func (e *engine) logSources() {
	for _, file := range configFiles {
		e.logger.Info("feature config source", LogKeyEvent, eventSource, "file", file, "source", string(e.sources[file]))
	}
}

func (e *engine) logUnusedKeys() {
	unused := []string{}
	for _, key := range e.known {
		if !e.namedInConfig(key) {
			unused = append(unused, key)
		}
	}
	e.logger.Info("feature keys present in no config", LogKeyEvent, eventUnusedKeys, "keys", unused)
}

func (e *engine) namedInConfig(key string) bool {
	_, enabled := e.matrix.enabled[key]
	_, strict := e.matrix.strict[key]
	_, loose := e.matrix.loose[key]
	_, disabled := e.matrix.disabled[key]
	return enabled || strict || loose || disabled
}

func (e *engine) logDrift(embedded enableConfig) {
	if e.sources[fileEnabled] != sourceExternal {
		return
	}
	var missing []string
	for key, providers := range embedded {
		if _, disabled := e.matrix.disabled[key]; disabled {
			continue
		}
		for _, provider := range providers {
			if !slices.Contains(e.matrix.enabled[key], provider) {
				missing = append(missing, key+"/"+provider)
			}
		}
	}
	if len(missing) == 0 {
		return
	}
	slices.Sort(missing)
	e.warn("external enable file lacks embedded entries", LogKeyEvent, eventDrift, "entries", missing, "remedy", driftRemedy)
}

type matrixRow struct {
	key   string
	cells string
}

// matrixRows returns the effective matrix, one row per known key.
func (e *engine) matrixRows() []matrixRow {
	providers := cloudcontrolv1beta1.AllProviders()
	matrix := effectiveMatrix(e.matrix, e.known, providers)
	rows := make([]matrixRow, 0, len(e.known))
	for _, key := range e.known {
		rows = append(rows, matrixRow{key: key, cells: formatMatrixCells(matrix[key], providers)})
	}
	return rows
}

func (e *engine) logMatrix() {
	for _, row := range e.matrixRows() {
		e.logger.Info("feature effective matrix", LogKeyEvent, eventMatrix, LogKeyKey, row.key, "cells", row.cells, "legend", matrixLegend)
	}
}

func formatMatrixCells(cells map[string]cellState, providers []string) string {
	parts := make([]string, 0, len(providers))
	for _, provider := range providers {
		parts = append(parts, provider+"="+string(cells[provider]))
	}
	return strings.Join(parts, " ")
}

func (e *engine) logLooseRules() {
	if len(e.loose) == 0 {
		return
	}
	e.warn("loose feature rules are active", LogKeyEvent, eventLooseRules, "rules", len(e.loose), "hint", looseHint)
	for _, unknown := range unknownAttributes(e.loose) {
		e.warn("loose feature rule names an attribute the context never carries",
			LogKeyEvent, eventUnknownAttribute, LogKeyKey, unknown.key, "attribute", unknown.attribute,
			"hint", "known attributes: "+strings.Join(contextAttributes, ", "))
	}
}

type keyedAttribute struct {
	key       string
	attribute string
}

func unknownAttributes(rules looseConfig) []keyedAttribute {
	seen := map[keyedAttribute]struct{}{}
	for _, rule := range rules {
		for name := range rule.Attributes {
			if !slices.Contains(contextAttributes, name) {
				seen[keyedAttribute{rule.Key, name}] = struct{}{}
			}
		}
	}
	found := make([]keyedAttribute, 0, len(seen))
	for entry := range seen {
		found = append(found, entry)
	}
	slices.SortFunc(found, func(a, b keyedAttribute) int {
		return cmp.Or(strings.Compare(a.key, b.key), strings.Compare(a.attribute, b.attribute))
	})
	return found
}

// issueCounts returns the number of reported errors and warnings.
func (e *engine) issueCounts() (errorCount, warningCount int) {
	for _, issue := range e.reported {
		switch issue.Severity {
		case severityError:
			errorCount++
		case severityWarning:
			warningCount++
		}
	}
	return errorCount, warningCount
}

func (e *engine) logSummary() {
	errorCount, warningCount := e.issueCounts()
	e.logger.Info("feature config summary", LogKeyEvent, eventSummary, "errors", errorCount, "warnings", warningCount)
}
