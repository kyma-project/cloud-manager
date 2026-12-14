package feature

import (
	"maps"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type probe struct {
	attrs map[string]string
	key   string
	want  bool
}

type invalidConfigCase struct {
	name      string
	file      string
	content   string
	extra     map[string]string
	path      string
	pathRegex string
	reason    string
	effect    string
	hint      string
	probes    []probe
	sole      bool
}

const (
	wildcardReason = "wildcard rule names only landscape, plane or feature, which select a whole landscape, plane or feature, and would enable every toggle across that scope"
	strictSibling  = "  - title: sibling\n    provider: aws\n    shoots: [s2]\n"
	looseSibling   = "  - title: sibling\n    key: waf\n    provider: aws\n"
)

var (
	awsShoot2             = map[string]string{"provider": "aws", "shoot": "s2"}
	awsShoot1             = map[string]string{"provider": "aws", "shoot": "s1"}
	gcpShoot1             = map[string]string{"provider": "gcp", "shoot": "s1"}
	misspelledAzureShoot1 = map[string]string{"provider": "azur", "shoot": "s1"}
	azureShoot1           = map[string]string{"provider": "azure", "shoot": "s1"}
	landscapeDevGcp       = map[string]string{"provider": "gcp", "landscape": "dev"}
	planeSkrGcp           = map[string]string{"provider": "gcp", "plane": "skr"}
	awsOnly               = map[string]string{"provider": "aws"}
	gcpOnly               = map[string]string{"provider": "gcp"}
	azureOnly             = map[string]string{"provider": "azure"}
	misspelledAzureOnly   = map[string]string{"provider": "azur"}
)

func newValidationEngine(t *testing.T, files map[string]string) (*engine, *testLogs) {
	t.Helper()
	logs := &testLogs{}
	e := newEngine(engineInput{
		Logger:          logs.logger(),
		ToggleKeys:      []string{"nfs", "redis", "rediscluster", "waf"},
		GateKeys:        []string{"exposeData"},
		EmbeddedEnabled: []byte(testEmbeddedEnabled),
		Dir:             writeConfigDir(t, files),
		SkipPkgPath:     unusedSkipPkgPath,
	})
	return e, logs
}

func loggedIssueAt(logs *testLogs, file, path string) (map[string]any, bool) {
	for _, entry := range logs.issues() {
		if entry["file"] == file && entry["path"] == path {
			return entry, true
		}
	}
	return nil, false
}

func loggedIssuesAt(logs *testLogs, file, path string) []map[string]any {
	var found []map[string]any
	for _, entry := range logs.issues() {
		if entry["file"] == file && entry["path"] == path {
			found = append(found, entry)
		}
	}
	return found
}

func loggedIssueInFile(logs *testLogs, file string) []map[string]any {
	var found []map[string]any
	for _, entry := range logs.issues() {
		if entry["file"] == file {
			found = append(found, entry)
		}
	}
	return found
}

func invalidConfigCases() []invalidConfigCase {
	const (
		strictShapeHint = "expected {title, provider, shoots: [..]}"
		looseRuleHint   = "expected {title, key, attributes}"
	)
	return []invalidConfigCase{
		{
			name: "enable file is unparseable YAML", file: fileEnabled, content: "redis: [aws\nnfs: [gcp]\n",
			pathRegex: `^line \d+$`, effect: "file ignored, embedded GA used",
			probes: []probe{{awsOnly, "nfs", true}, {awsOnly, "redis", false}},
		},
		{
			name: "enable file top level is a list", file: fileEnabled, content: "- nfs\n- redis\n",
			path: pathRoot, effect: "file ignored, embedded GA used", hint: "expected key: [providers]",
			probes: []probe{{awsOnly, "nfs", true}, {awsOnly, "redis", false}},
		},
		{
			name: "enable file is a bare scalar", file: fileEnabled, content: "just-a-string\n",
			path: pathRoot, effect: "file ignored, embedded GA used", hint: "expected key: [providers]",
			probes: []probe{{awsOnly, "nfs", true}, {awsOnly, "redis", false}},
		},
		{
			name: "enable file is empty mapping", file: fileEnabled, content: "{}\n",
			path: pathRoot, effect: "no entries, embedded GA used",
			probes: []probe{{awsOnly, "nfs", true}},
		},
		{
			name: "every enable entry is invalid", file: fileEnabled, content: "nfs: aws\nredis: [azur]\n",
			path: pathRoot, effect: "no entries, embedded GA used",
			probes: []probe{{awsOnly, "nfs", true}, {awsOnly, "redis", false}, {azureOnly, "redis", false}, {misspelledAzureOnly, "redis", false}},
		},
		{
			name: "enable entry is a string instead of a list", file: fileEnabled, content: "nfs: aws\nredis: [aws]\n",
			path: "nfs", effect: "key nfs not enabled", hint: "expected nfs: [aws]",
			probes: []probe{{awsOnly, "redis", true}, {awsOnly, "nfs", false}},
		},
		{
			name: "enable file lists a non-string provider", file: fileEnabled, content: "redis: [aws, 5]\n",
			path: "redis[1]", effect: "item skipped", hint: "expected a non-empty string", sole: true,
			probes: []probe{{awsOnly, "redis", true}, {gcpOnly, "redis", false}},
		},
		{
			name: "enable file lists unknown provider", file: fileEnabled, content: "redis: [aws, azur]\n",
			path: "redis[1]", effect: "provider azur skipped", hint: "did you mean azure",
			probes: []probe{{awsOnly, "redis", true}, {azureOnly, "redis", false}, {misspelledAzureOnly, "redis", false}},
		},
		{
			name: "enable file names key with wrong case", file: fileEnabled, content: "redisCluster: [aws]\nredis: [aws]\n",
			path: "redisCluster", effect: "key redisCluster not enabled", hint: "did you mean rediscluster",
			probes: []probe{{awsOnly, "redis", true}, {awsOnly, "rediscluster", false}, {awsOnly, "redisCluster", false}},
		},
		{
			name: "enable file names reserved key", file: fileEnabled, content: "module: [aws]\nredis: [aws]\n",
			path: "module", effect: "entry skipped", hint: "module is always on and not configurable",
			probes: []probe{{awsOnly, "redis", true}, {awsOnly, "module", false}},
		},
		{
			name: "strict file is unparseable YAML", file: fileStrict, content: "waf: [\n",
			pathRegex: `^line \d+$`, effect: "file ignored, no strict rules",
			probes: []probe{{awsShoot2, "waf", false}},
		},
		{
			name: "strict file top level is a list", file: fileStrict, content: "- title: x\n",
			path: pathRoot, effect: "file ignored, no strict rules", hint: "expected key: [{title, provider, shoots}]",
			probes: []probe{{awsShoot2, "waf", false}},
		},
		{
			name: "strict rule without provider", file: fileStrict,
			content: "waf:\n  - title: bad\n    shoots: [s1]\n" + strictSibling,
			path:    "waf[0] (bad)", effect: "rule skipped", hint: strictShapeHint,
			probes: []probe{{awsShoot2, "waf", true}, {awsShoot1, "waf", false}, {gcpShoot1, "waf", false}},
		},
		{
			name: "strict rule with empty shoots", file: fileStrict,
			content: "waf:\n  - title: bad\n    provider: aws\n    shoots: []\n" + strictSibling,
			path:    "waf[0] (bad)", effect: "rule skipped", hint: strictShapeHint,
			probes: []probe{{awsShoot2, "waf", true}, {awsShoot1, "waf", false}, {awsOnly, "waf", false}},
		},
		{
			name: "strict rule with attribute field", file: fileStrict,
			content: "waf:\n  - title: bad\n    provider: aws\n    shoots: [s1]\n    region: eu-1\n" + strictSibling,
			path:    "waf[0] (bad).region", effect: "rule skipped",
			hint:   "attribute rules belong in features_conditional_loose.yaml, as exceptions",
			probes: []probe{{awsShoot2, "waf", true}, {awsShoot1, "waf", false}, {gcpShoot1, "waf", false}},
		},
		{
			name: "strict rule with unknown provider", file: fileStrict,
			content: "waf:\n  - title: bad\n    provider: azur\n    shoots: [s1]\n" + strictSibling,
			path:    "waf[0] (bad).provider", effect: "rule skipped", hint: "did you mean azure",
			probes: []probe{{awsShoot2, "waf", true}, {misspelledAzureShoot1, "waf", false}, {azureShoot1, "waf", false}},
		},
		{
			name: "strict file names a former retired key as unknown", file: fileStrict,
			content: "gcpIpRangeV3:\n  - title: old\n    provider: aws\n    shoots: [s1]\nwaf:\n" + strictSibling,
			path:    "gcpIpRangeV3", effect: "entry skipped", hint: "",
			probes: []probe{{awsShoot2, "waf", true}, {awsShoot1, "gcpIpRangeV3", false}},
		},
		{
			name: "loose file is unparseable YAML", file: fileLoose, content: "api: [\n",
			pathRegex: `^line \d+$`, effect: "file ignored, no loose rules",
			probes: []probe{{awsOnly, "waf", false}},
		},
		{
			name: "loose file api is not a list", file: fileLoose, content: "api: foo\n",
			path: "api", effect: "file ignored, no loose rules", hint: "expected top-level api: [..]",
			probes: []probe{{awsOnly, "waf", false}},
		},
		{
			name: "loose file lacks api key", file: fileLoose, content: "rules: []\n",
			path: pathRoot, effect: "file ignored, no loose rules", hint: "expected top-level api: [..]",
			probes: []probe{{awsOnly, "waf", false}},
		},
		{
			name: "loose rule without key", file: fileLoose,
			content: "api:\n  - title: bad\n    provider: gcp\n" + looseSibling,
			path:    "api[0] (bad)", effect: "rule skipped", hint: looseRuleHint,
			probes: []probe{{awsOnly, "waf", true}, {gcpOnly, "waf", false}, {gcpOnly, "redis", false}},
		},
		{
			name: "loose rule with mistyped key", file: fileLoose,
			content: "api:\n  - title: bad\n    key: nfx\n    provider: gcp\n" + looseSibling,
			extra:   map[string]string{fileEnabled: "nfs: [aws]\n"},
			path:    "api[0] (bad).key", effect: "rule skipped", hint: "did you mean nfs",
			probes: []probe{{awsOnly, "waf", true}, {awsOnly, "nfs", true}, {gcpOnly, "nfs", false}, {gcpOnly, "nfx", false}},
		},
		{
			name: "loose wildcard rule without attributes", file: fileLoose,
			content: "api:\n  - title: bad\n    key: '*'\n" + looseSibling,
			path:    "api[0] (bad)", effect: "rule skipped", hint: "a loose rule needs at least one attribute",
			probes: []probe{{awsOnly, "waf", true}, {gcpOnly, "waf", false}, {gcpOnly, "redis", false}},
		},
		{
			name: "loose wildcard rule with only landscape", file: fileLoose,
			content: "api:\n  - title: bad\n    key: '*'\n    landscape: dev\n" + looseSibling,
			path:    "api[0] (bad)", reason: wildcardReason, effect: "rule skipped", hint: "a '*' rule needs an attribute other than landscape, plane or feature",
			probes: []probe{{awsOnly, "waf", true}, {landscapeDevGcp, "waf", false}, {landscapeDevGcp, "redis", false}},
		},
		{
			name: "loose wildcard rule with only feature", file: fileLoose,
			content: "api:\n  - title: bad\n    key: '*'\n    feature: waf\n" + looseSibling,
			path:    "api[0] (bad)", reason: wildcardReason, effect: "rule skipped", hint: "a '*' rule needs an attribute other than landscape, plane or feature",
			probes: []probe{{awsOnly, "waf", true}, {gcpOnly, "waf", false}, {gcpOnly, "redis", false}},
		},
		{
			name: "loose wildcard rule with only plane", file: fileLoose,
			content: "api:\n  - title: bad\n    key: '*'\n    plane: skr\n" + looseSibling,
			path:    "api[0] (bad)", reason: wildcardReason, effect: "rule skipped", hint: "a '*' rule needs an attribute other than landscape, plane or feature",
			probes: []probe{{awsOnly, "waf", true}, {planeSkrGcp, "waf", false}, {planeSkrGcp, "redis", false}},
		},
		{
			name: "loose rule without title and without attributes", file: fileLoose,
			content: "api:\n  - key: redis\n" + looseSibling,
			path:    "api[0]", effect: "rule skipped", hint: "a loose rule needs at least one attribute", sole: true,
			probes: []probe{{awsOnly, "waf", true}, {awsOnly, "redis", false}},
		},
		{
			name: "loose named-key rule without attributes", file: fileLoose,
			content: "api:\n  - title: bad\n    key: redis\n" + looseSibling,
			path:    "api[0] (bad)", effect: "rule skipped", hint: "a loose rule needs at least one attribute",
			probes: []probe{{awsOnly, "waf", true}, {gcpOnly, "waf", false}, {gcpOnly, "redis", false}, {awsOnly, "redis", false}},
		},
		{
			name: "disable file is unparseable YAML", file: fileDisabled, content: "disabledFeatures: [\n",
			extra:     map[string]string{fileEnabled: "redis: [aws]\n"},
			pathRegex: `^line \d+$`, effect: "file ignored, NOTHING is disabled",
			probes: []probe{{awsOnly, "redis", true}},
		},
		{
			name: "disable file disabledFeatures is a scalar", file: fileDisabled, content: "disabledFeatures: 5\n",
			extra: map[string]string{fileEnabled: "redis: [aws]\n"},
			path:  "disabledFeatures", effect: "file ignored, NOTHING is disabled", hint: "expected disabledFeatures: [..]",
			probes: []probe{{awsOnly, "redis", true}},
		},
		{
			name: "disable file has wrong top-level shape", file: fileDisabled, content: "- redis\n",
			extra: map[string]string{fileEnabled: "redis: [aws]\n"},
			path:  pathRoot, effect: "file ignored, NOTHING is disabled", hint: "expected disabledFeatures: [..]",
			probes: []probe{{awsOnly, "redis", true}},
		},
		{
			name: "disable file names key with wrong case", file: fileDisabled,
			content: "disabledFeatures: [Nfs, redis]\n",
			extra:   map[string]string{fileEnabled: "redis: [aws]\nnfs: [aws]\n"},
			path:    "disabledFeatures[0]", effect: "key Nfs NOT disabled, stays on if enabled", hint: "did you mean nfs",
			probes: []probe{{awsOnly, "redis", false}, {awsOnly, "nfs", true}},
		},
	}
}

func TestEngineInvalidConfigIsReportedAndOnlyTheBadUnitIsSkipped(t *testing.T) {
	for _, tt := range invalidConfigCases() {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{tt.file: tt.content}
			maps.Copy(files, tt.extra)

			e, logs := newValidationEngine(t, files)

			path := tt.path
			if tt.pathRegex != "" {
				found := loggedIssueInFile(logs, tt.file)
				require.NotEmpty(t, found)
				path, _ = found[0]["path"].(string)
				assert.Regexp(t, regexp.MustCompile(tt.pathRegex), path)
			}
			issuesAtPath := loggedIssuesAt(logs, tt.file, path)
			require.Len(t, issuesAtPath, 1, "issues for %s at %s: %v", tt.file, path, logs.issues())
			logged := issuesAtPath[0]
			assert.Equal(t, levelError, logged["level"])
			assert.Equal(t, "error", logged[LogKeySeverity])
			assert.Equal(t, eventConfigIssue, logged["event"])
			assert.NotEmpty(t, logged["reason"])
			if tt.reason != "" {
				assert.Equal(t, tt.reason, logged["reason"])
			}
			assert.Equal(t, tt.effect, logged["effect"])
			assert.Equal(t, tt.hint, logged["hint"])
			assert.Equal(t, tt.file+":"+path+": "+logged["reason"].(string)+" ("+tt.effect+")", logged["msg"])
			assert.Contains(t, e.issues(), configIssue{
				Severity: severityError,
				File:     tt.file,
				Path:     path,
				Reason:   logged["reason"].(string),
				Effect:   tt.effect,
				Hint:     tt.hint,
			})
			assert.Empty(t, logs.issuesWithSeverity("warning"))
			if tt.sole {
				assert.Len(t, logs.issues(), 1)
			}
			for _, p := range tt.probes {
				assert.Equal(t, p.want, e.value(attrCtx(p.attrs), p.key), "key %s attrs %v", p.key, p.attrs)
			}
		})
	}
}

func TestEngineRuleWithoutTitleOnlyWarns(t *testing.T) {
	tests := []struct {
		name  string
		file  string
		body  string
		path  string
		attrs map[string]string
	}{
		{"strict rule", fileStrict, "waf:\n  - provider: aws\n    shoots: [s1]\n", "waf[0]", map[string]string{"provider": "aws", "shoot": "s1"}},
		{"loose rule", fileLoose, "api:\n  - key: waf\n    provider: aws\n", "api[0]", awsOnly},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, logs := newValidationEngine(t, map[string]string{tt.file: tt.body})

			assert.True(t, e.value(attrCtx(tt.attrs), "waf"))
			assert.Empty(t, logs.issuesWithSeverity("error"))
			warnings := logs.issuesWithSeverity("warning")
			require.Len(t, warnings, 1)
			assert.Equal(t, levelInfo, warnings[0]["level"])
			assert.Equal(t, tt.file, warnings[0]["file"])
			assert.Equal(t, tt.path, warnings[0]["path"])
			assert.NotEmpty(t, warnings[0]["reason"])
			assert.Equal(t, "rule applies", warnings[0]["effect"])
			assert.Equal(t, tt.file+":"+tt.path+": rule has no title (rule applies)", warnings[0]["msg"])
		})
	}
}

func TestEngineInvalidRuleWithoutTitleReportsOnlyTheError(t *testing.T) {
	_, logs := newValidationEngine(t, map[string]string{fileStrict: "waf:\n  - provider: aws\n"})

	assert.Empty(t, logs.issuesWithSeverity("warning"))
	assert.Len(t, logs.issuesWithSeverity("error"), 1)
}

func TestEngineReservedAndUnknownKeyHints(t *testing.T) {
	tests := []struct {
		name   string
		key    string
		reason string
		hint   string
	}{
		{"prerequisite", "prerequisite", "reserved key", "prerequisite is on unless trial and not configurable"},
		{"unknown", "unknown", "reserved key", "unknown is never on and not configurable"},
		{"former retired key", "backupScheduleV2", "unknown key", ""},
		{"no near match", "zzzzzz", "unknown key", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, logs := newValidationEngine(t, map[string]string{fileEnabled: tt.key + ": [aws]\nredis: [aws]\n"})

			logged, ok := loggedIssueAt(logs, fileEnabled, tt.key)
			require.True(t, ok)
			assert.Equal(t, tt.reason, logged["reason"])
			assert.Equal(t, tt.hint, logged["hint"])
		})
	}
}

func TestEngineKeySuggestionBoundary(t *testing.T) {
	tests := []struct {
		key  string
		hint string
	}{
		{"nfsx", "did you mean nfs"},
		{"nfsxy", "did you mean nfs"},
		{"nfsxyz", ""},
		{"NFS", "did you mean nfs"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			_, logs := newValidationEngine(t, map[string]string{fileDisabled: "disabledFeatures: [" + tt.key + "]\n"})

			logged, ok := loggedIssueAt(logs, fileDisabled, "disabledFeatures[0]")
			require.True(t, ok)
			assert.Equal(t, tt.hint, logged["hint"])
		})
	}
}

func TestEngineUnknownProviderWithoutNearMatchListsKnownProviders(t *testing.T) {
	_, logs := newValidationEngine(t, map[string]string{fileEnabled: "redis: [aws, saturn]\n"})

	logged, ok := loggedIssueAt(logs, fileEnabled, "redis[1]")
	require.True(t, ok)
	assert.Equal(t, "known providers: aws, azure, gcp, openstack, alicloud", logged["hint"])
}

func TestEngineStrictRuleFieldSuggestion(t *testing.T) {
	_, logs := newValidationEngine(t, map[string]string{
		fileStrict: "waf:\n  - title: t\n    provider: aws\n    shoot: [s1]\n",
	})

	logged, ok := loggedIssueAt(logs, fileStrict, "waf[0] (t).shoot")
	require.True(t, ok)
	assert.Equal(t, "did you mean shoots", logged["hint"])
}

func TestEngineDuplicateKeysKeepTheFirstDefinition(t *testing.T) {
	e, logs := newValidationEngine(t, map[string]string{fileEnabled: "redis: [aws]\nredis: [gcp]\n"})

	assert.True(t, e.value(attrCtx(awsOnly), "redis"))
	assert.False(t, e.value(attrCtx(gcpOnly), "redis"))
	logged, ok := loggedIssueAt(logs, fileEnabled, "redis")
	require.True(t, ok)
	assert.Equal(t, "later definition ignored", logged["effect"])
}

func TestEngineEmptyListValuesAreNotIssues(t *testing.T) {
	files := map[string]string{
		fileEnabled:  "redis: [aws]\nnfs:\n",
		fileStrict:   "waf:\n",
		fileLoose:    "api:\n",
		fileDisabled: "disabledFeatures:\n",
	}

	e, logs := newValidationEngine(t, files)

	assert.Empty(t, logs.issuesWithSeverity("error"))
	assert.True(t, e.value(attrCtx(awsOnly), "redis"))
}

func TestEngineValidFilesProduceNoIssues(t *testing.T) {
	files := map[string]string{
		fileEnabled:  "redis: [aws, azure]\nexposeData: [aws]\n",
		fileStrict:   "waf:\n" + strictSibling,
		fileLoose:    "api:\n" + looseSibling + "  - title: all\n    key: '*'\n    globalAccount: ga\n",
		fileDisabled: "disabledFeatures: [nfs]\n",
	}

	e, logs := newValidationEngine(t, files)

	assert.Empty(t, logs.issues())
	assert.Empty(t, e.issues())
}

func TestEngineRuleIssuePathNamesTitleOnlyWhenPresent(t *testing.T) {
	tests := []struct {
		name string
		file string
		body string
		path string
	}{
		{"strict rule with title", fileStrict, "waf:\n  - title: bad\n    shoots: [s1]\n", "waf[0] (bad)"},
		{"strict rule without title", fileStrict, "waf:\n  - shoots: [s1]\n", "waf[0]"},
		{"loose rule with title", fileLoose, "api:\n  - title: bad\n    provider: gcp\n", "api[0] (bad)"},
		{"loose rule without title", fileLoose, "api:\n  - provider: gcp\n", "api[0]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, logs := newValidationEngine(t, map[string]string{tt.file: tt.body})

			_, ok := loggedIssueAt(logs, tt.file, tt.path)
			assert.True(t, ok, "issues: %v", logs.issues())
			assert.Equal(t, 1, countIssuesWithPath(e.issues(), tt.file, tt.path))
		})
	}
}

func TestEngineDuplicateKeyInsideARuleIsReportedAtTheRulePath(t *testing.T) {
	tests := []struct {
		name string
		file string
		body string
		path string
	}{
		{"strict rule with title", fileStrict, "waf:\n  - title: dup\n    provider: aws\n    shoots: [s1]\n    shoots: [s2]\n", "waf[0] (dup).shoots"},
		{"strict rule without title", fileStrict, "waf:\n  - provider: aws\n    shoots: [s1]\n    shoots: [s2]\n", "waf[0].shoots"},
		{"loose rule with title", fileLoose, "api:\n  - title: dup\n    key: waf\n    provider: aws\n    provider: gcp\n", "api[0] (dup).provider"},
		{"loose rule without title", fileLoose, "api:\n  - key: waf\n    provider: aws\n    provider: gcp\n", "api[0].provider"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, logs := newValidationEngine(t, map[string]string{tt.file: tt.body})

			logged, ok := loggedIssueAt(logs, tt.file, tt.path)
			require.True(t, ok, "issues: %v", logs.issues())
			assert.Equal(t, "later definition ignored", logged["effect"])
			assert.Equal(t, 1, countIssuesWithPath(e.issues(), tt.file, tt.path))
		})
	}
}

func countIssuesWithPath(issues []configIssue, file, path string) int {
	n := 0
	for _, i := range issues {
		if i.File == file && i.Path == path {
			n++
		}
	}
	return n
}
