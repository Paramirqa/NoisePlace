package importer

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

var ErrArtistNotFound = errors.New("artist importer: artist not found")

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
