package music

import "time"

// ReleaseType represents a release type in NoisePlace.
type ReleaseType string

const (
	ReleaseTypeAlbum  ReleaseType = "album"
	ReleaseTypeSingle ReleaseType = "single"
	ReleaseTypeEP     ReleaseType = "ep"
)

// ArtistSearchResult represents an artist found in an external catalog.
type ArtistSearchResult struct {
	ExternalID     string
	Name           string
	SortName       string
	Country        string
	Disambiguation string
}

// ReleaseSearchResult represents a release found in an external catalog.
type ReleaseSearchResult struct {
	ExternalID  string
	Title       string
	Type        ReleaseType
	Date        string
	Country     string
	ArtistNames []string
}

// ArtistDetails represents detailed artist information.
type ArtistDetails struct {
	ExternalID     string
	Name           string
	SortName       string
	Country        string
	Disambiguation string
	BeginDate      *time.Time
	EndDate        *time.Time
}

// ReleaseDetails represents detailed release information.
type ReleaseDetails struct {
	ExternalID string
	Title      string
	Type       ReleaseType
	Date       string
	Country    string
	Barcode    string
	Artists    []ReleaseArtist
}

// ReleaseArtist represents an artist associated with a release.
type ReleaseArtist struct {
	ExternalID string
	Name       string
	Role       string
	Position   int
}
