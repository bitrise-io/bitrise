package asdf

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bitrise-io/bitrise/v3/toolprovider/asdf/execenv"
	"github.com/bitrise-io/bitrise/v3/toolprovider/provider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstallTool_PluginUpdate(t *testing.T) {
	tests := []struct {
		name            string
		version         string
		strategy        provider.ResolutionStrategy
		wantVersion     string
		wantErr         string
		wantUpdate      bool
		wantInstallCall string
	}{
		{
			name:            "exact version is listed only after the update",
			version:         "3.4.9",
			strategy:        provider.ResolutionStrategyStrict,
			wantVersion:     "3.4.9",
			wantUpdate:      true,
			wantInstallCall: "install ruby 3.4.9",
		},
		{
			name:            "latest released version is listed only after the update",
			version:         "3.4.9",
			strategy:        provider.ResolutionStrategyLatestReleased,
			wantVersion:     "3.4.9",
			wantUpdate:      true,
			wantInstallCall: "install ruby 3.4.9",
		},
		{
			name:            "version is listed without an update",
			version:         "3.4.8",
			strategy:        provider.ResolutionStrategyStrict,
			wantVersion:     "3.4.8",
			wantInstallCall: "install ruby 3.4.8",
		},
		{
			name:       "version is not listed after the update either",
			version:    "9.9.9",
			strategy:   provider.ResolutionStrategyStrict,
			wantErr:    "no match for requested version 9.9.9",
			wantUpdate: true,
		},
		{
			name:     "other resolution errors do not trigger an update",
			version:  "3.4.8",
			strategy: provider.ResolutionStrategy(99),
			wantErr:  "resolve version: unknown resolution strategy",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "asdf"), []byte(fakeAsdf), 0755))
			asdf := AsdfToolProvider{
				ExecEnv: execenv.ExecEnv{EnvVars: map[string]string{
					"PATH":          dir + string(os.PathListSeparator) + os.Getenv("PATH"),
					"FAKE_ASDF_DIR": dir,
				}},
				Silent: true,
			}

			result, err := asdf.InstallTool(provider.ToolRequest{
				ToolName:           "ruby",
				UnparsedVersion:    tt.version,
				ResolutionStrategy: tt.strategy,
			})

			calls, readErr := os.ReadFile(filepath.Join(dir, "calls"))
			require.NoError(t, readErr)
			if tt.wantUpdate {
				assert.Contains(t, string(calls), "plugin update ruby")
			} else {
				assert.NotContains(t, string(calls), "plugin update ruby")
			}
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.NotContains(t, string(calls), "install ruby")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, provider.ToolInstallResult{ToolName: "ruby", ConcreteVersion: tt.wantVersion}, result)
			assert.Contains(t, string(calls), tt.wantInstallCall)
		})
	}
}

// fakeAsdf lists ruby 3.4.9 only after the ruby plugin is updated, like plugins that hardcode the installable versions.
const fakeAsdf = `#!/usr/bin/env bash
echo "$*" >> "$FAKE_ASDF_DIR/calls"
case "$*" in
  "--version") echo "asdf version 0.18.0" ;;
  "plugin list --urls") echo "ruby https://github.com/asdf-vm/asdf-ruby.git" ;;
  "plugin update ruby") touch "$FAKE_ASDF_DIR/updated" ;;
  "list ruby") echo "No compatible versions installed (ruby )" >&2; exit 1 ;;
  "list all ruby")
    echo "3.4.8"
    if [ -f "$FAKE_ASDF_DIR/updated" ]; then echo "3.4.9"; fi ;;
  "install ruby "*) ;;
  *) echo "unexpected command: asdf $*" >&2; exit 1 ;;
esac
`

func TestReleasedVersionsWithPrefix(t *testing.T) {
	versions := []string{"22.1.0", "22.10.0", "3.4.1", "22.0.0", "jruby-9.4.9.0"}

	assert.Equal(t, []string{"22.10.0", "22.1.0", "22.0.0", "3.4.1", "jruby-9.4.9.0"}, releasedVersionsWithPrefix(versions, ""))
	assert.Equal(t, []string{"22.10.0", "22.1.0"}, releasedVersionsWithPrefix(versions, "22.1"), "a plain string prefix, as asdf resolves it")
	assert.Equal(t, []string{"22.10.0", "22.1.0", "22.0.0"}, releasedVersionsWithPrefix(append(versions, "220.0.0"), "22."), "the prefix is used as given")
	assert.Nil(t, releasedVersionsWithPrefix(versions, "23"))
}
