package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"music-platform/internal/music"
)

type musicBrainzSearchTestProvider struct {
	artistPage  music.ArtistSearchPage
	releasePage music.ReleaseSearchPage

	artistErr  error
	releaseErr error

	artistQuery   string
	releaseQuery  string
	artistLimit   int
	releaseLimit  int
	artistOffset  int
	releaseOffset int
}

func (p *musicBrainzSearchTestProvider) SearchArtistsPage(
	_ context.Context,
	query string,
	limit int,
	offset int,
) (music.ArtistSearchPage, error) {
	p.artistQuery = query
	p.artistLimit = limit
	p.artistOffset = offset
	return p.artistPage, p.artistErr
}

func (p *musicBrainzSearchTestProvider) SearchReleasesPage(
	_ context.Context,
	query string,
	limit int,
	offset int,
) (music.ReleaseSearchPage, error) {
	p.releaseQuery = query
	p.releaseLimit = limit
	p.releaseOffset = offset
	return p.releasePage, p.releaseErr
}

func TestSearchMusicBrainzArtists(t *testing.T) {
	provider := &musicBrainzSearchTestProvider{
		artistPage: music.ArtistSearchPage{
			Items: []music.ArtistSearchResult{
				{
					ExternalID:     "artist-mbid",
					Name:           "Radiohead",
					SortName:       "Radiohead",
					Country:        "GB",
					Disambiguation: "English rock band",
				},
			},
			Total:  42,
			Limit:  10,
			Offset: 5,
		},
	}

	handler := &Handler{
		musicSearchProvider: provider,
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/musicbrainz/artists/search?q=Radiohead&limit=10&offset=5",
		nil,
	)
	rec := httptest.NewRecorder()

	handler.searchMusicBrainzArtists(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: got %d, want %d; body: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}

	var response musicBrainzSearchResponse[musicBrainzArtistSearchItem]
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(response.Items) != 1 {
		t.Fatalf("unexpected number of items: got %d, want 1", len(response.Items))
	}

	artist := response.Items[0]

	if artist.ExternalID != "artist-mbid" {
		t.Errorf("unexpected external ID: got %q", artist.ExternalID)
	}
	if artist.Name != "Radiohead" {
		t.Errorf("unexpected artist name: got %q", artist.Name)
	}
	if artist.SortName != "Radiohead" {
		t.Errorf("unexpected sort name: got %q", artist.SortName)
	}
	if artist.Country != "GB" {
		t.Errorf("unexpected country: got %q", artist.Country)
	}
	if artist.Disambiguation != "English rock band" {
		t.Errorf("unexpected disambiguation: got %q", artist.Disambiguation)
	}

	if response.Total != 42 || response.Limit != 10 || response.Offset != 5 {
		t.Errorf("unexpected pagination metadata: %+v", response)
	}

	if provider.artistQuery != "Radiohead" {
		t.Errorf("unexpected provider query: got %q", provider.artistQuery)
	}
	if provider.artistLimit != 10 || provider.artistOffset != 5 {
		t.Errorf("unexpected provider pagination: limit=%d offset=%d",
			provider.artistLimit, provider.artistOffset)
	}
}

func TestSearchMusicBrainzReleases(t *testing.T) {
	provider := &musicBrainzSearchTestProvider{
		releasePage: music.ReleaseSearchPage{
			Items: []music.ReleaseSearchResult{
				{
					ExternalID: "release-mbid",
					Title:      "OK Computer",
					Type:       music.ReleaseTypeAlbum,
					Date:       "1997-06-16",
					Country:    "GB",
					ArtistCredits: []music.ReleaseArtistCredit{
						{
							ExternalID: "artist-mbid",
							Name:       "Radiohead",
							JoinPhrase: "",
							Position:   0,
						},
					},
				},
			},
			Total:  15,
			Limit:  20,
			Offset: 0,
		},
	}

	handler := &Handler{
		musicSearchProvider: provider,
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/musicbrainz/releases/search?q=OK+Computer",
		nil,
	)
	rec := httptest.NewRecorder()

	handler.searchMusicBrainzReleases(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: got %d, want %d; body: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}

	var response musicBrainzSearchResponse[musicBrainzReleaseSearchItem]
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(response.Items) != 1 {
		t.Fatalf("unexpected number of items: got %d, want 1", len(response.Items))
	}

	release := response.Items[0]

	if release.ExternalID != "release-mbid" {
		t.Errorf("unexpected external ID: got %q", release.ExternalID)
	}
	if release.Title != "OK Computer" {
		t.Errorf("unexpected title: got %q", release.Title)
	}
	if release.Type != music.ReleaseTypeAlbum {
		t.Errorf("unexpected release type: got %q", release.Type)
	}
	if release.Date != "1997-06-16" {
		t.Errorf("unexpected date: got %q", release.Date)
	}
	if release.Country != "GB" {
		t.Errorf("unexpected country: got %q", release.Country)
	}

	if len(release.ArtistCredits) != 1 {
		t.Fatalf("unexpected number of artist credits: got %d",
			len(release.ArtistCredits))
	}

	credit := release.ArtistCredits[0]

	if credit.ExternalID != "artist-mbid" ||
		credit.Name != "Radiohead" ||
		credit.Position != 0 {
		t.Errorf("unexpected artist credit: %+v", credit)
	}

	if response.Total != 15 || response.Limit != 20 || response.Offset != 0 {
		t.Errorf("unexpected pagination metadata: %+v", response)
	}

	if provider.releaseQuery != "OK Computer" {
		t.Errorf("unexpected provider query: got %q", provider.releaseQuery)
	}
	if provider.releaseLimit != defaultMusicBrainzSearchLimit {
		t.Errorf("unexpected default limit: got %d", provider.releaseLimit)
	}
}

func TestMusicBrainzSearchValidation(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantStatus int
	}{
		{
			name:       "missing query",
			query:      "",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "whitespace query",
			query:      "   ",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "query too long",
			query:      strings.Repeat("a", maxMusicBrainzSearchQuerySize+1),
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := &musicBrainzSearchTestProvider{}
			handler := &Handler{
				musicSearchProvider: provider,
			}

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/musicbrainz/artists/search?q="+url.QueryEscape(tt.query),
				nil,
			)
			rec := httptest.NewRecorder()

			handler.searchMusicBrainzArtists(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("unexpected status: got %d, want %d; body: %s",
					rec.Code, tt.wantStatus, rec.Body.String())
			}

			if provider.artistQuery != "" {
				t.Errorf("provider must not be called for invalid query")
			}
		})
	}
}

func TestMusicBrainzSearchPaginationValidation(t *testing.T) {
	tests := []struct {
		name   string
		params string
	}{
		{name: "zero limit", params: "limit=0"},
		{name: "negative limit", params: "limit=-1"},
		{name: "limit above maximum", params: "limit=101"},
		{name: "non-numeric limit", params: "limit=abc"},
		{name: "negative offset", params: "offset=-1"},
		{name: "non-numeric offset", params: "offset=abc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := &musicBrainzSearchTestProvider{}
			handler := &Handler{
				musicSearchProvider: provider,
			}

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/musicbrainz/artists/search?q=test&"+tt.params,
				nil,
			)
			rec := httptest.NewRecorder()

			handler.searchMusicBrainzArtists(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("unexpected status: got %d, want %d; body: %s",
					rec.Code, http.StatusBadRequest, rec.Body.String())
			}

			if provider.artistQuery != "" {
				t.Errorf("provider must not be called for invalid pagination")
			}
		})
	}
}

func TestMusicBrainzSearchProviderErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{
			name:       "invalid request",
			err:        music.ErrInvalidRequest,
			wantStatus: http.StatusBadRequest,
			wantBody:   "invalid MusicBrainz search request",
		},
		{
			name:       "rate limited",
			err:        music.ErrRateLimited,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "MusicBrainz is temporarily unavailable",
		},
		{
			name:       "unavailable",
			err:        music.ErrUnavailable,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "MusicBrainz is temporarily unavailable",
		},
		{
			name:       "unexpected provider error",
			err:        errors.New("internal provider details"),
			wantStatus: http.StatusBadGateway,
			wantBody:   "MusicBrainz search failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := &musicBrainzSearchTestProvider{
				artistErr: tt.err,
			}
			handler := &Handler{
				musicSearchProvider: provider,
			}

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/musicbrainz/artists/search?q=test",
				nil,
			)
			rec := httptest.NewRecorder()

			handler.searchMusicBrainzArtists(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("unexpected status: got %d, want %d; body: %s",
					rec.Code, tt.wantStatus, rec.Body.String())
			}

			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("unexpected response body: got %q, want it to contain %q",
					rec.Body.String(), tt.wantBody)
			}

			if strings.Contains(rec.Body.String(), "internal provider details") {
				t.Error("response must not expose internal provider errors")
			}
		})
	}
}

func TestMusicBrainzSearchProviderNotConfigured(t *testing.T) {
	handler := &Handler{}

	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name:    "artists",
			handler: handler.searchMusicBrainzArtists,
		},
		{
			name:    "releases",
			handler: handler.searchMusicBrainzReleases,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodGet,
				"/?q=test",
				nil,
			)
			rec := httptest.NewRecorder()

			tt.handler(rec, req)

			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("unexpected status: got %d, want %d; body: %s",
					rec.Code, http.StatusServiceUnavailable, rec.Body.String())
			}
		})
	}
}
