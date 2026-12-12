package musicbrainz

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"music-platform/internal/music"
)

const releaseSearchLimit = 25

type releaseSearchResponse struct {
	Releases []releaseResponse `json:"releases"`
}

type releaseResponse struct {
	ID           string         `json:"id"`
	Title        string         `json:"title"`
	Date         string         `json:"date"`
	Country      string         `json:"country"`
	Barcode      string         `json:"barcode"`
	ReleaseGroup releaseGroup   `json:"release-group"`
	ArtistCredit []artistCredit `json:"artist-credit"`
}

type releaseGroup struct {
	PrimaryType string `json:"primary-type"`
}

type artistCredit struct {
	Name       string        `json:"name"`
	JoinPhrase string        `json:"joinphrase"`
	Artist     releaseArtist `json:"artist"`
}

type releaseArtist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SearchReleases searches for releases in MusicBrainz.
func (c *Client) SearchReleases(
	ctx context.Context,
	query string,
	types []music.ReleaseType,
) ([]music.ReleaseSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, music.ErrInvalidRequest
	}

	params := url.Values{}
	params.Set("query", query)
	params.Set("fmt", "json")
	params.Set("limit", fmt.Sprintf("%d", releaseSearchLimit))

	var response releaseSearchResponse
	if err := c.doJSON(ctx, "release/", params, &response); err != nil {
		return nil, fmt.Errorf("musicbrainz: search releases: %w", err)
	}

	results := make([]music.ReleaseSearchResult, 0, len(response.Releases))

	for _, release := range response.Releases {
		result := mapReleaseSearchResult(release)

		if len(types) > 0 && !containsReleaseType(types, result.Type) {
			continue
		}

		results = append(results, result)
	}

	return results, nil
}

// GetRelease retrieves a release by its MusicBrainz ID.
func (c *Client) GetRelease(
	ctx context.Context,
	externalID string,
) (*music.ReleaseDetails, error) {
	externalID = strings.TrimSpace(externalID)
	if externalID == "" {
		return nil, music.ErrInvalidRequest
	}

	params := url.Values{}
	params.Set("fmt", "json")
	params.Set("inc", "artist-credits")

	var response releaseResponse
	path := "release/" + url.PathEscape(externalID)

	if err := c.doJSON(ctx, path, params, &response); err != nil {
		return nil, fmt.Errorf("musicbrainz: get release: %w", err)
	}

	result := mapReleaseDetails(response)
	return &result, nil
}

func containsReleaseType(types []music.ReleaseType, target music.ReleaseType) bool {
	for _, releaseType := range types {
		if releaseType == target {
			return true
		}
	}

	return false
}
