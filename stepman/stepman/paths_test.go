package stepman

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
)

const (
	givenSteplibURI  = "https://github.com/bitrise-io/steplib"
	givenFolderAlias = "12334556"
	givenHomePath    = "/usr/testeruser/"
	givenStepID      = "test-custom-step"
	givenStepVersion = "0.5.6"
)

func GivenRoute() SteplibRoute {
	return SteplibRoute{
		SteplibURI:  givenSteplibURI,
		FolderAlias: givenFolderAlias,
	}
}

func TestCacheDir(t *testing.T) {
	t.Setenv("HOME", givenHomePath)
	t.Setenv("XDG_CACHE_HOME", "")
	userCacheDir, err := os.UserCacheDir()
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(userCacheDir, "bitrise", "stepman"), CacheDir())
}

func TestStepmanDirs_WithoutHome(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	unrelatedDir := filepath.Join(workDir, ".stepman")
	require.NoError(t, os.Mkdir(unrelatedDir, 0o755))

	assert.True(t, filepath.IsAbs(CacheDir()))
	require.Error(t, RemoveLegacyStepmanDir())
	assert.DirExists(t, unrelatedDir, "must not delete relative to the working directory")
}

func TestRemoveLegacyStepmanDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "")
	legacyDir := filepath.Join(home, ".stepman")
	require.NoError(t, os.MkdirAll(filepath.Join(legacyDir, "step_collections"), 0o755))
	require.NoError(t, EnsureCacheDir())

	require.NoError(t, RemoveLegacyStepmanDir())
	assert.NoDirExists(t, legacyDir)
	assert.DirExists(t, CacheDir())

	require.NoError(t, RemoveLegacyStepmanDir(), "removing a missing dir is not an error")
}

func Test_GivenStepmanDir_WhenGetCollectionDirPathCalled_ThenGoodPathReturned(t *testing.T) {
	// Given
	oldhome := os.Getenv("HOME")
	err := os.Setenv("HOME", givenHomePath)
	defer func() {
		err := os.Setenv("HOME", oldhome)
		require.NoError(t, err)
	}()
	require.NoError(t, err)

	expected := filepath.Join(CacheDir(), "step_collections")

	// When
	actual := GetCollectionsDirPath()

	// Then
	assert.Equal(t, expected, actual)
}

func Test_GivenRoute_WhenGetLibraryBaseDirPathCalled_ThenGoodPathReturned(t *testing.T) {
	// Given
	route := GivenRoute()
	expected := filepath.Join(GetCollectionsDirPath(), route.FolderAlias, "collection")

	// When
	actual := GetLibraryBaseDirPath(route)

	// Then
	assert.Equal(t, expected, actual)
}

func Test_GivenRouteAndStepId_WhenGetStepCollectionDirPath_ThenGoodPathReturned(t *testing.T) {
	// Given
	route := GivenRoute()
	step := givenStepID
	version := givenStepVersion
	expected := filepath.Join(GetLibraryBaseDirPath(route), "steps", step, version)

	// When
	actual := GetStepCollectionDirPath(route, step, version)

	// Then
	assert.Equal(t, expected, actual)
}

func Test_GivenRouteAndStepId_WhenGetStepGlobalInfoPathCalled_ThenGoodPathReturned(t *testing.T) {
	// Given
	route := GivenRoute()
	step := givenStepID
	expected := filepath.Join(GetLibraryBaseDirPath(route), "steps", step, "step-info.yml")

	// When
	actual := GetStepGlobalInfoPath(route, step)

	// Then
	assert.Equal(t, expected, actual)
}
