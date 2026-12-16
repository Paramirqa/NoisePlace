package importer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	sqldb "music-platform/internal/database/sqlc"
	"music-platform/internal/music"

	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrInvalidReleaseExternalID = errors.New(
		"release importer: external ID is required",
	)
	ErrInvalidReleaseData = errors.New(
		"release importer: provider returned invalid release data",
	)
	ErrReleaseNotFound = errors.New(
		"release importer: release not found",
	)
	ErrReleaseArtistNotFound = errors.New(
		"release importer: artist is not imported",
	)
	ErrDuplicateArtistCredit = errors.New(
		"release importer: duplicate artist credit",
	)
)

type ReleaseImportProvider interface {
	GetRelease(
		ctx context.Context,
		externalID string,
	) (*music.ReleaseDetails, error)
}

type ReleaseImportRepository interface {
	GetReleaseByExternalID(
		ctx context.Context,
		source string,
		externalID string,
	) (sqldb.Release, error)

	GetArtistByExternalID(
		ctx context.Context,
		source string,
		externalID string,
	) (sqldb.Artist, error)

	CreateReleaseWithExternalID(
		ctx context.Context,
		source string,
		externalID string,
		title string,
		releaseType string,
		releaseDate pgtype.Date,
		artistIDs []int64,
	) (sqldb.Release, error)
}

type ReleaseImportService struct {
	provider   ReleaseImportProvider
	repository ReleaseImportRepository
}

func NewReleaseImporter(
	provider ReleaseImportProvider,
	repository ReleaseImportRepository,
) *ReleaseImportService {
	return &ReleaseImportService{
		provider:   provider,
		repository: repository,
	}
}

// ImportRelease imports a release from MusicBrainz.
// The boolean result is true when a new release was created.
func (s *ReleaseImportService) ImportRelease(
	ctx context.Context,
	externalID string,
) (sqldb.Release, bool, error) {
	externalID = strings.TrimSpace(externalID)
	if externalID == "" {
		return sqldb.Release{}, false, ErrInvalidReleaseExternalID
	}

	existing, err := s.repository.GetReleaseByExternalID(
		ctx,
		musicBrainzSource,
		externalID,
	)
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, ErrReleaseNotFound) {
		return sqldb.Release{}, false, fmt.Errorf(
			"release importer: find existing release: %w",
			err,
		)
	}

	details, err := s.provider.GetRelease(ctx, externalID)
	if err != nil {
		return sqldb.Release{}, false, fmt.Errorf(
			"release importer: get MusicBrainz release: %w",
			err,
		)
	}

	if details == nil ||
		strings.TrimSpace(details.ExternalID) != externalID ||
		strings.TrimSpace(details.Title) == "" ||
		len(details.ArtistCredits) == 0 {
		return sqldb.Release{}, false, ErrInvalidReleaseData
	}

	releaseType := string(details.Type)
	if releaseType == "" {
		releaseType = "other"
	}

	switch releaseType {
	case "album", "single", "ep":
		// Supported MusicBrainz primary types.
	default:
		releaseType = "other"
	}

	releaseDate, err := parseMusicBrainzReleaseDate(details.Date)
	if err != nil {
		return sqldb.Release{}, false, ErrInvalidReleaseData
	}

	artistIDs := make([]int64, 0, len(details.ArtistCredits))
	seenArtists := make(map[string]struct{}, len(details.ArtistCredits))

	for _, credit := range details.ArtistCredits {
		artistExternalID := strings.TrimSpace(credit.ExternalID)
		if artistExternalID == "" {
			return sqldb.Release{}, false, ErrInvalidReleaseData
		}

		if _, exists := seenArtists[artistExternalID]; exists {
			return sqldb.Release{}, false, ErrDuplicateArtistCredit
		}
		seenArtists[artistExternalID] = struct{}{}

		artist, err := s.repository.GetArtistByExternalID(
			ctx,
			musicBrainzSource,
			artistExternalID,
		)
		if errors.Is(err, ErrArtistNotFound) {
			return sqldb.Release{}, false, fmt.Errorf(
				"%w: %s",
				ErrReleaseArtistNotFound,
				artistExternalID,
			)
		}
		if err != nil {
			return sqldb.Release{}, false, fmt.Errorf(
				"release importer: find artist %s: %w",
				artistExternalID,
				err,
			)
		}

		artistIDs = append(artistIDs, artist.ID)
	}

	release, err := s.repository.CreateReleaseWithExternalID(
		ctx,
		musicBrainzSource,
		externalID,
		strings.TrimSpace(details.Title),
		releaseType,
		releaseDate,
		artistIDs,
	)
	if err == nil {
		return release, true, nil
	}

	// Another request may have imported this release concurrently.
	if isUniqueViolation(err) {
		existing, lookupErr := s.repository.GetReleaseByExternalID(
			ctx,
			musicBrainzSource,
			externalID,
		)
		if lookupErr == nil {
			return existing, false, nil
		}
	}

	return sqldb.Release{}, false, fmt.Errorf(
		"release importer: create release: %w",
		err,
	)
}

// MusicBrainz dates may have year, month, or full-day precision.
// PostgreSQL DATE cannot preserve partial precision, so partial dates
// are stored as NULL rather than inventing a month or day.
func parseMusicBrainzReleaseDate(value string) (pgtype.Date, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return pgtype.Date{}, nil
	}

	if len(value) == 4 {
		if _, err := time.Parse("2006", value); err != nil {
			return pgtype.Date{}, err
		}
		return pgtype.Date{}, nil
	}

	if len(value) == 7 {
		if _, err := time.Parse("2006-01", value); err != nil {
			return pgtype.Date{}, err
		}
		return pgtype.Date{}, nil
	}

	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return pgtype.Date{}, err
	}

	return pgtype.Date{
		Time:  parsed,
		Valid: true,
	}, nil
}
