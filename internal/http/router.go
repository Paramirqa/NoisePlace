package http

import (
	"net/http"

	sqldb "music-platform/internal/database/sqlc"
	"music-platform/internal/music"
	"music-platform/internal/music/importer"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db                  *pgxpool.Pool
	queries             *sqldb.Queries
	jwtSecret           string
	artistImporter      *importer.Service
	releaseImporter     *importer.ReleaseImportService
	musicSearchProvider music.PaginatedSearchProvider
}

func NewRouter(db *pgxpool.Pool, jwtSecret string) http.Handler {
	return NewRouterWithProviders(db, jwtSecret, nil, nil)
}

func NewRouterWithArtistProvider(
	db *pgxpool.Pool,
	jwtSecret string,
	provider importer.Provider,
) http.Handler {
	return NewRouterWithProviders(db, jwtSecret, provider, nil)
}

func NewRouterWithProviders(
	db *pgxpool.Pool,
	jwtSecret string,
	artistProvider importer.Provider,
	releaseProvider importer.ReleaseImportProvider,
) http.Handler {
	h := &Handler{
		db:        db,
		queries:   sqldb.New(db),
		jwtSecret: jwtSecret,
	}

	repository := importer.NewPostgresRepository(db)

	if artistProvider != nil {
		h.artistImporter = importer.New(artistProvider, repository)

		if searchProvider, ok := artistProvider.(music.PaginatedSearchProvider); ok {
			h.musicSearchProvider = searchProvider
		}
	}

	if releaseProvider != nil {
		h.releaseImporter = importer.NewReleaseImporter(
			releaseProvider,
			repository,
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

	h.registerHealthRoutes(r)
	h.registerAuthRoutes(r)
	h.registerUserRoutes(r)
	h.registerLibraryRoutes(r)
	h.registerArtistRoutes(r)
	h.registerReleaseRoutes(r)
	h.registerReleaseImportRoutes(r)
	h.registerMusicBrainzSearchRoutes(r)
	h.registerRatingRoutes(r)
	h.registerNotesRoutes(r)
	h.registerPlaylistRoutes(r)

	return r
}
