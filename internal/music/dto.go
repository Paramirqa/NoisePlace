package music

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
	ExternalID    string
	Title         string
	Type          ReleaseType
	Date          string
	Country       string
	ArtistCredits []ReleaseArtistCredit
}

// ArtistDetails represents detailed artist information.
type ArtistDetails struct {
	ExternalID     string
	Name           string
	SortName       string
	Country        string
	Disambiguation string
	BeginDate      string
	EndDate        string
}

// ReleaseDetails represents detailed release information.
type ReleaseDetails struct {
	ExternalID    string
	Title         string
	Type          ReleaseType
	Date          string
	Country       string
	Barcode       string
	ArtistCredits []ReleaseArtistCredit
}

// ReleaseArtistCredit represents an artist credit associated with a release.
type ReleaseArtistCredit struct {
	ExternalID string
	Name       string
	JoinPhrase string
	Position   int
}
