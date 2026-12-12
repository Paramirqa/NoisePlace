package musicbrainz

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"music-platform/internal/music"
)

func TestSearchReleases(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/release/" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		if r.URL.Query().Get("query") != "Radiohead" {
			t.Errorf("unexpected query: %s", r.URL.Query().Get("query"))
		}

		if r.URL.Query().Get("limit") != "25" {
			t.Errorf("unexpected limit: %s", r.URL.Query().Get("limit"))
		}

		_ = json.NewEncoder(w).Encode(releaseSearchResponse{
			Releases: []releaseResponse{
				{
					ID:      "album-1",
					Title:   "OK Computer",
					Date:    "1997-06-16",
					Country: "GB",
					ReleaseGroup: releaseGroup{
						PrimaryType: "Album",
					},
					ArtistCredit: []artistCredit{
						{
							Name:       "Radiohead",
							JoinPhrase: "",
							Artist: releaseArtist{
								ID:   "artist-1",
								Name: "Radiohead",
							},
						},
					},
				},
				{
					ID:    "single-1",
					Title: "Creep",
					ReleaseGroup: releaseGroup{
						PrimaryType: "Single",
					},
				},
			},
		})
	}))
	defer server.Close()

	client := newClient(server.Client(), server.URL)

	results, err := client.SearchReleases(context.Background(), "Radiohead", nil)
	if err != nil {
		t.Fatalf("SearchReleases returned error: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 releases, got %d", len(results))
	}

	if results[0].ExternalID != "album-1" {
		t.Errorf("unexpected external ID: %s", results[0].ExternalID)
	}

	if results[0].Type != music.ReleaseTypeAlbum {
		t.Errorf("unexpected release type: %s", results[0].Type)
	}

	if len(results[0].ArtistCredits) != 1 {
		t.Fatalf("expected 1 artist credit, got %d", len(results[0].ArtistCredits))
	}

	if results[0].ArtistCredits[0].Name != "Radiohead" {
		t.Errorf("unexpected artist credit name: %s", results[0].ArtistCredits[0].Name)
	}

	if results[0].ArtistCredits[0].ExternalID != "artist-1" {
		t.Errorf("unexpected artist external ID: %s", results[0].ArtistCredits[0].ExternalID)
	}
}

func TestSearchReleases_FiltersByType(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(releaseSearchResponse{
			Releases: []releaseResponse{
				{
					ID: "album-1",
					ReleaseGroup: releaseGroup{
						PrimaryType: "Album",
					},
				},
				{
					ID: "single-1",
					ReleaseGroup: releaseGroup{
						PrimaryType: "Single",
					},
				},
				{
					ID: "ep-1",
					ReleaseGroup: releaseGroup{
						PrimaryType: "EP",
					},
				},
			},
		})
	}))
	defer server.Close()

	client := newClient(server.Client(), server.URL)

	results, err := client.SearchReleases(
		context.Background(),
		"Radiohead",
		[]music.ReleaseType{music.ReleaseTypeAlbum, music.ReleaseTypeEP},
	)
	if err != nil {
		t.Fatalf("SearchReleases returned error: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 releases, got %d", len(results))
	}

	if results[0].Type != music.ReleaseTypeAlbum {
		t.Errorf("expected album, got %s", results[0].Type)
	}

	if results[1].Type != music.ReleaseTypeEP {
		t.Errorf("expected EP, got %s", results[1].Type)
	}
}

func TestSearchReleases_RejectsEmptyQuery(t *testing.T) {
	client := newClient(http.DefaultClient, "http://localhost")

	_, err := client.SearchReleases(context.Background(), "  ", nil)
	if err != music.ErrInvalidRequest {
		t.Errorf("expected ErrInvalidRequest, got %v", err)
	}
}

func TestGetRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/release/release-1" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		if r.URL.Query().Get("inc") != "artist-credits" {
			t.Errorf("unexpected inc parameter: %s", r.URL.Query().Get("inc"))
		}

		_ = json.NewEncoder(w).Encode(releaseResponse{
			ID:      "release-1",
			Title:   "OK Computer",
			Date:    "1997-06-16",
			Country: "GB",
			Barcode: "123456789",
			ReleaseGroup: releaseGroup{
				PrimaryType: "Album",
			},
			ArtistCredit: []artistCredit{
				{
					Name:       "Radiohead",
					JoinPhrase: "",
					Artist: releaseArtist{
						ID:   "artist-1",
						Name: "Radiohead",
					},
				},
			},
		})
	}))
	defer server.Close()

	client := newClient(server.Client(), server.URL)

	result, err := client.GetRelease(context.Background(), "release-1")
	if err != nil {
		t.Fatalf("GetRelease returned error: %v", err)
	}

	if result.ExternalID != "release-1" {
		t.Errorf("unexpected external ID: %s", result.ExternalID)
	}

	if result.Type != music.ReleaseTypeAlbum {
		t.Errorf("unexpected release type: %s", result.Type)
	}

	if result.Barcode != "123456789" {
		t.Errorf("unexpected barcode: %s", result.Barcode)
	}

	if len(result.ArtistCredits) != 1 {
		t.Fatalf("expected 1 artist credit, got %d", len(result.ArtistCredits))
	}

	credit := result.ArtistCredits[0]

	if credit.ExternalID != "artist-1" {
		t.Errorf("unexpected artist ID: %s", credit.ExternalID)
	}

	if credit.Name != "Radiohead" {
		t.Errorf("unexpected artist name: %s", credit.Name)
	}

	if credit.Position != 0 {
		t.Errorf("unexpected artist position: %d", credit.Position)
	}
}

func TestGetRelease_RejectsEmptyID(t *testing.T) {
	client := newClient(http.DefaultClient, "http://localhost")

	_, err := client.GetRelease(context.Background(), " ")
	if err != music.ErrInvalidRequest {
		t.Errorf("expected ErrInvalidRequest, got %v", err)
	}
}

func TestMapReleaseType(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected music.ReleaseType
	}{
		{"album", "Album", music.ReleaseTypeAlbum},
		{"single", "Single", music.ReleaseTypeSingle},
		{"ep", "EP", music.ReleaseTypeEP},
		{"unknown", "Broadcast", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapReleaseType(tt.input)
			if got != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}

func TestMapReleaseDetails_PreservesArtistCredits(t *testing.T) {
	release := releaseResponse{
		ArtistCredit: []artistCredit{
			{
				Name:       "Artist A",
				JoinPhrase: " feat. ",
				Artist: releaseArtist{
					ID:   "artist-a",
					Name: "Artist A",
				},
			},
			{
				Name: "Guest Name",
				Artist: releaseArtist{
					ID:   "artist-b",
					Name: "Artist B",
				},
			},
		},
	}

	result := mapReleaseDetails(release)

	if len(result.ArtistCredits) != 2 {
		t.Fatalf("expected 2 artist credits, got %d", len(result.ArtistCredits))
	}

	first := result.ArtistCredits[0]

	if first.ExternalID != "artist-a" {
		t.Errorf("expected artist-a, got %s", first.ExternalID)
	}

	if first.Name != "Artist A" {
		t.Errorf("expected Artist A, got %s", first.Name)
	}

	if first.JoinPhrase != " feat. " {
		t.Errorf("expected join phrase %q, got %q", " feat. ", first.JoinPhrase)
	}

	if first.Position != 0 {
		t.Errorf("expected position 0, got %d", first.Position)
	}

	second := result.ArtistCredits[1]

	if second.ExternalID != "artist-b" {
		t.Errorf("expected artist-b, got %s", second.ExternalID)
	}

	if second.Name != "Guest Name" {
		t.Errorf("expected credit name Guest Name, got %s", second.Name)
	}

	if second.Position != 1 {
		t.Errorf("expected position 1, got %d", second.Position)
	}
}

func TestMapArtistCredits_FallsBackToArtistName(t *testing.T) {
	credits := mapArtistCredits([]artistCredit{
		{
			Artist: releaseArtist{
				ID:   "artist-1",
				Name: "Official Artist Name",
			},
		},
	})

	if len(credits) != 1 {
		t.Fatalf("expected 1 artist credit, got %d", len(credits))
	}

	if credits[0].Name != "Official Artist Name" {
		t.Errorf("unexpected artist name: %s", credits[0].Name)
	}

	if credits[0].ExternalID != "artist-1" {
		t.Errorf("unexpected artist external ID: %s", credits[0].ExternalID)
	}
}

func TestMapReleaseSearchResult_PreservesArtistCredits(t *testing.T) {
	release := releaseResponse{
		ArtistCredit: []artistCredit{
			{
				Name:       "Artist A",
				JoinPhrase: " & ",
				Artist: releaseArtist{
					ID:   "artist-a",
					Name: "Artist A",
				},
			},
			{
				Name: "Artist B",
				Artist: releaseArtist{
					ID:   "artist-b",
					Name: "Artist B",
				},
			},
		},
	}

	result := mapReleaseSearchResult(release)

	if len(result.ArtistCredits) != 2 {
		t.Fatalf("expected 2 artist credits, got %d", len(result.ArtistCredits))
	}

	if result.ArtistCredits[0].JoinPhrase != " & " {
		t.Errorf("unexpected first join phrase: %q", result.ArtistCredits[0].JoinPhrase)
	}

	if result.ArtistCredits[1].Name != "Artist B" {
		t.Errorf("unexpected second artist name: %s", result.ArtistCredits[1].Name)
	}

	if result.ArtistCredits[1].Position != 1 {
		t.Errorf("expected second artist position 1, got %d", result.ArtistCredits[1].Position)
	}
}

func TestMapArtistCredits_Empty(t *testing.T) {
	credits := mapArtistCredits(nil)

	if !reflect.DeepEqual(credits, []music.ReleaseArtistCredit{}) {
		t.Errorf("expected empty artist credits, got %#v", credits)
	}
}
