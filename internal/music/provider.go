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

// PaginatedSearchProvider defines paginated search capabilities
// for external music catalogs.
type PaginatedSearchProvider interface {
	SearchArtistsPage(
		ctx context.Context,
		query string,
		limit int,
		offset int,
	) (ArtistSearchPage, error)

	SearchReleasesPage(
		ctx context.Context,
		query string,
		limit int,
		offset int,
	) (ReleaseSearchPage, error)
}

// ArtistSearchPage contains a page of artist search results.
type ArtistSearchPage struct {
	Items  []ArtistSearchResult
	Total  int
	Limit  int
	Offset int
}

// ReleaseSearchPage contains a page of release search results.
type ReleaseSearchPage struct {
	Items  []ReleaseSearchResult
	Total  int
	Limit  int
	Offset int
}
