package edge

import (
	_ "embed"
	"slices"
)

//go:embed features_enabled.yaml
var featuresEnabled []byte

// FeaturesEnabled returns a copy of the embedded edge features_enabled.yaml.
func FeaturesEnabled() []byte {
	return slices.Clone(featuresEnabled)
}
