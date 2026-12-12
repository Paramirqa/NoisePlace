package musicbrainz

import "music-platform/internal/music"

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
