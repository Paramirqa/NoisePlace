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
	"unicode/utf8"

	"music-platform/internal/database"
	apihttp "music-platform/internal/http"
)

type userProfileResponse struct {
	ID              int64   `json:"id"`
	Username        string  `json:"username"`
	DisplayName     *string `json:"display_name"`
	Bio             *string `json:"bio"`
	IsProfilePublic bool    `json:"is_profile_public"`
	IsLibraryPublic bool    `json:"is_library_public"`
	Email           string  `json:"email"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

func TestUserProfileIntegration(t *testing.T) {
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
	var username string
	var email string

	err = db.QueryRow(
		ctx,
		`SELECT username, email FROM users WHERE id = $1`,
		userID,
	).Scan(&username, &email)
	if err != nil {
		t.Fatalf("get test user: %v", err)
	}

	profileURL := fmt.Sprintf("/api/v1/users/%s", username)
	const currentUserURL = "/api/v1/users/me"

	t.Run("public_profile_without_authentication", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			profileURL,
			nil,
			"",
		)

		assertCatalogStatus(t, response, http.StatusOK)

		var profile userProfileResponse
		if err := json.Unmarshal(response.Body, &profile); err != nil {
			t.Fatalf("decode public profile: %v; body: %s", err, response.Body)
		}

		if profile.ID != userID {
			t.Errorf("expected user ID %d, got %d", userID, profile.ID)
		}

		if profile.Username != username {
			t.Errorf(
				"expected username %q, got %q",
				username,
				profile.Username,
			)
		}

		if profile.DisplayName != nil {
			t.Errorf("expected nil display_name, got %q", *profile.DisplayName)
		}

		if profile.Bio != nil {
			t.Errorf("expected nil bio, got %q", *profile.Bio)
		}

		if !profile.IsProfilePublic {
			t.Error("expected is_profile_public to default to true")
		}

		if !profile.IsLibraryPublic {
			t.Error("expected is_library_public to default to true")
		}

		if _, exists := decodeJSONMap(t, response.Body)["email"]; exists {
			t.Error("public profile must not expose email")
		}

		if _, exists := decodeJSONMap(t, response.Body)["password_hash"]; exists {
			t.Error("public profile must not expose password_hash")
		}

		if _, exists := decodeJSONMap(t, response.Body)["role"]; exists {
			t.Error("public profile must not expose role")
		}
	})

	t.Run("unknown_username_returns_not_found", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			"/api/v1/users/nonexistent_user",
			nil,
			"",
		)

		assertCatalogStatus(t, response, http.StatusNotFound)
	})

	t.Run("private_profile_returns_not_found", func(t *testing.T) {
		_, err := db.Exec(
			ctx,
			`UPDATE users SET is_profile_public = FALSE WHERE id = $1`,
			userID,
		)
		if err != nil {
			t.Fatalf("make profile private: %v", err)
		}

		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			profileURL,
			nil,
			"",
		)

		assertCatalogStatus(t, response, http.StatusNotFound)
	})

	t.Run("requires_authentication_for_update", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]string{"display_name": "Unauthorized"},
			"",
		)

		assertCatalogStatus(t, response, http.StatusUnauthorized)
	})

	t.Run("update_display_name_and_bio", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]any{
				"display_name": "NoisePlace User",
				"bio":          "Music enthusiast",
			},
			userToken,
		)

		assertCatalogStatus(t, response, http.StatusOK)

		var profile userProfileResponse
		if err := json.Unmarshal(response.Body, &profile); err != nil {
			t.Fatalf("decode updated profile: %v; body: %s", err, response.Body)
		}

		if profile.DisplayName == nil || *profile.DisplayName != "NoisePlace User" {
			t.Errorf("unexpected display_name: %v", profile.DisplayName)
		}

		if profile.Bio == nil || *profile.Bio != "Music enthusiast" {
			t.Errorf("unexpected bio: %v", profile.Bio)
		}

		if profile.Username != username {
			t.Errorf("username unexpectedly changed to %q", profile.Username)
		}
	})

	t.Run("partial_update_preserves_other_fields", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]string{
				"display_name": "Updated Name",
			},
			userToken,
		)

		assertCatalogStatus(t, response, http.StatusOK)

		var profile userProfileResponse
		if err := json.Unmarshal(response.Body, &profile); err != nil {
			t.Fatalf("decode updated profile: %v; body: %s", err, response.Body)
		}

		if profile.DisplayName == nil || *profile.DisplayName != "Updated Name" {
			t.Errorf("unexpected display_name: %v", profile.DisplayName)
		}

		if profile.Bio == nil || *profile.Bio != "Music enthusiast" {
			t.Errorf("bio should remain unchanged, got %v", profile.Bio)
		}
	})

	t.Run("null_clears_profile_fields", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]any{
				"display_name": nil,
				"bio":          nil,
			},
			userToken,
		)

		assertCatalogStatus(t, response, http.StatusOK)

		var profile userProfileResponse
		if err := json.Unmarshal(response.Body, &profile); err != nil {
			t.Fatalf("decode updated profile: %v; body: %s", err, response.Body)
		}

		if profile.DisplayName != nil {
			t.Errorf("expected display_name to be null, got %q", *profile.DisplayName)
		}

		if profile.Bio != nil {
			t.Errorf("expected bio to be null, got %q", *profile.Bio)
		}
	})

	t.Run("empty_patch_returns_bad_request", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]any{},
			userToken,
		)

		assertCatalogStatus(t, response, http.StatusBadRequest)
	})

	t.Run("unknown_fields_are_rejected", func(t *testing.T) {
		for _, field := range []string{"username", "email", "role"} {
			t.Run(field, func(t *testing.T) {
				response := requestJSON(
					t,
					server.URL,
					http.MethodPatch,
					currentUserURL,
					map[string]string{
						field: "attempted modification",
					},
					userToken,
				)

				assertCatalogStatus(t, response, http.StatusBadRequest)
			})
		}
	})

	t.Run("invalid_field_types_are_rejected", func(t *testing.T) {
		invalidBodies := []map[string]any{
			{"display_name": 123},
			{"display_name": true},
			{"display_name": []string{"invalid"}},
			{"bio": 123},
			{"bio": false},
			{"bio": map[string]string{"value": "invalid"}},
		}

		for i, body := range invalidBodies {
			t.Run(fmt.Sprintf("case_%d", i+1), func(t *testing.T) {
				response := requestJSON(
					t,
					server.URL,
					http.MethodPatch,
					currentUserURL,
					body,
					userToken,
				)

				assertCatalogStatus(t, response, http.StatusBadRequest)
			})
		}
	})

	t.Run("display_name_length_limit", func(t *testing.T) {
		valid := strings.Repeat("a", 50)
		invalid := strings.Repeat("a", 51)

		response := requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]string{"display_name": valid},
			userToken,
		)
		assertCatalogStatus(t, response, http.StatusOK)

		response = requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]string{"display_name": invalid},
			userToken,
		)
		assertCatalogStatus(t, response, http.StatusBadRequest)
	})

	t.Run("bio_length_limit", func(t *testing.T) {
		valid := strings.Repeat("a", 500)
		invalid := strings.Repeat("a", 501)

		response := requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]string{"bio": valid},
			userToken,
		)
		assertCatalogStatus(t, response, http.StatusOK)

		response = requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]string{"bio": invalid},
			userToken,
		)
		assertCatalogStatus(t, response, http.StatusBadRequest)
	})

	t.Run("unicode_length_is_counted_in_runes", func(t *testing.T) {
		valid := strings.Repeat("я", 50)
		invalid := strings.Repeat("я", 51)

		if utf8.RuneCountInString(valid) != 50 {
			t.Fatal("invalid Unicode test fixture")
		}

		response := requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]string{"display_name": valid},
			userToken,
		)
		assertCatalogStatus(t, response, http.StatusOK)

		response = requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]string{"display_name": invalid},
			userToken,
		)
		assertCatalogStatus(t, response, http.StatusBadRequest)
	})

	t.Run("username_remains_unchanged", func(t *testing.T) {
		var storedUsername string
		err := db.QueryRow(
			ctx,
			`SELECT username FROM users WHERE id = $1`,
			userID,
		).Scan(&storedUsername)
		if err != nil {
			t.Fatalf("get stored username: %v", err)
		}

		if storedUsername != username {
			t.Errorf(
				"username changed: expected %q, got %q",
				username,
				storedUsername,
			)
		}
	})

	t.Run("current_user_endpoint_remains_compatible", func(t *testing.T) {
		response := requestJSON(
			t,
			server.URL,
			http.MethodGet,
			currentUserURL,
			nil,
			userToken,
		)

		assertCatalogStatus(t, response, http.StatusOK)

		var user map[string]any
		if err := json.Unmarshal(response.Body, &user); err != nil {
			t.Fatalf("decode current user: %v", err)
		}

		if user["username"] != username {
			t.Errorf("expected username %q, got %v", username, user["username"])
		}

		if user["email"] != email {
			t.Errorf("expected email %q, got %v", email, user["email"])
		}
	})

	t.Run("users_can_only_update_their_own_profile", func(t *testing.T) {
		_, err := db.Exec(
			ctx,
			`UPDATE users SET display_name = $1 WHERE id = $2`,
			"Original Name",
			userID,
		)
		if err != nil {
			t.Fatalf("set original display name: %v", err)
		}

		secondUserToken, _ := registerCatalogTestUser(t, server.URL)

		response := requestJSON(
			t,
			server.URL,
			http.MethodPatch,
			currentUserURL,
			map[string]string{"display_name": "Second User"},
			secondUserToken,
		)
		assertCatalogStatus(t, response, http.StatusOK)

		var storedName string
		err = db.QueryRow(
			ctx,
			`SELECT display_name FROM users WHERE id = $1`,
			userID,
		).Scan(&storedName)
		if err != nil {
			t.Fatalf("get original user's display name: %v", err)
		}

		if storedName != "Original Name" {
			t.Errorf(
				"another user modified the profile: expected %q, got %q",
				"Original Name",
				storedName,
			)
		}
	})

}

func decodeJSONMap(t *testing.T, body []byte) map[string]any {
	t.Helper()

	var result map[string]any
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("decode JSON object: %v; body: %s", err, body)
	}

	return result
}
