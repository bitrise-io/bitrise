//go:build linux_only
// +build linux_only

package stepbased

import (
	"os"
	"os/exec"
	"testing"

	"github.com/bitrise-io/bitrise/v3/integrationtests/internal/testhelpers"
	"github.com/bitrise-io/go-utils/command"
	"github.com/stretchr/testify/require"
)

func Test_ReadOnlyFilesystem(t *testing.T) {
	for name, args := range map[string][]string{
		"version":     {"--version"},
		"plugin list": {"plugin", "list"},
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath, err := exec.LookPath(testhelpers.BinPath())
			require.NoError(t, err)
			binary, err := os.Open(binaryPath)
			require.NoError(t, err)
			defer func() { require.NoError(t, binary.Close()) }()

			// The binary is piped in because a bind mount would resolve on the Docker host,
			// which has a different filesystem when the tests themselves run in a container.
			dockerArgs := append([]string{
				"run", "--rm", "-i", "--read-only", "--tmpfs", "/tmp:exec",
				"-e", "BITRISE_ANALYTICS_DISABLED=true",
				"debian:trixie-slim",
				"sh", "-c", `cat > /tmp/bitrise && chmod +x /tmp/bitrise && exec /tmp/bitrise "$@"`, "sh",
			}, args...)

			out, err := command.New("docker", dockerArgs...).SetStdin(binary).RunAndReturnTrimmedCombinedOutput()
			require.NoError(t, err, out)
		})
	}
}
