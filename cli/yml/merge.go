package yml

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/bitrise-io/bitrise/v3/cli/cmdutil"
	"github.com/bitrise-io/bitrise/v3/log"
	"github.com/bitrise-io/bitrise/v3/models"
	"github.com/bitrise-io/go-utils/fileutil"
	"github.com/bitrise-io/go-utils/pathutil"
	"github.com/spf13/cobra"
)

// NewMergeCommand ...
func NewMergeCommand() *cobra.Command {
	mergeConfigCommand := &cobra.Command{
		Use:   "merge",
		Short: "Resolves includes in a modular bitrise.yml and merges included config modules into a single bitrise.yml file.",
		Long: `Resolves includes in a modular bitrise.yml and merges included config modules into a single bitrise.yml file.

By default, the command looks for a bitrise.yml in the current directory; a
custom path can be given as a positional argument (unlike 'yml get'/'update'/
'validate', which take it via -c/--config).

With no --output, the merged config and config tree are printed to stdout;
with --output, they're written to bitrise.yml and config_tree.json in that
directory instead.`,
		Example: `  bitrise yml merge
  bitrise yml merge ./ci/bitrise.yml
  bitrise yml merge --output ./merged`,
		RunE: mergeConfig,
	}

	mergeConfigCommand.Flags().StringP("output", "o", "", "Output directory for the merged config file (bitrise.yml) and related config file tree (config_tree.json).")

	return mergeConfigCommand
}

func mergeConfig(cmd *cobra.Command, args []string) error {
	cmdutil.LogCommandParameters(cmd)

	var configPth string
	if len(args) > 0 {
		configPth = args[0]
	} else {
		configPth = "bitrise.yml"
	}
	outputDir, _ := cmd.Flags().GetString("output")

	merger, err := cmdutil.CreateDefaultMerger()
	if err != nil {
		return err
	}
	mergedConfigContent, configFileTree, err := merger.MergeConfig(configPth)
	if err != nil {
		return fmt.Errorf("failed to merge config: %w", err)
	}

	if outputDir == "" {
		if err := printOutputFiles(mergedConfigContent, *configFileTree); err != nil {
			return fmt.Errorf("failed to print output files: %w", err)
		}
	} else {
		if err := writeOutputFiles(mergedConfigContent, *configFileTree, outputDir); err != nil {
			return fmt.Errorf("failed to write output files: %w", err)
		}
	}

	return nil
}

func printOutputFiles(mergedConfigContent string, configFileTree models.ConfigFileTreeModel) error {
	log.Printf("config tree:")
	configTreeBytes, err := json.MarshalIndent(configFileTree, "", "\t")
	if err != nil {
		return fmt.Errorf("failed to parse config tree: %s", err)
	}
	log.Printf("%s", configTreeBytes)

	log.Print()
	log.Printf("merged config:")
	log.Printf("%s", mergedConfigContent)

	return nil
}

func writeOutputFiles(mergedConfigContent string, configFileTree models.ConfigFileTreeModel, outputDir string) error {
	if err := pathutil.EnsureDirExist(outputDir); err != nil {
		return err
	}

	configTreeBytes, err := json.MarshalIndent(configFileTree, "", "\t")
	if err != nil {
		return fmt.Errorf("failed to parse config tree: %s", err)
	}

	configTreePth := filepath.Join(outputDir, "config_tree.json")
	if err := fileutil.WriteBytesToFile(configTreePth, configTreeBytes); err != nil {
		return fmt.Errorf("failed to write config tree to file: %s", err)
	}

	mergedConfigPth := filepath.Join(outputDir, "bitrise.yml")
	if err := fileutil.WriteStringToFile(mergedConfigPth, mergedConfigContent); err != nil {
		return fmt.Errorf("failed to write merged config to file: %s", err)
	}

	return nil
}
