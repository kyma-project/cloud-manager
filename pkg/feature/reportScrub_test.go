package feature

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestScrubDir(t *testing.T) {
	const (
		legacy   = "legacy feature flag config is not read by this engine; use a config directory"
		nearMiss = "file name is close to features_enabled.yaml but is not that file"
	)
	type row struct{ reason, want string }
	prose := []row{
		{legacy, legacy},
		{nearMiss, nearMiss},
		{"dir-like words: configuration features config_x", "dir-like words: configuration features config_x"},
	}
	tests := []struct {
		name string
		dir  string
		// joined is the spelling of dir in errors about files joined to it
		joined string
	}{
		{"absolute", "/a/b", "/a/b"},
		{"trailing slash", "/a/b/", "/a/b"},
		{"dot slash", "./a/b", "a/b"},
		{"double slash", "a//b", "a/b"},
		{"word config", "config", "config"},
		{"word features", "features", "features"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := slices.Concat(prose, []row{
				{"open " + tt.joined + "/features_enabled.yaml: permission denied", "open features_enabled.yaml: permission denied"},
				{`open "` + tt.joined + `/features_strict.yaml": denied`, `open "features_strict.yaml": denied`},
				{"read " + tt.dir + ": x", "read " + dirLabel + ": x"},
				{"stat " + tt.dir, "stat " + dirLabel},
			})
			for _, r := range rows {
				got := scrubDir(r.reason, tt.dir)
				assert.Equal(t, r.want, got, r.reason)
				assert.NotRegexp(t, leakPattern(tt.joined), got, r.reason)
			}
		})
	}

	for _, dir := range []string{".", "/", ""} {
		t.Run("unscrubbable "+dir, func(t *testing.T) {
			for _, reason := range []string{"read " + dir + ": x", legacy, nearMiss} {
				assert.Equal(t, reason, scrubDir(reason, dir), reason)
			}
		})
	}

	t.Run("a longer path sharing the prefix is not a match", func(t *testing.T) {
		assert.Equal(t, "open /a/bc/x: denied", scrubDir("open /a/bc/x: denied", "/a/b"))
		assert.Equal(t, "open /x/a/b/y: denied", scrubDir("open /x/a/b/y: denied", "/a/b"))
	})
}

// leakPattern matches the directory where it stands as a path: before a separator, ':', a quote or the end.
func leakPattern(dir string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[\s"'(` + "`" + `])` + regexp.QuoteMeta(strings.TrimRight(dir, "/")) + `(/|:|["'` + "`" + `)]|$)`)
}
