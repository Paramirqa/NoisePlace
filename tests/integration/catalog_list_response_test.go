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

type releaseListResponse struct {
	Items  []releaseListItem `json:"items"`
	Total  int64             `json:"total"`
	Limit  int32             `json:"limit"`
	Offset int32             `json:"offset"`
}

type releaseListItem struct {
	ID      int64               `json:"id"`
	Title   string              `json:"title"`
	Artists []releaseListArtist `json:"artists"`
}

type releaseListArtist struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Position int32  `json:"position"`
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
	artistNames := make([]string, 0, 3)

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
		artistNames = append(artistNames, name)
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

	// Release 1 has two artists. The featured artist is deliberately
	// inserted first with a higher position to verify response ordering.
	relations := []struct {
		releaseID int64
		artistID  int64
		role      string
		position  int32
	}{
		{
			releaseID: releaseIDs[0],
			artistID:  artistIDs[1],
			role:      "featured",
			position:  1,
		},
		{
			releaseID: releaseIDs[0],
			artistID:  artistIDs[0],
			role:      "primary",
			position:  0,
		},
		{
			releaseID: releaseIDs[1],
			artistID:  artistIDs[2],
			role:      "primary",
			position:  0,
		},
	}

	for _, relation := range relations {
		_, err := db.Exec(ctx, `
			INSERT INTO release_artists (release_id, artist_id, role, position)
			VALUES ($1, $2, $3, $4)
		`,
			relation.releaseID,
			relation.artistID,
			relation.role,
			relation.position,
		)
		if err != nil {
			t.Fatalf("create test release artist relation: %v", err)
		}
	}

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

		t.Run("includes_artists", func(t *testing.T) {
			testReleaseListArtists(
				t,
				server.URL,
				"List Response Test Release",
				releaseIDs,
				artistIDs,
				artistNames,
			)
		})
	})
}

func testReleaseListArtists(
	t *testing.T,
	baseURL string,
	query string,
	releaseIDs []int64,
	artistIDs []int64,
	artistNames []string,
) {
	t.Helper()

	response := requestJSON(
		t,
		baseURL,
		http.MethodGet,
		fmt.Sprintf(
			"/api/v1/releases?query=%s&limit=10&offset=0",
			url.QueryEscape(query),
		),
		nil,
		"",
	)

	assertCatalogStatus(t, response, http.StatusOK)

	var result releaseListResponse
	if err := json.Unmarshal(response.Body, &result); err != nil {
		t.Fatalf("decode release list response: %v; body: %s", err, response.Body)
	}

	if result.Items == nil {
		t.Fatal("expected items array, got null")
	}

	if len(result.Items) != 3 {
		t.Fatalf("expected 3 releases, got %d", len(result.Items))
	}

	if result.Total != 3 {
		t.Errorf("expected total 3, got %d", result.Total)
	}

	if result.Limit != 10 {
		t.Errorf("expected limit 10, got %d", result.Limit)
	}

	if result.Offset != 0 {
		t.Errorf("expected offset 0, got %d", result.Offset)
	}

	releasesByID := make(map[int64]releaseListItem, len(result.Items))
	for _, release := range result.Items {
		releasesByID[release.ID] = release
	}

	// First release: two artists in position order.
	firstRelease, ok := releasesByID[releaseIDs[0]]
	if !ok {
		t.Fatalf("first test release %d not found in response", releaseIDs[0])
	}

	if firstRelease.Artists == nil {
		t.Fatal("expected artists array for first release, got null")
	}

	if len(firstRelease.Artists) != 2 {
		t.Fatalf("expected 2 artists for first release, got %d", len(firstRelease.Artists))
	}

	expectedFirstArtists := []releaseListArtist{
		{
			ID:       artistIDs[0],
			Name:     artistNames[0],
			Role:     "primary",
			Position: 0,
		},
		{
			ID:       artistIDs[1],
			Name:     artistNames[1],
			Role:     "featured",
			Position: 1,
		},
	}

	for i, expected := range expectedFirstArtists {
		actual := firstRelease.Artists[i]

		if actual.ID != expected.ID {
			t.Errorf(
				"first release artist %d: expected ID %d, got %d",
				i,
				expected.ID,
				actual.ID,
			)
		}

		if actual.Name != expected.Name {
			t.Errorf(
				"first release artist %d: expected name %q, got %q",
				i,
				expected.Name,
				actual.Name,
			)
		}

		if actual.Role != expected.Role {
			t.Errorf(
				"first release artist %d: expected role %q, got %q",
				i,
				expected.Role,
				actual.Role,
			)
		}

		if actual.Position != expected.Position {
			t.Errorf(
				"first release artist %d: expected position %d, got %d",
				i,
				expected.Position,
				actual.Position,
			)
		}
	}

	// Second release: one artist.
	secondRelease, ok := releasesByID[releaseIDs[1]]
	if !ok {
		t.Fatalf("second test release %d not found in response", releaseIDs[1])
	}

	if secondRelease.Artists == nil {
		t.Fatal("expected artists array for second release, got null")
	}

	if len(secondRelease.Artists) != 1 {
		t.Fatalf("expected 1 artist for second release, got %d", len(secondRelease.Artists))
	}

	secondArtist := secondRelease.Artists[0]

	if secondArtist.ID != artistIDs[2] {
		t.Errorf("expected second release artist ID %d, got %d", artistIDs[2], secondArtist.ID)
	}

	if secondArtist.Name != artistNames[2] {
		t.Errorf("expected second release artist name %q, got %q", artistNames[2], secondArtist.Name)
	}

	// Third release: no artists, but the JSON field must be an empty array.
	thirdRelease, ok := releasesByID[releaseIDs[2]]
	if !ok {
		t.Fatalf("third test release %d not found in response", releaseIDs[2])
	}

	if thirdRelease.Artists == nil {
		t.Fatal("expected empty artists array for third release, got null")
	}

	if len(thirdRelease.Artists) != 0 {
		t.Errorf("expected 0 artists for third release, got %d", len(thirdRelease.Artists))
	}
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
