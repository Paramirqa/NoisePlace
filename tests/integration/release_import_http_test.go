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

type releaseImportHTTPResult struct {
	details *music.ReleaseDetails
	err     error
}

type releaseImportHTTPProvider struct {
	results map[string]releaseImportHTTPResult
	calls   map[string]int
}

func (p *releaseImportHTTPProvider) GetRelease(
	_ context.Context,
	externalID string,
) (*music.ReleaseDetails, error) {
	p.calls[externalID]++

	result, ok := p.results[externalID]
	if !ok {
		return nil, music.ErrNotFound
	}

	return result.details, result.err
}

func TestReleaseImportHTTPIntegration(t *testing.T) {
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

	artistID := uniqueArtistImportID(t)
	releaseID := uniqueArtistImportID(t)
	missingArtistReleaseID := uniqueArtistImportID(t)
	notFoundID := uniqueArtistImportID(t)
	unavailableID := uniqueArtistImportID(t)

	artistProvider := &artistImportHTTPProvider{
		results: map[string]artistImportHTTPResult{
			artistID: {
				details: &music.ArtistDetails{
					ExternalID: artistID,
					Name:       "Release HTTP Test Artist",
					SortName:   "Artist, Release HTTP Test",
				},
			},
		},
		calls: make(map[string]int),
	}

	releaseProvider := &releaseImportHTTPProvider{
		results: map[string]releaseImportHTTPResult{
			releaseID: {
				details: &music.ReleaseDetails{
					ExternalID: releaseID,
					Title:      "HTTP Imported Release",
					Type:       music.ReleaseTypeAlbum,
					Date:       "2026-06-15",
					ArtistCredits: []music.ReleaseArtistCredit{
						{
							ExternalID: artistID,
							Name:       "Release HTTP Test Artist",
							Position:   0,
						},
					},
				},
			},
			missingArtistReleaseID: {
				details: &music.ReleaseDetails{
					ExternalID: missingArtistReleaseID,
					Title:      "Release With Missing Artist",
					Type:       music.ReleaseTypeEP,
					ArtistCredits: []music.ReleaseArtistCredit{
						{
							ExternalID: uniqueArtistImportID(t),
							Name:       "Not Imported Artist",
							Position:   0,
						},
					},
				},
			},
			notFoundID: {
				err: music.ErrNotFound,
			},
			unavailableID: {
				err: music.ErrUnavailable,
			},
		},
		calls: make(map[string]int),
	}

	server := httptest.NewServer(
		apihttp.NewRouterWithProviders(
			db,
			testJWTSecret,
			artistProvider,
			releaseProvider,
		),
	)
	t.Cleanup(server.Close)

	userToken, userID := registerCatalogTestUser(t, server.URL)

	const artistEndpoint = "/api/v1/artists/import/musicbrainz"
	const releaseEndpoint = "/api/v1/releases/import/musicbrainz"

	t.Run("requires_authentication", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPost,
			releaseEndpoint,
			map[string]string{"musicbrainz_id": releaseID},
			"",
		)
		assertCatalogStatus(t, response, http.StatusUnauthorized)
	})

	t.Run("requires_admin", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPost,
			releaseEndpoint,
			map[string]string{"musicbrainz_id": releaseID},
			userToken,
		)
		assertCatalogStatus(t, response, http.StatusForbidden)
	})

	if releaseProvider.calls[releaseID] != 0 {
		t.Fatalf(
			"provider must not be called for unauthorized requests, got %d calls",
			releaseProvider.calls[releaseID],
		)
	}

	if _, err := db.Exec(
		ctx,
		`UPDATE users SET role = 'admin' WHERE id = $1`,
		userID,
	); err != nil {
		t.Fatalf("promote test user to admin: %v", err)
	}

	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`
				DELETE FROM releases
				WHERE id IN (
					SELECT release_id
					FROM release_external_ids
					WHERE source = 'musicbrainz'
					  AND external_id = ANY($1)
				)
			`,
			[]string{
				releaseID,
				missingArtistReleaseID,
				notFoundID,
				unavailableID,
			},
		)
		if err != nil {
			t.Errorf("delete imported test releases: %v", err)
		}

		_, err = db.Exec(
			context.Background(),
			`
				DELETE FROM artists
				WHERE id IN (
					SELECT artist_id
					FROM artist_external_ids
					WHERE source = 'musicbrainz'
					  AND external_id = $1
				)
			`,
			artistID,
		)
		if err != nil {
			t.Errorf("delete imported test artist: %v", err)
		}
	})

	adminRequest := func(externalID string) httpResponse {
		t.Helper()

		return requestJSON(
			t,
			server.URL,
			http.MethodPost,
			releaseEndpoint,
			map[string]string{"musicbrainz_id": externalID},
			userToken,
		)
	}

	t.Run("successful_import_returns_created", func(t *testing.T) {
		artistResponse := requestJSON(
			t,
			server.URL,
			http.MethodPost,
			artistEndpoint,
			map[string]string{"musicbrainz_id": artistID},
			userToken,
		)
		assertCatalogStatus(t, artistResponse, http.StatusCreated)

		response := adminRequest(releaseID)
		assertCatalogStatus(t, response, http.StatusCreated)

		var release struct {
			ID          int64  `json:"id"`
			Title       string `json:"title"`
			ReleaseType string `json:"release_type"`
		}
		if err := json.Unmarshal(response.Body, &release); err != nil {
			t.Fatalf("decode imported release: %v; body: %s", err, response.Body)
		}

		if release.ID <= 0 {
			t.Fatalf("expected positive release ID, got %d", release.ID)
		}
		if release.Title != "HTTP Imported Release" {
			t.Errorf("unexpected release title: %q", release.Title)
		}
		if release.ReleaseType != "album" {
			t.Errorf("release type = %q, want album", release.ReleaseType)
		}

		var storedExternalID string
		err := db.QueryRow(
			ctx,
			`
				SELECT external_id
				FROM release_external_ids
				WHERE release_id = $1 AND source = 'musicbrainz'
			`,
			release.ID,
		).Scan(&storedExternalID)
		if err != nil {
			t.Fatalf("get stored release external ID: %v", err)
		}
		if storedExternalID != releaseID {
			t.Errorf(
				"expected external ID %q, got %q",
				releaseID,
				storedExternalID,
			)
		}

		var linkedArtistID int64
		var role string
		var position int
		err = db.QueryRow(
			ctx,
			`
				SELECT artist_id, role, position
				FROM release_artists
				WHERE release_id = $1
			`,
			release.ID,
		).Scan(&linkedArtistID, &role, &position)
		if err != nil {
			t.Fatalf("get release artist link: %v", err)
		}

		if role != "primary" {
			t.Errorf("artist role = %q, want primary", role)
		}
		if position != 0 {
			t.Errorf("artist position = %d, want 0", position)
		}

		var expectedArtistID int64
		err = db.QueryRow(
			ctx,
			`
				SELECT artist_id
				FROM artist_external_ids
				WHERE source = 'musicbrainz' AND external_id = $1
			`,
			artistID,
		).Scan(&expectedArtistID)
		if err != nil {
			t.Fatalf("get expected artist ID: %v", err)
		}
		if linkedArtistID != expectedArtistID {
			t.Errorf(
				"linked artist ID = %d, want %d",
				linkedArtistID,
				expectedArtistID,
			)
		}
	})

	t.Run("repeated_import_returns_ok", func(t *testing.T) {
		response := adminRequest(releaseID)
		assertCatalogStatus(t, response, http.StatusOK)

		if releaseProvider.calls[releaseID] != 1 {
			t.Errorf(
				"expected provider to be called once, got %d",
				releaseProvider.calls[releaseID],
			)
		}
	})

	t.Run("missing_artist_returns_conflict", func(t *testing.T) {
		response := adminRequest(missingArtistReleaseID)
		assertCatalogStatus(t, response, http.StatusConflict)

		if releaseProvider.calls[missingArtistReleaseID] != 1 {
			t.Errorf(
				"expected one provider call, got %d",
				releaseProvider.calls[missingArtistReleaseID],
			)
		}

		var count int
		err := db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM release_external_ids
				WHERE source = 'musicbrainz' AND external_id = $1
			`,
			missingArtistReleaseID,
		).Scan(&count)
		if err != nil {
			t.Fatalf("check release external ID mapping: %v", err)
		}
		if count != 0 {
			t.Errorf("expected no release mapping, got %d", count)
		}
	})

	t.Run("unknown_musicbrainz_release_returns_not_found", func(t *testing.T) {
		response := adminRequest(notFoundID)
		assertCatalogStatus(t, response, http.StatusNotFound)

		if releaseProvider.calls[notFoundID] != 1 {
			t.Errorf(
				"expected one provider call, got %d",
				releaseProvider.calls[notFoundID],
			)
		}
	})

	t.Run("provider_unavailable_returns_service_unavailable", func(t *testing.T) {
		response := adminRequest(unavailableID)
		assertCatalogStatus(t, response, http.StatusServiceUnavailable)

		if releaseProvider.calls[unavailableID] != 1 {
			t.Errorf(
				"expected one provider call, got %d",
				releaseProvider.calls[unavailableID],
			)
		}
	})

	t.Run("empty_musicbrainz_id_returns_bad_request", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPost,
			releaseEndpoint,
			map[string]string{"musicbrainz_id": " "},
			userToken,
		)
		assertCatalogStatus(t, response, http.StatusBadRequest)
	})

	t.Run("invalid_musicbrainz_id_returns_bad_request", func(t *testing.T) {
		response := adminRequest("not-a-uuid")
		assertCatalogStatus(t, response, http.StatusBadRequest)

		if releaseProvider.calls["not-a-uuid"] != 0 {
			t.Error("provider must not be called for an invalid UUID")
		}
	})
}
