package importer

import (
	"context"
	"errors"
	"testing"

	sqldb "music-platform/internal/database/sqlc"
	"music-platform/internal/music"
)

type mockProvider struct {
	details *music.ArtistDetails
	err     error
	calls   int
}

func (m *mockProvider) GetArtist(
	_ context.Context,
	externalID string,
) (*music.ArtistDetails, error) {
	m.calls++
	return m.details, m.err
}

type mockRepository struct {
	artist      sqldb.Artist
	lookupErr   error
	createErr   error
	lookupCalls int
	createCalls int
}

func (m *mockRepository) GetArtistByExternalID(
	_ context.Context,
	_ string,
	_ string,
) (sqldb.Artist, error) {
	m.lookupCalls++
	return m.artist, m.lookupErr
}

func (m *mockRepository) CreateArtistWithExternalID(
	_ context.Context,
	_, _, name, normalizedName, sortName string,
) (sqldb.Artist, error) {
	m.createCalls++
	if m.createErr != nil {
		return sqldb.Artist{}, m.createErr
	}

	return sqldb.Artist{
		ID:             42,
		Name:           name,
		NormalizedName: normalizedName,
	}, nil
}

func TestImportArtistCreatesNewArtist(t *testing.T) {
	provider := &mockProvider{
		details: &music.ArtistDetails{
			ExternalID: "musicbrainz-artist-id",
			Name:       "  Test Artist  ",
			SortName:   " Artist, Test ",
		},
	}
	repository := &mockRepository{
		lookupErr: ErrArtistNotFound,
	}

	service := New(provider, repository)

	artist, created, err := service.ImportArtist(
		context.Background(),
		"musicbrainz-artist-id",
	)
	if err != nil {
		t.Fatalf("ImportArtist() error = %v", err)
	}

	if !created {
		t.Fatal("expected created to be true")
	}
	if artist.ID != 42 {
		t.Fatalf("expected artist ID 42, got %d", artist.ID)
	}
	if artist.Name != "Test Artist" {
		t.Fatalf("unexpected artist name %q", artist.Name)
	}
	if artist.NormalizedName != "test artist" {
		t.Fatalf("unexpected normalized name %q", artist.NormalizedName)
	}
	if provider.calls != 1 {
		t.Fatalf("expected one provider call, got %d", provider.calls)
	}
	if repository.createCalls != 1 {
		t.Fatalf("expected one create call, got %d", repository.createCalls)
	}
}

func TestImportArtistReturnsExistingArtist(t *testing.T) {
	existing := sqldb.Artist{
		ID:             7,
		Name:           "Existing Artist",
		NormalizedName: "existing artist",
	}

	provider := &mockProvider{}
	repository := &mockRepository{
		artist: existing,
	}

	service := New(provider, repository)

	artist, created, err := service.ImportArtist(
		context.Background(),
		"musicbrainz-artist-id",
	)
	if err != nil {
		t.Fatalf("ImportArtist() error = %v", err)
	}

	if created {
		t.Fatal("expected created to be false")
	}
	if artist.ID != existing.ID {
		t.Fatalf("expected existing artist ID %d, got %d", existing.ID, artist.ID)
	}
	if provider.calls != 0 {
		t.Fatalf("provider must not be called, got %d calls", provider.calls)
	}
	if repository.createCalls != 0 {
		t.Fatalf("artist must not be created, got %d calls", repository.createCalls)
	}
}

func TestImportArtistReturnsProviderError(t *testing.T) {
	providerErr := errors.New("MusicBrainz unavailable")
	provider := &mockProvider{err: providerErr}
	repository := &mockRepository{
		lookupErr: ErrArtistNotFound,
	}

	service := New(provider, repository)

	_, _, err := service.ImportArtist(
		context.Background(),
		"musicbrainz-artist-id",
	)
	if !errors.Is(err, providerErr) {
		t.Fatalf("expected provider error %v, got %v", providerErr, err)
	}
	if repository.createCalls != 0 {
		t.Fatal("artist must not be created when provider fails")
	}
}
