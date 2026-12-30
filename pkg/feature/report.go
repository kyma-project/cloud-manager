package feature

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	reportSchemaVersion = 1

	// Feature kinds: crd is a registry toggle, gate is a behavior gate.
	kindCRD  = "crd"
	kindGate = "gate"

	ruleTypeStrict = "strict"
	ruleTypeLoose  = "loose"

	dirLabel = "config dir"

	// pathStart and pathEnd are the characters that may stand before and after a path in an error text.
	// Whitespace does not end a bare directory name, or prose that contains the same word would match.
	pathStart = " \t\n\"'(`"
	pathEnd   = ":\"'`)"
)

// ReportInput selects the feature config to report on: a directory, or parsed files keyed by base name.
// Neither set reports the embedded config. EdgeEnabled is the edge features_enabled.yaml content.
type ReportInput struct {
	Dir         string
	Files       map[string]*yaml.Node
	EdgeEnabled []byte
}

// MatrixReport is the structured configured feature matrix of a config set.
// Cells are each key's own configured state as the engine logs it; gate logic that combines keys
// (nukeBackupsAzure also being on where nfsBackup is) is not folded in.
// Every string in the report is untrusted plain text; consumers must escape it before rendering.
type MatrixReport struct {
	SchemaVersion int `json:"schemaVersion"`
	// Providers is every known provider, the columns of the matrix.
	Providers []string `json:"providers"`
	// Files maps each features_* file name to its state: loaded, blank, absent or ignored.
	Files    map[string]string `json:"files"`
	Features []ReportFeature   `json:"features"`
	Issues   []ReportIssue     `json:"issues"`
}

// ReportFeature is one feature key with its configured state per provider.
type ReportFeature struct {
	Key string `json:"key"`
	// Kind is crd or gate.
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Providers are the providers the edge config lists for the key, plus any provider whose cell is not off.
	Providers []string `json:"providers"`
	// GAProviders are the known providers the embedded GA config lists for the key.
	GAProviders []string `json:"gaProviders"`
	// Cells maps each of Providers to on, off, conditional or disabled-by-list.
	Cells map[string]string       `json:"cells"`
	Rules map[string][]ReportRule `json:"rules,omitempty"`
}

// ReportRule is a strict or loose rule that can make a conditional cell turn on.
type ReportRule struct {
	// Type is strict or loose.
	Type       string            `json:"type"`
	Title      string            `json:"title"`
	Provider   string            `json:"provider,omitempty"`
	Shoots     []string          `json:"shoots,omitempty"`
	Key        string            `json:"key,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// ReportIssue is one problem found in the config.
type ReportIssue struct {
	// Severity is error or warning.
	Severity string `json:"severity"`
	File     string `json:"file"`
	Path     string `json:"path"`
	// Reason is the cause of the problem.
	Reason string `json:"reason"`
	Effect string `json:"effect"`
	Hint   string `json:"hint,omitempty"`
}

// BuildMatrixReport builds the configured feature matrix report on a private engine; it touches no global state.
func BuildMatrixReport(in ReportInput) (MatrixReport, error) {
	return buildMatrixReport(in, defaultEngineInput())
}

func buildMatrixReport(in ReportInput, base engineInput) (MatrixReport, error) {
	if in.Dir != "" && in.Files != nil {
		return MatrixReport{}, errors.New("report input sets both Dir and Files, set one")
	}
	edge, err := parseEnableConfig(in.EdgeEnabled)
	if err != nil {
		return MatrixReport{}, fmt.Errorf("report input EdgeEnabled is not an enable config: %w", err)
	}
	base.Dir, base.Files = in.Dir, in.Files
	return newEngine(base).matrixReport(edge, in.Dir), nil
}

func (e *engine) matrixReport(edge enableConfig, dir string) MatrixReport {
	providers, matrix := e.matrixCells()
	features := make([]ReportFeature, 0, len(e.known))
	for _, key := range e.known {
		applicable := applicableProviders(providers, edge[key], matrix[key])
		info := e.decoded.info[key]
		features = append(features, ReportFeature{
			Key:         key,
			Kind:        e.kindOf(key),
			Title:       info.title,
			Description: info.description,
			Providers:   applicable,
			GAProviders: filterProviders(providers, e.decoded.embedded[key]),
			Cells:       stateNames(matrix[key], applicable),
			Rules:       e.conditionalRules(key, applicable, matrix[key]),
		})
	}
	return MatrixReport{
		SchemaVersion: reportSchemaVersion,
		Providers:     providers,
		Files:         e.fileStates(),
		Features:      features,
		Issues:        reportIssues(e.reported, dir),
	}
}

func (e *engine) kindOf(key string) string {
	if _, isToggle := e.matrix.toggles[key]; isToggle {
		return kindCRD
	}
	return kindGate
}

// applicableProviders are the providers the edge config lists, plus those where this config does more than leave the key off.
func applicableProviders(providers, edgeListed []string, cells map[string]cellState) []string {
	return slices.DeleteFunc(slices.Clone(providers), func(provider string) bool {
		return !slices.Contains(edgeListed, provider) && cells[provider] == cellOff
	})
}

// filterProviders returns the known providers that are listed, in the order of known.
func filterProviders(known, listed []string) []string {
	return slices.DeleteFunc(slices.Clone(known), func(provider string) bool {
		return !slices.Contains(listed, provider)
	})
}

func stateNames(cells map[string]cellState, providers []string) map[string]string {
	names := make(map[string]string, len(providers))
	for _, provider := range providers {
		names[provider] = string(cells[provider])
	}
	return names
}

// conditionalRules lists, per provider, the rules that make the key's conditional cell turn on.
func (e *engine) conditionalRules(key string, providers []string, cells map[string]cellState) map[string][]ReportRule {
	rules := map[string][]ReportRule{}
	for _, provider := range providers {
		if cells[provider] != cellConditional {
			continue
		}
		if list := e.rulesFor(key, provider); len(list) > 0 {
			rules[provider] = list
		}
	}
	if len(rules) == 0 {
		return nil
	}
	return rules
}

func (e *engine) rulesFor(key, provider string) []ReportRule {
	var rules []ReportRule
	for _, rule := range e.decoded.set.strict[key] {
		if rule.mayApplyTo(provider) {
			rules = append(rules, strictReportRule(rule))
		}
	}
	scope := e.matrix.looseKeys(key)
	for _, rule := range e.decoded.set.loose {
		if slices.Contains(scope, rule.Key) && rule.mayApplyTo(provider) {
			rules = append(rules, looseReportRule(rule))
		}
	}
	return rules
}

func strictReportRule(rule strictRule) ReportRule {
	return ReportRule{
		Type:     ruleTypeStrict,
		Title:    cmp.Or(rule.Title, rule.Path),
		Provider: rule.Provider,
		Shoots:   rule.Shoots,
	}
}

func looseReportRule(rule looseRule) ReportRule {
	return ReportRule{
		Type:       ruleTypeLoose,
		Title:      cmp.Or(rule.Title, rule.Path),
		Key:        rule.Key,
		Attributes: rule.Attributes,
	}
}

func (e *engine) fileStates() map[string]string {
	states := make(map[string]string, len(configFiles))
	for _, name := range configFiles {
		outcome := e.decoded.set.outcomes[name]
		if e.sources[name] == sourceIgnored {
			outcome = outcomeIgnored
		}
		states[name] = outcome.String()
	}
	return states
}

func reportIssues(issues []configIssue, dir string) []ReportIssue {
	out := []ReportIssue{}
	for _, issue := range issues {
		file := issue.File
		if dir != "" && file == dir {
			file = dirLabel
		}
		out = append(out, ReportIssue{
			Severity: reportSeverity(issue.Severity),
			File:     file,
			Path:     issue.Path,
			Reason:   scrubDir(issue.Reason, dir),
			Effect:   issue.Effect,
			Hint:     issue.Hint,
		})
	}
	return out
}

// reportSeverity maps the engine's info issues to warning: the report has two severities.
func reportSeverity(severity issueSeverity) string {
	if severity == severityError {
		return string(severityError)
	}
	return string(severityWarning)
}

// scrubDir hides the config directory in text that embeds it, such as OS errors.
// A path prefix "<dir>/" is dropped; the bare directory is replaced by dirLabel only where it ends a path,
// that is before ':', a quote, ')', a backtick or the end of the text, or before a separator that ends the text or is
// followed by one of those, '(' or whitespace. Prose that merely contains the same word is left alone.
// "", "." and "/" name no directory worth hiding and are not scrubbed.
func scrubDir(text, dir string) string {
	candidates := scrubCandidates(dir)
	if len(candidates) == 0 {
		return text
	}
	var out strings.Builder
	for i := 0; i < len(text); {
		if n := pathMatch(text, i, candidates); n > 0 {
			i += n
			if i+1 < len(text) && text[i] == filepath.Separator && !strings.ContainsRune(pathEnd+pathStart, rune(text[i+1])) {
				i++
				continue
			}
			out.WriteString(dirLabel)
			if i < len(text) && text[i] == filepath.Separator {
				i++
			}
			continue
		}
		out.WriteByte(text[i])
		i++
	}
	return out.String()
}

// scrubCandidates are the spellings of dir that an error can carry, longest first, without trailing separators.
func scrubCandidates(dir string) []string {
	clean := filepath.Clean(dir)
	if dir == "" || clean == "." || clean == string(filepath.Separator) {
		return nil
	}
	var out []string
	for _, spelling := range []string{dir, clean} {
		spelling = strings.TrimRight(spelling, string(filepath.Separator))
		if spelling != "" && !slices.Contains(out, spelling) {
			out = append(out, spelling)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// pathMatch returns the length of the candidate that is a path at text[i:], or 0.
func pathMatch(text string, i int, candidates []string) int {
	if i > 0 && !strings.ContainsRune(pathStart, rune(text[i-1])) {
		return 0
	}
	for _, c := range candidates {
		if !strings.HasPrefix(text[i:], c) {
			continue
		}
		end := i + len(c)
		if end == len(text) || text[end] == filepath.Separator || strings.ContainsRune(pathEnd, rune(text[end])) {
			return len(c)
		}
	}
	return 0
}
