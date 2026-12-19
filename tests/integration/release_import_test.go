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
	"time"

	"music-platform/internal/database"
	"music-platform/internal/music"
	"music-platform/internal/music/importer"

	"github.com/jackc/pgx/v5/pgtype"
)

type releaseImportTestProvider struct {
	details *music.ReleaseDetails
	err     error
	calls   int
}

func (p *releaseImportTestProvider) GetRelease(
	_ context.Context,
	_ string,
) (*music.ReleaseDetails, error) {
	p.calls++

	if p.err != nil {
		return nil, p.err
	}

	return p.details, nil
}

func TestReleaseImportIntegration(t *testing.T) {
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
	repository := importer.NewPostgresRepository(db)

	var artistIDs []int64
	var releaseIDs []int64

	t.Cleanup(func() {
		for _, releaseID := range releaseIDs {
			_, err := db.Exec(
				context.Background(),
				`DELETE FROM releases WHERE id = $1`,
				releaseID,
			)
			if err != nil {
				t.Errorf("delete test release %d: %v", releaseID, err)
			}
		}

		for _, artistID := range artistIDs {
			_, err := db.Exec(
				context.Background(),
				`DELETE FROM artists WHERE id = $1`,
				artistID,
			)
			if err != nil {
				t.Errorf("delete test artist %d: %v", artistID, err)
			}
		}
	})

	// Create two artists that can be referenced by imported releases.
	for i := 1; i <= 2; i++ {
		externalID := fmt.Sprintf("artist-%d-%s", i, suffix)
		name := fmt.Sprintf("Release Import Artist %d %s", i, suffix)

		artist, err := repository.CreateArtistWithExternalID(
			ctx,
			"musicbrainz",
			externalID,
			name,
			strings.ToLower(name),
			"",
		)
		if err != nil {
			t.Fatalf("create test artist %d: %v", i, err)
		}

		artistIDs = append(artistIDs, artist.ID)
	}

	artistCredits := []music.ReleaseArtistCredit{
		{
			ExternalID: fmt.Sprintf("artist-1-%s", suffix),
			Name:       "Artist One",
			Position:   0,
		},
		{
			ExternalID: fmt.Sprintf("artist-2-%s", suffix),
			Name:       "Artist Two",
			Position:   1,
		},
	}

	t.Run("imports_album_single_and_ep_with_artist_order", func(t *testing.T) {
		tests := []struct {
			name        string
			releaseType music.ReleaseType
		}{
			{
				name:        "album",
				releaseType: music.ReleaseTypeAlbum,
			},
			{
				name:        "single",
				releaseType: music.ReleaseTypeSingle,
			},
			{
				name:        "ep",
				releaseType: music.ReleaseTypeEP,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				externalID := fmt.Sprintf("%s-%s", tt.name, suffix)
				title := fmt.Sprintf("Imported %s %s", tt.name, suffix)

				provider := &releaseImportTestProvider{
					details: &music.ReleaseDetails{
						ExternalID:    externalID,
						Title:         title,
						Type:          tt.releaseType,
						Date:          "2026-01-15",
						ArtistCredits: artistCredits,
					},
				}

				service := importer.NewReleaseImporter(provider, repository)

				release, created, err := service.ImportRelease(ctx, externalID)
				if err != nil {
					t.Fatalf("import release: %v", err)
				}

				if !created {
					t.Fatal("expected a newly created release")
				}

				if release.ID <= 0 {
					t.Fatalf("expected positive release ID, got %d", release.ID)
				}

				releaseIDs = append(releaseIDs, release.ID)

				if release.Title != title {
					t.Errorf("release title = %q, want %q", release.Title, title)
				}

				if release.ReleaseType != string(tt.releaseType) {
					t.Errorf(
						"release type = %q, want %q",
						release.ReleaseType,
						tt.releaseType,
					)
				}

				if !release.ReleaseDate.Valid ||
					release.ReleaseDate.Time.Format("2006-01-02") != "2026-01-15" {
					t.Errorf("unexpected release date: %+v", release.ReleaseDate)
				}

				if provider.calls != 1 {
					t.Errorf("provider calls = %d, want 1", provider.calls)
				}

				// Verify the external ID mapping.
				found, err := repository.GetReleaseByExternalID(
					ctx,
					"musicbrainz",
					externalID,
				)
				if err != nil {
					t.Fatalf("get release by external ID: %v", err)
				}

				if found.ID != release.ID {
					t.Errorf(
						"external ID lookup returned release %d, want %d",
						found.ID,
						release.ID,
					)
				}

				// Verify artist links, their roles and their original order.
				rows, err := db.Query(
					ctx,
					`
						SELECT artist_id, role, position
						FROM release_artists
						WHERE release_id = $1
						ORDER BY position
					`,
					release.ID,
				)
				if err != nil {
					t.Fatalf("query release artists: %v", err)
				}

				var (
					gotArtistIDs []int64
					gotRoles     []string
					gotPositions []int32
				)

				for rows.Next() {
					var artistID int64
					var role string
					var position int32

					if err := rows.Scan(&artistID, &role, &position); err != nil {
						rows.Close()
						t.Fatalf("scan release artist: %v", err)
					}

					gotArtistIDs = append(gotArtistIDs, artistID)
					gotRoles = append(gotRoles, role)
					gotPositions = append(gotPositions, position)
				}

				rowsErr := rows.Err()
				rows.Close()

				if rowsErr != nil {
					t.Fatalf("iterate release artists: %v", rowsErr)
				}

				if len(gotArtistIDs) != 2 {
					t.Fatalf("got %d artist links, want 2", len(gotArtistIDs))
				}

				for i := range artistIDs {
					if gotArtistIDs[i] != artistIDs[i] {
						t.Errorf(
							"artist at position %d = %d, want %d",
							i,
							gotArtistIDs[i],
							artistIDs[i],
						)
					}

					if gotRoles[i] != "primary" {
						t.Errorf(
							"artist role at position %d = %q, want primary",
							i,
							gotRoles[i],
						)
					}

					if gotPositions[i] != int32(i) {
						t.Errorf(
							"artist position = %d, want %d",
							gotPositions[i],
							i,
						)
					}
				}

				// Repeating the import must return the existing release.
				repeated, repeatedCreated, err := service.ImportRelease(
					ctx,
					externalID,
				)
				if err != nil {
					t.Fatalf("repeat release import: %v", err)
				}

				if repeatedCreated {
					t.Fatal("expected existing release, not a new one")
				}

				if repeated.ID != release.ID {
					t.Errorf(
						"repeated import returned ID %d, want %d",
						repeated.ID,
						release.ID,
					)
				}

				if provider.calls != 1 {
					t.Errorf(
						"provider was called again for existing release: %d calls",
						provider.calls,
					)
				}
			})
		}
	})

	t.Run("missing_artist_prevents_release_creation", func(t *testing.T) {
		externalID := "missing-artist-" + suffix

		provider := &releaseImportTestProvider{
			details: &music.ReleaseDetails{
				ExternalID: externalID,
				Title:      "Release With Missing Artist " + suffix,
				Type:       music.ReleaseTypeAlbum,
				ArtistCredits: []music.ReleaseArtistCredit{
					{
						ExternalID: fmt.Sprintf("artist-1-%s", suffix),
						Name:       "Artist One",
						Position:   0,
					},
					{
						ExternalID: "unknown-artist-" + suffix,
						Name:       "Unknown Artist",
						Position:   1,
					},
				},
			},
		}

		service := importer.NewReleaseImporter(provider, repository)

		_, _, err := service.ImportRelease(ctx, externalID)
		if !errors.Is(err, importer.ErrReleaseArtistNotFound) {
			t.Fatalf(
				"error = %v, want ErrReleaseArtistNotFound",
				err,
			)
		}

		_, lookupErr := repository.GetReleaseByExternalID(
			ctx,
			"musicbrainz",
			externalID,
		)
		if !errors.Is(lookupErr, importer.ErrReleaseNotFound) {
			t.Fatalf(
				"expected no release after missing artist, got %v",
				lookupErr,
			)
		}
	})

	t.Run("provider_error_does_not_create_release", func(t *testing.T) {
		externalID := "provider-error-" + suffix
		providerErr := fmt.Errorf("%w: HTTP 503", music.ErrUnavailable)
		provider := &releaseImportTestProvider{
			err: providerErr,
		}

		service := importer.NewReleaseImporter(provider, repository)

		_, _, err := service.ImportRelease(ctx, externalID)
		if !errors.Is(err, music.ErrUnavailable) {
			t.Fatalf("expected music.ErrUnavailable, got %v", err)
		}

		if !errors.Is(err, providerErr) {
			t.Fatalf("expected original provider error, got %v", err)
		}

		if provider.calls != 1 {
			t.Fatalf("provider calls = %d, want 1", provider.calls)
		}

		_, lookupErr := repository.GetReleaseByExternalID(
			ctx,
			"musicbrainz",
			externalID,
		)
		if !errors.Is(lookupErr, importer.ErrReleaseNotFound) {
			t.Fatalf(
				"expected no release after provider error, got %v",
				lookupErr,
			)
		}
	})

	t.Run("failed_artist_link_rolls_back_entire_transaction", func(t *testing.T) {
		externalID := "rollback-" + suffix
		title := "Rollback Test Release " + suffix

		// The first artist exists, the second ID violates the foreign key.
		// The release and external ID must be rolled back as well.
		_, err := repository.CreateReleaseWithExternalID(
			ctx,
			"musicbrainz",
			externalID,
			title,
			"album",
			musicDate("2026-01-15"),
			[]int64{artistIDs[0], 0},
		)
		if err == nil {
			t.Fatal("expected foreign key violation for invalid artist ID")
		}

		_, lookupErr := repository.GetReleaseByExternalID(
			ctx,
			"musicbrainz",
			externalID,
		)
		if !errors.Is(lookupErr, importer.ErrReleaseNotFound) {
			t.Fatalf(
				"release mapping exists after rollback: %v",
				lookupErr,
			)
		}

		var releaseCount int
		err = db.QueryRow(
			ctx,
			`SELECT COUNT(*) FROM releases WHERE title = $1`,
			title,
		).Scan(&releaseCount)
		if err != nil {
			t.Fatalf("count rollback test releases: %v", err)
		}

		if releaseCount != 0 {
			t.Fatalf(
				"expected release transaction rollback, found %d releases",
				releaseCount,
			)
		}

		var externalIDCount int
		err = db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM release_external_ids
				WHERE source = $1 AND external_id = $2
			`,
			"musicbrainz",
			externalID,
		).Scan(&externalIDCount)
		if err != nil {
			t.Fatalf("count rollback test external IDs: %v", err)
		}

		if externalIDCount != 0 {
			t.Fatalf(
				"expected external ID rollback, found %d mappings",
				externalIDCount,
			)
		}
	})
}
func musicDate(value string) pgtype.Date {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		panic(err)
	}

	return pgtype.Date{
		Time:  parsed,
		Valid: true,
	}
}
