package feature

import (
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const (
	hintEnabledShape    = "expected key: [providers]"
	hintEnabledEntry    = "expected %s: [aws]"
	hintStrictShape     = "expected key: [{title, provider, shoots}]"
	hintStrictRule      = "expected {title, provider, shoots: [..]}"
	hintStrictAttribute = "attribute rules belong in " + fileLoose + ", as exceptions"
	hintLooseShape      = "expected top-level api: [..]"
	hintLooseRule       = "expected {title, key, attributes}"
	hintLooseAttribute  = "a loose rule needs at least one attribute"
	hintLooseWildcard   = "a '*' rule needs an attribute other than landscape, plane or feature"
	hintDisabledShape   = "expected disabledFeatures: [..]"
	hintNonEmptyString  = "expected a non-empty string"
	hintMissingTitle    = "add a title so the rule can be identified in logs"

	effectNoEntries               = "no entries, embedded GA used"
	effectEntrySkipped            = "entry skipped"
	effectRuleSkipped             = "rule skipped"
	effectRuleApplies             = "rule applies"
	effectItemSkipped             = "item skipped"
	effectProviderSkipped         = "provider %s skipped"
	effectKeyNotEnabled           = "key %s not enabled"
	effectKeyNotDisabled          = "key %s NOT disabled, stays on if enabled"
	effectDuplicateIgnored        = "later definition ignored"
	effectDirIgnored              = "directory ignored, embedded GA used"
	effectNothingEnabled          = "no feature is enabled"
	effectDriftSkipped            = "drift check skipped"
	effectFileIgnored             = "file ignored"
	effectUnrecognizedNotReported = "unrecognized files are not reported"

	fieldAPI              = "api"
	fieldDisabledFeatures = "disabledFeatures"
)

var universalAttributes = []string{types.KeyLandscape, types.KeyPlane, types.KeyFeature}

var strictRuleFields = []string{ruleFieldTitle, types.KeyProvider, ruleFieldShoots}

type strictRule struct {
	Title    string
	Path     string
	Provider string
	Shoots   []string
}

type looseRule struct {
	Title      string
	Path       string
	Key        string
	Attributes attributeRule
}

type validator struct {
	file   string
	keys   keyCatalog
	issues []configIssue
}

func (v *validator) add(severity issueSeverity, path, reason, effect, hint string) {
	v.issues = append(v.issues, configIssue{
		Severity: severity,
		File:     v.file,
		Path:     path,
		Reason:   reason,
		Effect:   effect,
		Hint:     hint,
	})
}

func (v *validator) fail(path, reason, effect, hint string) {
	v.add(severityError, path, reason, effect, hint)
}

func (v *validator) rejectBadKey(path, key, unknownEffect, reservedEffect string) bool {
	judgement := v.keys.judge(key)
	if judgement.Verdict == keyValid {
		return false
	}
	effect := unknownEffect
	if judgement.Verdict == keyReserved {
		effect = reservedEffect
	}
	v.fail(path, judgement.Reason, effect, judgement.Hint)
	return true
}

func (v *validator) wrongShape(root *yaml.Node, expected, hint string) {
	v.fail(pathRoot, fmt.Sprintf("top level is %s, expected %s", describeNode(root), expected), ignoredFileEffect[v.file], hint)
}

type mapEntry struct {
	key   string
	value *yaml.Node
}

// dedupeEntries keeps the first definition of each key and returns the repeated keys.
func dedupeEntries(n *yaml.Node) (entries []mapEntry, duplicates []string) {
	entries = make([]mapEntry, 0, len(n.Content)/2)
	seen := map[string]struct{}{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i].Value
		if _, dup := seen[key]; dup {
			duplicates = append(duplicates, key)
			continue
		}
		seen[key] = struct{}{}
		entries = append(entries, mapEntry{key: key, value: n.Content[i+1]})
	}
	return entries, duplicates
}

func (v *validator) reportDuplicates(parentPath string, duplicates []string) {
	for _, key := range duplicates {
		v.fail(joinPath(parentPath, key), "key is defined more than once", effectDuplicateIgnored, "")
	}
}

func (v *validator) uniqueEntries(parentPath string, n *yaml.Node) []mapEntry {
	entries, duplicates := dedupeEntries(n)
	v.reportDuplicates(parentPath, duplicates)
	return entries
}

func fieldOf(entries []mapEntry, name string) *yaml.Node {
	for _, e := range entries {
		if e.key == name {
			return e.value
		}
	}
	return nil
}

func joinPath(parent, child string) string {
	if parent == "" {
		return child
	}
	return parent + "." + child
}

func indexPath(parent string, i int) string {
	return fmt.Sprintf("%s[%d]", parent, i)
}

func titledPath(path, title string) string {
	if title == "" {
		return path
	}
	return fmt.Sprintf("%s (%s)", path, title)
}

func describeNode(n *yaml.Node) string {
	switch n.Kind {
	case yaml.MappingNode:
		return "a mapping"
	case yaml.SequenceNode:
		return "a list"
	default:
		return "a scalar"
	}
}

func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

func asList(n *yaml.Node) ([]*yaml.Node, bool) {
	if n == nil {
		return nil, false
	}
	if isNull(n) {
		return nil, true
	}
	return n.Content, n.Kind == yaml.SequenceNode
}

func isNonEmptyString(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.ScalarNode && n.Tag == "!!str" && n.Value != ""
}

func (v *validator) topLevelList(root *yaml.Node, name, hint string) ([]*yaml.Node, bool) {
	var field *yaml.Node
	if root.Kind == yaml.MappingNode {
		field = fieldOf(v.uniqueEntries("", root), name)
	}
	list, ok := asList(field)
	switch {
	case ok:
	case field != nil:
		v.fail(name, fmt.Sprintf("%s is %s, expected a list", name, describeNode(field)), ignoredFileEffect[v.file], hint)
	default:
		v.wrongShape(root, "a mapping with a list under "+name, hint)
	}
	return list, ok
}

func (c keyCatalog) decodeEnabled(root *yaml.Node) (enableConfig, []configIssue, bool) {
	v := &validator{file: fileEnabled, keys: c}
	if root.Kind != yaml.MappingNode {
		v.wrongShape(root, "a mapping", hintEnabledShape)
		return nil, v.issues, false
	}
	cfg := enableConfig{}
	for _, entry := range v.uniqueEntries("", root) {
		v.enabledEntry(cfg, entry)
	}
	return cfg, v.issues, true
}

func (v *validator) enabledEntry(cfg enableConfig, entry mapEntry) {
	notEnabled := fmt.Sprintf(effectKeyNotEnabled, entry.key)
	if v.rejectBadKey(entry.key, entry.key, notEnabled, effectEntrySkipped) {
		return
	}
	items, ok := asList(entry.value)
	if !ok {
		reason := fmt.Sprintf("expected a list of providers, found %s", describeNode(entry.value))
		v.fail(entry.key, reason, notEnabled, fmt.Sprintf(hintEnabledEntry, entry.key))
		return
	}
	providers := v.providers(entry.key, items)
	if len(items) == 0 || len(providers) > 0 {
		cfg[entry.key] = providers
	}
}

func (v *validator) providers(path string, items []*yaml.Node) []string {
	var providers []string
	for i, item := range items {
		if provider, ok := v.provider(indexPath(path, i), item); ok {
			providers = append(providers, provider)
		}
	}
	return providers
}

func (v *validator) provider(path string, item *yaml.Node) (string, bool) {
	if !isNonEmptyString(item) {
		v.fail(path, "provider must be a non-empty string", effectItemSkipped, hintNonEmptyString)
		return "", false
	}
	return item.Value, v.requireKnownProvider(path, item.Value, fmt.Sprintf(effectProviderSkipped, item.Value))
}

func (v *validator) requireKnownProvider(path, name, effect string) bool {
	if slices.Contains(cloudcontrolv1beta1.AllProviders(), name) {
		return true
	}
	v.fail(path, "unknown provider "+name, effect, providerHint(name))
	return false
}

func (c keyCatalog) decodeStrict(root *yaml.Node) (strictConfig, []configIssue, bool) {
	v := &validator{file: fileStrict, keys: c}
	if root.Kind != yaml.MappingNode {
		v.wrongShape(root, "a mapping", hintStrictShape)
		return nil, v.issues, false
	}
	cfg := strictConfig{}
	for _, entry := range v.uniqueEntries("", root) {
		v.strictEntry(cfg, entry)
	}
	return cfg, v.issues, true
}

func (v *validator) strictEntry(cfg strictConfig, entry mapEntry) {
	if v.rejectBadKey(entry.key, entry.key, effectEntrySkipped, effectEntrySkipped) {
		return
	}
	items, ok := asList(entry.value)
	if !ok {
		v.fail(entry.key, fmt.Sprintf("expected a list of rules, found %s", describeNode(entry.value)), effectEntrySkipped, hintStrictShape)
		return
	}
	for i, item := range items {
		if rule, ok := v.strictRule(indexPath(entry.key, i), item); ok {
			cfg[entry.key] = append(cfg[entry.key], rule)
		}
	}
}

func (v *validator) strictRule(path string, n *yaml.Node) (strictRule, bool) {
	entries, ok := v.ruleEntries(path, n, hintStrictRule)
	if !ok {
		return strictRule{}, false
	}
	rule := strictRule{Title: titleOf(entries), Path: path}
	issuePath := titledPath(path, rule.Title)
	valid := v.strictExtraFields(issuePath, entries)
	valid = v.strictProvider(issuePath, fieldOf(entries, types.KeyProvider), &rule) && valid
	valid = v.strictShoots(issuePath, fieldOf(entries, ruleFieldShoots), &rule) && valid
	if valid {
		v.warnMissingTitle(path, entries)
	}
	return rule, valid
}

func (v *validator) ruleEntries(path string, n *yaml.Node, hint string) ([]mapEntry, bool) {
	if n.Kind != yaml.MappingNode {
		v.fail(path, fmt.Sprintf("rule must be a mapping, found %s", describeNode(n)), effectRuleSkipped, hint)
		return nil, false
	}
	entries, duplicates := dedupeEntries(n)
	v.reportDuplicates(titledPath(path, titleOf(entries)), duplicates)
	return entries, true
}

func (v *validator) strictExtraFields(path string, entries []mapEntry) bool {
	valid := true
	for _, entry := range entries {
		if slices.Contains(strictRuleFields, entry.key) {
			continue
		}
		hint := suggest(entry.key, strictRuleFields)
		if hint == "" {
			hint = hintStrictAttribute
		}
		v.fail(joinPath(path, entry.key), fmt.Sprintf("field %q is not allowed in a strict rule", entry.key), effectRuleSkipped, hint)
		valid = false
	}
	return valid
}

func (v *validator) strictProvider(path string, node *yaml.Node, rule *strictRule) bool {
	if !isNonEmptyString(node) {
		v.fail(path, "provider is required and must be a non-empty string", effectRuleSkipped, hintStrictRule)
		return false
	}
	if !v.requireKnownProvider(joinPath(path, types.KeyProvider), node.Value, effectRuleSkipped) {
		return false
	}
	rule.Provider = node.Value
	return true
}

func (v *validator) strictShoots(path string, node *yaml.Node, rule *strictRule) bool {
	items, ok := asList(node)
	shoots, allStrings := stringValues(items)
	if !ok || len(items) == 0 || !allStrings {
		v.fail(path, "shoots must be a non-empty list of strings", effectRuleSkipped, hintStrictRule)
		return false
	}
	rule.Shoots = shoots
	return true
}

func stringValues(items []*yaml.Node) ([]string, bool) {
	values := make([]string, 0, len(items))
	for _, item := range items {
		if !isNonEmptyString(item) {
			return nil, false
		}
		values = append(values, item.Value)
	}
	return values, true
}

func titleOf(entries []mapEntry) string {
	if title := fieldOf(entries, ruleFieldTitle); isNonEmptyString(title) {
		return title.Value
	}
	return ""
}

func (v *validator) warnMissingTitle(path string, entries []mapEntry) {
	if isNonEmptyString(fieldOf(entries, ruleFieldTitle)) {
		return
	}
	v.add(severityWarning, path, "rule has no title", effectRuleApplies, hintMissingTitle)
}

func (c keyCatalog) decodeLoose(root *yaml.Node) (looseConfig, []configIssue, bool) {
	v := &validator{file: fileLoose, keys: c}
	items, ok := v.topLevelList(root, fieldAPI, hintLooseShape)
	if !ok {
		return nil, v.issues, false
	}
	var cfg looseConfig
	for i, item := range items {
		if rule, ok := v.looseRule(indexPath(fieldAPI, i), item); ok {
			cfg = append(cfg, rule)
		}
	}
	return cfg, v.issues, true
}

func (v *validator) looseRule(path string, n *yaml.Node) (looseRule, bool) {
	entries, ok := v.ruleEntries(path, n, hintLooseRule)
	if !ok {
		return looseRule{}, false
	}
	rule := looseRule{Title: titleOf(entries), Path: path, Attributes: attributeRule{}}
	issuePath := titledPath(path, rule.Title)
	valid := v.looseKey(issuePath, fieldOf(entries, ruleFieldKey), &rule)
	valid = v.looseAttributes(issuePath, entries, &rule) && valid
	if valid {
		valid = v.requireAttributes(issuePath, rule)
	}
	if valid {
		v.warnMissingTitle(path, entries)
	}
	return rule, valid
}

func (v *validator) looseKey(path string, node *yaml.Node, rule *looseRule) bool {
	if !isNonEmptyString(node) {
		v.fail(path, "key is required and must be a non-empty string", effectRuleSkipped, hintLooseRule)
		return false
	}
	if node.Value != wildcardKey && v.rejectBadKey(joinPath(path, ruleFieldKey), node.Value, effectRuleSkipped, effectRuleSkipped) {
		return false
	}
	rule.Key = node.Value
	return true
}

func (v *validator) looseAttributes(path string, entries []mapEntry, rule *looseRule) bool {
	valid := true
	for _, entry := range entries {
		if entry.key == ruleFieldTitle || entry.key == ruleFieldKey {
			continue
		}
		if !isNonEmptyString(entry.value) {
			v.fail(joinPath(path, entry.key), fmt.Sprintf("attribute %q must be a non-empty string", entry.key), effectRuleSkipped, hintNonEmptyString)
			valid = false
			continue
		}
		rule.Attributes[entry.key] = entry.value.Value
	}
	return valid
}

func (v *validator) requireAttributes(path string, rule looseRule) bool {
	if len(rule.Attributes) == 0 {
		v.fail(path, "rule has no attributes and would enable the key everywhere", effectRuleSkipped, hintLooseAttribute)
		return false
	}
	if rule.Key == wildcardKey && !narrowsAnything(rule.Attributes) {
		v.fail(path, "wildcard rule names only landscape, plane or feature, which select a whole landscape, plane or feature, and would enable every toggle across that scope", effectRuleSkipped, hintLooseWildcard)
		return false
	}
	return true
}

func narrowsAnything(attrs attributeRule) bool {
	for name := range attrs {
		if !slices.Contains(universalAttributes, name) {
			return true
		}
	}
	return false
}

func (c keyCatalog) decodeDisabled(root *yaml.Node) (disabledConfig, []configIssue, bool) {
	v := &validator{file: fileDisabled, keys: c}
	items, ok := v.topLevelList(root, fieldDisabledFeatures, hintDisabledShape)
	if !ok {
		return nil, v.issues, false
	}
	var cfg disabledConfig
	for i, item := range items {
		if key, ok := v.disabledKey(indexPath(fieldDisabledFeatures, i), item); ok {
			cfg = append(cfg, key)
		}
	}
	return cfg, v.issues, true
}

func (v *validator) disabledKey(path string, item *yaml.Node) (string, bool) {
	if !isNonEmptyString(item) {
		v.fail(path, "feature key must be a non-empty string", effectEntrySkipped, hintNonEmptyString)
		return "", false
	}
	if v.rejectBadKey(path, item.Value, fmt.Sprintf(effectKeyNotDisabled, item.Value), effectEntrySkipped) {
		return "", false
	}
	return item.Value, true
}
