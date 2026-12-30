package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/edge"
)

var update = flag.Bool("update", false, "rewrite testdata/golden.json")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func execute(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func reportOf(t *testing.T, stdout string) feature.MatrixReport {
	t.Helper()
	var report feature.MatrixReport
	require.NoError(t, json.Unmarshal([]byte(stdout), &report))
	return report
}

func TestHelp(t *testing.T) {
	for name, tt := range map[string]struct {
		args      []string
		listsFlag bool
	}{
		"matrix -h":     {[]string{"matrix", "-h"}, true},
		"matrix --help": {[]string{"matrix", "--help"}, true},
		"-h":            {[]string{"-h"}, false},
		"help":          {[]string{"help"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := execute(t, tt.args...)
			assert.Equal(t, exitOK, code)
			assert.Contains(t, stdout, "usage: featurectl")
			assert.Empty(t, stderr)
			assert.Equal(t, tt.listsFlag, strings.Contains(stdout, "config-dir"), stdout)
			assert.Equal(t, tt.listsFlag, strings.Contains(stdout, "values-file"), stdout)
		})
	}
}

func TestStdoutWriteFailure(t *testing.T) {
	var errOut bytes.Buffer

	code := run([]string{"matrix", "--config-dir", t.TempDir()}, failingWriter{}, &errOut)

	assert.Equal(t, exitError, code)
	assert.Contains(t, errOut.String(), "disk full")
}

func TestInvocationErrors(t *testing.T) {
	for name, tt := range map[string]struct {
		args       []string
		wantStderr string
	}{
		"no subcommand":      {nil, "usage: featurectl <command>"},
		"unknown subcommand": {[]string{"matrx"}, `featurectl: unknown command "matrx"`},
		"no input flag":      {[]string{"matrix"}, "exactly one of --config-dir and --values-file is required"},
		"unknown flag":       {[]string{"matrix", "--nope"}, "flag provided but not defined: -nope"},
		"positional":         {[]string{"matrix", "--config-dir", t.TempDir(), "extra"}, `unexpected argument "extra"`},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := execute(t, tt.args...)
			assert.Equal(t, exitUsage, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tt.wantStderr)
			assert.Contains(t, stderr, "usage: featurectl")
		})
	}
}

func TestUnusableConfigDir(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file.yaml")
	require.NoError(t, os.WriteFile(file, []byte("nfs: [aws]\n"), 0o600))
	locked := filepath.Join(base, "locked")
	require.NoError(t, os.Mkdir(locked, 0o700))
	require.NoError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	canEnforceDirPermissions := os.Geteuid() != 0 && runtime.GOOS != "windows"

	for name, path := range map[string]string{
		"missing path":    filepath.Join(base, "missing"),
		"regular file":    file,
		"unreadable dir":  locked,
		"missing nesting": filepath.Join(file, "child"),
	} {
		t.Run(name, func(t *testing.T) {
			if path == locked && !canEnforceDirPermissions {
				t.Skip("directory permissions are not enforced for this user")
			}
			code, stdout, stderr := execute(t, "matrix", "--config-dir", path)
			assert.Equal(t, exitError, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, path)
		})
	}
}

func TestMalformedFileInConfigDir(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "features_conditional.yaml"), []byte("nfs: [unterminated\n"), 0o600))

	code, stdout, stderr := execute(t, "matrix", "--config-dir", dir)

	assert.Equal(t, exitOK, code, stderr)
	report := reportOf(t, stdout)
	assert.Equal(t, "ignored", report.Files["features_conditional.yaml"])
	var hasErrorIssueForFile bool
	for _, issue := range report.Issues {
		if issue.File == "features_conditional.yaml" && issue.Severity == "error" {
			hasErrorIssueForFile = true
		}
	}
	assert.True(t, hasErrorIssueForFile, "no error issue names the file: %+v", report.Issues)
}

func TestEdgeProvidersComeFromEmbeddedEdgeConfig(t *testing.T) {
	var embedded map[string][]string
	require.NoError(t, yaml.Unmarshal(edge.FeaturesEnabled(), &embedded))
	require.NotEmpty(t, embedded)

	code, stdout, stderr := execute(t, "matrix", "--config-dir", t.TempDir())

	require.Equal(t, exitOK, code, stderr)
	report := reportOf(t, stdout)
	require.NotEmpty(t, report.Features)
	for _, f := range report.Features {
		assert.ElementsMatch(t, embedded[f.Key], f.Providers, f.Key)
	}
}

// golden.json is a reviewed snapshot of the live registry and the GA config.
// Regenerate it with `go test ./cmd/featurectl -update`; edits to the registry or the GA config change it.
func TestGolden(t *testing.T) {
	code, stdout, stderr := execute(t, "matrix", "--config-dir", filepath.Join("testdata", "config"))

	require.Equal(t, exitOK, code, stderr)
	golden := filepath.Join("testdata", "golden.json")
	if *update {
		require.NoError(t, os.WriteFile(golden, []byte(stdout), 0o600))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), stdout)
	assert.Equal(t, 1, reportOf(t, stdout).SchemaVersion)
}

func writeValuesFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "values.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestValuesFileEqualsConfigDir(t *testing.T) {
	codeV, outV, errV := execute(t, "matrix", "--values-file", filepath.Join("testdata", "values.yaml"))
	codeD, outD, errD := execute(t, "matrix", "--config-dir", filepath.Join("testdata", "values-dir"))

	require.Equal(t, exitOK, codeV, errV)
	require.Equal(t, exitOK, codeD, errD)
	assert.JSONEq(t, outD, outV)
	report := reportOf(t, outV)
	assert.Equal(t, 1, report.SchemaVersion)
	assert.Equal(t, "ignored", report.Files["features_enabled.yaml"])
	assert.Equal(t, "loaded", report.Files["features_conditional.yaml"])
	assert.Contains(t, report.Issues, feature.ReportIssue{
		Severity: "error",
		File:     "features_enabled.yaml",
		Path:     "nfs[0]",
		Reason:   "unknown provider azur",
		Effect:   "provider azur skipped",
		Hint:     "did you mean azure",
	})
}

func TestValuesFileIgnoresOldFeatureFlagBlock(t *testing.T) {
	codeWithout, without, errWithout := execute(t, "matrix", "--values-file", filepath.Join("testdata", "values.yaml"))
	code, with, stderr := execute(t, "matrix", "--values-file", filepath.Join("testdata", "values-featureflags.yaml"))

	require.Equal(t, exitOK, codeWithout, errWithout)
	require.Equal(t, exitOK, code, stderr)
	assert.Equal(t, without, with)
}

func TestUnusableValuesFile(t *testing.T) {
	base := t.TempDir()
	locked := filepath.Join(base, "locked.yaml")
	require.NoError(t, os.WriteFile(locked, []byte("manager: {}\n"), 0o600))
	require.NoError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o600) })
	_, err := os.ReadFile(locked)
	canEnforceFilePermissions := err != nil

	for name, path := range map[string]string{
		"missing file":          filepath.Join(base, "missing.yaml"),
		"directory":             base,
		"invalid yaml":          writeValuesFile(t, "manager: [unterminated\n"),
		"configFiles is a list": writeValuesFile(t, "manager:\n  configFiles:\n    - features_enabled\n"),
		"manager is a scalar":   writeValuesFile(t, "manager: 1\n"),
		"unreadable file":       locked,
	} {
		t.Run(name, func(t *testing.T) {
			if path == locked && !canEnforceFilePermissions {
				t.Skip("file permissions are not enforced for this user")
			}
			code, stdout, stderr := execute(t, "matrix", "--values-file", path)
			assert.Equal(t, exitError, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, path)
		})
	}
}

func TestBothInputFlagsAreAUsageError(t *testing.T) {
	code, stdout, stderr := execute(t, "matrix", "--values-file", filepath.Join("testdata", "values.yaml"), "--config-dir", t.TempDir())

	assert.Equal(t, exitUsage, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "exactly one of --config-dir and --values-file is required")
	assert.Contains(t, stderr, "usage: featurectl")
}

func TestEmptyFeaturesEnabledInValuesIsBlank(t *testing.T) {
	path := writeValuesFile(t, "manager:\n  configFiles:\n    features_enabled:\n")

	code, stdout, stderr := execute(t, "matrix", "--values-file", path)

	require.Equal(t, exitOK, code, stderr)
	assert.Equal(t, "blank", reportOf(t, stdout).Files["features_enabled.yaml"])
}

// An empty config dir falls back to the embedded config, which is what a values file without feature files reports.
func TestValuesFileWithoutFeatureFilesMatchesEmptyConfigDir(t *testing.T) {
	codeWant, want, errWant := execute(t, "matrix", "--config-dir", t.TempDir())
	require.Equal(t, exitOK, codeWant, errWant)

	for name, content := range map[string]string{
		"configFiles without features keys": "manager:\n  configFiles:\n    cloudmanager:\n      restConfig:\n        qps: 100\n",
		"no manager key":                    "argosap:\n  version: 0.0.0\n",
		"empty manager":                     "manager:\n",
		"empty configFiles":                 "manager:\n  configFiles:\n",
		"empty document":                    "",
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := execute(t, "matrix", "--values-file", writeValuesFile(t, content))

			require.Equal(t, exitOK, code, stderr)
			assert.Equal(t, want, stdout)
			report := reportOf(t, stdout)
			require.NotEmpty(t, report.Files)
			for _, state := range report.Files {
				assert.Equal(t, "absent", state)
			}
		})
	}
}

func TestValuesFileNearMissKeysMatchConfigDir(t *testing.T) {
	for _, name := range []string{"feature_enabled", "features_enable"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, name+".yaml"), []byte("nfs: [aws]\n"), 0o600))
			values := writeValuesFile(t, "manager:\n  configFiles:\n    "+name+":\n      nfs: [aws]\n")

			codeV, outV, errV := execute(t, "matrix", "--values-file", values)
			codeD, outD, errD := execute(t, "matrix", "--config-dir", dir)

			require.Equal(t, exitOK, codeV, errV)
			require.Equal(t, exitOK, codeD, errD)
			issues := reportOf(t, outV).Issues
			require.Len(t, issues, 1)
			assert.Equal(t, name+".yaml", issues[0].File)
			assert.Equal(t, "warning", issues[0].Severity)
			assert.NotEmpty(t, issues[0].Hint)
			assert.Equal(t, reportOf(t, outD).Issues, issues)
		})
	}
}

// The chart renders each configFiles value with toYaml, so a string value is mounted as a block scalar again.
func TestValuesFileBlockScalarMatchesMountedFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "features_enabled.yaml"), []byte("|\n  nfs: [aws]\n"), 0o600))
	values := writeValuesFile(t, "manager:\n  configFiles:\n    features_enabled: |\n      nfs: [aws]\n")

	codeV, outV, errV := execute(t, "matrix", "--values-file", values)
	codeD, outD, errD := execute(t, "matrix", "--config-dir", dir)

	require.Equal(t, exitOK, codeV, errV)
	require.Equal(t, exitOK, codeD, errD)
	assert.JSONEq(t, outD, outV)
	report := reportOf(t, outV)
	assert.Equal(t, "ignored", report.Files["features_enabled.yaml"])
	require.Len(t, report.Issues, 1)
	assert.Equal(t, "top level is a scalar, expected a mapping", report.Issues[0].Reason)
}

func TestValuesFileUnrelatedKeyGetsNoIssue(t *testing.T) {
	path := writeValuesFile(t, "manager:\n  configFiles:\n    cloudmanager:\n      restConfig:\n        qps: 100\n")

	code, stdout, stderr := execute(t, "matrix", "--values-file", path)

	require.Equal(t, exitOK, code, stderr)
	assert.Empty(t, reportOf(t, stdout).Issues)
}

const plainValues = `manager:
  configFiles:
    features_enabled:
      nfs: [gcp, aws]
    features_conditional:
      nfs:
        # slack 2026-03-07, #team-channel, Jane Doe
        - title: Enable SapNfsVolume for BDC
          provider: openstack
          shoots:
            - s-0001 # sandbox-0
`

func TestValuesFileResolvesAliasesAndMergeKeys(t *testing.T) {
	for name, anchored := range map[string]string{
		"anchor on configFiles": `shared: &files
  features_enabled:
    nfs: [gcp, aws]
  features_conditional:
    nfs:
      # slack 2026-03-07, #team-channel, Jane Doe
      - title: Enable SapNfsVolume for BDC
        provider: openstack
        shoots:
          - s-0001 # sandbox-0
manager:
  configFiles: *files
`,
		"alias on a features value": `shared:
  enabled: &enabled
    nfs: [gcp, aws]
  conditional: &conditional
    nfs:
      # slack 2026-03-07, #team-channel, Jane Doe
      - title: Enable SapNfsVolume for BDC
        provider: openstack
        shoots:
          - s-0001 # sandbox-0
manager:
  configFiles:
    features_enabled: *enabled
    features_conditional: *conditional
`,
		"merge key under manager": `base: &base
  configFiles:
    features_enabled:
      nfs: [gcp, aws]
    features_conditional:
      nfs:
        # slack 2026-03-07, #team-channel, Jane Doe
        - title: Enable SapNfsVolume for BDC
          provider: openstack
          shoots:
            - s-0001 # sandbox-0
manager:
  <<: *base
`,
		"merge key sequence under manager": `other: &other
  replicas: 2
base: &base
  configFiles:
    features_enabled:
      nfs: [gcp, aws]
    features_conditional:
      nfs:
        # slack 2026-03-07, #team-channel, Jane Doe
        - title: Enable SapNfsVolume for BDC
          provider: openstack
          shoots:
            - s-0001 # sandbox-0
manager:
  <<: [*other, *base]
`,
		"explicit key wins over merged": `base: &base
  configFiles:
    features_enabled:
      nfs: [azure]
manager:
  <<: *base
  configFiles:
    features_enabled:
      nfs: [gcp, aws]
    features_conditional:
      nfs:
        # slack 2026-03-07, #team-channel, Jane Doe
        - title: Enable SapNfsVolume for BDC
          provider: openstack
          shoots:
            - s-0001 # sandbox-0
`,
		"merge key under configFiles": `base: &base
  features_enabled:
    nfs: [gcp, aws]
manager:
  configFiles:
    <<: *base
    features_conditional:
      nfs:
        # slack 2026-03-07, #team-channel, Jane Doe
        - title: Enable SapNfsVolume for BDC
          provider: openstack
          shoots:
            - s-0001 # sandbox-0
`,
		"alias inside a features_enabled entry": `providers: &providers [gcp, aws]
manager:
  configFiles:
    features_enabled:
      nfs: *providers
    features_conditional:
      nfs:
        # slack 2026-03-07, #team-channel, Jane Doe
        - title: Enable SapNfsVolume for BDC
          provider: openstack
          shoots:
            - s-0001 # sandbox-0
`,
		"merge key inside a rule": `rule: &rule
  title: Enable SapNfsVolume for BDC
  provider: openstack
manager:
  configFiles:
    features_enabled:
      nfs: [gcp, aws]
    features_conditional:
      nfs:
        # slack 2026-03-07, #team-channel, Jane Doe
        - <<: *rule
          shoots:
            - s-0001 # sandbox-0
`,
	} {
		t.Run(name, func(t *testing.T) {
			codeP, plain, errP := execute(t, "matrix", "--values-file", writeValuesFile(t, plainValues))
			code, got, stderr := execute(t, "matrix", "--values-file", writeValuesFile(t, anchored))

			require.Equal(t, exitOK, codeP, errP)
			require.Equal(t, exitOK, code, stderr)
			assert.Equal(t, plain, got)
			assert.Equal(t, "loaded", reportOf(t, got).Files["features_enabled.yaml"])
		})
	}
}

func TestValuesFileRecursiveAliasIsUnusable(t *testing.T) {
	path := writeValuesFile(t, "manager:\n  configFiles:\n    features_enabled: &loop\n      nfs: *loop\n")

	code, stdout, stderr := execute(t, "matrix", "--values-file", path)

	assert.Equal(t, exitError, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, path)
}

func TestEmptyFlagValueCountsAsNotGiven(t *testing.T) {
	values := filepath.Join("testdata", "values.yaml")
	_, want, _ := execute(t, "matrix", "--values-file", values)

	code, got, stderr := execute(t, "matrix", "--config-dir", "", "--values-file", values)
	assert.Equal(t, exitOK, code, stderr)
	assert.Equal(t, want, got)

	code, stdout, stderr := execute(t, "matrix", "--config-dir", "")
	assert.Equal(t, exitUsage, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "exactly one of --config-dir and --values-file is required")
	assert.Contains(t, stderr, "usage: featurectl")
}
