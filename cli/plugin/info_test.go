package plugin

import (
	"os"
	"testing"

	"github.com/bitrise-io/bitrise/v3/plugins"
	"github.com/stretchr/testify/require"
)

func TestCreatePluginInfoLocal(t *testing.T) {
	tmpDir := t.TempDir()
	plugins.ForceInitPaths(tmpDir)

	srcDir := plugins.GetPluginSrcDir("demo")
	require.NoError(t, os.MkdirAll(srcDir, 0755))

	defPath := plugins.GetPluginDefinitionPath("demo")
	require.NoError(t, os.WriteFile(defPath, []byte("name: demo\ndescription: local\n"), 0644))

	require.NoError(t, plugins.AddPluginRoute(plugins.PluginRoute{Name: "demo", Source: "./demo"}))

	info, err := createPluginInfo("demo")
	require.NoError(t, err)
	require.Equal(t, "demo", info.Name)
	require.Equal(t, "", info.Version)
}
