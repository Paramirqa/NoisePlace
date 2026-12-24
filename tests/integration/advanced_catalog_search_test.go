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

type advancedSearchResponse[T any] struct {
	Items  []T   `json:"items"`
	Total  int64 `json:"total"`
	Limit  int32 `json:"limit"`
	Offset int32 `json:"offset"`
}

type advancedSearchArtist struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type advancedSearchRelease struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Artists []struct {
		ID int64 `json:"id"`
	} `json:"artists"`
}

type advancedSearchFixtures struct {
	artistIDs  []int64
	releaseIDs []int64
	prefix     string
}

func TestAdvancedCatalogSearchIntegration(t *testing.T) {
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

	fixtures := advancedSearchFixtures{
		prefix: fmt.Sprintf(
			"Advanced Search Test %d",
			time.Now().UnixNano(),
		),
	}

	t.Cleanup(func() {
		cleanupCtx := context.Background()

		if len(fixtures.releaseIDs) > 0 {
			_, err := db.Exec(
				cleanupCtx,
				`DELETE FROM release_artists WHERE release_id = ANY($1)`,
				fixtures.releaseIDs,
			)
			if err != nil {
				t.Errorf("delete test release artist relations: %v", err)
			}

			_, err = db.Exec(
				cleanupCtx,
				`DELETE FROM releases WHERE id = ANY($1)`,
				fixtures.releaseIDs,
			)
			if err != nil {
				t.Errorf("delete test releases: %v", err)
			}
		}

		if len(fixtures.artistIDs) > 0 {
			_, err := db.Exec(
				cleanupCtx,
				`DELETE FROM artists WHERE id = ANY($1)`,
				fixtures.artistIDs,
			)
			if err != nil {
				t.Errorf("delete test artists: %v", err)
			}
		}
	})

	createArtist := func(suffix string) int64 {
		t.Helper()

		name := fmt.Sprintf("%s Artist %s", fixtures.prefix, suffix)
		normalizedName := strings.ToLower(name)

		var id int64
		err := db.QueryRow(
			ctx,
			`
				INSERT INTO artists (name, normalized_name)
				VALUES ($1, $2)
				RETURNING id
			`,
			name,
			normalizedName,
		).Scan(&id)
		if err != nil {
			t.Fatalf("create test artist %q: %v", name, err)
		}

		fixtures.artistIDs = append(fixtures.artistIDs, id)
		return id
	}

	alphaArtistID := createArtist("Alpha")
	betaArtistID := createArtist("Beta")
	gammaArtistID := createArtist("Gamma")

	createRelease := func(
		title string,
		releaseType string,
		releaseDate time.Time,
	) int64 {
		t.Helper()

		fullTitle := fmt.Sprintf("%s Release %s", fixtures.prefix, title)

		var id int64
		err := db.QueryRow(
			ctx,
			`
				INSERT INTO releases (title, release_type, release_date)
				VALUES ($1, $2, $3)
				RETURNING id
			`,
			fullTitle,
			releaseType,
			releaseDate,
		).Scan(&id)
		if err != nil {
			t.Fatalf("create test release %q: %v", fullTitle, err)
		}

		fixtures.releaseIDs = append(fixtures.releaseIDs, id)
		return id
	}

	linkArtist := func(releaseID, artistID int64, role string, position int32) {
		t.Helper()

		_, err := db.Exec(
			ctx,
			`
				INSERT INTO release_artists (release_id, artist_id, role, position)
				VALUES ($1, $2, $3, $4)
			`,
			releaseID,
			artistID,
			role,
			position,
		)
		if err != nil {
			t.Fatalf(
				"link artist %d to release %d: %v",
				artistID,
				releaseID,
				err,
			)
		}
	}

	alphaAlbumID := createRelease(
		"Alpha Album",
		"album",
		time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
	)

	betaSingleID := createRelease(
		"Beta Single",
		"single",
		time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
	)

	gammaEPID := createRelease(
		"Gamma EP",
		"ep",
		time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC),
	)

	deltaAlbumID := createRelease(
		"Delta Album",
		"album",
		time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC),
	)

	// Alpha Album has two artists. This verifies that filtering by artist
	// does not return the same release more than once.
	linkArtist(alphaAlbumID, alphaArtistID, "primary", 0)
	linkArtist(alphaAlbumID, betaArtistID, "featured", 1)

	linkArtist(betaSingleID, alphaArtistID, "primary", 0)
	linkArtist(gammaEPID, betaArtistID, "primary", 0)
	linkArtist(deltaAlbumID, alphaArtistID, "primary", 0)

	searchQuery := strings.ToLower(fixtures.prefix)

	t.Run("artists", func(t *testing.T) {
		t.Run("sort_by_name_ascending", func(t *testing.T) {
			params := url.Values{
				"query":      {searchQuery},
				"sort_by":    {"name"},
				"sort_order": {"asc"},
			}

			result := requestAdvancedArtists(t, server.URL, params)

			expected := []int64{
				alphaArtistID,
				betaArtistID,
				gammaArtistID,
			}

			assertAdvancedArtistIDs(t, result.Items, expected)

			if result.Total != 3 {
				t.Errorf("expected total 3, got %d", result.Total)
			}
		})

		t.Run("sort_by_name_descending", func(t *testing.T) {
			params := url.Values{
				"query":      {searchQuery},
				"sort_by":    {"name"},
				"sort_order": {"desc"},
			}

			result := requestAdvancedArtists(t, server.URL, params)

			expected := []int64{
				gammaArtistID,
				betaArtistID,
				alphaArtistID,
			}

			assertAdvancedArtistIDs(t, result.Items, expected)
		})

		t.Run("pagination_and_total", func(t *testing.T) {
			params := url.Values{
				"query":      {searchQuery},
				"sort_by":    {"name"},
				"sort_order": {"asc"},
				"limit":      {"2"},
				"offset":     {"1"},
			}

			result := requestAdvancedArtists(t, server.URL, params)

			expected := []int64{
				betaArtistID,
				gammaArtistID,
			}

			assertAdvancedArtistIDs(t, result.Items, expected)

			if result.Total != 3 {
				t.Errorf("expected total 3, got %d", result.Total)
			}
			if result.Limit != 2 || result.Offset != 1 {
				t.Errorf(
					"unexpected pagination metadata: limit=%d offset=%d",
					result.Limit,
					result.Offset,
				)
			}
		})

		t.Run("invalid_sort_parameters", func(t *testing.T) {
			tests := []struct {
				name   string
				params url.Values
			}{
				{
					name: "invalid_sort_by",
					params: url.Values{
						"sort_by": {"normalized_name"},
					},
				},
				{
					name: "invalid_sort_order",
					params: url.Values{
						"sort_order": {"sideways"},
					},
				},
			}

			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					response := requestJSON(
						t,
						server.URL,
						http.MethodGet,
						"/api/v1/artists?"+tt.params.Encode(),
						nil,
						"",
					)

					assertCatalogStatus(t, response, http.StatusBadRequest)
				})
			}
		})
	})

	t.Run("releases", func(t *testing.T) {
		t.Run("filter_by_release_type", func(t *testing.T) {
			params := url.Values{
				"query":        {searchQuery},
				"release_type": {"album"},
				"sort_by":      {"title"},
				"sort_order":   {"asc"},
			}

			result := requestAdvancedReleases(t, server.URL, params)

			expected := []int64{
				alphaAlbumID,
				deltaAlbumID,
			}

			assertAdvancedReleaseIDs(t, result.Items, expected)

			if result.Total != 2 {
				t.Errorf("expected total 2, got %d", result.Total)
			}
		})

		t.Run("filter_by_artist", func(t *testing.T) {
			params := url.Values{
				"query":      {searchQuery},
				"artist_id":  {fmt.Sprintf("%d", alphaArtistID)},
				"sort_by":    {"title"},
				"sort_order": {"asc"},
			}

			result := requestAdvancedReleases(t, server.URL, params)

			expected := []int64{
				alphaAlbumID,
				betaSingleID,
				deltaAlbumID,
			}

			assertAdvancedReleaseIDs(t, result.Items, expected)

			if result.Total != 3 {
				t.Errorf("expected total 3, got %d", result.Total)
			}
		})

		t.Run("combined_filters_and_pagination", func(t *testing.T) {
			params := url.Values{
				"query":        {searchQuery},
				"release_type": {"album"},
				"artist_id":    {fmt.Sprintf("%d", alphaArtistID)},
				"sort_by":      {"title"},
				"sort_order":   {"asc"},
				"limit":        {"1"},
				"offset":       {"1"},
			}

			result := requestAdvancedReleases(t, server.URL, params)

			expected := []int64{deltaAlbumID}
			assertAdvancedReleaseIDs(t, result.Items, expected)

			if result.Total != 2 {
				t.Errorf("expected total 2, got %d", result.Total)
			}
			if result.Limit != 1 || result.Offset != 1 {
				t.Errorf(
					"unexpected pagination metadata: limit=%d offset=%d",
					result.Limit,
					result.Offset,
				)
			}
		})

		t.Run("sort_by_title_descending", func(t *testing.T) {
			params := url.Values{
				"query":      {searchQuery},
				"sort_by":    {"title"},
				"sort_order": {"desc"},
			}

			result := requestAdvancedReleases(t, server.URL, params)

			expected := []int64{
				gammaEPID,
				deltaAlbumID,
				betaSingleID,
				alphaAlbumID,
			}

			assertAdvancedReleaseIDs(t, result.Items, expected)
		})

		t.Run("sort_by_release_date_ascending", func(t *testing.T) {
			params := url.Values{
				"query":      {searchQuery},
				"sort_by":    {"release_date"},
				"sort_order": {"asc"},
			}

			result := requestAdvancedReleases(t, server.URL, params)

			expected := []int64{
				alphaAlbumID,
				gammaEPID,
				deltaAlbumID,
				betaSingleID,
			}

			assertAdvancedReleaseIDs(t, result.Items, expected)
		})

		t.Run("invalid_filter_and_sort_parameters", func(t *testing.T) {
			tests := []struct {
				name   string
				params url.Values
			}{
				{
					name: "invalid_release_type",
					params: url.Values{
						"release_type": {"unknown"},
					},
				},
				{
					name: "invalid_artist_id",
					params: url.Values{
						"artist_id": {"0"},
					},
				},
				{
					name: "non_numeric_artist_id",
					params: url.Values{
						"artist_id": {"abc"},
					},
				},
				{
					name: "invalid_sort_by",
					params: url.Values{
						"sort_by": {"artist"},
					},
				},
				{
					name: "invalid_sort_order",
					params: url.Values{
						"sort_order": {"sideways"},
					},
				},
			}

			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					response := requestJSON(
						t,
						server.URL,
						http.MethodGet,
						"/api/v1/releases?"+tt.params.Encode(),
						nil,
						"",
					)

					assertCatalogStatus(t, response, http.StatusBadRequest)
				})
			}
		})
	})
}

func requestAdvancedArtists(
	t *testing.T,
	baseURL string,
	params url.Values,
) advancedSearchResponse[advancedSearchArtist] {
	t.Helper()

	response := requestJSON(
		t,
		baseURL,
		http.MethodGet,
		"/api/v1/artists?"+params.Encode(),
		nil,
		"",
	)

	assertCatalogStatus(t, response, http.StatusOK)

	var result advancedSearchResponse[advancedSearchArtist]
	if err := json.Unmarshal(response.Body, &result); err != nil {
		t.Fatalf("decode artist search response: %v; body: %s", err, response.Body)
	}

	if result.Items == nil {
		t.Fatal("expected items array, got null")
	}

	return result
}

func requestAdvancedReleases(
	t *testing.T,
	baseURL string,
	params url.Values,
) advancedSearchResponse[advancedSearchRelease] {
	t.Helper()

	response := requestJSON(
		t,
		baseURL,
		http.MethodGet,
		"/api/v1/releases?"+params.Encode(),
		nil,
		"",
	)

	assertCatalogStatus(t, response, http.StatusOK)

	var result advancedSearchResponse[advancedSearchRelease]
	if err := json.Unmarshal(response.Body, &result); err != nil {
		t.Fatalf("decode release search response: %v; body: %s", err, response.Body)
	}

	if result.Items == nil {
		t.Fatal("expected items array, got null")
	}

	return result
}

func assertAdvancedArtistIDs(
	t *testing.T,
	items []advancedSearchArtist,
	expected []int64,
) {
	t.Helper()

	if len(items) != len(expected) {
		t.Fatalf("expected %d artists, got %d", len(expected), len(items))
	}

	for i, expectedID := range expected {
		if items[i].ID != expectedID {
			t.Errorf(
				"artist at position %d: expected ID %d, got %d",
				i,
				expectedID,
				items[i].ID,
			)
		}
	}
}

func assertAdvancedReleaseIDs(
	t *testing.T,
	items []advancedSearchRelease,
	expected []int64,
) {
	t.Helper()

	if len(items) != len(expected) {
		t.Fatalf("expected %d releases, got %d", len(expected), len(items))
	}

	seen := make(map[int64]bool, len(items))

	for i, expectedID := range expected {
		actualID := items[i].ID

		if actualID != expectedID {
			t.Errorf(
				"release at position %d: expected ID %d, got %d",
				i,
				expectedID,
				actualID,
			)
		}

		if seen[actualID] {
			t.Errorf("duplicate release ID %d in search response", actualID)
		}
		seen[actualID] = true
	}
}
