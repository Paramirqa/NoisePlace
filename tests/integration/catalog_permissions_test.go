package integration

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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

func TestCatalogPermissionsIntegration(t *testing.T) {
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

	userToken, userID := registerCatalogTestUser(t, server.URL)

	// New users must receive the regular user role.
	var role string
	if err := db.QueryRow(ctx,
		`SELECT role FROM users WHERE id = $1`,
		userID,
	).Scan(&role); err != nil {
		t.Fatalf("get registered user role: %v", err)
	}
	if role != "user" {
		t.Fatalf("expected role %q, got %q", "user", role)
	}

	// Create catalog fixtures directly in the database.
	var artistID int64
	err = db.QueryRow(ctx, `
		INSERT INTO artists (name, normalized_name, sort_name)
		VALUES (
			'Catalog Permissions Artist',
			'catalog permissions artist',
			'Catalog Permissions Artist'
		)
		RETURNING id
	`).Scan(&artistID)
	if err != nil {
		t.Fatalf("create test artist: %v", err)
	}

	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`DELETE FROM artists WHERE id = $1`,
			artistID,
		)
		if err != nil {
			t.Errorf("delete test artist: %v", err)
		}
	})

	var secondArtistID int64
	err = db.QueryRow(ctx, `
		INSERT INTO artists (name, normalized_name, sort_name)
		VALUES (
			'Catalog Permissions Featured Artist',
			'catalog permissions featured artist',
			'Catalog Permissions Featured Artist'
		)
		RETURNING id
	`).Scan(&secondArtistID)
	if err != nil {
		t.Fatalf("create second test artist: %v", err)
	}

	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`DELETE FROM artists WHERE id = $1`,
			secondArtistID,
		)
		if err != nil {
			t.Errorf("delete second test artist: %v", err)
		}
	})

	var releaseID int64
	err = db.QueryRow(ctx, `
		INSERT INTO releases (title, release_type)
		VALUES ('Catalog Permissions Release', 'album')
		RETURNING id
	`).Scan(&releaseID)
	if err != nil {
		t.Fatalf("create test release: %v", err)
	}

	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`DELETE FROM releases WHERE id = $1`,
			releaseID,
		)
		if err != nil {
			t.Errorf("delete test release: %v", err)
		}
	})

	if _, err := db.Exec(ctx, `
		INSERT INTO release_artists (release_id, artist_id, role, position)
		VALUES ($1, $2, 'primary', 0)
	`, releaseID, artistID); err != nil {
		t.Fatalf("create test release artist relation: %v", err)
	}

	artistPath := fmt.Sprintf("/api/v1/artists/%d", artistID)
	releasePath := fmt.Sprintf("/api/v1/releases/%d", releaseID)
	releaseArtistsPath := releasePath + "/artists"
	releaseArtistPath := fmt.Sprintf(
		"%s/artists/%d",
		releasePath,
		artistID,
	)

	// Every catalog mutation must require authentication and admin role.
	mutations := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{
			name:   "create_artist",
			method: http.MethodPost,
			path:   "/api/v1/artists",
			body: map[string]any{
				"name": "Unauthorized Artist",
			},
		},
		{
			name:   "update_artist",
			method: http.MethodPut,
			path:   artistPath,
			body: map[string]any{
				"name": "Unauthorized Artist Update",
			},
		},
		{
			name:   "create_release",
			method: http.MethodPost,
			path:   "/api/v1/releases",
			body: map[string]any{
				"title":        "Unauthorized Release",
				"release_type": "album",
				"artists": []map[string]any{
					{"artist_id": artistID, "role": "primary"},
				},
			},
		},
		{
			name:   "update_release",
			method: http.MethodPut,
			path:   releasePath,
			body: map[string]any{
				"title":        "Unauthorized Release Update",
				"release_type": "album",
			},
		},
		{
			name:   "delete_release",
			method: http.MethodDelete,
			path:   releasePath,
		},
		{
			name:   "add_release_artist",
			method: http.MethodPost,
			path:   releaseArtistsPath,
			body: map[string]any{
				"artist_id": secondArtistID,
				"role":      "featured",
				"position":  1,
			},
		},
		{
			name:   "update_release_artist",
			method: http.MethodPut,
			path:   fmt.Sprintf("%s/artists/%d", releasePath, secondArtistID),
			body: map[string]any{
				"role":     "featured",
				"position": 1,
			},
		},
		{
			name:   "remove_release_artist",
			method: http.MethodDelete,
			path:   releaseArtistPath,
		},
	}

	for _, mutation := range mutations {
		t.Run(mutation.name+"_requires_authentication", func(t *testing.T) {
			response := requestJSON(
				t,
				server.URL,
				mutation.method,
				mutation.path,
				mutation.body,
				"",
			)
			assertCatalogStatus(t, response, http.StatusUnauthorized)
		})

		t.Run(mutation.name+"_requires_admin", func(t *testing.T) {
			response := requestJSON(
				t,
				server.URL,
				mutation.method,
				mutation.path,
				mutation.body,
				userToken,
			)
			assertCatalogStatus(t, response, http.StatusForbidden)
		})
	}

	t.Run("invalid_token_returns_unauthorized", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPost,
			"/api/v1/artists",
			map[string]string{"name": "Invalid Token Artist"},
			"invalid.jwt.token",
		)
		assertCatalogStatus(t, response, http.StatusUnauthorized)
	})

	// GET endpoints must remain publicly accessible.
	t.Run("public_artist_endpoints", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			artistPath,
			nil,
			"",
		)
		assertCatalogStatus(t, response, http.StatusOK)

		response = requestJSON(
			t,
			server.URL,
			http.MethodGet,
			"/api/v1/artists?query=Catalog",
			nil,
			"",
		)
		assertCatalogStatus(t, response, http.StatusOK)
	})

	t.Run("public_release_endpoints", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			releasePath,
			nil,
			"",
		)
		assertCatalogStatus(t, response, http.StatusOK)

		response = requestJSON(
			t,
			server.URL,
			http.MethodGet,
			"/api/v1/releases?query=Catalog",
			nil,
			"",
		)
		assertCatalogStatus(t, response, http.StatusOK)

		response = requestJSON(
			t,
			server.URL,
			http.MethodGet,
			releaseArtistsPath,
			nil,
			"",
		)
		assertCatalogStatus(t, response, http.StatusOK)
	})

	// Promote the test user directly in the database.
	// There is intentionally no public role-management endpoint.
	if _, err := db.Exec(ctx,
		`UPDATE users SET role = 'admin' WHERE id = $1`,
		userID,
	); err != nil {
		t.Fatalf("promote test user to admin: %v", err)
	}

	adminRequest := func(method, path string, body any) httpResponse {
		t.Helper()
		return requestJSON(t, server.URL, method, path, body, userToken)
	}

	// Admin can create an artist.
	artistResponse := adminRequest(
		http.MethodPost,
		"/api/v1/artists",
		map[string]string{"name": "Admin Created Artist"},
	)
	assertCatalogStatus(t, artistResponse, http.StatusCreated)

	var createdArtist struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(artistResponse.Body, &createdArtist); err != nil {
		t.Fatalf("decode created artist: %v; body: %s", err, artistResponse.Body)
	}
	if createdArtist.ID <= 0 {
		t.Fatalf("expected positive artist ID, got %d", createdArtist.ID)
		t.Cleanup(func() {
			_, err := db.Exec(
				context.Background(),
				`DELETE FROM artists WHERE id = $1`,
				createdArtist.ID,
			)
			if err != nil {
				t.Errorf("delete admin-created artist: %v", err)
			}
		})
	}

	// Admin can update an artist.
	artistUpdate := adminRequest(
		http.MethodPut,
		artistPath,
		map[string]string{"name": "Admin Updated Artist"},
	)
	assertCatalogStatus(t, artistUpdate, http.StatusOK)

	// Admin can create a release.
	releaseResponse := adminRequest(
		http.MethodPost,
		"/api/v1/releases",
		map[string]any{
			"title":        "Admin Created Release",
			"release_type": "album",
			"artists": []map[string]any{
				{"artist_id": artistID, "role": "primary", "position": 0},
			},
		},
	)
	assertCatalogStatus(t, releaseResponse, http.StatusCreated)

	var createdRelease struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(releaseResponse.Body, &createdRelease); err != nil {
		t.Fatalf("decode created release: %v; body: %s", err, releaseResponse.Body)
	}
	if createdRelease.ID <= 0 {
		t.Fatalf("expected positive release ID, got %d", createdRelease.ID)
	}

	createdReleasePath := fmt.Sprintf("/api/v1/releases/%d", createdRelease.ID)

	// Admin can update a release.
	releaseUpdate := adminRequest(
		http.MethodPut,
		createdReleasePath,
		map[string]any{
			"title":        "Admin Updated Release",
			"release_type": "album",
		},
	)
	assertCatalogStatus(t, releaseUpdate, http.StatusOK)

	// Admin can add, update and remove release-artist relations.
	createdReleaseArtistsPath := createdReleasePath + "/artists"
	addArtistResponse := adminRequest(
		http.MethodPost,
		createdReleaseArtistsPath,
		map[string]any{
			"artist_id": secondArtistID,
			"role":      "featured",
			"position":  1,
		},
	)
	assertCatalogStatus(t, addArtistResponse, http.StatusCreated)

	createdRelationPath := fmt.Sprintf(
		"%s/artists/%d",
		createdReleasePath,
		secondArtistID,
	)
	updateArtistResponse := adminRequest(
		http.MethodPut,
		createdRelationPath,
		map[string]any{
			"role":     "producer",
			"position": 2,
		},
	)
	assertCatalogStatus(t, updateArtistResponse, http.StatusOK)

	removeArtistResponse := adminRequest(
		http.MethodDelete,
		createdRelationPath,
		nil,
	)
	assertCatalogStatus(t, removeArtistResponse, http.StatusNoContent)

	// Admin can delete a release.
	deleteReleaseResponse := adminRequest(
		http.MethodDelete,
		createdReleasePath,
		nil,
	)
	assertCatalogStatus(t, deleteReleaseResponse, http.StatusNoContent)
}

func registerCatalogTestUser(t *testing.T, baseURL string) (string, int64) {
	t.Helper()

	randomBytes := make([]byte, 6)
	if _, err := rand.Read(randomBytes); err != nil {
		t.Fatalf("generate unique test identity: %v", err)
	}

	username := "catalog_" + hex.EncodeToString(randomBytes)
	email := username + "@example.com"
	password := "integration-test-password"

	registerResponse := requestJSON(
		t,
		baseURL,
		http.MethodPost,
		"/api/v1/auth/register",
		map[string]string{
			"username": username,
			"email":    email,
			"password": password,
		},
		"",
	)
	assertCatalogStatus(t, registerResponse, http.StatusCreated)

	var user struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(registerResponse.Body, &user); err != nil {
		t.Fatalf("decode registered user: %v; body: %s", err, registerResponse.Body)
	}
	if user.ID <= 0 {
		t.Fatalf("expected positive user ID, got %d", user.ID)
	}

	loginResponse := requestJSON(
		t,
		baseURL,
		http.MethodPost,
		"/api/v1/auth/login",
		map[string]string{
			"email":    email,
			"password": password,
		},
		"",
	)
	assertCatalogStatus(t, loginResponse, http.StatusOK)

	var login struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(loginResponse.Body, &login); err != nil {
		t.Fatalf("decode login response: %v; body: %s", err, loginResponse.Body)
	}
	if login.AccessToken == "" {
		t.Fatal("login returned an empty access token")
	}

	return login.AccessToken, user.ID
}

func assertCatalogStatus(t *testing.T, response httpResponse, expectedStatus int) {
	t.Helper()

	if response.StatusCode != expectedStatus {
		t.Fatalf(
			"expected status %d, got %d; body: %s",
			expectedStatus,
			response.StatusCode,
			response.Body,
		)
	}
}
