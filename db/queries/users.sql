-- name: CreateUser :one
INSERT INTO users (
    username,
    email,
    password_hash
)
VALUES (
    sqlc.arg(username),
    sqlc.arg(email),
    sqlc.arg(password_hash)
)
RETURNING
    id,
    username,
    email,
    created_at,
    updated_at;


-- name: GetUserByID :one
SELECT
    id,
    username,
    email,
    password_hash,
    created_at,
    updated_at
FROM users
WHERE id = sqlc.arg(id)
LIMIT 1;


-- name: GetUserByEmail :one
SELECT
    id,
    username,
    email,
    password_hash,
    created_at,
    updated_at
FROM users
WHERE email = sqlc.arg(email)
LIMIT 1;


-- name: GetUserByUsername :one
SELECT
    id,
    username,
    email,
    password_hash,
    created_at,
    updated_at
FROM users
WHERE username = sqlc.arg(username)
LIMIT 1;


-- name: UpdateUser :one
UPDATE users
SET
    username = sqlc.arg(username),
    email = sqlc.arg(email),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
RETURNING
    id,
    username,
    email,
    created_at,
    updated_at;

-- name: GetUserRole :one
SELECT role
FROM users
WHERE id = sqlc.arg(id)
LIMIT 1;

-- name: GetPublicUserProfile :one
SELECT
    id,
    username,
    display_name,
    bio,
    is_profile_public,
    is_library_public,
    created_at
FROM users
WHERE username = sqlc.arg(username)
  AND is_profile_public = TRUE
LIMIT 1;

-- name: UpdateUserProfile :one
UPDATE users
SET
    display_name = CASE
        WHEN sqlc.arg(update_display_name)::boolean
            THEN sqlc.narg(display_name)::text
        ELSE display_name
    END,
    bio = CASE
        WHEN sqlc.arg(update_bio)::boolean
            THEN sqlc.narg(bio)::text
        ELSE bio
    END,
    is_profile_public = COALESCE(
        sqlc.narg(is_profile_public)::boolean,
        is_profile_public
    ),
    is_library_public = COALESCE(
        sqlc.narg(is_library_public)::boolean,
        is_library_public
    ),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
RETURNING
    id,
    username,
    display_name,
    bio,
    is_profile_public,
    is_library_public,
    created_at,
    updated_at;
