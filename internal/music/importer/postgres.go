package importer

import (
	"context"
	"errors"
	"fmt"

	sqldb "music-platform/internal/database/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	db *pgxpool.Pool
}

func NewPostgresRepository(db *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) GetArtistByExternalID(
	ctx context.Context,
	source string,
	externalID string,
) (sqldb.Artist, error) {
	artist, err := sqldb.New(r.db).GetArtistByExternalID(
		ctx,
		sqldb.GetArtistByExternalIDParams{
			Source:     source,
			ExternalID: externalID,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqldb.Artist{}, ErrArtistNotFound
	}
	if err != nil {
		return sqldb.Artist{}, fmt.Errorf("get artist by external ID: %w", err)
	}

	return artist, nil
}

func (r *PostgresRepository) CreateArtistWithExternalID(
	ctx context.Context,
	source string,
	externalID string,
	name string,
	normalizedName string,
	sortName string,
) (sqldb.Artist, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return sqldb.Artist{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	queries := sqldb.New(tx)

	artist, err := queries.CreateArtist(
		ctx,
		sqldb.CreateArtistParams{
			Name:           name,
			NormalizedName: normalizedName,
			SortName: pgtype.Text{
				String: sortName,
				Valid:  sortName != "",
			},
		},
	)
	if err != nil {
		return sqldb.Artist{}, fmt.Errorf("create artist: %w", err)
	}

	_, err = queries.AddArtistExternalID(
		ctx,
		sqldb.AddArtistExternalIDParams{
			ArtistID:   artist.ID,
			Source:     source,
			ExternalID: externalID,
		},
	)
	if err != nil {
		return sqldb.Artist{}, fmt.Errorf("add artist external ID: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return sqldb.Artist{}, fmt.Errorf("commit transaction: %w", err)
	}

	return artist, nil
}
