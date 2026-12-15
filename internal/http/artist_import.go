package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	"music-platform/internal/music"
	"music-platform/internal/music/importer"
)

var musicBrainzIDPattern = regexp.MustCompile(
	`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`,
)

func (h *Handler) importArtistFromMusicBrainz(
	w http.ResponseWriter,
	r *http.Request,
) {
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
	artist, created, err := h.artistImporter.ImportArtist(
		r.Context(),
		externalID,
	)
	if err != nil {
		switch {
		case errors.Is(err, importer.ErrInvalidExternalID),
			errors.Is(err, music.ErrInvalidRequest):
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid MusicBrainz artist ID",
			})

		case errors.Is(err, music.ErrNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "artist not found in MusicBrainz",
			})

		case errors.Is(err, music.ErrRateLimited),
			errors.Is(err, music.ErrUnavailable):
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error": "MusicBrainz is temporarily unavailable",
			})

		case errors.Is(err, importer.ErrInvalidArtistData):
			writeJSON(w, http.StatusBadGateway, map[string]string{
				"error": "MusicBrainz returned invalid artist data",
			})

		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "failed to import artist",
			})
		}
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}

	writeJSON(w, status, artist)
}
