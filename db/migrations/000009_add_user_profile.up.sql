ALTER TABLE users
    ADD COLUMN display_name TEXT,
    ADD COLUMN bio TEXT,
    ADD COLUMN is_profile_public BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN is_library_public BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE users
    ADD CONSTRAINT users_display_name_length
        CHECK (display_name IS NULL OR CHAR_LENGTH(display_name) <= 50),
    ADD CONSTRAINT users_bio_length
        CHECK (bio IS NULL OR CHAR_LENGTH(bio) <= 500);