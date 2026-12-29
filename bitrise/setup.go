package bitrise

import (
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/bitrise-io/bitrise/v3/configs"
	"github.com/bitrise-io/bitrise/v3/log"
	"github.com/bitrise-io/bitrise/v3/plugins"
	"github.com/bitrise-io/bitrise/v3/stepman/stepman"
	"github.com/bitrise-io/bitrise/v3/stepman/toolkits"
	"github.com/bitrise-io/bitrise/v3/version"
	"github.com/bitrise-io/go-utils/colorstring"
)

type SetupMode string

const (
	SetupModeDefault SetupMode = "default"
	SetupModeMinimal SetupMode = "minimal"
)

const (
	minEnvmanVersion  = "2.5.5"
	minStepmanVersion = "0.18.7"
)

type PluginDependency struct {
	Source     string
	MinVersion string
}

var PluginDependencyMap = map[string]PluginDependency{
	"init": {
		Source:     "https://github.com/bitrise-io/bitrise-plugins-init.git",
		MinVersion: "1.14.0",
	},
	"step": {
		Source:     "https://github.com/bitrise-io/bitrise-plugins-step.git",
		MinVersion: "0.10.7",
	},
	"workflow-editor": {
		Source:     "https://github.com/bitrise-io/bitrise-workflow-editor.git",
		MinVersion: "2.5.16176",
	},
}

func RunSetupIfNeeded(logger log.Logger) error {
	noUpdate := os.Getenv(configs.SetupNoUpdateEnvKey) == "true"

	versionMatch, setupVersion := configs.CheckIsSetupWasDoneForVersion(version.VERSION)
	if setupVersion == "" {
		log.Infof("No setup was done yet, running setup now...")
		return RunSetup(logger, version.VERSION, SetupModeMinimal, false, false)
	}
	if !versionMatch {
		log.Infof("Setup was last performed for version %s, current version is %s. Re-running setup now...", setupVersion, version.VERSION)
		return RunSetup(logger, version.VERSION, SetupModeMinimal, false, noUpdate)
	}
	return nil
}

func RunSetup(logger log.Logger, appVersion string, setupMode SetupMode, doCleanSetup bool, noUpdate bool) error {
	log.Infof("Setup Bitrise tools...")
	log.Printf("Clean before setup: %v", doCleanSetup)
	log.Printf("Setup mode: %s", setupMode)
	log.Printf("System: %s/%s", runtime.GOOS, runtime.GOARCH)

	if doCleanSetup {
		if err := configs.DeleteBitriseConfigDir(); err != nil {
			return err
		}

		if err := configs.InitPaths(); err != nil {
			return err
		}

		if err := plugins.InitPaths(); err != nil {
			return err
		}
	}

	if err := doSetupBitriseCoreTools(noUpdate); err != nil {
		return fmt.Errorf("failed to do common/platform independent setup, error: %s", err)
	}

	switch runtime.GOOS {
	case "darwin":
		if err := doSetupOnOSX(); err != nil {
			return fmt.Errorf("failed to do macOS-specific setup, error: %s", err)
		}
	case "linux":
	default:
		return fmt.Errorf("unsupported platform: %s", runtime.GOOS)
	}

	if setupMode != SetupModeMinimal {
		if err := doSetupPlugins(noUpdate); err != nil {
			return fmt.Errorf("failed to do Plugins setup, error: %s", err)
		}
	}

	if err := doSetupToolkits(logger); err != nil {
		return fmt.Errorf("failed to do Toolkits setup, error: %s", err)
	}

	if err := stepman.RemoveLegacyStepmanDir(); err != nil {
		log.Warnf("Failed to remove the unused ~/.stepman directory: %s", err)
	}

	log.Print()
	log.Donef("Bitrise tools are installed and ready to use!")

	if err := configs.SaveSetupSuccessForVersion(appVersion); err != nil {
		return fmt.Errorf("failed to save setup-success into config file, error: %s", err)
	}

	return nil
}

func doSetupToolkits(logger log.Logger) error {
	log.Print()
	log.Infof("Checking Bitrise Toolkits...")

	coreToolkits := toolkits.AllSupportedToolkits(logger)

	for _, aCoreTK := range coreToolkits {
		toolkitName := aCoreTK.ToolkitName()
		isInstallRequired, checkResult, err := aCoreTK.Check()
		if err != nil {
			return fmt.Errorf("failed to perform toolkit check (%s), error: %s", toolkitName, err)
		}

		if isInstallRequired {
			log.Warnf("No installed/suitable %s found, installing toolkit ...", toolkitName)
			installResult, err := aCoreTK.Install()
			if err != nil {
				return fmt.Errorf("failed to install toolkit (%s), error: %s", toolkitName, err)
			}
			log.Debugf("Toolkit %s installed in %s", toolkitName, installResult.InstallDuration)

			isInstallRequired, checkResult, err = aCoreTK.Check()
			if err != nil {
				return fmt.Errorf("failed to perform toolkit check (%s), error: %s", toolkitName, err)
			}
		}
		if isInstallRequired {
			return fmt.Errorf("toolkit (%s) still reports that it isn't (properly) installed", toolkitName)
		}

		log.Printf("%s %s (%s): %s", colorstring.Green("[OK]"), toolkitName, checkResult.Version, checkResult.Path)
	}

	return nil
}

func doSetupPlugins(noUpdate bool) error {
	log.Print()
	log.Infof("Checking Bitrise Plugins...")

	for pluginName, pluginDependency := range PluginDependencyMap {
		if err := CheckIsPluginInstalled(pluginName, pluginDependency, noUpdate); err != nil {
			return fmt.Errorf("plugin (%s) failed to install: %s", pluginName, err)
		}
	}

	return nil
}

func doSetupBitriseCoreTools(noUpdate bool) error {
	log.Print()
	log.Infof("Checking Bitrise Core tools...")

	if err := CheckIsEnvmanInstalled(minEnvmanVersion, noUpdate); err != nil {
		return fmt.Errorf("failed to install envman: %s", err)
	}

	if err := CheckIsStepmanInstalled(minStepmanVersion, noUpdate); err != nil {
		return fmt.Errorf("failed to install stepman: %s", err)
	}

	return nil
}

func doSetupOnOSX() error {
	log.Print()
	log.Infof("Doing macOS-specific setup")
	log.Printf("Checking required tools...")

	if err := CheckIsHomebrewInstalled(); err != nil {
		return errors.New(fmt.Sprint("Homebrew not installed or has some issues. Please fix these before calling setup again. Err:", err))
	}

	return nil
}
