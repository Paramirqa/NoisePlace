package musicbrainz

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"music-platform/internal/music"
)

const (
	minSearchLimit = 1
	maxSearchLimit = 100
)

// SearchArtistsPage searches for artists in MusicBrainz with pagination.
func (c *Client) SearchArtistsPage(
	ctx context.Context,
	query string,
	limit int,
	offset int,
) (music.ArtistSearchPage, error) {
	query = strings.TrimSpace(query)

	if query == "" || !validSearchPagination(limit, offset) {
		return music.ArtistSearchPage{}, music.ErrInvalidRequest
	}

	params := url.Values{}
	params.Set("query", query)
	params.Set("fmt", "json")
	params.Set("limit", fmt.Sprintf("%d", limit))
	params.Set("offset", fmt.Sprintf("%d", offset))

	var response struct {
		Count   int              `json:"count"`
		Offset  int              `json:"offset"`
		Artists []artistResponse `json:"artists"`
	}

	if err := c.doJSON(ctx, "artist/", params, &response); err != nil {
		return music.ArtistSearchPage{}, fmt.Errorf(
			"musicbrainz: search artists: %w",
			err,
		)
	}

	items := make([]music.ArtistSearchResult, 0, len(response.Artists))
	for _, artist := range response.Artists {
		items = append(items, mapArtistSearchResult(artist))
	}

	return music.ArtistSearchPage{
		Items:  items,
		Total:  response.Count,
		Limit:  limit,
		Offset: offset,
	}, nil
}

// SearchReleasesPage searches for releases in MusicBrainz with pagination.
func (c *Client) SearchReleasesPage(
	ctx context.Context,
	query string,
	limit int,
	offset int,
) (music.ReleaseSearchPage, error) {
	query = strings.TrimSpace(query)

	if query == "" || !validSearchPagination(limit, offset) {
		return music.ReleaseSearchPage{}, music.ErrInvalidRequest
	}

	params := url.Values{}
	params.Set("query", query)
	params.Set("fmt", "json")
	params.Set("limit", fmt.Sprintf("%d", limit))
	params.Set("offset", fmt.Sprintf("%d", offset))

	var response struct {
		Count    int               `json:"count"`
		Offset   int               `json:"offset"`
		Releases []releaseResponse `json:"releases"`
	}

	if err := c.doJSON(ctx, "release/", params, &response); err != nil {
		return music.ReleaseSearchPage{}, fmt.Errorf(
			"musicbrainz: search releases: %w",
			err,
		)
	}

	items := make([]music.ReleaseSearchResult, 0, len(response.Releases))
	for _, release := range response.Releases {
		items = append(items, mapReleaseSearchResult(release))
	}

	return music.ReleaseSearchPage{
		Items:  items,
		Total:  response.Count,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func validSearchPagination(limit, offset int) bool {
	return limit >= minSearchLimit &&
		limit <= maxSearchLimit &&
		offset >= 0
}
