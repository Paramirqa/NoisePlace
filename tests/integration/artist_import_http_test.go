package integration

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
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

type artistImportHTTPResult struct {
	details *music.ArtistDetails
	err     error
}

type artistImportHTTPProvider struct {
	results map[string]artistImportHTTPResult
	calls   map[string]int
}

func (p *artistImportHTTPProvider) GetArtist(
	_ context.Context,
	externalID string,
) (*music.ArtistDetails, error) {
	p.calls[externalID]++

	result, ok := p.results[externalID]
	if !ok {
		return nil, music.ErrNotFound
	}

	return result.details, result.err
}

func TestArtistImportHTTPIntegration(t *testing.T) {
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

	successID := uniqueArtistImportID(t)
	notFoundID := uniqueArtistImportID(t)
	unavailableID := uniqueArtistImportID(t)

	provider := &artistImportHTTPProvider{
		results: map[string]artistImportHTTPResult{
			successID: {
				details: &music.ArtistDetails{
					ExternalID: successID,
					Name:       "HTTP Imported Artist",
					SortName:   "Artist, HTTP Imported",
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
		apihttp.NewRouterWithArtistProvider(db, testJWTSecret, provider),
	)
	t.Cleanup(server.Close)

	userToken, userID := registerCatalogTestUser(t, server.URL)

	const endpoint = "/api/v1/artists/import/musicbrainz"

	t.Run("requires_authentication", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPost,
			endpoint,
			map[string]string{"musicbrainz_id": successID},
			"",
		)
		assertCatalogStatus(t, response, http.StatusUnauthorized)
	})

	t.Run("requires_admin", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPost,
			endpoint,
			map[string]string{"musicbrainz_id": successID},
			userToken,
		)
		assertCatalogStatus(t, response, http.StatusForbidden)
	})

	if provider.calls[successID] != 0 {
		t.Fatalf(
			"provider must not be called for unauthorized requests, got %d calls",
			provider.calls[successID],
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
				DELETE FROM artists
				WHERE id IN (
					SELECT artist_id
					FROM artist_external_ids
					WHERE source = 'musicbrainz'
					  AND external_id = ANY($1)
				)
			`,
			[]string{successID, notFoundID, unavailableID},
		)
		if err != nil {
			t.Errorf("delete imported test artists: %v", err)
		}
	})

	adminRequest := func(externalID string) httpResponse {
		t.Helper()

		return requestJSON(
			t,
			server.URL,
			http.MethodPost,
			endpoint,
			map[string]string{"musicbrainz_id": externalID},
			userToken,
		)
	}

	t.Run("successful_import_returns_created", func(t *testing.T) {
		response := adminRequest(successID)
		assertCatalogStatus(t, response, http.StatusCreated)

		var artist struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal(response.Body, &artist); err != nil {
			t.Fatalf("decode imported artist: %v; body: %s", err, response.Body)
		}

		if artist.ID <= 0 {
			t.Fatalf("expected positive artist ID, got %d", artist.ID)
		}
		if artist.Name != "HTTP Imported Artist" {
			t.Errorf("unexpected artist name: %q", artist.Name)
		}

		var storedExternalID string
		err := db.QueryRow(
			ctx,
			`
				SELECT external_id
				FROM artist_external_ids
				WHERE artist_id = $1 AND source = 'musicbrainz'
			`,
			artist.ID,
		).Scan(&storedExternalID)
		if err != nil {
			t.Fatalf("get stored external ID: %v", err)
		}
		if storedExternalID != successID {
			t.Errorf(
				"expected external ID %q, got %q",
				successID,
				storedExternalID,
			)
		}
	})

	t.Run("repeated_import_returns_ok", func(t *testing.T) {
		response := adminRequest(successID)
		assertCatalogStatus(t, response, http.StatusOK)

		if provider.calls[successID] != 1 {
			t.Errorf(
				"expected provider to be called once, got %d",
				provider.calls[successID],
			)
		}
	})

	t.Run("unknown_musicbrainz_artist_returns_not_found", func(t *testing.T) {
		response := adminRequest(notFoundID)
		assertCatalogStatus(t, response, http.StatusNotFound)

		if provider.calls[notFoundID] != 1 {
			t.Errorf(
				"expected one provider call, got %d",
				provider.calls[notFoundID],
			)
		}

		var count int
		err := db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM artist_external_ids
				WHERE source = 'musicbrainz' AND external_id = $1
			`,
			notFoundID,
		).Scan(&count)
		if err != nil {
			t.Fatalf("check external ID mapping: %v", err)
		}
		if count != 0 {
			t.Errorf("expected no external ID mapping, got %d", count)
		}
	})

	t.Run("provider_unavailable_returns_service_unavailable", func(t *testing.T) {
		response := adminRequest(unavailableID)
		assertCatalogStatus(t, response, http.StatusServiceUnavailable)

		if provider.calls[unavailableID] != 1 {
			t.Errorf(
				"expected one provider call, got %d",
				provider.calls[unavailableID],
			)
		}

		var count int
		err := db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM artist_external_ids
				WHERE source = 'musicbrainz' AND external_id = $1
			`,
			unavailableID,
		).Scan(&count)
		if err != nil {
			t.Fatalf("check external ID mapping: %v", err)
		}
		if count != 0 {
			t.Errorf("expected no external ID mapping, got %d", count)
		}
	})

	t.Run("empty_musicbrainz_id_returns_bad_request", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPost,
			endpoint,
			map[string]string{"musicbrainz_id": " "},
			userToken,
		)
		assertCatalogStatus(t, response, http.StatusBadRequest)
	})
	t.Run("invalid_musicbrainz_id_returns_bad_request", func(t *testing.T) {
		beforeCalls := provider.calls["not-a-uuid"]

		response := adminRequest("not-a-uuid")
		assertCatalogStatus(t, response, http.StatusBadRequest)

		if provider.calls["not-a-uuid"] != beforeCalls {
			t.Error("provider must not be called for an invalid UUID")
		}
	})
}

func uniqueArtistImportID(t *testing.T) string {
	t.Helper()

	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		t.Fatalf("generate unique external ID: %v", err)
	}

	// Set UUID version 4 and RFC 4122 variant bits.
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80

	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		value[0:4],
		value[4:6],
		value[6:8],
		value[8:10],
		value[10:16],
	)
}
