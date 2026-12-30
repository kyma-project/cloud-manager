package feature

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"gopkg.in/yaml.v3"
)

const (
	fileEnabled  = "features_enabled.yaml"
	fileStrict   = "features_conditional.yaml"
	fileLoose    = "features_conditional_loose.yaml"
	fileDisabled = "features_disabled.yaml"
	fileLegacy   = "featureFlags.yaml"

	nearMissMaxDistance = 3
	pathRoot            = "(root)"
)

var yamlErrorLine = regexp.MustCompile(`line (\d+)`)

var configFiles = []string{fileEnabled, fileStrict, fileLoose, fileDisabled}

var ignoredFileEffect = map[string]string{
	fileEnabled:  "file ignored, embedded GA used",
	fileStrict:   "file ignored, no strict rules",
	fileLoose:    "file ignored, no loose rules",
	fileDisabled: "file ignored, NOTHING is disabled",
}

type configSource string

const (
	sourceEmbedded configSource = "embedded"
	sourceExternal configSource = "external"
	sourceIgnored  configSource = "ignored"
	sourceAbsent   configSource = "absent"
)

type issueSeverity string

const (
	severityError   issueSeverity = "error"
	severityWarning issueSeverity = "warning"
	severityInfo    issueSeverity = "info"
)

type configIssue struct {
	Severity issueSeverity
	File     string
	Path     string
	Reason   string
	Effect   string
	Hint     string
}

func (i configIssue) String() string {
	return fmt.Sprintf("%s:%s: %s (%s)", i.File, i.Path, i.Reason, i.Effect)
}

type enableConfig map[string][]string

type strictConfig map[string][]strictRule

type looseConfig []looseRule

type disabledConfig []string

type decodeFunc[T any] func(root *yaml.Node) (T, []configIssue, bool)

type fileOutcome int

const (
	outcomeAbsent fileOutcome = iota
	outcomeBlank
	outcomeLoaded
	outcomeIgnored
)

func (o fileOutcome) String() string {
	switch o {
	case outcomeBlank:
		return "blank"
	case outcomeLoaded:
		return "loaded"
	case outcomeIgnored:
		return "ignored"
	default:
		return "absent"
	}
}

type configSet struct {
	enabled  enableConfig
	strict   strictConfig
	loose    looseConfig
	disabled disabledConfig
	outcomes map[string]fileOutcome
	issues   []configIssue
}

func loadConfigDir(dir string, keys keyCatalog) *configSet {
	set := &configSet{outcomes: map[string]fileOutcome{}}
	if dir == "" {
		return set
	}
	if issue := checkConfigDir(dir); issue != nil {
		set.issues = append(set.issues, *issue)
		return set
	}
	loadFiles(set, keys, func(name string) (*yaml.Node, fileOutcome) { return readConfigNode(set, dir, name) })
	set.issues = append(set.issues, dirFileIssues(dir)...)
	return set
}

// loadConfigNodes loads already parsed files keyed by base name; other names only get the unrecognized file issues.
func loadConfigNodes(files map[string]*yaml.Node, keys keyCatalog) *configSet {
	set := &configSet{outcomes: map[string]fileOutcome{}}
	loadFiles(set, keys, func(name string) (*yaml.Node, fileOutcome) { return nodeRoot(files[name]) })
	set.issues = append(set.issues, unrecognizedFileIssues(slices.Sorted(maps.Keys(files)))...)
	return set
}

func loadFiles(set *configSet, keys keyCatalog, load func(name string) (*yaml.Node, fileOutcome)) {
	set.outcomes[fileEnabled] = loadInto(set, fileEnabled, load, &set.enabled, keys.decodeEnabled)
	set.outcomes[fileStrict] = loadInto(set, fileStrict, load, &set.strict, keys.decodeStrict)
	set.outcomes[fileLoose] = loadInto(set, fileLoose, load, &set.loose, keys.decodeLoose)
	set.outcomes[fileDisabled] = loadInto(set, fileDisabled, load, &set.disabled, keys.decodeDisabled)
}

func checkConfigDir(dir string) *configIssue {
	info, err := os.Stat(dir)
	switch {
	case err != nil:
		return &configIssue{
			Severity: severityError,
			File:     dir,
			Path:     pathRoot,
			Reason:   fmt.Sprintf("config directory is not accessible: %v", err),
			Effect:   effectDirIgnored,
		}
	case !info.IsDir():
		return &configIssue{
			Severity: severityError,
			File:     dir,
			Path:     pathRoot,
			Reason:   "config directory path is not a directory",
			Effect:   effectDirIgnored,
		}
	}
	return nil
}

func loadInto[T any](s *configSet, name string, load func(name string) (*yaml.Node, fileOutcome), target *T, decode decodeFunc[T]) fileOutcome {
	root, outcome := load(name)
	if root == nil {
		return outcome
	}
	return decodeNode(s, name, root, target, decode)
}

func decodeNode[T any](s *configSet, name string, root *yaml.Node, target *T, decode decodeFunc[T]) fileOutcome {
	decoded, issues, ok := decode(root)
	s.issues = append(s.issues, issues...)
	if !ok {
		return outcomeIgnored
	}
	*target = decoded
	return outcomeLoaded
}

// readConfigNode reads and parses a file; the node is nil unless the file holds a document to decode.
func readConfigNode(s *configSet, dir, name string) (*yaml.Node, fileOutcome) {
	data, outcome, issue := readConfigFile(dir, name)
	if issue != nil {
		s.issues = append(s.issues, *issue)
	}
	if outcome != outcomeLoaded {
		return nil, outcome
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, outcomeBlank
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		s.issues = append(s.issues, parseErrorIssue(name, err))
		return nil, outcomeIgnored
	}
	return nodeRoot(&doc)
}

// nodeRoot returns the content of a document or bare node; the node is nil when the file is absent or blank.
func nodeRoot(n *yaml.Node) (*yaml.Node, fileOutcome) {
	switch {
	case n == nil:
		return nil, outcomeAbsent
	case n.Kind == yaml.DocumentNode:
		n = documentRoot(n)
	case n.Kind == 0 || isNull(n):
		n = nil
	}
	if n == nil {
		return nil, outcomeBlank
	}
	return n, outcomeLoaded
}

func parseErrorIssue(name string, err error) configIssue {
	path := pathRoot
	if match := yamlErrorLine.FindStringSubmatch(err.Error()); match != nil {
		path = "line " + match[1]
	}
	return configIssue{
		Severity: severityError,
		File:     name,
		Path:     path,
		Reason:   err.Error(),
		Effect:   ignoredFileEffect[name],
	}
}

func readConfigFile(dir, name string) ([]byte, fileOutcome, *configIssue) {
	info, err := os.Stat(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, outcomeAbsent, nil
	}
	if err != nil {
		return unreadableFile(name, err)
	}
	if info.IsDir() {
		return unreadableFile(name, errors.New("path is a directory, expected a file"))
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return unreadableFile(name, err)
	}
	if len(data) == 0 {
		return nil, outcomeAbsent, nil
	}
	return data, outcomeLoaded, nil
}

func unreadableFile(name string, err error) ([]byte, fileOutcome, *configIssue) {
	return nil, outcomeIgnored, &configIssue{
		Severity: severityError,
		File:     name,
		Path:     pathRoot,
		Reason:   err.Error(),
		Effect:   ignoredFileEffect[name],
	}
}

func parseEnableConfig(data []byte) (enableConfig, error) {
	var cfg enableConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func documentRoot(doc *yaml.Node) *yaml.Node {
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || isNull(doc.Content[0]) {
		return nil
	}
	return doc.Content[0]
}

func dirFileIssues(dir string) []configIssue {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []configIssue{{
			Severity: severityWarning,
			File:     dir,
			Path:     pathRoot,
			Reason:   fmt.Sprintf("config directory cannot be listed: %v", err),
			Effect:   effectUnrecognizedNotReported,
		}}
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return unrecognizedFileIssues(names)
}

func unrecognizedFileIssues(names []string) []configIssue {
	var issues []configIssue
	for _, name := range names {
		if issue := unrecognizedFileIssue(name); issue != nil {
			issues = append(issues, *issue)
		}
	}
	return issues
}

func unrecognizedFileIssue(name string) *configIssue {
	if name == fileLegacy {
		return &configIssue{
			Severity: severityInfo,
			File:     name,
			Path:     pathRoot,
			Reason:   "legacy feature flag config is not read by this engine; use a config directory",
			Effect:   effectFileIgnored,
		}
	}
	closest, distance := closestConfigFile(name)
	if distance == 0 || distance > nearMissMaxDistance {
		return nil
	}
	return &configIssue{
		Severity: severityWarning,
		File:     name,
		Path:     pathRoot,
		Reason:   fmt.Sprintf("file name is close to %s but is not that file", closest),
		Effect:   effectFileIgnored,
		Hint:     fmt.Sprintf(hintDidYouMean, closest),
	}
}

func closestConfigFile(name string) (string, int) {
	closest, best := "", -1
	for _, candidate := range configFiles {
		if d := editDistance(name, candidate); best < 0 || d < best {
			closest, best = candidate, d
		}
	}
	return closest, best
}
