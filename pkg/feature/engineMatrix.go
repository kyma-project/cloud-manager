package feature

import (
	"slices"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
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
	if applies(c.strict[key]) || slices.ContainsFunc(c.looseKeys(key), func(k string) bool { return applies(c.loose[k]) }) {
		return cellConditional
	}
	return cellOff
}

// looseKeys are the keys of the loose rules that scope to key: its own, and for a registry toggle also the wildcard "*".
// The wildcard scopes to registry toggles only.
func (c matrixConfig) looseKeys(key string) []string {
	if _, isToggle := c.toggles[key]; isToggle {
		return []string{key, wildcardKey}
	}
	return []string{key}
}

func rulesMayApply(rules []compiledRule, provider string) bool {
	return slices.ContainsFunc(rules, func(rule compiledRule) bool { return rule.attrs.mayApplyTo(provider) })
}

// matrixCells returns the effective state of every known key on every provider.
func (e *engine) matrixCells() (providers []string, matrix map[string]map[string]cellState) {
	providers = cloudcontrolv1beta1.AllProviders()
	return providers, effectiveMatrix(e.matrix, e.known, providers)
}
