package importer

import (
	"context"
	"errors"
	"fmt"

	sqldb "music-platform/internal/database/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (r *PostgresRepository) GetReleaseByExternalID(
	ctx context.Context,
	source string,
	externalID string,
) (sqldb.Release, error) {
	release, err := sqldb.New(r.db).GetReleaseByExternalID(
		ctx,
		sqldb.GetReleaseByExternalIDParams{
			Source:     source,
			ExternalID: externalID,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqldb.Release{}, ErrReleaseNotFound
	}
	if err != nil {
		return sqldb.Release{}, fmt.Errorf(
			"get release by external ID: %w",
			err,
		)
	}

	return release, nil
}

func (r *PostgresRepository) CreateReleaseWithExternalID(
	ctx context.Context,
	source string,
	externalID string,
	title string,
	releaseType string,
	releaseDate pgtype.Date,
	artistIDs []int64,
) (sqldb.Release, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return sqldb.Release{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	queries := sqldb.New(tx)

	release, err := queries.CreateRelease(
		ctx,
		sqldb.CreateReleaseParams{
			Title:       title,
			ReleaseType: releaseType,
			ReleaseDate: releaseDate,
			Description: pgtype.Text{},
			CoverUrl:    pgtype.Text{},
		},
	)
	if err != nil {
		return sqldb.Release{}, fmt.Errorf("create release: %w", err)
	}

	_, err = queries.AddReleaseExternalID(
		ctx,
		sqldb.AddReleaseExternalIDParams{
			ReleaseID:  release.ID,
			Source:     source,
			ExternalID: externalID,
		},
	)
	if err != nil {
		return sqldb.Release{}, fmt.Errorf(
			"add release external ID: %w",
			err,
		)
	}

	for position, artistID := range artistIDs {
		err = queries.AddReleaseArtist(
			ctx,
			sqldb.AddReleaseArtistParams{
				ReleaseID: release.ID,
				ArtistID:  artistID,
				Role:      "primary",
				Position:  int32(position),
			},
		)
		if err != nil {
			return sqldb.Release{}, fmt.Errorf(
				"add release artist at position %d: %w",
				position,
				err,
			)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return sqldb.Release{}, fmt.Errorf(
			"commit transaction: %w",
			err,
		)
	}

	return release, nil
}
