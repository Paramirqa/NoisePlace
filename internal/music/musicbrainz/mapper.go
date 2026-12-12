package musicbrainz

import (
	"music-platform/internal/music"
	"strings"
)

func mapArtistSearchResult(artist artistResponse) music.ArtistSearchResult {
	return music.ArtistSearchResult{
		ExternalID:     artist.ID,
		Name:           artist.Name,
		SortName:       artist.SortName,
		Country:        artist.Country,
		Disambiguation: artist.Disambiguation,
	}
}

func mapArtistDetails(artist artistResponse) music.ArtistDetails {
	return music.ArtistDetails{
		ExternalID:     artist.ID,
		Name:           artist.Name,
		SortName:       artist.SortName,
		Country:        artist.Country,
		Disambiguation: artist.Disambiguation,
		BeginDate:      artist.LifeSpan.Begin,
		EndDate:        artist.LifeSpan.End,
	}
}

func mapReleaseSearchResult(release releaseResponse) music.ReleaseSearchResult {
	credits := mapArtistCredits(release.ArtistCredit)

	return music.ReleaseSearchResult{
		ExternalID:    release.ID,
		Title:         release.Title,
		Type:          mapReleaseType(release.ReleaseGroup.PrimaryType),
		Date:          release.Date,
		Country:       release.Country,
		ArtistCredits: credits,
	}
}

func mapReleaseDetails(release releaseResponse) music.ReleaseDetails {
	return music.ReleaseDetails{
		ExternalID:    release.ID,
		Title:         release.Title,
		Type:          mapReleaseType(release.ReleaseGroup.PrimaryType),
		Date:          release.Date,
		Country:       release.Country,
		Barcode:       release.Barcode,
		ArtistCredits: mapArtistCredits(release.ArtistCredit),
	}
}

func mapArtistCredits(credits []artistCredit) []music.ReleaseArtistCredit {
	result := make([]music.ReleaseArtistCredit, 0, len(credits))

	for position, credit := range credits {
		name := strings.TrimSpace(credit.Name)
		if name == "" {
			name = credit.Artist.Name
		}

		result = append(result, music.ReleaseArtistCredit{
			ExternalID: credit.Artist.ID,
			Name:       name,
			JoinPhrase: credit.JoinPhrase,
			Position:   position,
		})
	}

	return result
}

func mapReleaseType(primaryType string) music.ReleaseType {
	switch strings.ToLower(strings.TrimSpace(primaryType)) {
	case "album":
		return music.ReleaseTypeAlbum
	case "single":
		return music.ReleaseTypeSingle
	case "ep":
		return music.ReleaseTypeEP
	default:
		return ""
	}
}
