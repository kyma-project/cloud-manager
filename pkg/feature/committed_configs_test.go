package feature

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	envValidateDir       = "FEATURE_VALIDATE_DIR"
	edgeConfigDir        = "edge"
	committedFixturesDir = "testdata/committed"
)

func reportConfigDir(dir string) (report string, errorCount int) {
	var out strings.Builder
	e := newEngineFromDir(logr.Discard(), dir)
	fmt.Fprintf(&out, "Effective matrix of %s\n", describeDir(dir))
	for _, row := range e.matrixRows() {
		fmt.Fprintf(&out, "  %-24s %s\n", row.key, row.cells)
	}
	for _, issue := range e.issues() {
		fmt.Fprintf(&out, "%s %s\n", issue.Severity, issue)
		if issue.Hint != "" {
			fmt.Fprintf(&out, "    hint: %s\n", issue.Hint)
		}
	}
	errorCount, _ = e.issueCounts()
	return out.String(), errorCount
}

func TestCommittedConfigs(t *testing.T) {
	dirs := []struct{ name, dir string }{
		{"embedded", ""},
		{"edge", edgeConfigDir},
	}
	if dir := os.Getenv(envValidateDir); dir != "" {
		dirs = append(dirs, struct{ name, dir string }{envValidateDir, dir})
	}
	for _, d := range dirs {
		t.Run(d.name, func(t *testing.T) {
			report, errorCount := reportConfigDir(d.dir)
			fmt.Print(report)
			assert.Zero(t, errorCount)
		})
	}
}

func TestReportConfigDir(t *testing.T) {
	fixture := func(name string) string { return filepath.Join(committedFixturesDir, name) }

	t.Run("embedded report starts with its header", func(t *testing.T) {
		report, _ := reportConfigDir("")
		assert.True(t, strings.HasPrefix(report, "Effective matrix of the embedded config\n"), report)
	})

	t.Run("matrix row of a fixture", func(t *testing.T) {
		report, _ := reportConfigDir(fixture("warning"))
		assert.Contains(t, report, fmt.Sprintf("Effective matrix of config dir %q\n", fixture("warning")))
		assert.Regexp(t, `(?m)^  nfs +aws=on azure=conditional gcp=on openstack=off alicloud=off$`, report)
	})

	t.Run("missing directory is one error naming it", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "missing")
		report, errorCount := reportConfigDir(dir)
		assert.Equal(t, 1, errorCount)
		assert.Contains(t, report, "error "+dir+":(root): config directory is not accessible")
	})

	t.Run("every error is reported in one run", func(t *testing.T) {
		report, errorCount := reportConfigDir(fixture("invalid"))
		require.Equal(t, 2, errorCount)
		assert.Contains(t, report, "features_enabled.yaml:nfsx: unknown key (key nfsx not enabled)")
		assert.Contains(t, report, "features_enabled.yaml:redis[1]: unknown provider azur (provider azur skipped)")
	})

	t.Run("warning does not count as error and is printed", func(t *testing.T) {
		report, errorCount := reportConfigDir(fixture("warning"))
		require.Zero(t, errorCount)
		assert.Contains(t, report, "warning features_conditional.yaml:nfs[0]: rule has no title (rule applies)")
	})
}
