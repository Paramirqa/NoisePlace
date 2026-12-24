
-- name: CreateRelease :one
INSERT INTO releases (
    title,
    release_type,
    release_date,
    description,
    cover_url
)
VALUES (
    sqlc.arg(title),
    sqlc.arg(release_type),
    sqlc.narg(release_date),
    sqlc.narg(description),
    sqlc.narg(cover_url)
)
RETURNING *;


-- name: GetRelease :one
SELECT *
FROM releases
WHERE id = sqlc.arg(id)
LIMIT 1;


-- name: SearchReleases :many
SELECT r.*
FROM releases AS r
WHERE r.title ILIKE '%' || sqlc.arg(query)::TEXT || '%'
  AND (
      sqlc.narg(release_type)::TEXT IS NULL
      OR r.release_type = sqlc.narg(release_type)::TEXT
  )
  AND (
      sqlc.narg(artist_id)::BIGINT IS NULL
      OR EXISTS (
          SELECT 1
          FROM release_artists AS ra
          WHERE ra.release_id = r.id
            AND ra.artist_id = sqlc.narg(artist_id)::BIGINT
      )
  )
ORDER BY
    CASE
        WHEN sqlc.arg(sort_by)::TEXT = 'title'
         AND sqlc.arg(sort_order)::TEXT = 'asc'
        THEN r.title
    END ASC,
    CASE
        WHEN sqlc.arg(sort_by)::TEXT = 'title'
         AND sqlc.arg(sort_order)::TEXT = 'desc'
        THEN r.title
    END DESC,
    CASE
        WHEN sqlc.arg(sort_by)::TEXT = 'release_date'
         AND sqlc.arg(sort_order)::TEXT = 'asc'
        THEN r.release_date
    END ASC NULLS LAST,
    CASE
        WHEN sqlc.arg(sort_by)::TEXT = 'release_date'
         AND sqlc.arg(sort_order)::TEXT = 'desc'
        THEN r.release_date
    END DESC NULLS LAST,
    CASE
        WHEN sqlc.arg(sort_by)::TEXT = 'title'
        THEN r.release_date
    END DESC NULLS LAST,
    r.title ASC,
    r.id ASC
LIMIT sqlc.arg(page_limit)::INTEGER
OFFSET sqlc.arg(page_offset)::INTEGER;


-- name: UpdateRelease :one
UPDATE releases
SET
    title = sqlc.arg(title),
    release_type = sqlc.arg(release_type),
    release_date = sqlc.narg(release_date),
    description = sqlc.narg(description),
    cover_url = sqlc.narg(cover_url),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
RETURNING *;


-- name: DeleteRelease :execrows
DELETE FROM releases
WHERE id = sqlc.arg(id);


-- name: CountSearchReleases :one
SELECT COUNT(*)::BIGINT
FROM releases AS r
WHERE r.title ILIKE '%' || sqlc.arg(query)::TEXT || '%'
  AND (
      sqlc.narg(release_type)::TEXT IS NULL
      OR r.release_type = sqlc.narg(release_type)::TEXT
  )
  AND (
      sqlc.narg(artist_id)::BIGINT IS NULL
      OR EXISTS (
          SELECT 1
          FROM release_artists AS ra
          WHERE ra.release_id = r.id
            AND ra.artist_id = sqlc.narg(artist_id)::BIGINT
      )
  );
