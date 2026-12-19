package integration

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"music-platform/internal/database"
	"music-platform/internal/music"
	"music-platform/internal/music/importer"
)

type artistImportTestProvider struct {
	details *music.ArtistDetails
	err     error
	calls   int
}

func (p *artistImportTestProvider) GetArtist(
	_ context.Context,
	externalID string,
) (*music.ArtistDetails, error) {
	p.calls++

	if p.err != nil {
		return nil, p.err
	}

	if p.details != nil {
		return p.details, nil
	}

	return &music.ArtistDetails{
		ExternalID: externalID,
		Name:       "Imported Integration Artist",
		SortName:   "Artist, Imported Integration",
	}, nil
}

func TestArtistImportIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping integration tests")
	}

	parsedURL, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}

	dbName := strings.TrimPrefix(parsedURL.Path, "/")
	if dbName == "" || !strings.HasSuffix(dbName, "_test") {
		t.Fatalf(
			"refusing to run integration tests against database %q: database name must end in _test",
			dbName,
		)
	}

	ctx := context.Background()

	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(db.Close)

	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		t.Fatalf("generate unique test ID: %v", err)
	}

	suffix := hex.EncodeToString(randomBytes)
	externalID := "integration-" + suffix
	providerErrorExternalID := "provider-error-" + suffix

	artistName := "Imported Integration Artist " + suffix
	conflictingArtistName := "Conflicting Integration Artist " + suffix

	repository := importer.NewPostgresRepository(db)

	var importedArtistID int64

	t.Cleanup(func() {
		if importedArtistID == 0 {
			return
		}

		_, err := db.Exec(
			context.Background(),
			`DELETE FROM artists WHERE id = $1`,
			importedArtistID,
		)
		if err != nil {
			t.Errorf("delete imported test artist: %v", err)
		}
	})

	t.Run("successful_import", func(t *testing.T) {
		provider := &artistImportTestProvider{
			details: &music.ArtistDetails{
				ExternalID: externalID,
				Name:       artistName,
				SortName:   "Artist, Imported Integration",
			},
		}

		service := importer.New(provider, repository)

		artist, created, err := service.ImportArtist(ctx, externalID)
		if err != nil {
			t.Fatalf("import artist: %v", err)
		}

		if !created {
			t.Fatal("expected a newly created artist")
		}

		if artist.ID <= 0 {
			t.Fatalf("expected positive artist ID, got %d", artist.ID)
		}

		importedArtistID = artist.ID

		if artist.Name != artistName {
			t.Errorf("expected artist name %q, got %q", artistName, artist.Name)
		}

		if artist.NormalizedName != strings.ToLower(artistName) {
			t.Errorf(
				"expected normalized name %q, got %q",
				strings.ToLower(artistName),
				artist.NormalizedName,
			)
		}

		if !artist.SortName.Valid {
			t.Fatal("expected sort name to be stored")
		}

		if artist.SortName.String != "Artist, Imported Integration" {
			t.Errorf(
				"unexpected sort name %q",
				artist.SortName.String,
			)
		}

		if provider.calls != 1 {
			t.Fatalf("expected one provider call, got %d", provider.calls)
		}

		found, err := repository.GetArtistByExternalID(
			ctx,
			"musicbrainz",
			externalID,
		)
		if err != nil {
			t.Fatalf("get artist by external ID: %v", err)
		}

		if found.ID != artist.ID {
			t.Fatalf(
				"expected artist ID %d from external ID lookup, got %d",
				artist.ID,
				found.ID,
			)
		}
	})

	t.Run("repeated_import_returns_existing_artist", func(t *testing.T) {
		provider := &artistImportTestProvider{
			details: &music.ArtistDetails{
				ExternalID: externalID,
				Name:       "Changed Name Must Not Be Saved",
				SortName:   "Changed Sort Name",
			},
		}

		service := importer.New(provider, repository)

		artist, created, err := service.ImportArtist(ctx, externalID)
		if err != nil {
			t.Fatalf("repeat artist import: %v", err)
		}

		if created {
			t.Fatal("expected existing artist to be returned without creation")
		}

		if artist.ID != importedArtistID {
			t.Fatalf(
				"expected existing artist ID %d, got %d",
				importedArtistID,
				artist.ID,
			)
		}

		if artist.Name != artistName {
			t.Errorf(
				"existing artist name was unexpectedly changed: got %q",
				artist.Name,
			)
		}

		if provider.calls != 0 {
			t.Errorf(
				"provider must not be called for an existing artist, got %d calls",
				provider.calls,
			)
		}
	})

	t.Run("unknown_external_id_returns_not_found", func(t *testing.T) {
		_, err := repository.GetArtistByExternalID(
			ctx,
			"musicbrainz",
			"missing-"+suffix,
		)

		if !errors.Is(err, importer.ErrArtistNotFound) {
			t.Fatalf(
				"expected ErrArtistNotFound, got %v",
				err,
			)
		}
	})

	t.Run("provider_error_does_not_create_artist", func(t *testing.T) {
		providerErr := fmt.Errorf("%w: HTTP 503", music.ErrUnavailable)
		provider := &artistImportTestProvider{
			err: providerErr,
		}

		service := importer.New(provider, repository)

		_, _, err := service.ImportArtist(ctx, providerErrorExternalID)
		if !errors.Is(err, music.ErrUnavailable) {
			t.Fatalf("expected music.ErrUnavailable, got %v", err)
		}

		if !errors.Is(err, providerErr) {
			t.Fatalf("expected original provider error, got %v", err)
		}

		if provider.calls != 1 {
			t.Fatalf("expected one provider call, got %d", provider.calls)
		}

		_, lookupErr := repository.GetArtistByExternalID(
			ctx,
			"musicbrainz",
			providerErrorExternalID,
		)
		if !errors.Is(lookupErr, importer.ErrArtistNotFound) {
			t.Fatalf(
				"expected no artist mapping after provider error, got %v",
				lookupErr,
			)
		}
	})

	t.Run("unique_conflict_rolls_back_artist_creation", func(t *testing.T) {
		_, err := repository.CreateArtistWithExternalID(
			ctx,
			"musicbrainz",
			externalID,
			conflictingArtistName,
			strings.ToLower(conflictingArtistName),
			"",
		)
		if err == nil {
			t.Fatal("expected unique constraint violation")
		}

		var conflictingArtistCount int
		err = db.QueryRow(
			ctx,
			`SELECT COUNT(*) FROM artists WHERE name = $1`,
			conflictingArtistName,
		).Scan(&conflictingArtistCount)
		if err != nil {
			t.Fatalf("count conflicting artists: %v", err)
		}

		if conflictingArtistCount != 0 {
			t.Fatalf(
				"expected transaction rollback to remove conflicting artist, found %d records",
				conflictingArtistCount,
			)
		}

		existing, err := repository.GetArtistByExternalID(
			ctx,
			"musicbrainz",
			externalID,
		)
		if err != nil {
			t.Fatalf("get original artist after conflict: %v", err)
		}

		if existing.ID != importedArtistID {
			t.Errorf(
				"expected original artist ID %d, got %d",
				importedArtistID,
				existing.ID,
			)
		}

		if existing.Name != artistName {
			t.Errorf(
				"original artist name changed after conflict: got %q",
				existing.Name,
			)
		}
	})

	t.Run("external_id_is_unique", func(t *testing.T) {
		_, err := repository.CreateArtistWithExternalID(
			ctx,
			"musicbrainz",
			externalID,
			fmt.Sprintf("Another Artist %s", suffix),
			fmt.Sprintf("another artist %s", suffix),
			"",
		)
		if err == nil {
			t.Fatal("expected duplicate external ID to be rejected")
		}

		var count int
		err = db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM artist_external_ids
				WHERE source = $1 AND external_id = $2
			`,
			"musicbrainz",
			externalID,
		).Scan(&count)
		if err != nil {
			t.Fatalf("count external ID mappings: %v", err)
		}

		if count != 1 {
			t.Fatalf("expected exactly one external ID mapping, got %d", count)
		}
	})
}
