package feature

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	edgeconfig "github.com/kyma-project/cloud-manager/pkg/feature/edge"
)

const (
	reportFixturesDir = "testdata/report"
	allStatesFixture  = "all-states"
	expectedReport    = "expected.json"
)

func fixtureBase() engineInput {
	return engineInput{
		Logger:          logr.Discard(),
		ToggleKeys:      []string{"nfs", "redis", "waf"},
		GateKeys:        []string{"exposeData"},
		EmbeddedEnabled: []byte(testEmbeddedEnabled),
		SkipPkgPath:     unusedSkipPkgPath,
		Info: map[string]featureInfo{
			"nfs":        {title: "NFS volumes", description: "NFS volumes and mounts"},
			"redis":      {title: "Redis instances", description: "Redis instances"},
			"waf":        {title: "AWS WAF policies", description: "AWS WAF policies"},
			"exposeData": {title: "Exposed data", description: "Reading the exposed data"},
		},
	}
}

// fixtureBaseNoGA is fixtureBase without an embedded GA config.
func fixtureBaseNoGA() engineInput {
	base := fixtureBase()
	base.EmbeddedEnabled = nil
	return base
}

func featureOf(t *testing.T, report MatrixReport, key string) ReportFeature {
	t.Helper()
	for _, feature := range report.Features {
		if feature.Key == key {
			return feature
		}
	}
	require.Failf(t, "feature not in the report", key)
	return ReportFeature{}
}

func fixtureReport(t *testing.T, in ReportInput) MatrixReport {
	t.Helper()
	report, err := buildMatrixReport(in, fixtureBase())
	require.NoError(t, err)
	return report
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return string(data)
}

func parseFiles(t *testing.T, contents map[string]string) map[string]*yaml.Node {
	t.Helper()
	files := map[string]*yaml.Node{}
	for name, content := range contents {
		var doc yaml.Node
		require.NoError(t, yaml.Unmarshal([]byte(content), &doc))
		files[name] = &doc
	}
	return files
}

func TestMatrixReportStatesMatchExpectedFixture(t *testing.T) {
	expected, err := os.ReadFile(filepath.Join(reportFixturesDir, allStatesFixture, expectedReport))
	require.NoError(t, err)

	report := fixtureReport(t, ReportInput{
		Dir:         filepath.Join(reportFixturesDir, allStatesFixture),
		EdgeEnabled: []byte("nfs: [aws, azure, gcp]\n"),
	})

	assert.JSONEq(t, string(expected), toJSON(t, report))
}

func TestMatrixReportFilesInputEqualsDirInput(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
	}{
		{name: "all files loaded", files: map[string]string{
			fileEnabled:  "nfs: [aws, gcp]\nexposeData: [aws]\n",
			fileStrict:   strictWafAwsFile,
			fileLoose:    looseHeader + "    key: redis\n    globalAccount: ga-1\n",
			fileDisabled: "disabledFeatures: [exposeData]\n",
		}},
		{name: "blank enable file", files: map[string]string{fileEnabled: "  \n"}},
		{name: "enable file with an unknown provider", files: map[string]string{fileEnabled: "redis: [azur]\n"}},
		{name: "enable file of the wrong shape", files: map[string]string{fileEnabled: "- nfs\n"}},
		{name: "no files", files: map[string]string{}},
		{name: "misspelled and legacy file names", files: map[string]string{
			fileEnabled:            "nfs: [aws]\n",
			"features_enable.yaml": "nfs: [gcp]\n",
			fileLegacy:             "featureFlags: {}\n",
		}},
		{name: "strict rule with comments parses the same from dir and files", files: map[string]string{
			fileStrict: `nfs:
  # requested-by: a@example.com | reason: https://x/1
  - title: First
    provider: openstack
    shoots:
      - s-1 # env-0
      # left out, not on KCP: s-9
      - s-2
`,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fromDir := fixtureReport(t, ReportInput{Dir: writeConfigDir(t, tt.files)})

			fromFiles := fixtureReport(t, ReportInput{Files: parseFiles(t, tt.files)})

			assert.JSONEq(t, toJSON(t, fromDir), toJSON(t, fromFiles))
		})
	}
}

func TestMatrixReportEnabledFileTheEngineDiscardsIsIgnored(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "every entry is invalid", content: "redis: [azur]\n"},
		{name: "no entries", content: "{}\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{fileEnabled: tt.content}
			for name, in := range map[string]ReportInput{
				"dir":   {Dir: writeConfigDir(t, files)},
				"files": {Files: parseFiles(t, files)},
			} {
				report := fixtureReport(t, in)

				assert.Equal(t, "ignored", report.Files[fileEnabled], name)
				assert.NotEmpty(t, report.Issues, name)
			}
		})
	}
}

func TestMatrixReportFileStates(t *testing.T) {
	report := fixtureReport(t, ReportInput{Files: parseFiles(t, map[string]string{
		fileEnabled: "- nfs\n",
		fileStrict:  "   \n",
		fileLoose:   looseHeader + "    key: redis\n    globalAccount: ga-1\n",
	})})

	assert.Equal(t, map[string]string{
		fileEnabled:  "ignored",
		fileStrict:   "blank",
		fileLoose:    "loaded",
		fileDisabled: "absent",
	}, report.Files)
	require.Len(t, report.Issues, 1)
	assert.Equal(t, fileEnabled, report.Issues[0].File)
	assert.Equal(t, "error", report.Issues[0].Severity)
	assert.NotEmpty(t, report.Issues[0].Reason)
	assert.NotEmpty(t, report.Issues[0].Effect)
}

func TestMatrixReportIssueHintIsKeptWhenSetAndOmittedWhenEmpty(t *testing.T) {
	report := fixtureReport(t, ReportInput{Files: parseFiles(t, map[string]string{fileEnabled: "nfsx: [aws]\n"})})

	require.Len(t, report.Issues, 2)
	withHint := issueAt(t, report, fileEnabled, "nfsx")
	withoutHint := issueAt(t, report, fileEnabled, "(root)")
	assert.Equal(t, "did you mean nfs", withHint.Hint)
	assert.Empty(t, withoutHint.Hint)
	assert.JSONEq(t, `{"severity":"error","file":"features_enabled.yaml","path":"nfsx","reason":"unknown key","effect":"key nfsx not enabled","hint":"did you mean nfs"}`, toJSON(t, withHint))
	assert.NotContains(t, toJSON(t, withoutHint), `"hint"`)
}

func TestMatrixReportIssueSeverityIsErrorOrWarning(t *testing.T) {
	files := map[string]string{
		fileEnabled:  "nfs: [aws]\n",
		fileLegacy:   "featureFlags: {}\n",
		fileStrict:   "waf:\n  - provider: aws\n    shoots: [s-0001]\n",
		fileDisabled: "disabledFeatures: [nfx]\n",
	}

	report := fixtureReport(t, ReportInput{Dir: writeConfigDir(t, files)})

	type location struct{ file, path string }
	severities := map[location]string{}
	for _, issue := range report.Issues {
		severities[location{issue.File, issue.Path}] = issue.Severity
	}
	assert.Equal(t, map[location]string{
		{fileLegacy, "(root)"}:                "warning",
		{fileStrict, "waf[0]"}:                "warning",
		{fileDisabled, "disabledFeatures[0]"}: "error",
	}, severities)
}

func TestMatrixReportMissingDirIsOneIssueWithoutThePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")

	report, err := BuildMatrixReport(ReportInput{Dir: dir})

	require.NoError(t, err)
	require.Len(t, report.Issues, 1)
	assert.Equal(t, "error", report.Issues[0].Severity)
	assert.Equal(t, "config dir", report.Issues[0].File)
	for _, name := range configFiles {
		assert.Equal(t, "absent", report.Files[name], name)
	}
	marshalled := toJSON(t, report)
	assert.NotContains(t, marshalled, dir)
	assert.NotContains(t, marshalled, filepath.Dir(dir))
}

func TestMatrixReportUnreadableFileIssueDoesNotNameTheDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any file")
	}
	dir := writeConfigDir(t, map[string]string{fileStrict: "nfs: []\n"})
	require.NoError(t, os.Chmod(filepath.Join(dir, fileStrict), 0))

	report, err := BuildMatrixReport(ReportInput{Dir: dir})

	require.NoError(t, err)
	require.Len(t, report.Issues, 1)
	assert.Equal(t, fileStrict, report.Issues[0].File)
	assert.Contains(t, report.Issues[0].Reason, "permission denied")
	assert.NotContains(t, toJSON(t, report), dir)
}

func TestMatrixReportWithoutIssuesEmitsAnEmptyList(t *testing.T) {
	assert.Contains(t, toJSON(t, fixtureReport(t, ReportInput{})), `"issues":[]`)
}

func TestMatrixReportRejectsDirAndFilesTogether(t *testing.T) {
	_, err := BuildMatrixReport(ReportInput{Dir: t.TempDir(), Files: map[string]*yaml.Node{}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "Dir")
	assert.Contains(t, err.Error(), "Files")
}

func TestMatrixReportEmptyDirFallsBackToEmbeddedDefaults(t *testing.T) {
	embedded, err := BuildMatrixReport(ReportInput{})
	require.NoError(t, err)

	empty, err := BuildMatrixReport(ReportInput{Dir: t.TempDir()})
	require.NoError(t, err)

	assert.Equal(t, embedded.Features, empty.Features)
	for _, name := range configFiles {
		assert.Equal(t, "absent", empty.Files[name], name)
	}
	assert.Empty(t, empty.Issues)
	assert.NotEmpty(t, empty.Features)
}

func TestMatrixReportAgreesWithEngineLog(t *testing.T) {
	for _, d := range []struct{ name, dir string }{{"embedded", ""}, {"edge", edgeConfigDir}} {
		t.Run(d.name, func(t *testing.T) {
			logs := &testLogs{}
			newEngineFromDir(logs.logger(), d.dir)
			in := ReportInput{Dir: d.dir}
			if d.dir != "" {
				edge, err := os.ReadFile(filepath.Join(d.dir, fileEnabled))
				require.NoError(t, err)
				in.EdgeEnabled = edge
			}

			report, err := BuildMatrixReport(in)

			require.NoError(t, err)
			require.NotEmpty(t, report.Features)
			require.Len(t, logs.withEvent(eventMatrix), len(report.Features))
			for _, feature := range report.Features {
				logged := matrixCells(t, logs, feature.Key)
				for _, provider := range report.Providers {
					if state, applicable := feature.Cells[provider]; applicable {
						assert.Equal(t, logged[provider], state, feature.Key+"/"+provider)
					} else {
						assert.Equal(t, string(cellOff), logged[provider], feature.Key+"/"+provider)
					}
				}
			}
		})
	}
}

func TestMatrixReportFeatureMetadata(t *testing.T) {
	base := fixtureBase()
	base.EmbeddedEnabled = []byte("nfs: [aws]\n")
	in := ReportInput{
		Files:       parseFiles(t, map[string]string{fileEnabled: "nfs: [openstack]\nexposeData: [gcp]\n"}),
		EdgeEnabled: []byte("nfs: [aws, gcp]\n"),
	}

	report, err := buildMatrixReport(in, base)

	require.NoError(t, err)
	nfs := featureOf(t, report, "nfs")
	assert.Equal(t, []string{"aws", "gcp", "openstack"}, nfs.Providers)
	assert.Equal(t, map[string]string{"aws": "off", "gcp": "off", "openstack": "on"}, nfs.Cells)
	assert.Equal(t, []string{"aws"}, nfs.GAProviders)
	assert.Equal(t, "crd", nfs.Kind)
	assert.Equal(t, "NFS volumes", nfs.Title)
	assert.Equal(t, "NFS volumes and mounts", nfs.Description)
	gate := featureOf(t, report, "exposeData")
	assert.Equal(t, "gate", gate.Kind)
	assert.Equal(t, []string{"gcp"}, gate.Providers)
}

func TestMatrixReportFeatureWithoutProvidersEmitsEmptyCollections(t *testing.T) {
	report := fixtureReport(t, ReportInput{Files: parseFiles(t, map[string]string{fileEnabled: "nfs: [aws]\n"})})

	redis := toJSON(t, featureOf(t, report, "redis"))

	assert.Contains(t, redis, `"providers":[]`)
	assert.Contains(t, redis, `"gaProviders":[]`)
	assert.Contains(t, redis, `"cells":{}`)
	assert.NotContains(t, redis, `"rules"`)
}

func TestMatrixReportEdgeListsOnlyKnownProvidersOfKnownKeys(t *testing.T) {
	report := fixtureReport(t, ReportInput{
		Files:       parseFiles(t, map[string]string{fileEnabled: "waf: [aws]\n"}),
		EdgeEnabled: []byte("nfs: [gcp, azur]\nunknownKey: [aws]\n"),
	})

	assert.Equal(t, []string{"gcp"}, featureOf(t, report, "nfs").Providers)
	assert.Len(t, report.Features, 4)
}

func TestMatrixReportRejectsEdgeThatIsNotAnEnableConfig(t *testing.T) {
	_, err := buildMatrixReport(ReportInput{EdgeEnabled: []byte("- nfs\n")}, fixtureBase())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "EdgeEnabled")
}

func TestMatrixReportConditionalCellKeepsItsProvider(t *testing.T) {
	report := fixtureReport(t, ReportInput{Files: parseFiles(t, map[string]string{fileStrict: strictWafAwsFile})})

	waf := featureOf(t, report, "waf")

	assert.Equal(t, []string{"aws"}, waf.Providers)
	assert.Equal(t, map[string]string{"aws": "conditional"}, waf.Cells)
}

func TestMatrixReportOfCommittedRegistryDescribesEveryFeature(t *testing.T) {
	report, err := BuildMatrixReport(ReportInput{})

	require.NoError(t, err)
	require.Len(t, report.Features, len(registry)+len(behaviorGates))
	for _, feature := range report.Features {
		assert.NotEmpty(t, feature.Title, feature.Key)
		assert.NotEmpty(t, feature.Description, feature.Key)
		_, isToggle := registry[feature.Key]
		wantKind := "gate"
		if isToggle {
			wantKind = "crd"
		}
		assert.Equal(t, wantKind, feature.Kind, feature.Key)
	}
}

func reportOfFiles(t *testing.T, files map[string]string) MatrixReport {
	t.Helper()
	base := fixtureBaseNoGA()
	report, err := buildMatrixReport(ReportInput{Files: parseFiles(t, files)}, base)
	require.NoError(t, err)
	return report
}

func titles(rules []ReportRule) []string {
	out := make([]string, 0, len(rules))
	for _, rule := range rules {
		out = append(out, rule.Title)
	}
	return out
}

func TestMatrixReportRulesAreScopedToTheirCell(t *testing.T) {
	base := fixtureBaseNoGA()
	base.ToggleKeys = append(base.ToggleKeys, "rediscluster")
	base.Info["rediscluster"] = featureInfo{title: "Redis clusters", description: "Redis clusters"}
	report, err := buildMatrixReport(ReportInput{Files: parseFiles(t, map[string]string{
		fileStrict: `
nfs:
  - title: Enable NFS for BDC
    provider: openstack
    shoots: [s-0001, s-0002]
  - title: Enable NFS on aws
    provider: aws
    shoots: [s-0003]
  - provider: gcp
    shoots: [s-0004]
`,
		fileLoose: looseHeader + "    key: rediscluster\n    globalAccount: ga-0001\n",
	})}, base)
	require.NoError(t, err)

	nfs := featureOf(t, report, "nfs")
	redis := featureOf(t, report, "rediscluster")

	assert.Equal(t, []ReportRule{{
		Type:     ruleTypeStrict,
		Title:    "Enable NFS for BDC",
		Provider: "openstack",
		Shoots:   []string{"s-0001", "s-0002"},
	}}, nfs.Rules["openstack"])
	assert.Equal(t, []string{"Enable NFS on aws"}, titles(nfs.Rules["aws"]))
	assert.Equal(t, []string{"nfs[2]"}, titles(nfs.Rules["gcp"]))
	assert.Equal(t, []string{"aws", "azure", "gcp", "openstack", "alicloud"}, redis.Providers)
	for _, provider := range redis.Providers {
		assert.Equal(t, []ReportRule{{
			Type:       ruleTypeLoose,
			Title:      "t",
			Key:        "rediscluster",
			Attributes: map[string]string{"globalAccount": "ga-0001"},
		}}, redis.Rules[provider], provider)
	}
}

func TestMatrixReportStrictRuleWithoutShootsIsNotListed(t *testing.T) {
	report := reportOfFiles(t, map[string]string{fileStrict: `
nfs:
  - title: no shoots
    provider: aws
    shoots: []
  - title: with shoots
    provider: aws
    shoots: [s-0001]
`})

	nfs := featureOf(t, report, "nfs")

	assert.Equal(t, []string{"with shoots"}, titles(nfs.Rules["aws"]))
	assert.Equal(t, effectRuleSkipped, issueAt(t, report, fileStrict, "nfs[0] (no shoots)").Effect)
}

func TestMatrixReportUntitledLooseRuleIsTitledByItsPath(t *testing.T) {
	report := reportOfFiles(t, map[string]string{fileLoose: "api:\n  - key: redis\n    globalAccount: ga-0001\n"})

	redis := featureOf(t, report, "redis")

	assert.Equal(t, []string{"api[0]"}, titles(redis.Rules["aws"]))
}

func TestMatrixReportLooseRuleWithProviderAppearsOnlyUnderIt(t *testing.T) {
	base := fixtureBaseNoGA()
	report, err := buildMatrixReport(ReportInput{
		Files:       parseFiles(t, map[string]string{fileLoose: looseHeader + "    key: nfs\n    provider: aws\n"}),
		EdgeEnabled: []byte("nfs: [aws, azure, gcp, openstack, alicloud]\n"),
	}, base)
	require.NoError(t, err)

	nfs := featureOf(t, report, "nfs")

	assert.Equal(t, "conditional", nfs.Cells["aws"])
	assert.Equal(t, "off", nfs.Cells["gcp"])
	assert.Equal(t, []string{"aws"}, slices.Collect(maps.Keys(nfs.Rules)))
	assert.Equal(t, []string{"t"}, titles(nfs.Rules["aws"]))
}

func TestMatrixReportLooseRuleOfAnotherKeyIsNotListed(t *testing.T) {
	report := reportOfFiles(t, map[string]string{
		fileStrict: "nfs:\n  - title: Enable NFS\n    provider: openstack\n    shoots: [s-0001]\n",
		fileLoose:  looseHeader + "    key: redis\n    globalAccount: ga-0001\n",
	})

	nfs := featureOf(t, report, "nfs")

	assert.Equal(t, []string{"Enable NFS"}, titles(nfs.Rules["openstack"]))
	assert.Equal(t, []string{"openstack"}, nfs.Providers)
}

func TestMatrixReportUnparsableEnabledFileIsIgnoredWithItsIssue(t *testing.T) {
	report := fixtureReport(t, ReportInput{Dir: writeConfigDir(t, map[string]string{fileEnabled: "{{not yaml"})})

	assert.Equal(t, "ignored", report.Files[fileEnabled])
	require.Len(t, report.Issues, 1)
	assert.Equal(t, fileEnabled, report.Issues[0].File)
	assert.Equal(t, "error", report.Issues[0].Severity)
	assert.NotEmpty(t, report.Issues[0].Reason)
}

func TestMatrixReportListsRulesOfConditionalCellsOnly(t *testing.T) {
	base := fixtureBase()
	report, err := buildMatrixReport(ReportInput{Files: parseFiles(t, map[string]string{
		fileStrict:  strictWafAwsFile,
		fileEnabled: "waf: [aws]\n",
	})}, base)
	require.NoError(t, err)

	waf := featureOf(t, report, "waf")

	assert.Equal(t, map[string]string{"aws": "on"}, waf.Cells)
	assert.Empty(t, waf.Rules)
	assert.NotContains(t, toJSON(t, waf), `"rules"`)
}

func TestMatrixReportAccountWideRuleAppliesToRegistryTogglesOnly(t *testing.T) {
	base := fixtureBaseNoGA()
	base.ToggleKeys = append(base.ToggleKeys, "nfs41Gcp")
	base.Info["nfs41Gcp"] = featureInfo{title: "NFS 4.1 on GCP", description: "NFS 4.1 on GCP"}
	report, err := buildMatrixReport(ReportInput{Files: parseFiles(t, map[string]string{
		fileEnabled: "exposeData: [aws]\n",
		fileLoose: `api:
  - title: Enable all
    key: '*'
    globalAccount: ga-0001
  - title: Enable nfs41Gcp
    key: nfs41Gcp
    globalAccount: ga-0001
`,
	})}, base)
	require.NoError(t, err)

	for _, key := range []string{"nfs", "redis", "waf", "nfs41Gcp"} {
		feature := featureOf(t, report, key)
		require.Equal(t, report.Providers, feature.Providers, key)
		for _, provider := range report.Providers {
			assert.Equal(t, string(cellConditional), feature.Cells[provider], key+"/"+provider)
			want := []string{"Enable all"}
			if key == "nfs41Gcp" {
				want = append(want, "Enable nfs41Gcp")
			}
			assert.Equal(t, want, titles(feature.Rules[provider]), key+"/"+provider)
			assert.Equal(t, wildcardKey, feature.Rules[provider][0].Key, key+"/"+provider)
		}
	}
	gate := featureOf(t, report, "exposeData")
	assert.Equal(t, map[string]string{"aws": "on"}, gate.Cells)
	assert.Empty(t, gate.Rules)
}

func TestMatrixReportAccountWideRuleDoesNotTurnGateOnConditional(t *testing.T) {
	report := reportOfFiles(t, map[string]string{
		fileEnabled: "nfs: [aws]\n",
		fileLoose:   looseHeader + "    key: '*'\n    globalAccount: ga-0001\n",
	})

	gate := featureOf(t, report, "exposeData")

	assert.Empty(t, gate.Providers)
	assert.Empty(t, gate.Rules)
}

func issueAt(t *testing.T, report MatrixReport, file, path string) ReportIssue {
	t.Helper()
	for _, issue := range report.Issues {
		if issue.File == file && issue.Path == path {
			return issue
		}
	}
	require.Failf(t, "issue not in the report", "%s %s", file, path)
	return ReportIssue{}
}

func TestMatrixReportIssuesCarryTheirHint(t *testing.T) {
	report := reportOfFiles(t, map[string]string{
		fileDisabled: "disabledFeatures:\n  - Nfs\n",
		fileEnabled:  "redis: [aws, azur]\n",
		fileStrict:   "waf:\n  - provider: aws\n    shoots: [s-0001]\n",
	})

	assert.Len(t, report.Issues, 3)
	assert.Equal(t, ReportIssue{
		Severity: "error",
		File:     fileDisabled,
		Path:     "disabledFeatures[0]",
		Reason:   "unknown key",
		Effect:   "key Nfs NOT disabled, stays on if enabled",
		Hint:     "did you mean nfs",
	}, issueAt(t, report, fileDisabled, "disabledFeatures[0]"))
	assert.Equal(t, ReportIssue{
		Severity: "error",
		File:     fileEnabled,
		Path:     "redis[1]",
		Reason:   "unknown provider azur",
		Effect:   "provider azur skipped",
		Hint:     "did you mean azure",
	}, issueAt(t, report, fileEnabled, "redis[1]"))
	assert.Equal(t, ReportIssue{
		Severity: "warning",
		File:     fileStrict,
		Path:     "waf[0]",
		Reason:   "rule has no title",
		Effect:   "rule applies",
		Hint:     "add a title so the rule can be identified in logs",
	}, issueAt(t, report, fileStrict, "waf[0]"))
}

func layoutBase(toggles ...string) engineInput {
	base := fixtureBaseNoGA()
	base.GateKeys = nil
	base.ToggleKeys = toggles
	base.Info = map[string]featureInfo{
		"nfs":          {title: "NFS volumes", description: "NFS volumes"},
		"nfsBackup":    {title: "NFS backups", description: "NFS backups"},
		"rediscluster": {title: "Redis clusters", description: "Redis clusters"},
	}
	return base
}

func TestMatrixReportOfLandscapeLayoutsMatchesExpectedFixture(t *testing.T) {
	layouts := map[string][]string{
		"stage-layout": {"nfs", "rediscluster"},
		"prod-layout":  {"nfs", "nfsBackup"},
	}
	for layout, toggles := range layouts {
		t.Run(layout, func(t *testing.T) {
			dir := filepath.Join(reportFixturesDir, layout)
			expected, err := os.ReadFile(filepath.Join(dir, expectedReport))
			require.NoError(t, err)

			report, err := buildMatrixReport(ReportInput{Dir: dir}, layoutBase(toggles...))

			require.NoError(t, err)
			assert.Empty(t, report.Issues)
			assert.JSONEq(t, string(expected), toJSON(t, report))
		})
	}
}

func TestMatrixReportConditionalCellsListTheirRules(t *testing.T) {
	build := func(in ReportInput, base engineInput) MatrixReport {
		report, err := buildMatrixReport(in, base)
		require.NoError(t, err)
		return report
	}
	reports := map[string]MatrixReport{
		"all-states": build(ReportInput{
			Dir:         filepath.Join(reportFixturesDir, allStatesFixture),
			EdgeEnabled: []byte("nfs: [aws, azure, gcp]\n"),
		}, fixtureBase()),
		"stage-layout": build(ReportInput{Dir: filepath.Join(reportFixturesDir, "stage-layout")}, layoutBase("nfs", "rediscluster")),
		"prod-layout":  build(ReportInput{Dir: filepath.Join(reportFixturesDir, "prod-layout")}, layoutBase("nfs", "nfsBackup")),
		"embedded":     build(ReportInput{EdgeEnabled: edgeconfig.FeaturesEnabled()}, defaultEngineInput()),
		"edge":         build(ReportInput{Dir: edgeConfigDir, EdgeEnabled: edgeconfig.FeaturesEnabled()}, defaultEngineInput()),
	}

	var conditionals int
	for name, report := range reports {
		for _, feature := range report.Features {
			for provider, state := range feature.Cells {
				if state != string(cellConditional) {
					continue
				}
				conditionals++
				assert.NotEmpty(t, feature.Rules[provider], "%s: %s on %s", name, feature.Key, provider)
			}
		}
	}
	assert.NotZero(t, conditionals, "no fixture has a conditional cell, the invariant is vacuous")
}

func TestBuildMatrixReportLeavesTheCurrentEngineUnchanged(t *testing.T) {
	before := currentEngine.Load()

	_, err := BuildMatrixReport(ReportInput{Dir: filepath.Join(reportFixturesDir, allStatesFixture)})
	require.NoError(t, err)
	_, err = BuildMatrixReport(ReportInput{Files: parseFiles(t, map[string]string{fileEnabled: "nfs: [aws]\n"})})
	require.NoError(t, err)

	assert.Same(t, before, currentEngine.Load())
}
