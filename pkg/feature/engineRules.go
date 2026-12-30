package feature

import (
	"cmp"
	"maps"
	"slices"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/util"
)

const (
	wildcardKey = "*"

	ruleFieldTitle  = "title"
	ruleFieldKey    = "key"
	ruleFieldShoots = "shoots"
)

type attributeRule map[string]string

func (r attributeRule) matches(attrs map[string]any) bool {
	for name, want := range r {
		if util.CastInterfaceToString(attrs[name]) != want {
			return false
		}
	}
	return true
}

// mayApplyTo reports whether a context of the provider can satisfy the rule: it names no provider, or that one.
func (r attributeRule) mayApplyTo(provider string) bool {
	want, constrained := r[types.KeyProvider]
	return !constrained || want == provider
}

func (r strictRule) mayApplyTo(provider string) bool {
	return r.Provider == provider
}

func (r looseRule) mayApplyTo(provider string) bool {
	return r.Attributes.mayApplyTo(provider)
}

type compiledRule struct {
	label string
	path  string
	attrs attributeRule
	names []string
}

func newCompiledRule(title, path string, attrs attributeRule) compiledRule {
	return compiledRule{
		label: cmp.Or(title, path),
		path:  path,
		attrs: attrs,
		names: slices.Sorted(maps.Keys(attrs)),
	}
}

func anyRuleMatches(rules []compiledRule, attrs map[string]any) bool {
	return slices.ContainsFunc(rules, func(rule compiledRule) bool {
		return rule.attrs.matches(attrs)
	})
}

// absentAttributes lists the attributes the context lacks, provided every attribute it does carry matches.
func (r compiledRule) absentAttributes(attrs map[string]any) []string {
	var absent []string
	for _, name := range r.names {
		got := util.CastInterfaceToString(attrs[name])
		switch {
		case got == "":
			absent = append(absent, name)
		case got != r.attrs[name]:
			return nil
		}
	}
	return absent
}

func compileStrictRules(cfg strictConfig) map[string][]compiledRule {
	rules := map[string][]compiledRule{}
	for key, strict := range cfg {
		for _, rule := range strict {
			for _, shoot := range rule.Shoots {
				attrs := attributeRule{types.KeyProvider: rule.Provider, types.KeyShoot: shoot}
				rules[key] = append(rules[key], newCompiledRule(rule.Title, rule.Path, attrs))
			}
		}
	}
	return rules
}

func compileLooseRules(cfg looseConfig) map[string][]compiledRule {
	rules := map[string][]compiledRule{}
	for _, rule := range cfg {
		rules[rule.Key] = append(rules[rule.Key], newCompiledRule(rule.Title, rule.Path, rule.Attributes))
	}
	return rules
}

func toSet(items []string) map[string]struct{} {
	set := make(map[string]struct{}, len(items))
	for _, item := range items {
		set[item] = struct{}{}
	}
	return set
}
