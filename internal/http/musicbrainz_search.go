package http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"music-platform/internal/music"

	"github.com/go-chi/chi/v5"
)

const (
	defaultMusicBrainzSearchLimit = 20
	maxMusicBrainzSearchLimit     = 100
	maxMusicBrainzSearchQuerySize = 200
)

type musicBrainzArtistSearchItem struct {
	ExternalID     string `json:"external_id"`
	Name           string `json:"name"`
	SortName       string `json:"sort_name"`
	Country        string `json:"country"`
	Disambiguation string `json:"disambiguation"`
}

type musicBrainzReleaseArtistCredit struct {
	ExternalID string `json:"external_id"`
	Name       string `json:"name"`
	JoinPhrase string `json:"join_phrase"`
	Position   int    `json:"position"`
}

type musicBrainzReleaseSearchItem struct {
	ExternalID    string                           `json:"external_id"`
	Title         string                           `json:"title"`
	Type          music.ReleaseType                `json:"type"`
	Date          string                           `json:"date"`
	Country       string                           `json:"country"`
	ArtistCredits []musicBrainzReleaseArtistCredit `json:"artist_credits"`
}

type musicBrainzSearchResponse[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

func (h *Handler) registerMusicBrainzSearchRoutes(r chi.Router) {
	r.With(h.adminMiddleware).Get(
		"/api/v1/musicbrainz/artists/search",
		h.searchMusicBrainzArtists,
	)

	r.With(h.adminMiddleware).Get(
		"/api/v1/musicbrainz/releases/search",
		h.searchMusicBrainzReleases,
	)
}

func (h *Handler) searchMusicBrainzArtists(
	w http.ResponseWriter,
	r *http.Request,
) {
	if h.musicSearchProvider == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "MusicBrainz search is not configured",
		})
		return
	}

	query, limit, offset, ok := parseMusicBrainzSearchParams(w, r)
	if !ok {
		return
	}

	page, err := h.musicSearchProvider.SearchArtistsPage(
		r.Context(),
		query,
		limit,
		offset,
	)
	if err != nil {
		writeMusicBrainzSearchError(w, err)
		return
	}

	items := make([]musicBrainzArtistSearchItem, 0, len(page.Items))
	for _, artist := range page.Items {
		items = append(items, musicBrainzArtistSearchItem{
			ExternalID:     artist.ExternalID,
			Name:           artist.Name,
			SortName:       artist.SortName,
			Country:        artist.Country,
			Disambiguation: artist.Disambiguation,
		})
	}

	writeJSON(w, http.StatusOK, musicBrainzSearchResponse[musicBrainzArtistSearchItem]{
		Items:  items,
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
	})
}

func (h *Handler) searchMusicBrainzReleases(
	w http.ResponseWriter,
	r *http.Request,
) {
	if h.musicSearchProvider == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "MusicBrainz search is not configured",
		})
		return
	}

	query, limit, offset, ok := parseMusicBrainzSearchParams(w, r)
	if !ok {
		return
	}

	page, err := h.musicSearchProvider.SearchReleasesPage(
		r.Context(),
		query,
		limit,
		offset,
	)
	if err != nil {
		writeMusicBrainzSearchError(w, err)
		return
	}

	items := make([]musicBrainzReleaseSearchItem, 0, len(page.Items))
	for _, release := range page.Items {
		credits := make(
			[]musicBrainzReleaseArtistCredit,
			0,
			len(release.ArtistCredits),
		)

		for _, credit := range release.ArtistCredits {
			credits = append(credits, musicBrainzReleaseArtistCredit{
				ExternalID: credit.ExternalID,
				Name:       credit.Name,
				JoinPhrase: credit.JoinPhrase,
				Position:   credit.Position,
			})
		}

		items = append(items, musicBrainzReleaseSearchItem{
			ExternalID:    release.ExternalID,
			Title:         release.Title,
			Type:          release.Type,
			Date:          release.Date,
			Country:       release.Country,
			ArtistCredits: credits,
		})
	}

	writeJSON(w, http.StatusOK, musicBrainzSearchResponse[musicBrainzReleaseSearchItem]{
		Items:  items,
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
	})
}

func parseMusicBrainzSearchParams(
	w http.ResponseWriter,
	r *http.Request,
) (string, int, int, bool) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	if query == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "q is required",
		})
		return "", 0, 0, false
	}

	if len(query) > maxMusicBrainzSearchQuerySize {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "q must not exceed 200 bytes",
		})
		return "", 0, 0, false
	}

	limit := defaultMusicBrainzSearchLimit
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > maxMusicBrainzSearchLimit {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "limit must be between 1 and 100",
			})
			return "", 0, 0, false
		}

		limit = parsed
	}

	offset := 0
	if value := r.URL.Query().Get("offset"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "offset must be a non-negative integer",
			})
			return "", 0, 0, false
		}

		offset = parsed
	}

	return query, limit, offset, true
}

func writeMusicBrainzSearchError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, music.ErrInvalidRequest):
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid MusicBrainz search request",
		})

	case errors.Is(err, music.ErrRateLimited),
		errors.Is(err, music.ErrUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "MusicBrainz is temporarily unavailable",
		})

	default:
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"error": "MusicBrainz search failed",
		})
	}
}
