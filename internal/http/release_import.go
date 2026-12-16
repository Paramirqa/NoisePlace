package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"music-platform/internal/music"
	"music-platform/internal/music/importer"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) registerReleaseImportRoutes(r chi.Router) {
	r.With(h.adminMiddleware).Post(
		"/api/v1/releases/import/musicbrainz",
		h.importReleaseFromMusicBrainz,
	)
}

func (h *Handler) importReleaseFromMusicBrainz(
	w http.ResponseWriter,
	r *http.Request,
) {
	if h.releaseImporter == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "MusicBrainz release import is not configured",
		})
		return
	}

	var req struct {
		MusicBrainzID string `json:"musicbrainz_id"`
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

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "request body must contain a single JSON object",
		})
		return
	}

	externalID := strings.TrimSpace(req.MusicBrainzID)
	if externalID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "musicbrainz_id is required",
		})
		return
	}

	if !musicBrainzIDPattern.MatchString(externalID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "musicbrainz_id must be a valid UUID",
		})
		return
	}

	release, created, err := h.releaseImporter.ImportRelease(
		r.Context(),
		externalID,
	)
	if err != nil {
		switch {
		case errors.Is(err, importer.ErrInvalidReleaseExternalID),
			errors.Is(err, music.ErrInvalidRequest):
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid MusicBrainz release ID",
			})

		case errors.Is(err, music.ErrNotFound),
			errors.Is(err, importer.ErrReleaseNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "release not found in MusicBrainz",
			})

		case errors.Is(err, importer.ErrReleaseArtistNotFound):
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": "one or more release artists are not imported; import all artists first",
			})

		case errors.Is(err, music.ErrRateLimited),
			errors.Is(err, music.ErrUnavailable):
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error": "MusicBrainz is temporarily unavailable",
			})

		case errors.Is(err, importer.ErrInvalidReleaseData),
			errors.Is(err, importer.ErrDuplicateArtistCredit):
			writeJSON(w, http.StatusBadGateway, map[string]string{
				"error": "MusicBrainz returned invalid release data",
			})

		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "failed to import release",
			})
		}
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}

	writeJSON(w, status, release)
}
