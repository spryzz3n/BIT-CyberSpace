-- Editing a level that students have taken copies it to a new version. The
-- copied questions share their files on disk with the version taken, so a
-- stored name may be recorded more than once.
ALTER TABLE question_files
    ADD INDEX idx_question_files_stored_name (stored_name),
    DROP INDEX uq_question_files_stored_name;
