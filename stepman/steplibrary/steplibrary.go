package steplibrary

import (
	"context"
	"fmt"

	"github.com/bitrise-io/bitrise/v3/stepman/internal/httpfetch"
	"github.com/bitrise-io/bitrise/v3/stepman/models"
	"github.com/bitrise-io/bitrise/v3/stepman/stepid"
	"github.com/bitrise-io/bitrise/v3/stepman/stepman"
)

// Inventory is one StepLib V2 inventory, served by one or more mirrors.
type Inventory struct {
	// Name identifies the StepLib in errors and in StepInfoModel.Library,
	// whichever mirror served the data.
	Name string
	// URLs are the base URLs of the mirrors, tried in order.
	URLs []string
}

// Client reads a StepLib V2 inventory. It is a handle, not a resource: copying
// one is cheap and safe, and every copy talks to the same inventory over the
// same HTTP client. Any state added later (a response cache, say) must sit
// behind a pointer or an interface so copies keep sharing it - a mutex or a
// bare map field would break that, and go vet only catches the mutex.
type Client struct {
	log           stepman.Logger
	inventoryName string
	api           API
}

func New(log stepman.Logger, inventory Inventory, fetcher httpfetch.Client) Client {
	return Client{
		log:           log,
		inventoryName: inventory.Name,
		api:           NewHTTPAPI(log, inventory.URLs, fetcher),
	}
}

func (c Client) FetchStepMetadata(ctx context.Context, stepRef stepid.CanonicalID) (models.StepInfoModel, error) {
	stepInfo, resolved, err := c.getStepVersionInfo(ctx, stepRef.IDorURI, stepRef.Version)
	if err != nil {
		return models.StepInfoModel{}, fmt.Errorf("resolve step version: %w", err)
	}

	stepModel, err := c.api.GetStepModel(ctx, resolved)
	if err != nil {
		return models.StepInfoModel{}, fmt.Errorf("fetch step definition: %w", err)
	}
	stepInfo.Step = stepModel

	return stepInfo, nil
}

// StepSourceDownloadLocations returns a priority order of step source zip download locations
func (c Client) StepSourceDownloadLocations(ctx context.Context, id, version, sourceGit string) ([]models.DownloadLocationModel, error) {
	bases, err := c.api.GetStepSourceDownloadLocations(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch download locations: %w", err)
	}
	return models.BuildStepSourceDownloadLocations(bases, id, version, sourceGit)
}
