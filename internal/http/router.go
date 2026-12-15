package http

import (
	"net/http"

	sqldb "music-platform/internal/database/sqlc"
	"music-platform/internal/music/importer"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db             *pgxpool.Pool
	queries        *sqldb.Queries
	jwtSecret      string
	artistImporter *importer.Service
}

func NewRouter(db *pgxpool.Pool, jwtSecret string) http.Handler {
	return NewRouterWithArtistProvider(db, jwtSecret, nil)
}

func NewRouterWithArtistProvider(
	db *pgxpool.Pool,
	jwtSecret string,
	provider importer.Provider,
) http.Handler {
	h := &Handler{
		db:        db,
		queries:   sqldb.New(db),
		jwtSecret: jwtSecret,
	}

	if provider != nil {
		h.artistImporter = importer.New(
			provider,
			importer.NewPostgresRepository(db),
		)
	}

	r := chi.NewRouter()

	// CORS middleware
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{
			"http://localhost:5173",
		},
		AllowedMethods: []string{
			"GET",
			"POST",
			"PUT",
			"PATCH",
			"DELETE",
			"OPTIONS",
		},
		AllowedHeaders: []string{
			"Accept",
			"Authorization",
			"Content-Type",
		},
		MaxAge: 300,
	}))

	// Health endpoints
	h.registerHealthRoutes(r)

	// Authentication endpoints
	h.registerAuthRoutes(r)

	// User endpoints
	h.registerUserRoutes(r)

	// Library endpoints
	h.registerLibraryRoutes(r)

	// Artist endpoints
	h.registerArtistRoutes(r)

	// Release endpoints
	h.registerReleaseRoutes(r)

	// Rating endpoints
	h.registerRatingRoutes(r)

	// Notes endpoints
	h.registerNotesRoutes(r)

	// Playlist endpoints
	h.registerPlaylistRoutes(r)

	return r
}
