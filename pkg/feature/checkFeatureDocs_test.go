package feature

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	checkDocsScript       = "hack/check-feature-docs.sh"
	checkDocsAddingDoc    = "docs/contributor/adding-a-feature.md"
	checkDocsOperatorDoc  = "docs/operator/feature-configuration.md"
	checkDocsPassedOutput = "feature docs check passed"
	checkDocsOneProblem   = "feature docs check failed: 1 problem(s)"
)

type docsCheckRun struct {
	output   string
	exitCode int
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	return root
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), rel))
	require.NoError(t, err)
	return string(b)
}

func writeTempCopy(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func replaceOnce(t *testing.T, content, old, replacement string) string {
	t.Helper()
	require.Contains(t, content, old, "the doc no longer has the text this test changes")
	return strings.Replace(content, old, replacement, 1)
}

func dropLinesContaining(t *testing.T, content, needle string) string {
	t.Helper()
	require.Contains(t, content, needle, "the doc no longer has the text this test removes")
	var kept []string
	for line := range strings.SplitSeq(content, "\n") {
		if !strings.Contains(line, needle) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

func runDocsCheck(t *testing.T, addingDoc, operatorDoc string) docsCheckRun {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not available")
	}
	dir := t.TempDir()
	cmd := exec.Command(bash, filepath.Join(repoRoot(t), checkDocsScript))
	cmd.Env = append(os.Environ(),
		"REPO_ROOT="+repoRoot(t),
		"ADDING_DOC="+writeTempCopy(t, dir, "adding-a-feature.md", addingDoc),
		"OPERATOR_DOC="+writeTempCopy(t, dir, "feature-configuration.md", operatorDoc),
		"EDGE_FILE="+filepath.Join(repoRoot(t), "pkg/feature/edge/features_enabled.yaml"),
		"GA_FILE="+filepath.Join(repoRoot(t), "pkg/feature/features_enabled.yaml"),
	)
	out, err := cmd.CombinedOutput()
	run := docsCheckRun{output: string(out)}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		run.exitCode = exitErr.ExitCode()
	} else {
		require.NoError(t, err)
	}
	return run
}

func TestCheckFeatureDocsPassesOnTheCommittedDocs(t *testing.T) {
	run := runDocsCheck(t, readRepoFile(t, checkDocsAddingDoc), readRepoFile(t, checkDocsOperatorDoc))

	assert.Equal(t, 0, run.exitCode, run.output)
	assert.Contains(t, run.output, checkDocsPassedOutput)
}

func TestCheckFeatureDocsFailsOnAGuardOrDefectReasonMissingFromTheContributorDoc(t *testing.T) {
	tests := []struct {
		name   string
		reason string
		kind   string
	}{
		{"guard reason", "guard: type does not implement ProviderAwareObject", "guard reason missing from"},
		{"looper gate defect reason", "invalidDeclaration", "looper gate defect reason missing from"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addingDoc := dropLinesContaining(t, readRepoFile(t, checkDocsAddingDoc), tt.reason)

			run := runDocsCheck(t, addingDoc, readRepoFile(t, checkDocsOperatorDoc))

			assert.Equal(t, 1, run.exitCode, run.output)
			assert.Contains(t, run.output, tt.kind)
			assert.Contains(t, run.output, tt.reason)
			assert.NotContains(t, run.output, checkDocsPassedOutput)
		})
	}
}

func TestCheckFeatureDocsFailsWhenTheOperatorKeyTableDiffersFromTheEdgeFile(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, doc string) string
		want   string
	}{
		{
			"provider missing from the table",
			func(t *testing.T, doc string) string {
				return replaceOnce(t, doc, "| `azureRwxPv` | `azure` |", "| `azureRwxPv` |  |")
			},
			"azureRwxPv: azure is in edge but missing on the operator page",
		},
		{
			"provider listed that the edge file lacks",
			func(t *testing.T, doc string) string {
				return replaceOnce(t, doc, "| `waf` | `aws` |", "| `waf` | `aws`, `gcp` |")
			},
			"waf: gcp is listed on the operator page but not in edge",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			operatorDoc := tt.change(t, readRepoFile(t, checkDocsOperatorDoc))

			run := runDocsCheck(t, readRepoFile(t, checkDocsAddingDoc), operatorDoc)

			assert.Equal(t, 1, run.exitCode, run.output)
			assert.Contains(t, run.output, tt.want)
			assert.Contains(t, run.output, checkDocsOneProblem)
			assert.NotContains(t, run.output, checkDocsPassedOutput)
		})
	}
}

func TestCheckFeatureDocsFailsWhenTheOnByDefaultColumnDiffersFromTheReleaseDefaults(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, doc string) string
		want   string
	}{
		{
			"provider missing from the column",
			func(t *testing.T, doc string) string {
				return replaceOnce(t, doc, "| aws, gcp | NFS volumes |", "| aws | NFS volumes |")
			},
			"nfs: gcp is in the release defaults but missing from the On by default column",
		},
		{
			"provider listed that the release defaults lack",
			func(t *testing.T, doc string) string {
				return replaceOnce(t, doc, "| aws, gcp | NFS volumes |", "| aws, gcp, azure | NFS volumes |")
			},
			"nfs: azure is in the On by default column but not in the release defaults",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			operatorDoc := tt.change(t, readRepoFile(t, checkDocsOperatorDoc))

			run := runDocsCheck(t, readRepoFile(t, checkDocsAddingDoc), operatorDoc)

			assert.Equal(t, 1, run.exitCode, run.output)
			assert.Contains(t, run.output, tt.want)
			assert.Contains(t, run.output, checkDocsOneProblem)
			assert.NotContains(t, run.output, checkDocsPassedOutput)
		})
	}
}

func TestCheckFeatureDocsFailsWhenAKeyRowIsDroppedFromTheOperatorTable(t *testing.T) {
	operatorDoc := dropLinesContaining(t, readRepoFile(t, checkDocsOperatorDoc),
		"| `nfsBackup` | `aws`, `azure`, `gcp`, `openstack` | none |")

	run := runDocsCheck(t, readRepoFile(t, checkDocsAddingDoc), operatorDoc)

	assert.Equal(t, 1, run.exitCode, run.output)
	assert.Contains(t, run.output, "key nfsBackup is in edge but missing on the operator page")
	assert.Contains(t, run.output, checkDocsOneProblem)
	assert.NotContains(t, run.output, checkDocsPassedOutput)
}

func TestCheckFeatureDocsFailsWhenTheGuardRowOfAGateDefectCodeIsMissing(t *testing.T) {
	addingDoc := dropLinesContaining(t, readRepoFile(t, checkDocsAddingDoc), "guard: unknownKey:")

	run := runDocsCheck(t, addingDoc, readRepoFile(t, checkDocsOperatorDoc))

	assert.Equal(t, 1, run.exitCode, run.output)
	assert.Contains(t, run.output, "guard row for gate defect code missing from")
	assert.Contains(t, run.output, "guard: unknownKey:")
	assert.Contains(t, run.output, checkDocsOneProblem)
	assert.NotContains(t, run.output, checkDocsPassedOutput)
}
