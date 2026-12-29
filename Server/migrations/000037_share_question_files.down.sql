-- Fails while two versions of a level share a file.
ALTER TABLE question_files
    ADD CONSTRAINT uq_question_files_stored_name
        UNIQUE (stored_name),
    DROP INDEX idx_question_files_stored_name;
