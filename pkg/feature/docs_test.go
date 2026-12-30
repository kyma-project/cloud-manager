package feature

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	docsKeyColumn      = "Key"
	docsControlsColumn = "Controls"
	setDocsTable       = "the operator doc key table"
	setDescriptions    = "the feature descriptions"
)

func tableCells(line string) []string {
	trimmed := strings.Trim(strings.TrimSpace(line), "|")
	cells := strings.Split(trimmed, "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// markdownColumn maps the first column named keyColumn to the column named valueColumn, for the first table that has both.
func markdownColumn(t *testing.T, doc, keyColumn, valueColumn string) map[string]string {
	t.Helper()
	lines := strings.Split(doc, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		header := tableCells(line)
		keyAt, valueAt := slices.Index(header, keyColumn), slices.Index(header, valueColumn)
		if keyAt < 0 || valueAt < 0 {
			continue
		}
		rows := map[string]string{}
		for _, row := range lines[i+2:] {
			if !strings.HasPrefix(strings.TrimSpace(row), "|") {
				break
			}
			cells := tableCells(row)
			require.Greater(t, len(cells), max(keyAt, valueAt), row)
			rows[strings.Trim(cells[keyAt], "`")] = cells[valueAt]
		}
		return rows
	}
	require.FailNow(t, "no table with the columns", keyColumn+", "+valueColumn)
	return nil
}

func TestMarkdownColumn(t *testing.T) {
	doc := "intro\n\n| Key | Extra | Controls |\n|---|---|---|\n| `a` | x | Does a |\n| b | y | Does b, `c` |\n\nafter | not | a table\n"

	assert.Equal(t, map[string]string{"a": "Does a", "b": "Does b, `c`"}, markdownColumn(t, doc, docsKeyColumn, docsControlsColumn))
}

func TestFeatureDescriptionsMatchTheOperatorDoc(t *testing.T) {
	documented := markdownColumn(t, readRepoFile(t, checkDocsOperatorDoc), docsKeyColumn, docsControlsColumn)
	described := map[string]string{}
	for key, info := range featureInfos() {
		described[key] = info.description
	}

	for key, description := range described {
		assert.Equal(t, documented[key], description, key)
	}
	assert.Empty(t, keyDiff(
		namedKeys{setDocsTable, slices.Collect(maps.Keys(documented))},
		namedKeys{setDescriptions, slices.Collect(maps.Keys(described))},
	))
}
