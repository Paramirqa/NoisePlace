package musicbrainz

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"music-platform/internal/music"
)

const artistSearchLimit = 25

type artistSearchResponse struct {
	Artists []artistResponse `json:"artists"`
}

type artistResponse struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	SortName       string         `json:"sort-name"`
	Country        string         `json:"country"`
	Disambiguation string         `json:"disambiguation"`
	LifeSpan       artistLifeSpan `json:"life-span"`
}

type artistLifeSpan struct {
	Begin string `json:"begin"`
	End   string `json:"end"`
}

// Name returns the provider name.
func (c *Client) Name() string {
	return "musicbrainz"
}

// SearchArtists searches for artists in MusicBrainz.
func (c *Client) SearchArtists(
	ctx context.Context,
	query string,
) ([]music.ArtistSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, music.ErrInvalidRequest
	}

	params := url.Values{}
	params.Set("query", query)
	params.Set("fmt", "json")
	params.Set("limit", fmt.Sprintf("%d", artistSearchLimit))

	var response artistSearchResponse
	if err := c.doJSON(ctx, "artist/", params, &response); err != nil {
		return nil, fmt.Errorf("musicbrainz: search artists: %w", err)
	}

	results := make([]music.ArtistSearchResult, 0, len(response.Artists))
	for _, artist := range response.Artists {
		results = append(results, mapArtistSearchResult(artist))
	}

	return results, nil
}

// GetArtist retrieves an artist by its MusicBrainz ID.
func (c *Client) GetArtist(
	ctx context.Context,
	externalID string,
) (*music.ArtistDetails, error) {
	externalID = strings.TrimSpace(externalID)
	if externalID == "" {
		return nil, music.ErrInvalidRequest
	}

	params := url.Values{}
	params.Set("fmt", "json")

	var response artistResponse
	path := "artist/" + url.PathEscape(externalID)

	if err := c.doJSON(ctx, path, params, &response); err != nil {
		return nil, fmt.Errorf("musicbrainz: get artist: %w", err)
	}

	result := mapArtistDetails(response)
	return &result, nil
}
