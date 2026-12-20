package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"music-platform/internal/database"
	apihttp "music-platform/internal/http"
	"music-platform/internal/music"
)

type musicBrainzSearchHTTPProvider struct {
	artistPage  music.ArtistSearchPage
	releasePage music.ReleaseSearchPage

	artistCalls  int
	releaseCalls int

	artistQuery   string
	releaseQuery  string
	artistLimit   int
	releaseLimit  int
	artistOffset  int
	releaseOffset int
}

func (p *musicBrainzSearchHTTPProvider) SearchArtistsPage(
	_ context.Context,
	query string,
	limit int,
	offset int,
) (music.ArtistSearchPage, error) {
	p.artistCalls++
	p.artistQuery = query
	p.artistLimit = limit
	p.artistOffset = offset

	return p.artistPage, nil
}

func (p *musicBrainzSearchHTTPProvider) SearchReleasesPage(
	_ context.Context,
	query string,
	limit int,
	offset int,
) (music.ReleaseSearchPage, error) {
	p.releaseCalls++
	p.releaseQuery = query
	p.releaseLimit = limit
	p.releaseOffset = offset

	return p.releasePage, nil
}
func (p *musicBrainzSearchHTTPProvider) GetArtist(
	_ context.Context,
	_ string,
) (*music.ArtistDetails, error) {
	return nil, music.ErrNotFound
}

func (p *musicBrainzSearchHTTPProvider) GetRelease(
	_ context.Context,
	_ string,
) (*music.ReleaseDetails, error) {
	return nil, music.ErrNotFound
}
func TestMusicBrainzSearchHTTPIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping integration tests")
	}

	parsedURL, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}

	dbName := strings.TrimPrefix(parsedURL.Path, "/")
	if dbName == "" || !strings.HasSuffix(dbName, "_test") {
		t.Fatalf("refusing to run integration tests against database %q", dbName)
	}

	ctx := context.Background()

	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(db.Close)

	provider := &musicBrainzSearchHTTPProvider{
		artistPage: music.ArtistSearchPage{
			Items: []music.ArtistSearchResult{
				{
					ExternalID:     "b10bbbfc-cf9e-42e0-be17-e2c3e1d2600d",
					Name:           "The Beatles",
					SortName:       "Beatles, The",
					Country:        "GB",
					Disambiguation: "British rock band",
				},
			},
			Total:  42,
			Limit:  10,
			Offset: 5,
		},
		releasePage: music.ReleaseSearchPage{
			Items: []music.ReleaseSearchResult{
				{
					ExternalID: "b84ee2e5-7f5c-4a2c-8e7b-5a3d7b9f1a11",
					Title:      "Abbey Road",
					Type:       music.ReleaseTypeAlbum,
					Date:       "1969-09-26",
					Country:    "GB",
					ArtistCredits: []music.ReleaseArtistCredit{
						{
							ExternalID: "b10bbbfc-cf9e-42e0-be17-e2c3e1d2600d",
							Name:       "The Beatles",
							JoinPhrase: "",
							Position:   0,
						},
					},
				},
			},
			Total:  17,
			Limit:  20,
			Offset: 0,
		},
	}

	server := httptest.NewServer(
		apihttp.NewRouterWithProviders(
			db,
			testJWTSecret,
			provider,
			nil,
		),
	)
	t.Cleanup(server.Close)

	userToken, userID := registerCatalogTestUser(t, server.URL)

	const artistsEndpoint = "/api/v1/musicbrainz/artists/search"
	const releasesEndpoint = "/api/v1/musicbrainz/releases/search"

	// Requests without authentication must be rejected.
	for _, endpoint := range []string{artistsEndpoint, releasesEndpoint} {
		t.Run("requires_authentication_"+strings.ReplaceAll(endpoint, "/", "_"), func(t *testing.T) {
			response := requestJSON(
				t,
				server.URL,
				http.MethodGet,
				endpoint+"?q=Beatles",
				nil,
				"",
			)
			assertCatalogStatus(t, response, http.StatusUnauthorized)
		})
	}

	// Regular users must not be allowed to search MusicBrainz.
	for _, endpoint := range []string{artistsEndpoint, releasesEndpoint} {
		t.Run("requires_admin_"+strings.ReplaceAll(endpoint, "/", "_"), func(t *testing.T) {
			response := requestJSON(
				t,
				server.URL,
				http.MethodGet,
				endpoint+"?q=Beatles",
				nil,
				userToken,
			)
			assertCatalogStatus(t, response, http.StatusForbidden)
		})
	}

	if provider.artistCalls != 0 || provider.releaseCalls != 0 {
		t.Fatal("provider must not be called for unauthorized requests")
	}

	if _, err := db.Exec(
		ctx,
		`UPDATE users SET role = 'admin' WHERE id = $1`,
		userID,
	); err != nil {
		t.Fatalf("promote test user to admin: %v", err)
	}

	adminRequest := func(path string) httpResponse {
		t.Helper()

		return requestJSON(
			t,
			server.URL,
			http.MethodGet,
			path,
			nil,
			userToken,
		)
	}

	t.Run("search_artists_returns_paginated_results", func(t *testing.T) {
		response := adminRequest(
			artistsEndpoint + "?q=" + url.QueryEscape("  Beatles  ") + "&limit=10&offset=5",
		)
		assertCatalogStatus(t, response, http.StatusOK)

		var result struct {
			Items []struct {
				ExternalID     string `json:"external_id"`
				Name           string `json:"name"`
				SortName       string `json:"sort_name"`
				Country        string `json:"country"`
				Disambiguation string `json:"disambiguation"`
			} `json:"items"`
			Total  int `json:"total"`
			Limit  int `json:"limit"`
			Offset int `json:"offset"`
		}

		if err := json.Unmarshal(response.Body, &result); err != nil {
			t.Fatalf("decode artist search response: %v; body: %s", err, response.Body)
		}

		if len(result.Items) != 1 {
			t.Fatalf("expected 1 artist, got %d", len(result.Items))
		}

		artist := result.Items[0]
		if artist.Name != "The Beatles" {
			t.Errorf("artist name = %q, want The Beatles", artist.Name)
		}
		if artist.ExternalID == "" {
			t.Error("artist external_id must not be empty")
		}
		if artist.SortName != "Beatles, The" {
			t.Errorf("artist sort_name = %q", artist.SortName)
		}
		if artist.Country != "GB" {
			t.Errorf("artist country = %q, want GB", artist.Country)
		}
		if artist.Disambiguation != "British rock band" {
			t.Errorf("unexpected artist disambiguation: %q", artist.Disambiguation)
		}

		if result.Total != 42 || result.Limit != 10 || result.Offset != 5 {
			t.Errorf(
				"unexpected pagination: total=%d limit=%d offset=%d",
				result.Total,
				result.Limit,
				result.Offset,
			)
		}

		if provider.artistQuery != "Beatles" {
			t.Errorf("provider query = %q, want Beatles", provider.artistQuery)
		}
		if provider.artistLimit != 10 || provider.artistOffset != 5 {
			t.Errorf(
				"provider pagination = limit %d offset %d, want 10 and 5",
				provider.artistLimit,
				provider.artistOffset,
			)
		}
	})

	t.Run("search_releases_returns_artist_credits", func(t *testing.T) {
		response := adminRequest(releasesEndpoint + "?q=Abbey+Road")
		assertCatalogStatus(t, response, http.StatusOK)

		var result struct {
			Items []struct {
				ExternalID    string `json:"external_id"`
				Title         string `json:"title"`
				Type          string `json:"type"`
				Date          string `json:"date"`
				Country       string `json:"country"`
				ArtistCredits []struct {
					ExternalID string `json:"external_id"`
					Name       string `json:"name"`
					JoinPhrase string `json:"join_phrase"`
					Position   int    `json:"position"`
				} `json:"artist_credits"`
			} `json:"items"`
			Total  int `json:"total"`
			Limit  int `json:"limit"`
			Offset int `json:"offset"`
		}

		if err := json.Unmarshal(response.Body, &result); err != nil {
			t.Fatalf("decode release search response: %v; body: %s", err, response.Body)
		}

		if len(result.Items) != 1 {
			t.Fatalf("expected 1 release, got %d", len(result.Items))
		}

		release := result.Items[0]
		if release.Title != "Abbey Road" {
			t.Errorf("release title = %q", release.Title)
		}
		if release.Type != string(music.ReleaseTypeAlbum) {
			t.Errorf("release type = %q", release.Type)
		}
		if release.Date != "1969-09-26" {
			t.Errorf("release date = %q", release.Date)
		}
		if release.Country != "GB" {
			t.Errorf("release country = %q", release.Country)
		}

		if len(release.ArtistCredits) != 1 {
			t.Fatalf("expected 1 artist credit, got %d", len(release.ArtistCredits))
		}
		if release.ArtistCredits[0].Name != "The Beatles" {
			t.Errorf("artist credit name = %q", release.ArtistCredits[0].Name)
		}
		if release.ArtistCredits[0].Position != 0 {
			t.Errorf("artist credit position = %d", release.ArtistCredits[0].Position)
		}

		if result.Total != 17 || result.Limit != 20 || result.Offset != 0 {
			t.Errorf(
				"unexpected pagination: total=%d limit=%d offset=%d",
				result.Total,
				result.Limit,
				result.Offset,
			)
		}

		if provider.releaseQuery != "Abbey Road" {
			t.Errorf("provider query = %q, want Abbey Road", provider.releaseQuery)
		}
		if provider.releaseLimit != 20 || provider.releaseOffset != 0 {
			t.Errorf(
				"provider pagination = limit %d offset %d, want defaults 20 and 0",
				provider.releaseLimit,
				provider.releaseOffset,
			)
		}
	})

	t.Run("empty_search_results_return_empty_items", func(t *testing.T) {
		provider.artistPage = music.ArtistSearchPage{
			Items:  []music.ArtistSearchResult{},
			Total:  0,
			Limit:  20,
			Offset: 0,
		}
		provider.releasePage = music.ReleaseSearchPage{
			Items:  []music.ReleaseSearchResult{},
			Total:  0,
			Limit:  20,
			Offset: 0,
		}

		for _, endpoint := range []string{artistsEndpoint, releasesEndpoint} {
			response := adminRequest(endpoint + "?q=NoSuchMusicBrainzEntity")
			assertCatalogStatus(t, response, http.StatusOK)

			var result struct {
				Items []json.RawMessage `json:"items"`
				Total int               `json:"total"`
			}
			if err := json.Unmarshal(response.Body, &result); err != nil {
				t.Fatalf("decode empty search response: %v; body: %s", err, response.Body)
			}
			if len(result.Items) != 0 || result.Total != 0 {
				t.Errorf(
					"expected empty result, got %d items and total %d",
					len(result.Items),
					result.Total,
				)
			}
		}
	})

	t.Run("search_does_not_modify_local_catalog", func(t *testing.T) {
		var artistsBefore int64
		var releasesBefore int64

		if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM artists`).Scan(&artistsBefore); err != nil {
			t.Fatalf("count artists before search: %v", err)
		}
		if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM releases`).Scan(&releasesBefore); err != nil {
			t.Fatalf("count releases before search: %v", err)
		}

		response := adminRequest(artistsEndpoint + "?q=Catalog+Mutation+Check")
		assertCatalogStatus(t, response, http.StatusOK)

		response = adminRequest(releasesEndpoint + "?q=Catalog+Mutation+Check")
		assertCatalogStatus(t, response, http.StatusOK)

		var artistsAfter int64
		var releasesAfter int64

		if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM artists`).Scan(&artistsAfter); err != nil {
			t.Fatalf("count artists after search: %v", err)
		}
		if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM releases`).Scan(&releasesAfter); err != nil {
			t.Fatalf("count releases after search: %v", err)
		}

		if artistsAfter != artistsBefore {
			t.Errorf("artist count changed after search: before=%d after=%d", artistsBefore, artistsAfter)
		}
		if releasesAfter != releasesBefore {
			t.Errorf("release count changed after search: before=%d after=%d", releasesBefore, releasesAfter)
		}
	})
}
