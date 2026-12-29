-- Exceptions to dealing a built level's questions at random: a question may
-- always be dealt ('default') or never ('omit'), for one student or, with no
-- user_id, for everyone. A student's own rule beats the one for everyone.
CREATE TABLE question_rules (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

    question_id BIGINT UNSIGNED NOT NULL,
    user_id BIGINT UNSIGNED NULL,
    action VARCHAR(16) NOT NULL,

    audience BIGINT UNSIGNED
        GENERATED ALWAYS AS (COALESCE(user_id, 0)) STORED,

    created_by BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    PRIMARY KEY (id),

    CONSTRAINT uq_question_rules_audience
        UNIQUE (question_id, audience),

    CONSTRAINT chk_question_rules_action
        CHECK (action IN ('default', 'omit')),

    CONSTRAINT fk_question_rules_question
        FOREIGN KEY (question_id)
        REFERENCES assessment_questions (id)
        ON UPDATE RESTRICT
        ON DELETE CASCADE,

    CONSTRAINT fk_question_rules_user
        FOREIGN KEY (user_id)
        REFERENCES users (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CONSTRAINT fk_question_rules_created_by
        FOREIGN KEY (created_by)
        REFERENCES users (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT
) ENGINE = InnoDB
  DEFAULT CHARACTER SET = utf8mb4
  COLLATE = utf8mb4_unicode_ci;
