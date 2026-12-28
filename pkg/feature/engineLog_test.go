package feature

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	validEnableFile  = "nfs: [aws, gcp]\n"
	strictWafAwsFile = "waf:\n  - title: t\n    provider: aws\n    shoots: [s1]\n"
	looseHeader      = "api:\n  - title: t\n"
)

func sourceOfFile(t *testing.T, logs *testLogs, file string) any {
	t.Helper()
	for _, entry := range logs.withEvent(eventSource) {
		if entry["file"] == file {
			return entry["source"]
		}
	}
	require.Failf(t, "no source entry", "file %s", file)
	return nil
}

func matrixCells(t *testing.T, logs *testLogs, key string) map[string]string {
	t.Helper()
	for _, entry := range logs.withEvent(eventMatrix) {
		if entry["key"] != key {
			continue
		}
		cells := map[string]string{}
		for cell := range strings.FieldsSeq(entry["cells"].(string)) {
			provider, state, ok := strings.Cut(cell, "=")
			require.True(t, ok, cell)
			cells[provider] = state
		}
		assert.NotEmpty(t, entry["legend"])
		return cells
	}
	require.Failf(t, "no matrix entry", "key %s", key)
	return nil
}

func TestStartupLogsSourcePerFile(t *testing.T) {
	tests := []struct {
		name   string
		files  map[string]string
		noDir  bool
		file   string
		source string
	}{
		{name: "no external directory", noDir: true, file: fileEnabled, source: "embedded"},
		{name: "valid external enable file", files: map[string]string{fileEnabled: validEnableFile}, file: fileEnabled, source: "external"},
		{name: "unparseable enable file", files: map[string]string{fileEnabled: "{{not yaml"}, file: fileEnabled, source: "ignored"},
		{name: "enable file whose entries all fail", files: map[string]string{fileEnabled: "redis: [azur]\n"}, file: fileEnabled, source: "ignored"},
		{name: "zero-byte enable file", files: map[string]string{fileEnabled: ""}, file: fileEnabled, source: "embedded"},
		{name: "directory without disable file", files: map[string]string{fileEnabled: validEnableFile}, file: fileDisabled, source: "absent"},
		{name: "unparseable disable file", files: map[string]string{fileDisabled: "{{not yaml"}, file: fileDisabled, source: "ignored"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := ""
			if !tt.noDir {
				dir = writeConfigDir(t, tt.files)
			}
			_, logs := newTestEngine(t, dir)

			assert.Equal(t, tt.source, sourceOfFile(t, logs, tt.file))
			assert.Len(t, logs.withEvent(eventSource), len(configFiles))
		})
	}
}

func TestStartupLogsKnownKeysPresentInNoConfig(t *testing.T) {
	dir := writeConfigDir(t, map[string]string{
		fileEnabled: "nfs: [aws]\n",
		fileStrict:  strictWafAwsFile,
	})

	_, logs := newTestEngine(t, dir)

	entries := logs.withEvent(eventUnusedKeys)
	require.Len(t, entries, 1)
	assert.ElementsMatch(t, []string{"redis", "exposeData"}, entries[0]["keys"])
}

func TestStartupUnusedKeysIgnoresWildcardAndCountsDisableList(t *testing.T) {
	dir := writeConfigDir(t, map[string]string{
		fileLoose:    looseHeader + "    key: '*'\n    globalAccount: ga-1\n",
		fileDisabled: "disabledFeatures: [redis]\n",
	})

	_, logs := newTestEngine(t, dir)

	entries := logs.withEvent(eventUnusedKeys)
	require.Len(t, entries, 1)
	assert.ElementsMatch(t, []string{"waf", "exposeData"}, entries[0]["keys"])
}

func TestStartupDriftWarning(t *testing.T) {
	tests := []struct {
		name  string
		noDir bool
		files map[string]string
		drift []string
	}{
		{name: "external lists only redis", files: map[string]string{fileEnabled: "redis: [aws]\n"}, drift: []string{"nfs/aws", "nfs/gcp"}},
		{name: "no external enable file", noDir: true},
		{name: "external lists nfs for aws and gcp", files: map[string]string{fileEnabled: validEnableFile}},
		{
			name:  "missing entries are disabled",
			files: map[string]string{fileEnabled: "redis: [aws]\n", fileDisabled: "disabledFeatures: [nfs]\n"},
		},
		{name: "external partly lacks a provider", files: map[string]string{fileEnabled: "nfs: [aws]\n"}, drift: []string{"nfs/gcp"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := ""
			if !tt.noDir {
				dir = writeConfigDir(t, tt.files)
			}
			_, logs := newTestEngine(t, dir)

			entries := logs.withEvent(eventDrift)
			if tt.drift == nil {
				assert.Empty(t, entries)
				return
			}
			require.Len(t, entries, 1)
			assert.Equal(t, tt.drift, entries[0]["entries"])
			assert.Equal(t, levelInfo, entries[0]["level"])
			assert.Equal(t, "warning", entries[0][LogKeySeverity])
			assert.Equal(t, "add to features_enabled.yaml, or list in features_disabled.yaml", entries[0]["remedy"])
		})
	}
}

func TestStartupMatrix(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		key   string
		on    map[string]string
		other string
	}{
		{
			name:  "external enable file lists redis for aws",
			files: map[string]string{fileEnabled: "redis: [aws]\n"},
			key:   "redis", on: map[string]string{"aws": "on"}, other: "off",
		},
		{
			name:  "strict rule for aws",
			files: map[string]string{fileStrict: strictWafAwsFile},
			key:   "waf", on: map[string]string{"aws": "conditional"}, other: "off",
		},
		{
			name:  "loose rule with provider gcp",
			files: map[string]string{fileLoose: looseHeader + "    key: waf\n    provider: gcp\n"},
			key:   "waf", on: map[string]string{"gcp": "conditional"}, other: "off",
		},
		{
			name:  "loose rule without provider",
			files: map[string]string{fileLoose: looseHeader + "    key: waf\n    globalAccount: ga-1\n"},
			key:   "waf", other: "conditional",
		},
		{
			name:  "wildcard loose rule covers a toggle",
			files: map[string]string{fileLoose: looseHeader + "    key: '*'\n    globalAccount: ga-1\n"},
			key:   "redis", other: "conditional",
		},
		{
			name:  "wildcard loose rule never covers a gate",
			files: map[string]string{fileLoose: looseHeader + "    key: '*'\n    globalAccount: ga-1\n"},
			key:   "exposeData", other: "off",
		},
		{
			name:  "enabled and disabled",
			files: map[string]string{fileEnabled: "nfs: [aws]\n", fileDisabled: "disabledFeatures: [nfs]\n"},
			key:   "nfs", on: map[string]string{"aws": "disabled-by-list"}, other: "off",
		},
		{
			name:  "embedded entry that is disabled",
			files: map[string]string{fileDisabled: "disabledFeatures: [nfs]\n"},
			key:   "nfs", on: map[string]string{"aws": "disabled-by-list", "gcp": "disabled-by-list"}, other: "off",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, logs := newTestEngine(t, writeConfigDir(t, tt.files))

			cells := matrixCells(t, logs, tt.key)

			require.Len(t, cells, len(cloudcontrolv1beta1.AllProviders()))
			for _, provider := range cloudcontrolv1beta1.AllProviders() {
				want := tt.other
				if state, ok := tt.on[provider]; ok {
					want = state
				}
				assert.Equal(t, want, cells[provider], provider)
			}
		})
	}
}

func TestStartupMatrixHasOneEntryPerKnownKey(t *testing.T) {
	_, logs := newTestEngine(t, "")

	entries := logs.withEvent(eventMatrix)
	var keys []string
	for _, entry := range entries {
		keys = append(keys, entry["key"].(string))
	}
	assert.Equal(t, []string{"exposeData", "nfs", "redis", "waf"}, keys)
	assert.Equal(t, "on", matrixCells(t, logs, "nfs")["aws"])
}

func rules(attrs ...attributeRule) []compiledRule {
	compiled := make([]compiledRule, 0, len(attrs))
	for _, a := range attrs {
		compiled = append(compiled, newCompiledRule("", "", a))
	}
	return compiled
}

func TestEffectiveMatrixIsPure(t *testing.T) {
	const aws, gcp = "aws", "gcp"
	toggles := func() map[string]struct{} { return map[string]struct{}{"nfs": {}, "waf": {}, "redis": {}} }
	tests := []struct {
		name  string
		build func() matrixConfig
		keys  []string
		want  map[string]map[string]cellState
	}{
		{
			name:  "enable list",
			build: func() matrixConfig { return matrixConfig{enabled: enableConfig{"nfs": {aws}}, toggles: toggles()} },
			keys:  []string{"nfs"},
			want:  map[string]map[string]cellState{"nfs": {aws: cellOn, gcp: cellOff}},
		},
		{
			name: "strict rule",
			build: func() matrixConfig {
				return matrixConfig{strict: map[string][]compiledRule{"waf": rules(attributeRule{"provider": gcp, "shoot": "s1"})}, toggles: toggles()}
			},
			keys: []string{"waf"},
			want: map[string]map[string]cellState{"waf": {aws: cellOff, gcp: cellConditional}},
		},
		{
			name: "loose rule with provider",
			build: func() matrixConfig {
				return matrixConfig{loose: map[string][]compiledRule{"waf": rules(attributeRule{"provider": aws})}, toggles: toggles()}
			},
			keys: []string{"waf"},
			want: map[string]map[string]cellState{"waf": {aws: cellConditional, gcp: cellOff}},
		},
		{
			name: "wildcard covers toggles only",
			build: func() matrixConfig {
				return matrixConfig{loose: map[string][]compiledRule{wildcardKey: rules(attributeRule{"globalAccount": "ga-1"})}, toggles: toggles()}
			},
			keys: []string{"redis", "gate"},
			want: map[string]map[string]cellState{
				"redis": {aws: cellConditional, gcp: cellConditional},
				"gate":  {aws: cellOff, gcp: cellOff},
			},
		},
		{
			name: "disabled suppresses on and conditional but not off",
			build: func() matrixConfig {
				return matrixConfig{
					enabled:  enableConfig{"nfs": {aws}},
					strict:   map[string][]compiledRule{"waf": rules(attributeRule{"provider": gcp, "shoot": "s1"})},
					disabled: map[string]struct{}{"nfs": {}, "waf": {}},
					toggles:  toggles(),
				}
			},
			keys: []string{"nfs", "waf"},
			want: map[string]map[string]cellState{
				"nfs": {aws: cellDisabledByList, gcp: cellOff},
				"waf": {aws: cellOff, gcp: cellDisabledByList},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, keys, providers := tt.build(), slices.Clone(tt.keys), []string{aws, gcp}

			matrix := effectiveMatrix(cfg, keys, providers)

			assert.Equal(t, tt.want, matrix)
			assert.Equal(t, tt.build(), cfg)
			assert.Equal(t, tt.keys, keys)
			assert.Equal(t, []string{aws, gcp}, providers)
		})
	}
}

func TestStartupLooseFileWarnings(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		loose    bool
		attrKeys []string
	}{
		{name: "unknown attribute", files: map[string]string{fileLoose: looseHeader + "    key: waf\n    colour: red\n"}, loose: true, attrKeys: []string{"colour"}},
		{name: "known attribute", files: map[string]string{fileLoose: looseHeader + "    key: waf\n    globalAccount: ga-1\n"}, loose: true},
		{name: "no loose file", files: map[string]string{fileEnabled: validEnableFile}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, logs := newTestEngine(t, writeConfigDir(t, tt.files))

			looseEntries := logs.withEvent(eventLooseRules)
			if tt.loose {
				require.Len(t, looseEntries, 1)
				assert.Equal(t, levelInfo, looseEntries[0]["level"])
				assert.Equal(t, "warning", looseEntries[0][LogKeySeverity])
				assert.Equal(t, 1, looseEntries[0]["rules"])
			} else {
				assert.Empty(t, looseEntries)
			}
			var attrs []string
			for _, entry := range logs.withEvent(eventUnknownAttribute) {
				assert.Equal(t, "warning", entry[LogKeySeverity])
				assert.Equal(t, "waf", entry["key"])
				attrs = append(attrs, entry["attribute"].(string))
			}
			assert.Equal(t, tt.attrKeys, attrs)
		})
	}
}

func TestStartupSummaryCountsConfigIssues(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		dir      string
		errors   int
		warnings int
	}{
		{name: "valid external enable file", files: map[string]string{fileEnabled: validEnableFile}},
		{name: "enable file with provider azur", files: map[string]string{fileEnabled: "nfs: [aws, gcp]\nredis: [aws, azur]\n"}, errors: 1},
		{name: "strict rule without title", files: map[string]string{fileStrict: "waf:\n  - provider: aws\n    shoots: [s1]\n"}, warnings: 1},
		{name: "info issues are not counted", dir: unrecognizedFixtureDir, warnings: 1},
		{
			name: "errors and warnings are counted separately",
			files: map[string]string{
				fileEnabled: "nfs: [aws, gcp]\nredis: [aws, azur]\n",
				fileStrict:  "waf:\n  - provider: aws\n    shoots: [s1]\n",
			},
			errors: 1, warnings: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tt.dir
			if dir == "" {
				dir = writeConfigDir(t, tt.files)
			}
			_, logs := newTestEngine(t, dir)

			entries := logs.withEvent(eventSummary)
			require.Len(t, entries, 1)
			assert.Equal(t, tt.errors, entries[0]["errors"])
			assert.Equal(t, tt.warnings, entries[0]["warnings"])
		})
	}
}

func TestContextAttributesCoverEveryTypesKeyConstant(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "types/types.go", nil, 0)
	require.NoError(t, err)

	values := map[string]string{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names {
				if i >= len(vs.Values) {
					continue
				}
				lit, isLit := vs.Values[i].(*ast.BasicLit)
				if !name.IsExported() || !strings.HasPrefix(name.Name, "Key") || !isLit || lit.Kind != token.STRING {
					continue
				}
				value, err := strconv.Unquote(lit.Value)
				require.NoError(t, err)
				values[name.Name] = value
			}
		}
	}

	require.NotEmpty(t, values)
	for name, value := range values {
		assert.Contains(t, contextAttributes, value, name)
	}
}

func TestFormatMatrixCells(t *testing.T) {
	cells := map[string]cellState{"aws": cellOn, "gcp": cellConditional, "azure": cellDisabledByList}

	assert.Equal(t, "aws=on azure=disabled-by-list gcp=conditional", formatMatrixCells(cells, []string{"aws", "azure", "gcp"}))
	assert.Equal(t, "gcp=conditional aws=on", formatMatrixCells(cells, []string{"gcp", "aws"}), "providers decide the order")
}
