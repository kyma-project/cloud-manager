package feature

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const (
	testEmbeddedEnabled    = "nfs: [aws, gcp]\n"
	unusedSkipPkgPath      = "example.invalid/unused"
	validFixtureDir        = "testdata/engine/valid"
	unrecognizedFixtureDir = "testdata/engine/unrecognized"
	levelInfo              = "info"
	levelError             = "error"
)

type testLogs struct {
	mu      sync.Mutex
	entries []map[string]any
}

type testSink struct {
	logs *testLogs
}

func (testSink) Init(logr.RuntimeInfo)                  {}
func (testSink) Enabled(int) bool                       { return true }
func (s testSink) WithValues(...any) logr.LogSink       { return s }
func (s testSink) WithName(string) logr.LogSink         { return s }
func (s testSink) Info(_ int, msg string, kv ...any)    { s.logs.record(levelInfo, msg, kv) }
func (s testSink) Error(_ error, msg string, kv ...any) { s.logs.record(levelError, msg, kv) }

func (l *testLogs) record(level, msg string, kv []any) {
	entry := map[string]any{"level": level, "msg": msg}
	for i := 0; i+1 < len(kv); i += 2 {
		entry[fmt.Sprint(kv[i])] = kv[i+1]
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, entry)
}

func (l *testLogs) logger() logr.Logger {
	return logr.New(testSink{logs: l})
}

func (l *testLogs) withEvent(event string) []map[string]any {
	var found []map[string]any
	for _, entry := range l.entries {
		if entry["event"] == event {
			found = append(found, entry)
		}
	}
	return found
}

func (l *testLogs) withoutStartup() []map[string]any {
	startup := []string{eventSource, eventUnusedKeys, eventDrift, eventMatrix, eventLooseRules, eventUnknownAttribute, eventSummary}
	var found []map[string]any
	for _, entry := range l.entries {
		if !slices.Contains(startup, entry["event"].(string)) {
			found = append(found, entry)
		}
	}
	return found
}

func (l *testLogs) issues() []map[string]any {
	return l.withEvent(eventConfigIssue)
}

func (l *testLogs) issuesWithSeverity(severity string) []map[string]any {
	var found []map[string]any
	for _, entry := range l.issues() {
		if entry[LogKeySeverity] == severity {
			found = append(found, entry)
		}
	}
	return found
}

func newTestEngine(t *testing.T, dir string) (*engine, *testLogs) {
	t.Helper()
	logs := &testLogs{}
	e := newEngine(engineInput{
		Logger:          logs.logger(),
		ToggleKeys:      []string{"nfs", "redis", "waf"},
		GateKeys:        []string{"exposeData"},
		EmbeddedEnabled: []byte(testEmbeddedEnabled),
		Dir:             dir,
		SkipPkgPath:     unusedSkipPkgPath,
	})
	return e, logs
}

func writeConfigDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	return dir
}

func providerCtx(provider string) context.Context {
	return ContextBuilderFromCtx(context.Background()).Provider(provider).Build(context.Background())
}

func TestEngineDefaultOffForUnlistedKeys(t *testing.T) {
	e, logs := newTestEngine(t, "")

	assert.False(t, e.value(providerCtx("aws"), "redis"))
	assert.True(t, e.value(providerCtx("aws"), "nfs"))
	assert.Empty(t, logs.issues())
}

func TestEngineEmbeddedAppliesWhenExternalEnableFileIsMissingOrZeroBytes(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
	}{
		{name: "missing", files: map[string]string{}},
		{name: "zero bytes", files: map[string]string{fileEnabled: ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, logs := newTestEngine(t, writeConfigDir(t, tt.files))

			assert.True(t, e.value(providerCtx("gcp"), "nfs"))
			assert.Empty(t, logs.issuesWithSeverity("error"))
			assert.Empty(t, logs.issuesWithSeverity("warning"))
		})
	}
}

func TestEngineExternalEnableFileReplacesEmbeddedWithoutMerging(t *testing.T) {
	e, logs := newTestEngine(t, validFixtureDir)

	assert.False(t, e.value(providerCtx("aws"), "nfs"))
	assert.True(t, e.value(providerCtx("aws"), "redis"))
	assert.Empty(t, logs.issues())
}

func TestEngineBlankEnableFileUsesEmbeddedAndWarns(t *testing.T) {
	blanks := map[string]string{
		"comments":   "# nothing here\n# still nothing\n",
		"whitespace": "  \n\t\n   \n",
		"null":       "null\n",
	}
	for name, content := range blanks {
		t.Run(name, func(t *testing.T) {
			e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileEnabled: content}))

			assert.True(t, e.value(providerCtx("aws"), "nfs"))
			assert.Empty(t, logs.issuesWithSeverity("error"))
			warnings := logs.issuesWithSeverity("warning")
			require.Len(t, warnings, 1)
			assert.Equal(t, levelInfo, warnings[0]["level"])
			assert.Equal(t, fileEnabled, warnings[0]["file"])
			assert.Equal(t, "no entries found", warnings[0]["reason"])
			assert.Equal(t, sourceEmbedded, e.sources[fileEnabled])
		})
	}
}

func TestEngineBlankNonEnableFilesAreSilent(t *testing.T) {
	tests := []struct {
		file    string
		content string
	}{
		{fileStrict, "# comments only\n"},
		{fileLoose, "null\n"},
		{fileDisabled, "   \n\n"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{tt.file: tt.content}))

			assert.Empty(t, logs.withoutStartup())
			assert.Equal(t, sourceExternal, e.sources[tt.file])
		})
	}
}

func TestEngineConfigPathIsDirectoryInsteadOfFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, fileEnabled), 0o700))

	e, logs := newTestEngine(t, dir)

	assert.True(t, e.value(providerCtx("aws"), "nfs"))
	errs := logs.issuesWithSeverity("error")
	require.Len(t, errs, 1)
	assert.Equal(t, levelError, errs[0]["level"])
	assert.Equal(t, fileEnabled, errs[0]["file"])
	assert.NotEmpty(t, errs[0]["reason"])
	assert.Equal(t, sourceIgnored, e.sources[fileEnabled])
}

func TestEngineDirectorySetButMissing(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")

	e, logs := newTestEngine(t, missing)

	assert.True(t, e.value(providerCtx("gcp"), "nfs"))
	errs := logs.issuesWithSeverity("error")
	require.Len(t, errs, 1)
	assert.Equal(t, missing, errs[0]["file"])
	assert.Equal(t, sourceEmbedded, e.sources[fileEnabled])
	assert.Equal(t, sourceAbsent, e.sources[fileDisabled])
}

func TestEngineUnrecognizedFilesInConfigDirectory(t *testing.T) {
	_, logs := newTestEngine(t, unrecognizedFixtureDir)

	assert.Empty(t, logs.issuesWithSeverity("error"))
	warnings := logs.issuesWithSeverity("warning")
	require.Len(t, warnings, 1)
	assert.Equal(t, "feature_enabled.yml", warnings[0]["file"])
	assert.Contains(t, warnings[0]["hint"], fileEnabled)
	infos := logs.issuesWithSeverity("info")
	require.Len(t, infos, 1)
	assert.Equal(t, fileLegacy, infos[0]["file"])
	assert.Empty(t, loggedIssueInFile(logs, "redis.yaml"))
}

func TestEngineRecordsSourcePerFile(t *testing.T) {
	t.Run("no directory", func(t *testing.T) {
		e, _ := newTestEngine(t, "")

		assert.Equal(t, sourceEmbedded, e.sources[fileEnabled])
		assert.Equal(t, sourceAbsent, e.sources[fileDisabled])
	})

	t.Run("external valid files", func(t *testing.T) {
		e, _ := newTestEngine(t, validFixtureDir)

		for _, file := range configFiles {
			assert.Equal(t, sourceExternal, e.sources[file], file)
		}
	})

	t.Run("external valid, unparseable and absent files", func(t *testing.T) {
		e, _ := newTestEngine(t, writeConfigDir(t, map[string]string{
			fileEnabled: "redis: [aws]\n",
			fileStrict:  "{{not yaml",
		}))

		assert.Equal(t, sourceExternal, e.sources[fileEnabled])
		assert.Equal(t, sourceIgnored, e.sources[fileStrict])
		assert.Equal(t, sourceAbsent, e.sources[fileLoose])
		assert.Equal(t, sourceAbsent, e.sources[fileDisabled])
	})

	t.Run("enable file that parses to no entries is ignored", func(t *testing.T) {
		e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileEnabled: "{}\n"}))

		assert.Equal(t, sourceIgnored, e.sources[fileEnabled])
		assert.True(t, e.value(providerCtx("aws"), "nfs"))
		assert.Len(t, logs.issuesWithSeverity("error"), 1)
	})

	t.Run("enable file with only empty provider lists turns GA off", func(t *testing.T) {
		e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileEnabled: "nfs: []\n"}))

		assert.Equal(t, sourceExternal, e.sources[fileEnabled])
		assert.False(t, e.value(providerCtx("aws"), "nfs"))
		assert.False(t, e.value(providerCtx("aws"), "redis"))
		assert.Empty(t, logs.issuesWithSeverity("error"))
	})
}

func TestEngineNearMissFileNameBoundary(t *testing.T) {
	tests := []struct {
		name     string
		fileName string
		warnings int
	}{
		{"distance 3 warns", "features_enabled.yaml.ba", 1},
		{"distance 4 is not mentioned", "features_enabled.yaml.bak", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, logs := newTestEngine(t, writeConfigDir(t, map[string]string{tt.fileName: "x: 1\n"}))

			assert.Len(t, logs.issuesWithSeverity("warning"), tt.warnings)
		})
	}
}

func attrCtx(attrs map[string]string) context.Context {
	b := ContextBuilderFromCtx(context.Background())
	for name, value := range attrs {
		b = b.Custom(name, value)
	}
	return b.Build(context.Background())
}

func TestEngineTrialIsOffForEveryKey(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		attrs map[string]string
		keys  []string
	}{
		{
			name:  "external enable file",
			files: map[string]string{fileEnabled: "nfs: [aws]\nexposeData: [aws]\n"},
			attrs: map[string]string{"provider": "aws"},
			keys:  []string{"nfs", "exposeData"},
		},
		{
			name: "loose rules naming the keys",
			files: map[string]string{fileLoose: "api:\n" +
				"  - title: a\n    key: nfs\n    provider: aws\n" +
				"  - title: b\n    key: exposeData\n    provider: aws\n"},
			attrs: map[string]string{"provider": "aws"},
			keys:  []string{"nfs", "exposeData"},
		},
		{
			name:  "loose wildcard rule",
			files: map[string]string{fileLoose: "api:\n  - title: t\n    key: '*'\n    provider: aws\n"},
			attrs: map[string]string{"provider": "aws"},
			keys:  []string{"nfs", "redis", "waf"},
		},
		{
			name:  "strict rule",
			files: map[string]string{fileStrict: "waf:\n  - title: t\n    provider: aws\n    shoots: [s1]\n"},
			attrs: map[string]string{"provider": "aws", "shoot": "s1"},
			keys:  []string{"waf"},
		},
	}
	for _, tt := range tests {
		for _, plan := range []string{types.BrokerPlanTrial, "aws"} {
			t.Run(tt.name+"/"+plan, func(t *testing.T) {
				e, logs := newTestEngine(t, writeConfigDir(t, tt.files))
				attrs := map[string]string{"brokerPlan": plan}
				maps.Copy(attrs, tt.attrs)

				for _, key := range tt.keys {
					assert.Equal(t, plan != types.BrokerPlanTrial, e.value(attrCtx(attrs), key), key)
				}
				assert.Empty(t, logs.withoutStartup())
			})
		}
	}
}
func TestEngineTrialWithoutProviderIsSilent(t *testing.T) {
	e, logs := newTestEngine(t, "")
	ctx := ContextBuilderFromCtx(context.Background()).BrokerPlan(types.BrokerPlanTrial).Build(context.Background())

	assert.False(t, e.value(ctx, "nfs"))
	assert.Empty(t, logs.withoutStartup())
}

func callFromA(e *engine, ctx context.Context, key string) (bool, string) {
	_, file, line, _ := runtime.Caller(0)
	return e.value(ctx, key), fmt.Sprintf("%s:%d", file, line+1)
}

func callFromB(e *engine, ctx context.Context, key string) (bool, string) {
	_, file, line, _ := runtime.Caller(0)
	return e.value(ctx, key), fmt.Sprintf("%s:%d", file, line+1)
}

func TestEngineMissingProviderFailsClosedWithOneErrorPerCaller(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
	}{
		{"not set", context.Background()},
		{"empty string", providerCtx("")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, logs := newTestEngine(t, "")

			first, caller := callFromA(e, tt.ctx, "nfs")
			second, _ := callFromA(e, tt.ctx, "nfs")

			assert.False(t, first)
			assert.False(t, second)
			errs := logs.withEvent(EventMissingProvider)
			require.Len(t, errs, 1)
			assert.Equal(t, levelError, errs[0]["level"])
			assert.Equal(t, "nfs", errs[0]["key"])
			assert.Equal(t, caller, errs[0]["caller"])
			assert.Equal(t, int64(1), e.suppressedMissingProvider("nfs", caller))
		})
	}
}

func TestEngineMissingProviderDifferentCallersOrKeysEachGetAnError(t *testing.T) {
	e, logs := newTestEngine(t, "")

	_, callerA := callFromA(e, context.Background(), "nfs")
	_, callerB := callFromB(e, context.Background(), "nfs")
	_, callerAOtherKey := callFromA(e, context.Background(), "redis")

	errs := logs.withEvent(EventMissingProvider)
	require.Len(t, errs, 3)
	assert.Equal(t, "nfs", errs[0]["key"])
	assert.Equal(t, callerA, errs[0]["caller"])
	assert.Equal(t, "nfs", errs[1]["key"])
	assert.Equal(t, callerB, errs[1]["caller"])
	assert.Equal(t, "redis", errs[2]["key"])
	assert.Equal(t, callerAOtherKey, errs[2]["caller"])
	assert.NotEqual(t, callerA, callerB)
}

func TestEngineMissingProviderCallerSkipsConfiguredPackage(t *testing.T) {
	logs := &testLogs{}
	e := newEngine(engineInput{
		Logger:          logs.logger(),
		EmbeddedEnabled: []byte(testEmbeddedEnabled),
		SkipPkgPath:     "github.com/kyma-project/cloud-manager/pkg/feature",
	})

	assert.False(t, e.value(context.Background(), "nfs"))

	errs := logs.withEvent(EventMissingProvider)
	require.Len(t, errs, 1)
	assert.Equal(t, levelError, errs[0]["level"])
	assert.Regexp(t, `testing/testing\.go:\d+$`, errs[0]["caller"])
}
func TestEngineMissingProviderDedupIsConcurrencySafe(t *testing.T) {
	const goroutines, callsEach = 16, 50
	e, logs := newTestEngine(t, "")

	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			for range callsEach {
				callFromA(e, context.Background(), "nfs")
			}
		})
	}
	wg.Wait()

	errs := logs.withEvent(EventMissingProvider)
	require.Len(t, errs, 1)
	caller, ok := errs[0]["caller"].(string)
	require.True(t, ok)
	assert.Equal(t, int64(goroutines*callsEach-1), e.suppressedMissingProvider("nfs", caller))
}

func TestEngineStrictRuleNeedsProviderAndListedShoot(t *testing.T) {
	dir := writeConfigDir(t, map[string]string{
		fileStrict: "waf:\n  - title: t\n    provider: aws\n    shoots: [s1, s2]\n",
	})
	tests := []struct {
		name     string
		attrs    map[string]string
		expected bool
	}{
		{"first shoot", map[string]string{"provider": "aws", "shoot": "s1"}, true},
		{"second shoot", map[string]string{"provider": "aws", "shoot": "s2"}, true},
		{"unlisted shoot", map[string]string{"provider": "aws", "shoot": "s3"}, false},
		{"other provider same shoot", map[string]string{"provider": "azure", "shoot": "s1"}, false},
		{"absent shoot", map[string]string{"provider": "aws"}, false},
		{"empty shoot", map[string]string{"provider": "aws", "shoot": ""}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := newTestEngine(t, dir)

			assert.Equal(t, tt.expected, e.value(attrCtx(tt.attrs), "waf"))
		})
	}
}

func TestEngineStrictMalformedRuleIsSkippedAndSiblingApplies(t *testing.T) {
	const sibling = "  - title: sibling\n    provider: aws\n    shoots: [s2]\n"
	malformed := map[string]string{
		"no shoots":      "  - title: bad\n    provider: aws\n",
		"non-string":     "  - title: bad\n    provider: aws\n    shoots: [s1, 1]\n",
		"empty provider": "  - title: bad\n    provider: ''\n    shoots: [s1]\n",
	}
	for name, rule := range malformed {
		t.Run(name, func(t *testing.T) {
			e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileStrict: "waf:\n" + rule + sibling}))

			assert.True(t, e.value(attrCtx(map[string]string{"provider": "aws", "shoot": "s2"}), "waf"))
			assert.False(t, e.value(attrCtx(map[string]string{"provider": "aws", "shoot": "s1"}), "waf"))
			errs := logs.issuesWithSeverity("error")
			require.Len(t, errs, 1)
			assert.Equal(t, fileStrict, errs[0]["file"])
			assert.Equal(t, "rule skipped", errs[0]["effect"])
		})
	}
}
func TestEngineLooseRuleNeedsEveryAttribute(t *testing.T) {
	dir := writeConfigDir(t, map[string]string{
		fileLoose: "api:\n  - title: t\n    key: waf\n    provider: aws\n    region: eu-1\n",
	})
	tests := []struct {
		name     string
		attrs    map[string]string
		expected bool
	}{
		{"all match", map[string]string{"provider": "aws", "region": "eu-1"}, true},
		{"other region", map[string]string{"provider": "aws", "region": "eu-2"}, false},
		{"other provider", map[string]string{"provider": "gcp", "region": "eu-1"}, false},
		{"absent region", map[string]string{"provider": "aws"}, false},
		{"empty region", map[string]string{"provider": "aws", "region": ""}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := newTestEngine(t, dir)

			assert.Equal(t, tt.expected, e.value(attrCtx(tt.attrs), "waf"))
		})
	}
}

func TestEngineLooseRuleAppliesOnlyToItsKey(t *testing.T) {
	dir := writeConfigDir(t, map[string]string{
		fileLoose: "api:\n  - title: t\n    key: waf\n    provider: aws\n",
	})
	e, _ := newTestEngine(t, dir)
	ctx := attrCtx(map[string]string{"provider": "aws"})

	assert.True(t, e.value(ctx, "waf"))
	assert.False(t, e.value(ctx, "redis"))
}

func TestEngineLooseMalformedRuleIsSkippedAndSiblingApplies(t *testing.T) {
	const sibling = "  - title: sibling\n    key: waf\n    provider: aws\n    region: eu-2\n"
	malformed := map[string]string{
		"non-string attribute": "  - title: bad\n    key: waf\n    provider: aws\n    region: 12\n",
		"empty attribute":      "  - title: bad\n    key: waf\n    provider: ''\n",
	}
	for name, rule := range malformed {
		t.Run(name, func(t *testing.T) {
			e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileLoose: "api:\n" + rule + sibling}))

			assert.True(t, e.value(attrCtx(map[string]string{"provider": "aws", "region": "eu-2"}), "waf"))
			assert.False(t, e.value(attrCtx(map[string]string{"provider": "aws", "region": "eu-1"}), "waf"))
			assert.False(t, e.value(attrCtx(map[string]string{"provider": "aws", "region": "12"}), "waf"))
			errs := logs.issuesWithSeverity("error")
			require.Len(t, errs, 1)
			assert.Equal(t, fileLoose, errs[0]["file"])
			assert.Equal(t, "rule skipped", errs[0]["effect"])
		})
	}
}

func TestEngineWronglyTypedEntryIsSkippedAndSiblingApplies(t *testing.T) {
	tests := []struct {
		name     string
		file     string
		content  string
		attrs    map[string]string
		key      string
		expected bool
		path     string
	}{
		{
			name:     "strict rule next to a wrongly typed entry",
			file:     fileStrict,
			content:  "waf:\n  - title: ok\n    provider: aws\n    shoots: [s1]\nnfs: not-a-list\n",
			attrs:    map[string]string{"provider": "aws", "shoot": "s1"},
			key:      "waf",
			expected: true,
			path:     "nfs",
		},
		{
			name:     "loose rule next to a wrongly typed rule",
			file:     fileLoose,
			content:  "api:\n  - title: ok\n    key: waf\n    provider: aws\n  - 5\n",
			attrs:    map[string]string{"provider": "aws"},
			key:      "waf",
			expected: true,
			path:     "api[1]",
		},
		{
			name:     "disable list next to a wrongly typed entry",
			file:     fileDisabled,
			content:  "disabledFeatures:\n  - nfs\n  - {a: b}\n",
			attrs:    map[string]string{"provider": "aws"},
			key:      "nfs",
			expected: false,
			path:     "disabledFeatures[1]",
		},
		{
			name:     "enable list next to a wrongly typed entry",
			file:     fileEnabled,
			content:  "redis: [aws]\nnfs: {a: b}\n",
			attrs:    map[string]string{"provider": "aws"},
			key:      "redis",
			expected: true,
			path:     "nfs",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{tt.file: tt.content}))

			assert.Equal(t, tt.expected, e.value(attrCtx(tt.attrs), tt.key))
			assert.Equal(t, sourceExternal, e.sources[tt.file])
			errs := logs.issuesWithSeverity("error")
			require.Len(t, errs, 1)
			assert.Equal(t, tt.file, errs[0]["file"])
			assert.Equal(t, tt.path, errs[0]["path"])
		})
	}
}

func TestEngineLooseWildcardCoversFeatureTogglesButNeverBehaviorGates(t *testing.T) {
	dir := writeConfigDir(t, map[string]string{
		fileLoose: "api:\n  - title: t\n    key: '*'\n    globalAccount: ga-phoenix\n",
	})
	e, _ := newTestEngine(t, dir)
	phoenix := attrCtx(map[string]string{"provider": "aws", "globalAccount": "ga-phoenix"})
	other := attrCtx(map[string]string{"provider": "aws", "globalAccount": "ga-other"})

	assert.True(t, e.value(phoenix, "waf"))
	assert.True(t, e.value(phoenix, "redis"))
	assert.False(t, e.value(phoenix, "exposeData"))
	assert.False(t, e.value(phoenix, "unregistered"))
	assert.False(t, e.value(other, "waf"))
}

func TestEngineDisableListWinsOverEveryEnableSource(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		attrs map[string]string
	}{
		{
			name:  "embedded enable list",
			files: map[string]string{},
			attrs: map[string]string{"provider": "aws"},
		},
		{
			name:  "external enable list",
			files: map[string]string{fileEnabled: "nfs: [aws]\n"},
			attrs: map[string]string{"provider": "aws"},
		},
		{
			name:  "loose wildcard rule",
			files: map[string]string{fileLoose: "api:\n  - title: t\n    key: '*'\n    globalAccount: ga-phoenix\n"},
			attrs: map[string]string{"provider": "aws", "globalAccount": "ga-phoenix"},
		},
		{
			name:  "loose named rule",
			files: map[string]string{fileLoose: "api:\n  - title: t\n    key: nfs\n    provider: gcp\n"},
			attrs: map[string]string{"provider": "gcp"},
		},
		{
			name:  "strict rule",
			files: map[string]string{fileStrict: "nfs:\n  - title: t\n    provider: azure\n    shoots: [s1]\n"},
			attrs: map[string]string{"provider": "azure", "shoot": "s1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withoutDisable := writeConfigDir(t, tt.files)
			enabled, _ := newTestEngine(t, withoutDisable)
			require.True(t, enabled.value(attrCtx(tt.attrs), "nfs"))

			files := map[string]string{fileDisabled: "disabledFeatures: [nfs]\n"}
			maps.Copy(files, tt.files)
			e, _ := newTestEngine(t, writeConfigDir(t, files))

			assert.False(t, e.value(attrCtx(tt.attrs), "nfs"))
		})
	}
}

func TestEngineUnlistableConfigDirectoryWarns(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions are not enforced for root")
	}
	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o300))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	e, logs := newTestEngine(t, dir)

	assert.True(t, e.value(providerCtx("aws"), "nfs"))
	warnings := logs.issuesWithSeverity("warning")
	require.Len(t, warnings, 1)
	assert.Equal(t, dir, warnings[0]["file"])
	assert.Equal(t, levelInfo, warnings[0]["level"])
	assert.Empty(t, logs.issuesWithSeverity("error"))
}

const (
	looseRegionRule  = "api:\n  - title: eu-only\n    key: waf\n    provider: aws\n    region: eu-1\n"
	strictShootRules = "waf:\n  - title: s1-only\n    provider: aws\n    shoots: [s1]\n"
)

func TestEngineAbsentRuleAttributeWarnsOncePerCaller(t *testing.T) {
	e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileLoose: looseRegionRule}))
	ctx := attrCtx(map[string]string{"provider": "aws"})

	first, callerA := callFromA(e, ctx, "waf")
	second, _ := callFromA(e, ctx, "waf")

	assert.False(t, first)
	assert.False(t, second)
	warnings := logs.withEvent(eventAbsentAttribute)
	require.Len(t, warnings, 1)
	assert.Equal(t, levelInfo, warnings[0]["level"])
	assert.Equal(t, "warning", warnings[0][LogKeySeverity])
	assert.Equal(t, "waf", warnings[0]["key"])
	assert.Equal(t, "eu-only", warnings[0]["rule"])
	assert.Equal(t, "region", warnings[0]["attribute"])
	assert.Equal(t, callerA, warnings[0]["caller"])
	assert.Equal(t, "this call site's context never carries region; the rule cannot match here", warnings[0]["hint"])

	_, callerB := callFromB(e, ctx, "waf")

	warnings = logs.withEvent(eventAbsentAttribute)
	require.Len(t, warnings, 2)
	assert.Equal(t, callerB, warnings[1]["caller"])
	assert.NotEqual(t, callerA, callerB)
}

func TestEngineAbsentRuleAttributeEmptyValueCountsAsAbsent(t *testing.T) {
	e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileLoose: looseRegionRule}))

	assert.False(t, e.value(attrCtx(map[string]string{"provider": "aws", "region": ""}), "waf"))

	assert.Len(t, logs.withEvent(eventAbsentAttribute), 1)
}

func TestEngineAbsentRuleAttributeNamesRuleByPathWhenUntitled(t *testing.T) {
	files := map[string]string{fileLoose: "api:\n  - key: redis\n    provider: gcp\n  - key: waf\n    region: eu-1\n"}
	e, logs := newTestEngine(t, writeConfigDir(t, files))

	assert.False(t, e.value(attrCtx(map[string]string{"provider": "aws"}), "waf"))

	warnings := logs.withEvent(eventAbsentAttribute)
	require.Len(t, warnings, 1)
	assert.Equal(t, "api[1]", warnings[0]["rule"])
}

func TestEngineAbsentRuleAttributeWildcardRuleWarnsForToggles(t *testing.T) {
	files := map[string]string{fileLoose: "api:\n  - title: any-eu\n    key: '*'\n    region: eu-1\n"}
	e, logs := newTestEngine(t, writeConfigDir(t, files))
	ctx := attrCtx(map[string]string{"provider": "aws"})

	assert.False(t, e.value(ctx, "redis"))
	assert.False(t, e.value(ctx, "exposeData"))

	warnings := logs.withEvent(eventAbsentAttribute)
	require.Len(t, warnings, 1)
	assert.Equal(t, "redis", warnings[0]["key"])
	assert.Equal(t, "any-eu", warnings[0]["rule"])
}

func TestEngineMismatchedPresentAttributeDoesNotWarn(t *testing.T) {
	e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileLoose: looseRegionRule}))

	assert.False(t, e.value(attrCtx(map[string]string{"provider": "aws", "region": "eu-2"}), "waf"))
	assert.False(t, e.value(attrCtx(map[string]string{"provider": "gcp", "region": "eu-1"}), "waf"))

	assert.Empty(t, logs.withEvent(eventAbsentAttribute))
}

func TestEngineStrictRuleWithoutShootWarnsOnce(t *testing.T) {
	e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileStrict: strictShootRules}))
	ctx := attrCtx(map[string]string{"provider": "aws"})

	first, caller := callFromA(e, ctx, "waf")
	second, _ := callFromA(e, ctx, "waf")

	assert.False(t, first)
	assert.False(t, second)
	warnings := logs.withEvent(eventAbsentAttribute)
	require.Len(t, warnings, 1)
	assert.Equal(t, "waf", warnings[0]["key"])
	assert.Equal(t, "s1-only", warnings[0]["rule"])
	assert.Equal(t, "shoot", warnings[0]["attribute"])
	assert.Equal(t, caller, warnings[0]["caller"])
}

func TestEngineStrictRuleWithoutTitleIsNamedByKeyAndIndex(t *testing.T) {
	files := map[string]string{fileStrict: "waf:\n  - provider: aws\n    shoots: [s1]\n"}
	e, logs := newTestEngine(t, writeConfigDir(t, files))

	assert.False(t, e.value(attrCtx(map[string]string{"provider": "aws"}), "waf"))

	warnings := logs.withEvent(eventAbsentAttribute)
	require.Len(t, warnings, 1)
	assert.Equal(t, "waf[0]", warnings[0]["rule"])
}

func TestEngineAbsentRuleAttributeIsSilentUnderTrialAndWithoutProvider(t *testing.T) {
	files := map[string]string{fileLoose: looseRegionRule, fileStrict: strictShootRules}
	e, logs := newTestEngine(t, writeConfigDir(t, files))

	assert.False(t, e.value(attrCtx(map[string]string{"provider": "aws", "brokerPlan": types.BrokerPlanTrial}), "waf"))
	assert.False(t, e.value(context.Background(), "waf"))

	assert.Empty(t, logs.withEvent(eventAbsentAttribute))
}

func TestEngineAbsentRuleAttributeDedupIsConcurrencySafe(t *testing.T) {
	const goroutines, callsEach = 16, 50
	e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileLoose: looseRegionRule}))
	ctx := attrCtx(map[string]string{"provider": "aws"})

	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			for range callsEach {
				callFromA(e, ctx, "waf")
			}
		})
	}
	wg.Wait()

	assert.Len(t, logs.withEvent(eventAbsentAttribute), 1)
}

func (e *engine) suppressedMissingProvider(key, caller string) int64 {
	entry, ok := e.dedup.Load(dedupKey{event: EventMissingProvider, key: key, caller: caller})
	if !ok {
		return 0
	}
	return entry.(*dedupEntry).suppressed.Load()
}

func TestEngineAbsentAttributeIgnoresRulesTheContextAlreadyExcludes(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		attrs map[string]string
	}{
		{
			name:  "strict rule for another provider",
			files: map[string]string{fileStrict: strictShootRules},
			attrs: map[string]string{"provider": "gcp"},
		},
		{
			name:  "loose rule for another provider",
			files: map[string]string{fileLoose: looseRegionRule},
			attrs: map[string]string{"provider": "gcp"},
		},
		{
			name:  "wildcard rule for another global account",
			files: map[string]string{fileLoose: "api:\n  - title: t\n    key: '*'\n    globalAccount: ga-1\n    region: eu-1\n"},
			attrs: map[string]string{"provider": "aws", "globalAccount": "ga-2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, logs := newTestEngine(t, writeConfigDir(t, tt.files))

			assert.False(t, e.value(attrCtx(tt.attrs), "waf"))

			assert.Empty(t, logs.withEvent(eventAbsentAttribute))
		})
	}
}

func TestEngineAbsentAttributeStillWarnsWhenPresentAttributesMatch(t *testing.T) {
	e, logs := newTestEngine(t, writeConfigDir(t, map[string]string{fileStrict: strictShootRules}))

	assert.False(t, e.value(attrCtx(map[string]string{"provider": "aws"}), "waf"))

	assert.Len(t, logs.withEvent(eventAbsentAttribute), 1)
}

func TestEngineAbsentAttributeDedupsPerKeyForWildcardRule(t *testing.T) {
	files := map[string]string{fileLoose: "api:\n  - title: any-eu\n    key: '*'\n    region: eu-1\n"}
	e, logs := newTestEngine(t, writeConfigDir(t, files))
	ctx := attrCtx(map[string]string{"provider": "aws"})

	callFromA(e, ctx, "redis")
	callFromA(e, ctx, "waf")
	callFromA(e, ctx, "redis")

	warnings := logs.withEvent(eventAbsentAttribute)
	require.Len(t, warnings, 2)
	assert.Equal(t, "redis", warnings[0]["key"])
	assert.Equal(t, "waf", warnings[1]["key"])
	assert.Equal(t, warnings[0]["caller"], warnings[1]["caller"])
}

func TestEngineAbsentAttributeDedupsPerRule(t *testing.T) {
	files := map[string]string{fileLoose: "api:\n" +
		"  - title: eu-1\n    key: waf\n    region: eu-1\n" +
		"  - title: eu-2\n    key: waf\n    region: eu-2\n"}
	e, logs := newTestEngine(t, writeConfigDir(t, files))

	callFromA(e, attrCtx(map[string]string{"provider": "aws"}), "waf")

	warnings := logs.withEvent(eventAbsentAttribute)
	require.Len(t, warnings, 2)
	assert.Equal(t, "eu-1", warnings[0]["rule"])
	assert.Equal(t, "eu-2", warnings[1]["rule"])
	assert.Equal(t, "region", warnings[0]["attribute"])
	assert.Equal(t, "region", warnings[1]["attribute"])
}

func TestEngineAbsentAttributeWarnsPerAttributeInNameOrder(t *testing.T) {
	files := map[string]string{fileLoose: "api:\n  - title: t\n    key: waf\n    region: eu-1\n    globalAccount: ga-1\n"}
	e, logs := newTestEngine(t, writeConfigDir(t, files))

	callFromA(e, attrCtx(map[string]string{"provider": "aws"}), "waf")

	warnings := logs.withEvent(eventAbsentAttribute)
	require.Len(t, warnings, 2)
	assert.Equal(t, "globalAccount", warnings[0]["attribute"])
	assert.Equal(t, "region", warnings[1]["attribute"])
}

func TestEngineAbsentAttributeIsSilentWhenKeyIsEnabledOrDisabled(t *testing.T) {
	const nfsRegionRule = "api:\n  - title: t\n    key: nfs\n    region: eu-1\n"
	tests := []struct {
		name     string
		files    map[string]string
		expected bool
	}{
		{"already enabled", map[string]string{fileLoose: nfsRegionRule}, true},
		{"disabled", map[string]string{fileLoose: nfsRegionRule, fileDisabled: "disabledFeatures: [nfs]\n"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, logs := newTestEngine(t, writeConfigDir(t, tt.files))

			assert.Equal(t, tt.expected, e.value(attrCtx(map[string]string{"provider": "aws"}), "nfs"))

			assert.Empty(t, logs.withEvent(eventAbsentAttribute))
		})
	}
}

func TestEngineLooseRuleNarrowing(t *testing.T) {
	tests := []struct {
		name     string
		rule     string
		attrs    map[string]string
		key      string
		accepted bool
	}{
		{"wildcard with only landscape", "key: '*'\n    landscape: dev\n", map[string]string{"provider": "aws", "landscape": "dev"}, "waf", false},
		{"wildcard with only plane", "key: '*'\n    plane: skr\n", map[string]string{"provider": "aws", "plane": "skr"}, "waf", false},
		{"wildcard with only feature", "key: '*'\n    feature: nfs\n", map[string]string{"provider": "aws", "feature": "nfs"}, "waf", false},
		{"wildcard with landscape and global account", "key: '*'\n    landscape: dev\n    globalAccount: ga-1\n", map[string]string{"provider": "aws", "landscape": "dev", "globalAccount": "ga-1"}, "waf", true},
		{"named key with only landscape", "key: waf\n    landscape: dev\n", map[string]string{"provider": "aws", "landscape": "dev"}, "waf", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{fileLoose: "api:\n  - title: t\n    " + tt.rule}
			e, logs := newTestEngine(t, writeConfigDir(t, files))

			assert.Equal(t, tt.accepted, e.value(attrCtx(tt.attrs), tt.key))
			if tt.accepted {
				assert.Empty(t, logs.issuesWithSeverity("error"))
			} else {
				assert.Len(t, logs.issuesWithSeverity("error"), 1)
			}
		})
	}
}

func TestEngineCorruptedEmbeddedEnableConfigEnablesNothing(t *testing.T) {
	logs := &testLogs{}
	e := newEngine(engineInput{
		Logger:          logs.logger(),
		ToggleKeys:      []string{"nfs"},
		EmbeddedEnabled: []byte("{{not yaml"),
		SkipPkgPath:     unusedSkipPkgPath,
	})

	assert.False(t, e.value(providerCtx("aws"), "nfs"))
	errs := logs.issuesWithSeverity("error")
	require.Len(t, errs, 1)
	assert.Equal(t, "embedded "+fileEnabled, errs[0]["file"])
	assert.Equal(t, effectNothingEnabled, errs[0]["effect"])
	summary := logs.withEvent(eventSummary)
	require.Len(t, summary, 1)
	assert.Equal(t, 1, summary[0]["errors"])
}

func TestEngineCorruptedEmbeddedEnableConfigIsReportedWhenExternalFileIsUsed(t *testing.T) {
	logs := &testLogs{}
	e := newEngine(engineInput{
		Logger:          logs.logger(),
		ToggleKeys:      []string{"nfs"},
		EmbeddedEnabled: []byte("{{not yaml"),
		Dir:             writeConfigDir(t, map[string]string{fileEnabled: "nfs: [aws]\n"}),
		SkipPkgPath:     unusedSkipPkgPath,
	})

	assert.True(t, e.value(providerCtx("aws"), "nfs"))
	errs := logs.issuesWithSeverity("error")
	require.Len(t, errs, 1)
	assert.Equal(t, "embedded "+fileEnabled, errs[0]["file"])
	assert.Equal(t, effectDriftSkipped, errs[0]["effect"])
	assert.Empty(t, logs.withEvent(eventDrift))
}
