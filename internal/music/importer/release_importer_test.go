package importer

import (
	"context"
	"errors"
	"testing"

	sqldb "music-platform/internal/database/sqlc"
	"music-platform/internal/music"

	"github.com/jackc/pgx/v5/pgtype"
)

type releaseProviderMock struct {
	details *music.ReleaseDetails
	err     error
	calls   int
}

func (m *releaseProviderMock) GetRelease(
	_ context.Context,
	_ string,
) (*music.ReleaseDetails, error) {
	m.calls++
	return m.details, m.err
}

type releaseRepositoryMock struct {
	release       sqldb.Release
	releaseErr    error
	artists       map[string]sqldb.Artist
	artistErr     error
	createErr     error
	createCalls   int
	createdTitle  string
	createdType   string
	createdDate   pgtype.Date
	createdIDs    []int64
	createdSource string
	createdID     string
}

func (m *releaseRepositoryMock) GetReleaseByExternalID(
	_ context.Context,
	_ string,
	_ string,
) (sqldb.Release, error) {
	return m.release, m.releaseErr
}

func (m *releaseRepositoryMock) GetArtistByExternalID(
	_ context.Context,
	_ string,
	externalID string,
) (sqldb.Artist, error) {
	artist, ok := m.artists[externalID]
	if !ok {
		if m.artistErr != nil {
			return sqldb.Artist{}, m.artistErr
		}
		return sqldb.Artist{}, ErrArtistNotFound
	}
	return artist, nil
}

func (m *releaseRepositoryMock) CreateReleaseWithExternalID(
	_ context.Context,
	source string,
	externalID string,
	title string,
	releaseType string,
	releaseDate pgtype.Date,
	artistIDs []int64,
) (sqldb.Release, error) {
	m.createCalls++
	m.createdSource = source
	m.createdID = externalID
	m.createdTitle = title
	m.createdType = releaseType
	m.createdDate = releaseDate
	m.createdIDs = artistIDs

	if m.createErr != nil {
		return sqldb.Release{}, m.createErr
	}

	return sqldb.Release{
		ID:          100,
		Title:       title,
		ReleaseType: releaseType,
		ReleaseDate: releaseDate,
	}, nil
}

func validReleaseDetails() *music.ReleaseDetails {
	return &music.ReleaseDetails{
		ExternalID: "release-uuid",
		Title:      "Test Release",
		Type:       music.ReleaseTypeAlbum,
		Date:       "2026-01-15",
		ArtistCredits: []music.ReleaseArtistCredit{
			{
				ExternalID: "artist-1",
				Name:       "Artist One",
				Position:   0,
			},
			{
				ExternalID: "artist-2",
				Name:       "Artist Two",
				Position:   1,
			},
		},
	}
}

func newReleaseImporter(
	details *music.ReleaseDetails,
) (*ReleaseImportService, *releaseProviderMock, *releaseRepositoryMock) {
	provider := &releaseProviderMock{details: details}
	repository := &releaseRepositoryMock{
		releaseErr: ErrReleaseNotFound,
		artists: map[string]sqldb.Artist{
			"artist-1": {ID: 10},
			"artist-2": {ID: 20},
		},
	}

	return NewReleaseImporter(provider, repository), provider, repository
}

func TestImportReleaseSuccess(t *testing.T) {
	details := validReleaseDetails()
	service, provider, repository := newReleaseImporter(details)

	release, created, err := service.ImportRelease(
		context.Background(),
		" release-uuid ",
	)
	if err != nil {
		t.Fatalf("ImportRelease() error = %v", err)
	}

	if !created {
		t.Fatal("expected release to be created")
	}
	if release.ID != 100 {
		t.Fatalf("release ID = %d, want 100", release.ID)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
	if repository.createCalls != 1 {
		t.Fatalf("create calls = %d, want 1", repository.createCalls)
	}
	if repository.createdSource != musicBrainzSource {
		t.Fatalf("source = %q", repository.createdSource)
	}
	if repository.createdID != "release-uuid" {
		t.Fatalf("external ID = %q", repository.createdID)
	}
	if repository.createdTitle != "Test Release" {
		t.Fatalf("title = %q", repository.createdTitle)
	}
	if repository.createdType != "album" {
		t.Fatalf("type = %q, want album", repository.createdType)
	}
	if len(repository.createdIDs) != 2 ||
		repository.createdIDs[0] != 10 ||
		repository.createdIDs[1] != 20 {
		t.Fatalf("artist IDs = %v, want [10 20]", repository.createdIDs)
	}
	if !repository.createdDate.Valid ||
		repository.createdDate.Time.Format("2006-01-02") != "2026-01-15" {
		t.Fatalf("unexpected release date: %+v", repository.createdDate)
	}
}

func TestImportReleaseAlreadyExists(t *testing.T) {
	service, provider, repository := newReleaseImporter(nil)
	repository.release = sqldb.Release{
		ID:    55,
		Title: "Existing Release",
	}
	repository.releaseErr = nil

	release, created, err := service.ImportRelease(
		context.Background(),
		"release-uuid",
	)
	if err != nil {
		t.Fatalf("ImportRelease() error = %v", err)
	}

	if created {
		t.Fatal("expected existing release")
	}
	if release.ID != 55 {
		t.Fatalf("release ID = %d, want 55", release.ID)
	}
	if provider.calls != 0 {
		t.Fatalf("provider calls = %d, want 0", provider.calls)
	}
	if repository.createCalls != 0 {
		t.Fatalf("create calls = %d, want 0", repository.createCalls)
	}
}

func TestImportReleaseRequiresExternalID(t *testing.T) {
	service, provider, repository := newReleaseImporter(nil)

	_, _, err := service.ImportRelease(context.Background(), "  ")
	if !errors.Is(err, ErrInvalidReleaseExternalID) {
		t.Fatalf("error = %v, want ErrInvalidReleaseExternalID", err)
	}
	if provider.calls != 0 || repository.createCalls != 0 {
		t.Fatal("dependencies should not be called")
	}
}

func TestImportReleaseProviderError(t *testing.T) {
	expectedErr := errors.New("provider unavailable")
	service, provider, repository := newReleaseImporter(nil)
	provider.err = expectedErr

	_, _, err := service.ImportRelease(
		context.Background(),
		"release-uuid",
	)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("error = %v, want provider error", err)
	}
	if repository.createCalls != 0 {
		t.Fatal("release must not be created")
	}
}

func TestImportReleaseInvalidProviderData(t *testing.T) {
	tests := []struct {
		name   string
		change func(*music.ReleaseDetails)
	}{
		{
			name: "nil details",
			change: func(details *music.ReleaseDetails) {
				_ = details
			},
		},
		{
			name: "empty title",
			change: func(details *music.ReleaseDetails) {
				details.Title = " "
			},
		},
		{
			name: "wrong external ID",
			change: func(details *music.ReleaseDetails) {
				details.ExternalID = "another-id"
			},
		},
		{
			name: "no artist credits",
			change: func(details *music.ReleaseDetails) {
				details.ArtistCredits = nil
			},
		},
		{
			name: "empty artist external ID",
			change: func(details *music.ReleaseDetails) {
				details.ArtistCredits[0].ExternalID = " "
			},
		},
		{
			name: "invalid date",
			change: func(details *music.ReleaseDetails) {
				details.Date = "not-a-date"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			details := validReleaseDetails()
			if tt.name == "nil details" {
				details = nil
			} else {
				tt.change(details)
			}

			service, _, repository := newReleaseImporter(details)

			_, _, err := service.ImportRelease(
				context.Background(),
				"release-uuid",
			)
			if !errors.Is(err, ErrInvalidReleaseData) {
				t.Fatalf("error = %v, want ErrInvalidReleaseData", err)
			}
			if repository.createCalls != 0 {
				t.Fatal("release must not be created")
			}
		})
	}
}

func TestImportReleaseRequiresImportedArtists(t *testing.T) {
	service, _, repository := newReleaseImporter(validReleaseDetails())
	delete(repository.artists, "artist-2")

	_, _, err := service.ImportRelease(
		context.Background(),
		"release-uuid",
	)
	if !errors.Is(err, ErrReleaseArtistNotFound) {
		t.Fatalf("error = %v, want ErrReleaseArtistNotFound", err)
	}
	if repository.createCalls != 0 {
		t.Fatal("release must not be created when an artist is missing")
	}
}

func TestImportReleaseDuplicateArtistCredit(t *testing.T) {
	details := validReleaseDetails()
	details.ArtistCredits[1].ExternalID = "artist-1"

	service, _, repository := newReleaseImporter(details)

	_, _, err := service.ImportRelease(
		context.Background(),
		"release-uuid",
	)
	if !errors.Is(err, ErrDuplicateArtistCredit) {
		t.Fatalf("error = %v, want ErrDuplicateArtistCredit", err)
	}
	if repository.createCalls != 0 {
		t.Fatal("release must not be created")
	}
}

func TestImportReleaseUnknownTypeUsesOther(t *testing.T) {
	details := validReleaseDetails()
	details.Type = "unknown"

	service, _, repository := newReleaseImporter(details)

	_, _, err := service.ImportRelease(
		context.Background(),
		"release-uuid",
	)
	if err != nil {
		t.Fatalf("ImportRelease() error = %v", err)
	}
	if repository.createdType != "other" {
		t.Fatalf("release type = %q, want other", repository.createdType)
	}
}

func TestParseMusicBrainzReleaseDate(t *testing.T) {
	tests := []struct {
		name      string
		value     string
		wantValid bool
		wantDate  string
		wantErr   bool
	}{
		{
			name:      "full date",
			value:     "2026-01-15",
			wantValid: true,
			wantDate:  "2026-01-15",
		},
		{
			name:  "year only",
			value: "2026",
		},
		{
			name:  "year and month",
			value: "2026-01",
		},
		{
			name:    "invalid date",
			value:   "2026-99-99",
			wantErr: true,
		},
		{
			name:  "empty date",
			value: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date, err := parseMusicBrainzReleaseDate(tt.value)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if date.Valid != tt.wantValid {
				t.Fatalf("date.Valid = %v, want %v", date.Valid, tt.wantValid)
			}
			if tt.wantValid && date.Time.Format("2006-01-02") != tt.wantDate {
				t.Fatalf("date = %s, want %s",
					date.Time.Format("2006-01-02"),
					tt.wantDate,
				)
			}
		})
	}
}
