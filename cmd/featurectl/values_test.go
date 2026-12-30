package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const valuesTail = "manager:\n  configFiles:\n    features_enabled:\n      nfs: *%s\n"

// repeat returns "*name, *name, ..." n times.
func repeat(name string, n int) string {
	return strings.TrimSuffix(strings.Repeat("*"+name+", ", n), ", ")
}

func billionLaughs(levels int) string {
	var b strings.Builder
	b.WriteString("l0: &l0 [x, x, x, x, x, x, x, x, x, x]\n")
	for i := 1; i < levels; i++ {
		fmt.Fprintf(&b, "l%d: &l%d [%s]\n", i, i, repeat(fmt.Sprintf("l%d", i-1), 10))
	}
	return b.String() + fmt.Sprintf(valuesTail, fmt.Sprintf("l%d", levels-1))
}

func mergeFanOut(levels int) string {
	var b strings.Builder
	b.WriteString("l0: &l0 {k: v}\n")
	for i := 1; i < levels; i++ {
		fmt.Fprintf(&b, "l%d: &l%d {<<: [%s]}\n", i, i, repeat(fmt.Sprintf("l%d", i-1), 2))
	}
	return b.String() + fmt.Sprintf(valuesTail, fmt.Sprintf("l%d", levels-1))
}

func mergeChain(levels int) string {
	var b strings.Builder
	b.WriteString("l0: &l0 {k: v}\n")
	for i := 1; i < levels; i++ {
		fmt.Fprintf(&b, "l%d: &l%d {<<: *l%d}\n", i, i, i-1)
	}
	return b.String() + fmt.Sprintf(valuesTail, fmt.Sprintf("l%d", levels-1))
}

func sequenceChain(levels int) string {
	var b strings.Builder
	b.WriteString("l0: &l0 [x]\n")
	for i := 1; i < levels; i++ {
		fmt.Fprintf(&b, "l%d: &l%d [*l%d]\n", i, i, i-1)
	}
	return b.String() + fmt.Sprintf(valuesTail, fmt.Sprintf("l%d", levels-1))
}

func TestValuesFileExpansionIsBounded(t *testing.T) {
	for name, tt := range map[string]struct{ values, wantStderr string }{
		"billion laughs":      {billionLaughs(9), fmt.Sprintf("more than %d nodes", maxNodes)},
		"merge fan-out":       {mergeFanOut(40), fmt.Sprintf("more than %d nodes", maxNodes)},
		"deep merge chain":    {mergeChain(300), fmt.Sprintf("deeper than %d levels", maxDepth)},
		"deep sequence chain": {sequenceChain(300), fmt.Sprintf("deeper than %d levels", maxDepth)},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeValuesFile(t, tt.values)

			code, stdout, stderr := execute(t, "matrix", "--values-file", path)

			assert.Equal(t, exitError, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, path)
			assert.Contains(t, stderr, tt.wantStderr)
		})
	}
}

func TestValuesFileChainWithinTheCapIsResolved(t *testing.T) {
	code, _, stderr := execute(t, "matrix", "--values-file", writeValuesFile(t, mergeChain(100)))

	assert.Equal(t, exitOK, code, stderr)
}

func TestValuesFileMalformedStructureIsUnusable(t *testing.T) {
	for name, tt := range map[string]struct{ values, wantStderr string }{
		"merge key refers to its own mapping": {"manager:\n  configFiles: &files\n    <<: *files\n", "merge key refers to its own mapping"},
		"merge value is a scalar":             {"manager:\n  configFiles:\n    <<: 1\n", "merge key value is not a map or a list of maps"},
		"merge value is a list of scalars":    {"manager:\n  configFiles:\n    <<: [1, 2]\n", "merge key value is not a map or a list of maps"},
		"top-level list":                      {"- manager\n- configFiles\n", "document is not a map"},
		"top-level scalar":                    {"just a string\n", "document is not a map"},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeValuesFile(t, tt.values)

			code, stdout, stderr := execute(t, "matrix", "--values-file", path)

			assert.Equal(t, exitError, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, path)
			assert.Contains(t, stderr, tt.wantStderr)
		})
	}
}

func TestValuesFileDuplicateAndMergedKeysResolveLikeHelm(t *testing.T) {
	for name, tt := range map[string]struct{ values, plain string }{
		"first merge source wins": {
			`a: &a {nfs: [gcp]}
b: &b {nfs: [aws]}
manager:
  configFiles:
    features_enabled:
      <<: [*a, *b]
`, "nfs: [gcp]"},
		"last duplicate own key wins": {
			`manager:
  configFiles:
    features_enabled:
      nfs: [aws]
      nfs: [gcp]
`, "nfs: [gcp]"},
		"own key wins over a merge source": {
			`a: &a {nfs: [aws]}
manager:
  configFiles:
    features_enabled:
      <<: *a
      nfs: [gcp]
`, "nfs: [gcp]"},
	} {
		t.Run(name, func(t *testing.T) {
			plain := "manager:\n  configFiles:\n    features_enabled:\n      " + tt.plain + "\n"
			codeP, want, errP := execute(t, "matrix", "--values-file", writeValuesFile(t, plain))
			code, got, stderr := execute(t, "matrix", "--values-file", writeValuesFile(t, tt.values))

			require.Equal(t, exitOK, codeP, errP)
			require.Equal(t, exitOK, code, stderr)
			assert.Equal(t, want, got)
			_, other, _ := execute(t, "matrix", "--values-file", writeValuesFile(t, strings.Replace(plain, "[gcp]", "[aws]", 1)))
			assert.NotEqual(t, other, got, "the losing value would give the same report")
		})
	}
}
