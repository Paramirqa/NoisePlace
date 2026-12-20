ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_display_name_length,
    DROP CONSTRAINT IF EXISTS users_bio_length,
    DROP COLUMN IF EXISTS display_name,
    DROP COLUMN IF EXISTS bio,
    DROP COLUMN IF EXISTS is_profile_public,
    DROP COLUMN IF EXISTS is_library_public;
