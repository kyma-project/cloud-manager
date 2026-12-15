package feature

import (
	"errors"
	"io/fs"
	"os"

	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const (
	EnvConfigDir        = types.EnvConfigDir
	EnvFeatureConfigDir = "FEATURE_CONFIG_DIR"

	// DefaultConfigDir is used when neither config dir variable is set.
	DefaultConfigDir = types.DefaultConfigDir
)

// resolveConfigDir returns DefaultConfigDir and false when neither variable is set. An empty value counts as unset.
func resolveConfigDir(getenv func(string) string) (dir string, explicit bool) {
	if dir := getenv(EnvFeatureConfigDir); dir != "" {
		return dir, true
	}
	if dir := getenv(EnvConfigDir); dir != "" {
		return dir, true
	}
	return DefaultConfigDir, false
}

// envConfigDir returns "" (embedded config) when the default dir is used and does not exist.
func envConfigDir(getenv func(string) string) string {
	dir, explicit := resolveConfigDir(getenv)
	if !explicit {
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			return ""
		}
	}
	return dir
}
