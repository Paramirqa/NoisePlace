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
	artistNames := make([]string, 0, len(release.ArtistCredit))

	for _, credit := range release.ArtistCredit {
		name := strings.TrimSpace(credit.Name)
		if name == "" {
			name = credit.Artist.Name
		}

		if name != "" {
			artistNames = append(artistNames, name)
		}
	}

	return music.ReleaseSearchResult{
		ExternalID:  release.ID,
		Title:       release.Title,
		Type:        mapReleaseType(release.ReleaseGroup.PrimaryType),
		Date:        release.Date,
		Country:     release.Country,
		ArtistNames: artistNames,
	}
}

func mapReleaseDetails(release releaseResponse) music.ReleaseDetails {
	artists := make([]music.ReleaseArtist, 0, len(release.ArtistCredit))

	for position, credit := range release.ArtistCredit {
		name := strings.TrimSpace(credit.Name)
		if name == "" {
			name = credit.Artist.Name
		}

		artists = append(artists, music.ReleaseArtist{
			ExternalID: credit.Artist.ID,
			Name:       name,
			Role:       "primary",
			Position:   position,
		})
	}

	return music.ReleaseDetails{
		ExternalID: release.ID,
		Title:      release.Title,
		Type:       mapReleaseType(release.ReleaseGroup.PrimaryType),
		Date:       release.Date,
		Country:    release.Country,
		Barcode:    release.Barcode,
		Artists:    artists,
	}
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
