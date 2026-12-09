package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"music-platform/internal/database"
	apihttp "music-platform/internal/http"
)

func TestArtistDiscographyIntegration(t *testing.T) {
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

	server := httptest.NewServer(apihttp.NewRouter(db, testJWTSecret))
	t.Cleanup(server.Close)

	var artistID int64
	err = db.QueryRow(ctx, `
		INSERT INTO artists (name, normalized_name)
		VALUES ('Discography Test Artist', 'discography test artist')
		RETURNING id
	`).Scan(&artistID)
	if err != nil {
		t.Fatalf("create test artist: %v", err)
	}

	t.Cleanup(func() {
		_, err := db.Exec(context.Background(),
			`DELETE FROM artists WHERE id = $1`, artistID)
		if err != nil {
			t.Errorf("delete test artist: %v", err)
		}
	})

	var emptyArtistID int64
	err = db.QueryRow(ctx, `
		INSERT INTO artists (name, normalized_name)
		VALUES ('Discography Empty Artist', 'discography empty artist')
		RETURNING id
	`).Scan(&emptyArtistID)
	if err != nil {
		t.Fatalf("create empty test artist: %v", err)
	}

	t.Cleanup(func() {
		_, err := db.Exec(context.Background(),
			`DELETE FROM artists WHERE id = $1`, emptyArtistID)
		if err != nil {
			t.Errorf("delete empty test artist: %v", err)
		}
	})

	releases := []struct {
		title string
		date  any
	}{
		{
			title: "Discography Release Old",
			date:  time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			title: "Discography Release New",
			date:  time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			title: "Discography Release Middle",
			date:  time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			title: "Discography Release Undated",
			date:  nil,
		},
	}

	var releaseIDs []int64

	t.Cleanup(func() {
		if len(releaseIDs) == 0 {
			return
		}

		_, err := db.Exec(context.Background(),
			`DELETE FROM releases WHERE id = ANY($1)`, releaseIDs)
		if err != nil {
			t.Errorf("delete test releases: %v", err)
		}
	})

	for _, release := range releases {
		var id int64
		err := db.QueryRow(ctx, `
			INSERT INTO releases (title, release_type, release_date)
			VALUES ($1, 'album', $2)
			RETURNING id
		`, release.title, release.date).Scan(&id)
		if err != nil {
			t.Fatalf("create test release %q: %v", release.title, err)
		}

		releaseIDs = append(releaseIDs, id)

		_, err = db.Exec(ctx, `
			INSERT INTO release_artists (release_id, artist_id, role, position)
			VALUES ($1, $2, 'primary', 0)
		`, id, artistID)
		if err != nil {
			t.Fatalf("link release %d to artist: %v", id, err)
		}
	}

	endpoint := fmt.Sprintf("/api/v1/artists/%d/releases", artistID)

	t.Run("public_without_authentication", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			endpoint,
			nil,
			"",
		)
		assertCatalogStatus(t, response, http.StatusOK)
	})

	t.Run("pagination_and_total", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			endpoint+"?limit=2&offset=0",
			nil,
			"",
		)
		assertCatalogStatus(t, response, http.StatusOK)

		var result catalogListResponse
		if err := json.Unmarshal(response.Body, &result); err != nil {
			t.Fatalf("decode response: %v; body: %s", err, response.Body)
		}

		if len(result.Items) != 2 || result.Total != 4 {
			t.Fatalf(
				"expected 2 items and total 4, got %d and %d",
				len(result.Items),
				result.Total,
			)
		}

		if result.Limit != 2 || result.Offset != 0 {
			t.Errorf("unexpected pagination metadata: %+v", result)
		}

		secondPage := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			endpoint+"?limit=2&offset=2",
			nil,
			"",
		)
		assertCatalogStatus(t, secondPage, http.StatusOK)

		var secondPageResult catalogListResponse
		if err := json.Unmarshal(secondPage.Body, &secondPageResult); err != nil {
			t.Fatalf("decode second page response: %v; body: %s",
				err, secondPage.Body)
		}

		if len(secondPageResult.Items) != 2 || secondPageResult.Total != 4 {
			t.Errorf(
				"expected 2 items and total 4 on second page, got %d and %d",
				len(secondPageResult.Items),
				secondPageResult.Total,
			)
		}

		if secondPageResult.Limit != 2 || secondPageResult.Offset != 2 {
			t.Errorf("unexpected second page metadata: %+v", secondPageResult)
		}
	})

	t.Run("release_order", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			endpoint,
			nil,
			"",
		)
		assertCatalogStatus(t, response, http.StatusOK)

		var result struct {
			Items []struct {
				Title string `json:"title"`
			} `json:"items"`
		}

		if err := json.Unmarshal(response.Body, &result); err != nil {
			t.Fatalf("decode response: %v; body: %s", err, response.Body)
		}

		expected := []string{
			"Discography Release New",
			"Discography Release Middle",
			"Discography Release Old",
			"Discography Release Undated",
		}

		if len(result.Items) != len(expected) {
			t.Fatalf(
				"expected %d releases, got %d; body: %s",
				len(expected),
				len(result.Items),
				response.Body,
			)
		}

		for i, title := range expected {
			if result.Items[i].Title != title {
				t.Errorf(
					"item %d: expected %q, got %q",
					i,
					title,
					result.Items[i].Title,
				)
			}
		}
	})

	t.Run("empty_discography", func(t *testing.T) {
		path := fmt.Sprintf("/api/v1/artists/%d/releases", emptyArtistID)
		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			path,
			nil,
			"",
		)
		assertCatalogStatus(t, response, http.StatusOK)

		var result catalogListResponse
		if err := json.Unmarshal(response.Body, &result); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		if result.Items == nil || len(result.Items) != 0 || result.Total != 0 {
			t.Errorf("expected empty items and total 0, got %+v", result)
		}
	})

	t.Run("unknown_artist", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			"/api/v1/artists/9223372036854775807/releases",
			nil,
			"",
		)
		assertCatalogStatus(t, response, http.StatusNotFound)
	})

	t.Run("invalid_pagination", func(t *testing.T) {
		for _, query := range []string{
			"?limit=0",
			"?limit=101",
			"?limit=abc",
			"?offset=-1",
			"?offset=abc",
		} {
			response := requestJSON(
				t,
				server.URL,
				http.MethodGet,
				endpoint+query,
				nil,
				"",
			)
			assertCatalogStatus(t, response, http.StatusBadRequest)
		}
	})
}
