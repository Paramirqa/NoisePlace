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

	"music-platform/internal/database"
	apihttp "music-platform/internal/http"
)

type catalogListResponse struct {
	Items  []json.RawMessage `json:"items"`
	Total  int64             `json:"total"`
	Limit  int32             `json:"limit"`
	Offset int32             `json:"offset"`
}

func TestCatalogListResponseIntegration(t *testing.T) {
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
		t.Fatalf(
			"refusing to run integration tests against database %q: database name must end in _test",
			dbName,
		)
	}

	ctx := context.Background()

	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(db.Close)

	server := httptest.NewServer(apihttp.NewRouter(db, testJWTSecret))
	t.Cleanup(server.Close)

	// Create unique catalog fixtures.
	var artistIDs []int64

	for i := 1; i <= 3; i++ {
		var id int64

		name := fmt.Sprintf("List Response Test Artist %d", i)
		normalizedName := strings.ToLower(name)

		err := db.QueryRow(ctx, `
			INSERT INTO artists (name, normalized_name)
			VALUES ($1, $2)
			RETURNING id
		`, name, normalizedName).Scan(&id)
		if err != nil {
			t.Fatalf("create test artist: %v", err)
		}

		artistIDs = append(artistIDs, id)
	}

	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`DELETE FROM artists WHERE id = ANY($1)`,
			artistIDs,
		)
		if err != nil {
			t.Errorf("delete test artists: %v", err)
		}
	})

	var releaseIDs []int64

	for i := 1; i <= 3; i++ {
		var id int64

		title := fmt.Sprintf("List Response Test Release %d", i)

		err := db.QueryRow(ctx, `
			INSERT INTO releases (title, release_type)
			VALUES ($1, 'album')
			RETURNING id
		`, title).Scan(&id)
		if err != nil {
			t.Fatalf("create test release: %v", err)
		}

		releaseIDs = append(releaseIDs, id)
	}

	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`DELETE FROM releases WHERE id = ANY($1)`,
			releaseIDs,
		)
		if err != nil {
			t.Errorf("delete test releases: %v", err)
		}
	})

	t.Run("artists", func(t *testing.T) {
		testCatalogListEndpoint(
			t,
			server.URL,
			"/api/v1/artists",
			"List Response Test Artist",
		)
	})

	t.Run("releases", func(t *testing.T) {
		testCatalogListEndpoint(
			t,
			server.URL,
			"/api/v1/releases",
			"List Response Test Release",
		)
	})
}

func testCatalogListEndpoint(
	t *testing.T,
	baseURL string,
	endpoint string,
	query string,
) {
	t.Helper()

	t.Run("list_without_query", func(t *testing.T) {
		response := requestJSON(
			t,
			baseURL,
			http.MethodGet,
			endpoint+"?limit=2&offset=0",
			nil,
			"",
		)

		assertCatalogStatus(t, response, http.StatusOK)

		var result catalogListResponse
		if err := json.Unmarshal(response.Body, &result); err != nil {
			t.Fatalf("decode list response: %v; body: %s", err, response.Body)
		}

		if len(result.Items) != 2 {
			t.Errorf("expected 2 items, got %d", len(result.Items))
		}
		if result.Total < 3 {
			t.Errorf("expected total to include all catalog entries, got %d", result.Total)
		}
		if result.Limit != 2 {
			t.Errorf("expected limit 2, got %d", result.Limit)
		}
		if result.Offset != 0 {
			t.Errorf("expected offset 0, got %d", result.Offset)
		}
	})

	t.Run("invalid_pagination_parameters", func(t *testing.T) {
		tests := []struct {
			name   string
			params string
		}{
			{
				name:   "zero_limit",
				params: "limit=0",
			},
			{
				name:   "limit_exceeds_max",
				params: "limit=101",
			},
			{
				name:   "negative_offset",
				params: "offset=-1",
			},
			{
				name:   "non_numeric_limit",
				params: "limit=abc",
			},
			{
				name:   "non_numeric_offset",
				params: "offset=abc",
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				response := requestJSON(
					t,
					baseURL,
					http.MethodGet,
					endpoint+"?"+tt.params,
					nil,
					"",
				)

				assertCatalogStatus(t, response, http.StatusBadRequest)
			})
		}
	})

	t.Run("pagination_and_total", func(t *testing.T) {
		response := requestJSON(
			t,
			baseURL,
			http.MethodGet,
			fmt.Sprintf("%s?query=%s&limit=2&offset=0", endpoint, url.QueryEscape(query)),
			nil,
			"",
		)

		assertCatalogStatus(t, response, http.StatusOK)

		var result catalogListResponse
		if err := json.Unmarshal(response.Body, &result); err != nil {
			t.Fatalf("decode list response: %v; body: %s", err, response.Body)
		}

		if len(result.Items) != 2 {
			t.Errorf("expected 2 items, got %d", len(result.Items))
		}
		if result.Total != 3 {
			t.Errorf("expected total 3, got %d", result.Total)
		}
		if result.Limit != 2 {
			t.Errorf("expected limit 2, got %d", result.Limit)
		}
		if result.Offset != 0 {
			t.Errorf("expected offset 0, got %d", result.Offset)
		}
	})

	t.Run("second_page", func(t *testing.T) {
		response := requestJSON(
			t,
			baseURL,
			http.MethodGet,
			fmt.Sprintf("%s?query=%s&limit=2&offset=2", endpoint, url.QueryEscape(query)),
			nil,
			"",
		)

		assertCatalogStatus(t, response, http.StatusOK)

		var result catalogListResponse
		if err := json.Unmarshal(response.Body, &result); err != nil {
			t.Fatalf("decode list response: %v; body: %s", err, response.Body)
		}

		if len(result.Items) != 1 {
			t.Errorf("expected 1 item on second page, got %d", len(result.Items))
		}
		if result.Total != 3 {
			t.Errorf("expected total 3, got %d", result.Total)
		}
		if result.Limit != 2 {
			t.Errorf("expected limit 2, got %d", result.Limit)
		}
		if result.Offset != 2 {
			t.Errorf("expected offset 2, got %d", result.Offset)
		}
	})

	t.Run("offset_beyond_results", func(t *testing.T) {
		response := requestJSON(
			t,
			baseURL,
			http.MethodGet,
			fmt.Sprintf("%s?query=%s&limit=2&offset=10", endpoint, url.QueryEscape(query)),
			nil,
			"",
		)

		assertCatalogStatus(t, response, http.StatusOK)

		var result catalogListResponse
		if err := json.Unmarshal(response.Body, &result); err != nil {
			t.Fatalf("decode list response: %v; body: %s", err, response.Body)
		}

		if result.Items == nil {
			t.Error("expected empty items array, got null")
		}
		if len(result.Items) != 0 {
			t.Errorf("expected 0 items, got %d", len(result.Items))
		}
		if result.Total != 3 {
			t.Errorf("expected total 3, got %d", result.Total)
		}
	})

	t.Run("empty_search_result", func(t *testing.T) {
		response := requestJSON(
			t,
			baseURL,
			http.MethodGet,
			fmt.Sprintf(
				"%s?query=%s",
				endpoint,
				url.QueryEscape("no-such-catalog-entry-35"),
			),
			nil,
			"",
		)

		assertCatalogStatus(t, response, http.StatusOK)

		var result catalogListResponse
		if err := json.Unmarshal(response.Body, &result); err != nil {
			t.Fatalf("decode list response: %v; body: %s", err, response.Body)
		}

		if result.Items == nil {
			t.Error("expected empty items array, got null")
		}
		if len(result.Items) != 0 {
			t.Errorf("expected 0 items, got %d", len(result.Items))
		}
		if result.Total != 0 {
			t.Errorf("expected total 0, got %d", result.Total)
		}
	})
}
