package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	sqldb "music-platform/internal/database/sqlc"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type artistReleaseResponse struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	ReleaseType string  `json:"release_type"`
	ReleaseDate *string `json:"release_date"`
	CoverURL    *string `json:"cover_url"`
}

func (h *Handler) registerArtistRoutes(r chi.Router) {
	r.With(h.adminMiddleware).Post("/api/v1/artists", h.createArtist)
	r.Get("/api/v1/artists/{id}", h.getArtist)
	r.Get("/api/v1/artists", h.searchArtists)
	r.Get("/api/v1/artists/{id}/releases", h.listArtistReleases)
	r.With(h.adminMiddleware).Put("/api/v1/artists/{id}", h.updateArtist)
	if h.artistImporter != nil {
		r.With(h.adminMiddleware).Post(
			"/api/v1/artists/import/musicbrainz",
			h.importArtistFromMusicBrainz,
		)
	}
}

func (h *Handler) createArtist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name           string  `json:"name"`
		NormalizedName string  `json:"normalized_name"`
		SortName       *string `json:"sort_name"`
		Description    *string `json:"description"`
		ImageURL       *string `json:"image_url"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON request body",
		})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "name is required",
		})
		return
	}

	normalizedName := strings.ToLower(strings.TrimSpace(req.NormalizedName))
	if normalizedName == "" {
		normalizedName = strings.ToLower(name)
	}

	if req.SortName != nil {
		value := strings.TrimSpace(*req.SortName)
		req.SortName = &value
	}

	if req.Description != nil {
		value := strings.TrimSpace(*req.Description)
		req.Description = &value
	}

	if req.ImageURL != nil {
		value := strings.TrimSpace(*req.ImageURL)
		req.ImageURL = &value
	}

	artist, err := h.queries.CreateArtist(r.Context(), sqldb.CreateArtistParams{
		Name:           name,
		NormalizedName: normalizedName,
		SortName:       nullableText(req.SortName),
		Description:    nullableText(req.Description),
		ImageUrl:       nullableText(req.ImageURL),
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to create artist",
		})
		return
	}

	writeJSON(w, http.StatusCreated, artist)
}

func (h *Handler) getArtist(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid artist id",
		})
		return
	}

	artist, err := h.queries.GetArtist(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "artist not found",
			})
			return
		}

		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to get artist",
		})
		return
	}

	writeJSON(w, http.StatusOK, artist)
}

func (h *Handler) searchArtists(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()

	query := strings.ToLower(strings.TrimSpace(params.Get("query")))

	limit := int32(20)
	offset := int32(0)

	if value := params.Get("limit"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 32)
		if err != nil || parsed < 1 || parsed > 100 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "limit must be between 1 and 100",
			})
			return
		}
		limit = int32(parsed)
	}

	if value := params.Get("offset"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 32)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "offset must be a non-negative integer",
			})
			return
		}
		offset = int32(parsed)
	}

	sortBy := strings.ToLower(strings.TrimSpace(params.Get("sort_by")))
	if sortBy == "" {
		sortBy = "name"
	}

	if sortBy != "name" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "sort_by must be name",
		})
		return
	}

	sortOrder := strings.ToLower(strings.TrimSpace(params.Get("sort_order")))
	if sortOrder == "" {
		sortOrder = "asc"
	}

	if sortOrder != "asc" && sortOrder != "desc" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "sort_order must be asc or desc",
		})
		return
	}

	artists, err := h.queries.SearchArtists(
		r.Context(),
		sqldb.SearchArtistsParams{
			Query:      query,
			SortBy:     sortBy,
			SortOrder:  sortOrder,
			PageLimit:  limit,
			PageOffset: offset,
		},
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to search artists",
		})
		return
	}

	total, err := h.queries.CountSearchArtists(r.Context(), query)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to count artists",
		})
		return
	}

	if artists == nil {
		artists = []sqldb.Artist{}
	}

	writeJSON(w, http.StatusOK, listResponse[sqldb.Artist]{
		Items:  artists,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}

func (h *Handler) updateArtist(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid artist id",
		})
		return
	}

	var req struct {
		Name           string  `json:"name"`
		NormalizedName string  `json:"normalized_name"`
		SortName       *string `json:"sort_name"`
		Description    *string `json:"description"`
		ImageURL       *string `json:"image_url"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON request body",
		})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "name is required",
		})
		return
	}

	normalizedName := strings.ToLower(strings.TrimSpace(req.NormalizedName))
	if normalizedName == "" {
		normalizedName = strings.ToLower(name)
	}

	if req.SortName != nil {
		value := strings.TrimSpace(*req.SortName)
		req.SortName = &value
	}

	if req.Description != nil {
		value := strings.TrimSpace(*req.Description)
		req.Description = &value
	}

	if req.ImageURL != nil {
		value := strings.TrimSpace(*req.ImageURL)
		req.ImageURL = &value
	}

	artist, err := h.queries.UpdateArtist(r.Context(), sqldb.UpdateArtistParams{
		ID:             id,
		Name:           name,
		NormalizedName: normalizedName,
		SortName:       nullableText(req.SortName),
		Description:    nullableText(req.Description),
		ImageUrl:       nullableText(req.ImageURL),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "artist not found",
			})
			return
		}

		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to update artist",
		})
		return
	}

	writeJSON(w, http.StatusOK, artist)
}

func (h *Handler) listArtistReleases(w http.ResponseWriter, r *http.Request) {
	artistID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || artistID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid artist id",
		})
		return
	}

	_, err = h.queries.GetArtist(r.Context(), artistID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "artist not found",
			})
			return
		}

		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to get artist",
		})
		return
	}

	limit := int32(20)
	offset := int32(0)

	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 32)
		if err != nil || parsed < 1 || parsed > 100 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "limit must be between 1 and 100",
			})
			return
		}
		limit = int32(parsed)
	}

	if value := r.URL.Query().Get("offset"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 32)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "offset must be a non-negative integer",
			})
			return
		}
		offset = int32(parsed)
	}

	releases, err := h.queries.ListArtistReleases(
		r.Context(),
		sqldb.ListArtistReleasesParams{
			ArtistID:   artistID,
			PageLimit:  limit,
			PageOffset: offset,
		},
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to list artist releases",
		})
		return
	}

	total, err := h.queries.CountArtistReleases(r.Context(), artistID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to count artist releases",
		})
		return
	}

	items := make([]artistReleaseResponse, 0, len(releases))
	for _, release := range releases {
		item := artistReleaseResponse{
			ID:          release.ID,
			Title:       release.Title,
			ReleaseType: release.ReleaseType,
		}

		if release.ReleaseDate.Valid {
			date := release.ReleaseDate.Time.Format("2006-01-02")
			item.ReleaseDate = &date
		}

		if release.CoverUrl.Valid {
			coverURL := release.CoverUrl.String
			item.CoverURL = &coverURL
		}

		items = append(items, item)
	}

	writeJSON(w, http.StatusOK, listResponse[artistReleaseResponse]{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}
