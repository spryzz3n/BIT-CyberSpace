-- The profile picture Google reported at the last sign-in.
ALTER TABLE users
    ADD COLUMN avatar_url VARCHAR(2048) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER google_subject;
