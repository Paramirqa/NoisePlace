package musicbrainz

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"music-platform/internal/music"
)

func TestName(t *testing.T) {
	client := NewClient()

	if got := client.Name(); got != "musicbrainz" {
		t.Fatalf("Name() = %q, want %q", got, "musicbrainz")
	}
}

func TestSearchArtists(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q, want GET", r.Method)
		}

		if r.URL.Path != "/artist/" {
			t.Errorf("path = %q, want /artist/", r.URL.Path)
		}

		if got := r.URL.Query().Get("query"); got != "Radiohead" {
			t.Errorf("query = %q, want Radiohead", got)
		}

		if got := r.URL.Query().Get("fmt"); got != "json" {
			t.Errorf("fmt = %q, want json", got)
		}

		if got := r.URL.Query().Get("limit"); got != "25" {
			t.Errorf("limit = %q, want 25", got)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"artists": []map[string]any{
				{
					"id":             "artist-123",
					"name":           "Radiohead",
					"sort-name":      "Radiohead",
					"country":        "GB",
					"disambiguation": "English alternative rock band",
				},
			},
		})
	}))
	defer server.Close()

	client := newClient(server.Client(), server.URL)

	results, err := client.SearchArtists(context.Background(), "Radiohead")
	if err != nil {
		t.Fatalf("SearchArtists() error = %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}

	got := results[0]

	if got.ExternalID != "artist-123" {
		t.Errorf("ExternalID = %q, want artist-123", got.ExternalID)
	}
	if got.Name != "Radiohead" {
		t.Errorf("Name = %q, want Radiohead", got.Name)
	}
	if got.Country != "GB" {
		t.Errorf("Country = %q, want GB", got.Country)
	}
	if got.Disambiguation != "English alternative rock band" {
		t.Errorf("Disambiguation = %q, unexpected value", got.Disambiguation)
	}
}

func TestSearchArtists_RejectsEmptyQuery(t *testing.T) {
	client := NewClient()

	_, err := client.SearchArtists(context.Background(), "   ")

	if !errors.Is(err, music.ErrInvalidRequest) {
		t.Fatalf("error = %v, want ErrInvalidRequest", err)
	}
}

func TestGetArtist(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q, want GET", r.Method)
		}

		if r.URL.Path != "/artist/artist-123" {
			t.Errorf("path = %q, want /artist/artist-123", r.URL.Path)
		}

		if got := r.URL.Query().Get("fmt"); got != "json" {
			t.Errorf("fmt = %q, want json", got)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "artist-123",
			"name": "Radiohead",
			"sort-name": "Radiohead",
			"country": "GB",
			"disambiguation": "English alternative rock band",
			"life-span": {
				"begin": "1985",
				"end": ""
			}
		}`))
	}))
	defer server.Close()

	client := newClient(server.Client(), server.URL)

	result, err := client.GetArtist(context.Background(), "artist-123")
	if err != nil {
		t.Fatalf("GetArtist() error = %v", err)
	}

	if result.ExternalID != "artist-123" {
		t.Errorf("ExternalID = %q, want artist-123", result.ExternalID)
	}
	if result.Name != "Radiohead" {
		t.Errorf("Name = %q, want Radiohead", result.Name)
	}
	if result.BeginDate != "1985" {
		t.Errorf("BeginDate = %q, want 1985", result.BeginDate)
	}
	if result.EndDate != "" {
		t.Errorf("EndDate = %q, want empty", result.EndDate)
	}
}

func TestGetArtist_RejectsEmptyID(t *testing.T) {
	client := NewClient()

	_, err := client.GetArtist(context.Background(), " ")

	if !errors.Is(err, music.ErrInvalidRequest) {
		t.Fatalf("error = %v, want ErrInvalidRequest", err)
	}
}
