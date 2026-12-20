package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	sqldb "music-platform/internal/database/sqlc"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	maxDisplayNameLength = 50
	maxBioLength         = 500
)

type updateUserProfileRequest struct {
	DisplayName json.RawMessage `json:"display_name"`
	Bio         json.RawMessage `json:"bio"`
}

func (h *Handler) registerUserRoutes(r chi.Router) {
	r.Get("/api/v1/users/{username}", h.getPublicUserProfile)

	r.With(h.authMiddleware).Get(
		"/api/v1/users/me",
		h.getCurrentUser,
	)

	r.With(h.authMiddleware).Patch(
		"/api/v1/users/me",
		h.updateCurrentUserProfile,
	)
}

func (h *Handler) getCurrentUser(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "authentication required",
		})
		return
	}

	user, err := h.queries.GetUserByID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "user not found",
			})
			return
		}

		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to get current user",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":         user.ID,
		"username":   user.Username,
		"email":      user.Email,
		"created_at": user.CreatedAt,
		"updated_at": user.UpdatedAt,
	})
}

func (h *Handler) getPublicUserProfile(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")

	if !usernamePattern.MatchString(username) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid username",
		})
		return
	}

	user, err := h.queries.GetPublicUserProfile(r.Context(), username)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "user not found",
			})
			return
		}

		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to get public user profile",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":                user.ID,
		"username":          user.Username,
		"display_name":      profileTextPointer(user.DisplayName),
		"bio":               profileTextPointer(user.Bio),
		"is_profile_public": user.IsProfilePublic,
		"is_library_public": user.IsLibraryPublic,
		"created_at":        user.CreatedAt,
	})
}

func (h *Handler) updateCurrentUserProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "authentication required",
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req updateUserProfileRequest
	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON request body",
		})
		return
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "request body must contain a single JSON object",
		})
		return
	}

	params := sqldb.UpdateUserProfileParams{
		ID: userID,
	}

	hasUpdates := false

	if req.DisplayName != nil {
		value, err := parseNullableProfileField(
			req.DisplayName,
			maxDisplayNameLength,
			"display_name",
		)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": err.Error(),
			})
			return
		}

		params.DisplayName = value
		params.UpdateDisplayName = true
		hasUpdates = true
	}

	if req.Bio != nil {
		value, err := parseNullableProfileField(
			req.Bio,
			maxBioLength,
			"bio",
		)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": err.Error(),
			})
			return
		}

		params.Bio = value
		params.UpdateBio = true
		hasUpdates = true
	}

	if !hasUpdates {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "at least one profile field must be provided",
		})
		return
	}

	user, err := h.queries.UpdateUserProfile(r.Context(), params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "user not found",
			})
			return
		}

		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to update user profile",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":                user.ID,
		"username":          user.Username,
		"display_name":      profileTextPointer(user.DisplayName),
		"bio":               profileTextPointer(user.Bio),
		"is_profile_public": user.IsProfilePublic,
		"is_library_public": user.IsLibraryPublic,
		"created_at":        user.CreatedAt,
		"updated_at":        user.UpdatedAt,
	})
}

func parseNullableProfileField(
	raw json.RawMessage,
	maxLength int,
	fieldName string,
) (pgtype.Text, error) {
	if strings.TrimSpace(string(raw)) == "null" {
		return pgtype.Text{}, nil
	}

	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return pgtype.Text{}, fmt.Errorf("%s must be a string or null", fieldName)
	}

	value = strings.TrimSpace(value)

	if !utf8.ValidString(value) {
		return pgtype.Text{}, fmt.Errorf("%s must contain valid UTF-8", fieldName)
	}

	if strings.ContainsRune(value, '\x00') {
		return pgtype.Text{}, fmt.Errorf("%s must not contain null characters", fieldName)
	}

	if utf8.RuneCountInString(value) > maxLength {
		return pgtype.Text{}, fmt.Errorf(
			"%s must not exceed %d characters",
			fieldName,
			maxLength,
		)
	}

	return nullableText(&value), nil
}

func profileTextPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}

	return &value.String
}
