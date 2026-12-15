package feature

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveConfigDir(t *testing.T) {
	tests := []struct {
		name         string
		c            string
		f            string
		want         string
		wantExplicit bool
	}{
		{"config dir only", "/a", "", "/a", true},
		{"feature dir overrides config dir", "/a", "/b", "/b", true},
		{"feature dir only", "", "/b", "/b", true},
		{"neither", "", "", DefaultConfigDir, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{}
			if tt.c != "" {
				env[EnvConfigDir] = tt.c
			}
			if tt.f != "" {
				env[EnvFeatureConfigDir] = tt.f
			}
			dir, explicit := resolveConfigDir(func(k string) string { return env[k] })
			assert.Equal(t, tt.want, dir)
			assert.Equal(t, tt.wantExplicit, explicit)
		})
	}
}
