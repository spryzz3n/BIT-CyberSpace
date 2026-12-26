-- Lab images built from archives administrators upload. The image is named
-- cyberspace/<name>:<id>, so every build has its own tag and rebuilding
-- never changes an image a level already uses.
CREATE TABLE lab_image_builds (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

    name VARCHAR(60)
        CHARACTER SET ascii
        COLLATE ascii_bin
        NOT NULL,
    -- The random name of the uploaded archive on disk.
    stored_name VARCHAR(64)
        CHARACTER SET ascii
        COLLATE ascii_bin
        NOT NULL,

    status VARCHAR(32) NOT NULL DEFAULT 'queued',
    error VARCHAR(1000) NULL,
    log MEDIUMTEXT NULL,

    created_by BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    started_at DATETIME(6) NULL,
    finished_at DATETIME(6) NULL,

    PRIMARY KEY (id),

    CONSTRAINT uq_lab_image_builds_stored_name
        UNIQUE (stored_name),

    CONSTRAINT chk_lab_image_builds_stored_name
        CHECK (stored_name REGEXP '^[0-9a-f]{32}$'),

    CONSTRAINT chk_lab_image_builds_status
        CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),

    CONSTRAINT chk_lab_image_builds_error
        CHECK ((status = 'failed') = (error IS NOT NULL)),

    CONSTRAINT fk_lab_image_builds_created_by
        FOREIGN KEY (created_by)
        REFERENCES users (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    INDEX idx_lab_image_builds_status (
        status,
        id
    )
) ENGINE = InnoDB
  DEFAULT CHARACTER SET = utf8mb4
  COLLATE = utf8mb4_unicode_ci;
