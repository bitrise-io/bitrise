package asdf

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/bitrise-io/bitrise/v3/log"
	"github.com/bitrise-io/bitrise/v3/toolprovider/asdf/execenv"
	"github.com/bitrise-io/bitrise/v3/toolprovider/provider"
)

type ProviderOptions struct {
	AsdfVersion string
}

type AsdfToolProvider struct {
	ExecEnv execenv.ExecEnv
	Silent  bool
}

func (a *AsdfToolProvider) ID() string {
	return "asdf"
}

func (a *AsdfToolProvider) Bootstrap() error {
	// TODO: not implemented yet. asdf has been installed to stacks for a while now, so this is not needed.
	// We might be able to replace asdf with Mise first.
	return nil
}

func (a *AsdfToolProvider) InstallTool(tool provider.ToolRequest) (provider.ToolInstallResult, error) {
	err := a.InstallPlugin(tool)
	if err != nil {
		return provider.ToolInstallResult{}, fmt.Errorf("install tool plugin %s: %w", tool.ToolName, err)
	}

	installedVersions, err := a.listInstalled(tool.ToolName)
	if err != nil {
		return provider.ToolInstallResult{}, fmt.Errorf("list installed versions: %w", err)
	}

	// Short-circuit for exact version match among installed versions.
	// Fetching released versions is a slow operation that we want to avoid.
	v := strings.TrimSpace(tool.UnparsedVersion)
	if tool.ResolutionStrategy == provider.ResolutionStrategyStrict && slices.Contains(installedVersions, v) {
		return provider.ToolInstallResult{
			ToolName:           tool.ToolName,
			IsAlreadyInstalled: true,
			ConcreteVersion:    v,
		}, nil
	}

	releasedVersions, err := a.listReleased(tool.ToolName)
	if err != nil {
		return provider.ToolInstallResult{}, fmt.Errorf("list released versions: %w", err)
	}

	if len(releasedVersions) == 0 && len(installedVersions) == 0 {
		return provider.ToolInstallResult{}, &ErrNoMatchingVersion{
			RequestedVersion:  tool.UnparsedVersion,
			AvailableVersions: releasedVersions,
		}
	}

	resolution, err := ResolveVersion(tool, releasedVersions, installedVersions)
	if err != nil {
		var nomatchErr *ErrNoMatchingVersion
		if errors.As(err, &nomatchErr) {
			if !a.Silent {
				log.Warnf("No matching version found, updating asdf-%s plugin and retrying...", tool.ToolName)
			}
			// Some asdf plugins hardcode the list of installable versions and need a new plugin release to support new versions.
			_, err = a.ExecEnv.RunAsdf("plugin", "update", string(tool.ToolName))
			if err != nil {
				return provider.ToolInstallResult{}, fmt.Errorf("update plugin: %w", err)
			}
			releasedVersions, err = a.listReleased(tool.ToolName)
			if err != nil {
				return provider.ToolInstallResult{}, fmt.Errorf("list released versions after plugin update: %w", err)
			}
			resolution, err = ResolveVersion(tool, releasedVersions, installedVersions)
			if err != nil {
				if errors.As(err, &nomatchErr) {
					errorDetails := provider.ToolInstallError{
						ToolName:         tool.ToolName,
						RequestedVersion: tool.UnparsedVersion,
						Cause:            nomatchErr.Error(),
						Recommendation:   fmt.Sprintf("You might want to use `%s:installed` or `%s:latest` to install the latest installed or latest released version of %s %s.", tool.UnparsedVersion, tool.UnparsedVersion, tool.ToolName, tool.UnparsedVersion),
					}
					return provider.ToolInstallResult{}, errorDetails
				}
				return provider.ToolInstallResult{}, fmt.Errorf("resolve version: %w", err)
			}
		} else {
			return provider.ToolInstallResult{}, fmt.Errorf("resolve version: %w", err)
		}
	}

	if resolution.IsInstalled {
		return provider.ToolInstallResult{
			ToolName:           tool.ToolName,
			IsAlreadyInstalled: true,
			ConcreteVersion:    resolution.VersionString,
		}, nil
	} else {
		err = a.installToolVersion(tool.ToolName, resolution.VersionString)
		if err != nil {
			return provider.ToolInstallResult{}, err
		}

		return provider.ToolInstallResult{
			ToolName:           tool.ToolName,
			IsAlreadyInstalled: false,
			ConcreteVersion:    resolution.VersionString,
		}, nil
	}
}

func (a *AsdfToolProvider) ListReleasedVersions(toolName provider.ToolID, prefix string) ([]string, error) {
	err := a.InstallPlugin(provider.ToolRequest{ToolName: toolName})
	if err != nil {
		return nil, fmt.Errorf("install tool plugin %s: %w", toolName, err)
	}

	versions, err := a.listReleased(toolName)
	if err != nil {
		return nil, err
	}
	return releasedVersionsWithPrefix(versions, prefix), nil
}

// releasedVersionsWithPrefix sorts and matches like ResolveVersion: semver newest first,
// and a plain string prefix, so 22.1 also covers 22.10.0.
func releasedVersionsWithPrefix(versions []string, prefix string) []string {
	sorted := logicallySortedVersions(versions)
	if prefix == "" {
		return sorted
	}

	var matching []string
	for _, v := range sorted {
		if strings.HasPrefix(v, prefix) {
			matching = append(matching, v)
		}
	}
	return matching
}

// ResolveLatestVersion resolves a tool to its latest version without installing it.
func (a *AsdfToolProvider) ResolveLatestVersion(tool provider.ToolRequest) (string, error) {
	err := a.InstallPlugin(tool)
	if err != nil {
		return "", fmt.Errorf("install tool plugin %s: %w", tool.ToolName, err)
	}

	installedVersions, err := a.listInstalled(tool.ToolName)
	if err != nil {
		return "", fmt.Errorf("list installed versions: %w", err)
	}

	releasedVersions, err := a.listReleased(tool.ToolName)
	if err != nil {
		return "", fmt.Errorf("list released versions: %w", err)
	}

	if len(releasedVersions) == 0 && len(installedVersions) == 0 {
		return "", &ErrNoMatchingVersion{
			RequestedVersion:  tool.UnparsedVersion,
			AvailableVersions: releasedVersions,
		}
	}

	resolution, err := ResolveVersion(tool, releasedVersions, installedVersions)
	if err != nil {
		var nomatchErr *ErrNoMatchingVersion
		if errors.As(err, &nomatchErr) {
			return "", provider.ToolInstallError{
				ToolName:         tool.ToolName,
				RequestedVersion: tool.UnparsedVersion,
				Cause:            nomatchErr.Error(),
			}
		}
		return "", fmt.Errorf("resolve version: %w", err)
	}

	return resolution.VersionString, nil
}
