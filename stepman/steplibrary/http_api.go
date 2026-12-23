package steplibrary

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/bitrise-io/bitrise/v3/stepman/internal/httpfetch"
	"github.com/bitrise-io/bitrise/v3/stepman/models"
	"github.com/bitrise-io/bitrise/v3/stepman/steplibrary/steplibindex"
	"github.com/bitrise-io/bitrise/v3/stepman/stepman"
)

// inventoryTimeout caps one inventory read, retries included. A server that
// never answers gets only two attempts within it.
const inventoryTimeout = 60 * time.Second

// HTTPAPI fetches the V2 inventory (step_ids/latest/versions/step-info/step.json)
// over HTTP. The base URLs are mirrors of one inventory: when one is unavailable,
// the next is tried.
type HTTPAPI struct {
	log      stepman.Logger
	baseURLs []string
	fetcher  httpfetch.Client

	// current is the index of the base URL in use. It only moves forward, so an
	// outage costs one round of retries per execution, not one per API call.
	current int
}

func NewHTTPAPI(log stepman.Logger, baseURLs []string, fetcher httpfetch.Client) *HTTPAPI {
	trimmed := make([]string, len(baseURLs))
	for i, baseURL := range baseURLs {
		trimmed[i] = strings.TrimRight(baseURL, "/")
	}
	return &HTTPAPI{
		log:      log,
		baseURLs: trimmed,
		fetcher:  fetcher,
		current:  0,
	}
}

func (h *HTTPAPI) GetAllStepIDs(ctx context.Context) ([]string, error) {
	var out steplibindex.StepIDs
	if err := h.fetchJSON(ctx, steplibindex.StepIDsPath().URL(), &out); err != nil {
		return nil, err
	}
	return out.StepIDs, nil
}

func (h *HTTPAPI) GetLatestStepVersions(ctx context.Context, id string) (steplibindex.LatestPointer, error) {
	p, err := steplibindex.LatestPointerPath(id)
	if err != nil {
		return steplibindex.LatestPointer{}, err
	}
	var out steplibindex.LatestPointer
	if err := h.fetchJSON(ctx, p.URL(), &out); err != nil {
		return steplibindex.LatestPointer{}, err
	}
	return out, nil
}

func (h *HTTPAPI) GetAllStepVersions(ctx context.Context, id string) ([]string, error) {
	p, err := steplibindex.VersionsPath(id)
	if err != nil {
		return nil, err
	}
	var out steplibindex.Versions
	if err := h.fetchJSON(ctx, p.URL(), &out); err != nil {
		return nil, err
	}
	return out.Versions, nil
}

func (h *HTTPAPI) GetStepGroupInfo(ctx context.Context, id string) (steplibindex.StepInfo, error) {
	p, err := steplibindex.StepInfoPath(id)
	if err != nil {
		return steplibindex.StepInfo{}, err
	}
	var out steplibindex.StepInfo
	if err := h.fetchJSON(ctx, p.URL(), &out); err != nil {
		return steplibindex.StepInfo{}, err
	}
	return out, nil
}

func (h *HTTPAPI) GetStepModel(ctx context.Context, step ResolvedStepVersion) (models.StepModel, error) {
	p, err := steplibindex.StepJSONPath(step.ID, step.Version)
	if err != nil {
		return models.StepModel{}, err
	}
	var out models.StepModel
	if err := h.fetchJSON(ctx, p.URL(), &out); err != nil {
		return models.StepModel{}, err
	}
	return out, nil
}

func (h *HTTPAPI) GetStepSourceDownloadLocations(ctx context.Context) ([]models.DownloadLocationModel, error) {
	var out steplibindex.Meta
	if err := h.fetchJSON(ctx, steplibindex.MetaPath().URL(), &out); err != nil {
		return nil, err
	}
	return out.DownloadLocations, nil
}

func (h *HTTPAPI) fetchJSON(ctx context.Context, path string, dst any) error {
	var err error
	for i := h.current; i < len(h.baseURLs); i++ {
		if err = h.fetchJSONFrom(ctx, h.baseURLs[i]+path, dst); err == nil {
			h.current = i
			return nil
		}
		h.log.Warnf("StepLib API request failed: %s", err)
	}
	return err
}

func (h *HTTPAPI) fetchJSONFrom(ctx context.Context, url string, dst any) (err error) {
	ctx, cancel := context.WithTimeout(ctx, inventoryTimeout)
	defer cancel()

	body, err := h.fetcher.Get(ctx, url)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := body.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close response body for %s: %w", url, cerr)
		}
	}()
	if derr := json.NewDecoder(body).Decode(dst); derr != nil {
		return fmt.Errorf("decode %s: %w", url, derr)
	}
	return nil
}
