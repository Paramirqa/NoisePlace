package importer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	sqldb "music-platform/internal/database/sqlc"
	"music-platform/internal/music"
)

const musicBrainzSource = "musicbrainz"

var (
	ErrInvalidExternalID = errors.New("artist importer: external ID is required")
	ErrInvalidArtistData = errors.New("artist importer: provider returned invalid artist data")
)

type Provider interface {
	GetArtist(ctx context.Context, externalID string) (*music.ArtistDetails, error)
}

type Repository interface {
	GetArtistByExternalID(
		ctx context.Context,
		source string,
		externalID string,
	) (sqldb.Artist, error)

	CreateArtistWithExternalID(
		ctx context.Context,
		source string,
		externalID string,
		name string,
		normalizedName string,
		sortName string,
	) (sqldb.Artist, error)
}

type Service struct {
	provider   Provider
	repository Repository
}

func New(provider Provider, repository Repository) *Service {
	return &Service{
		provider:   provider,
		repository: repository,
	}
}

// ImportArtist imports an artist from MusicBrainz.
// The boolean result is true when a new artist was created.
func (s *Service) ImportArtist(
	ctx context.Context,
	externalID string,
) (sqldb.Artist, bool, error) {
	externalID = strings.TrimSpace(externalID)
	if externalID == "" {
		return sqldb.Artist{}, false, ErrInvalidExternalID
	}

	existing, err := s.repository.GetArtistByExternalID(
		ctx,
		musicBrainzSource,
		externalID,
	)
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, ErrArtistNotFound) {
		return sqldb.Artist{}, false, fmt.Errorf(
			"artist importer: find existing artist: %w",
			err,
		)
	}

	details, err := s.provider.GetArtist(ctx, externalID)
	if err != nil {
		return sqldb.Artist{}, false, fmt.Errorf(
			"artist importer: get MusicBrainz artist: %w",
			err,
		)
	}

	if details == nil ||
		strings.TrimSpace(details.ExternalID) != externalID ||
		strings.TrimSpace(details.Name) == "" {
		return sqldb.Artist{}, false, ErrInvalidArtistData
	}

	name := strings.TrimSpace(details.Name)
	sortName := strings.TrimSpace(details.SortName)
	normalizedName := strings.ToLower(name)

	artist, err := s.repository.CreateArtistWithExternalID(
		ctx,
		musicBrainzSource,
		externalID,
		name,
		normalizedName,
		sortName,
	)
	if err == nil {
		return artist, true, nil
	}

	// Another request may have imported this external ID concurrently.
	// If so, return the record created by that request.
	if isUniqueViolation(err) {
		existing, lookupErr := s.repository.GetArtistByExternalID(
			ctx,
			musicBrainzSource,
			externalID,
		)
		if lookupErr == nil {
			return existing, false, nil
		}
	}

	return sqldb.Artist{}, false, fmt.Errorf(
		"artist importer: create artist: %w",
		err,
	)
}
