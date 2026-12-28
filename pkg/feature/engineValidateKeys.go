package feature

import (
	"fmt"
	"slices"
	"strings"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
)

const (
	suggestMaxDistance = 2

	reasonUnknownKey  = "unknown key"
	reasonReservedKey = "reserved key"

	hintDidYouMean     = "did you mean %s"
	hintKnownProviders = "known providers: %s"
)

var (
	reservedKeyHints = map[string]string{
		types.FeatureModule:       types.FeatureModule + " is always on and not configurable",
		types.FeaturePrerequisite: types.FeaturePrerequisite + " is on unless trial and not configurable",
		types.FeatureUnknown:      types.FeatureUnknown + " is never on and not configurable",
	}
)

type keyCatalog struct {
	known []string
}

func newKeyCatalog(toggleKeys, gateKeys []string) keyCatalog {
	known := slices.Concat(toggleKeys, gateKeys)
	slices.Sort(known)
	return keyCatalog{known: slices.Compact(known)}
}

type keyVerdict int

const (
	keyValid keyVerdict = iota
	keyReserved
	keyUnknown
)

type keyJudgement struct {
	Verdict keyVerdict
	Reason  string
	Hint    string
}

func (c keyCatalog) judge(key string) keyJudgement {
	if hint, reserved := reservedKeyHints[key]; reserved {
		return keyJudgement{Verdict: keyReserved, Reason: reasonReservedKey, Hint: hint}
	}
	if slices.Contains(c.known, key) {
		return keyJudgement{Verdict: keyValid}
	}
	return keyJudgement{Verdict: keyUnknown, Reason: reasonUnknownKey, Hint: suggest(key, c.known)}
}

func suggest(value string, candidates []string) string {
	best, bestDistance := "", suggestMaxDistance+1
	lower := strings.ToLower(value)
	for _, candidate := range candidates {
		if d := editDistance(lower, strings.ToLower(candidate)); d < bestDistance {
			best, bestDistance = candidate, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf(hintDidYouMean, best)
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr := make([]int, len(rb)+1)
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev = curr
	}
	return prev[len(rb)]
}

func providerHint(value string) string {
	if hint := suggest(value, cloudcontrolv1beta1.AllProviders()); hint != "" {
		return hint
	}
	return fmt.Sprintf(hintKnownProviders, strings.Join(cloudcontrolv1beta1.AllProviders(), ", "))
}
