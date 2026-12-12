package music

import "context"

// Provider defines a common interface for external music catalogs.
type Provider interface {
	Name() string

	SearchArtists(
		ctx context.Context,
		query string,
	) ([]ArtistSearchResult, error)

	SearchReleases(
		ctx context.Context,
		query string,
		types []ReleaseType,
	) ([]ReleaseSearchResult, error)

	GetArtist(
		ctx context.Context,
		externalID string,
	) (*ArtistDetails, error)

	GetRelease(
		ctx context.Context,
		externalID string,
	) (*ReleaseDetails, error)
}
