package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/G6kco/CyberSpace/internal/assessments"
	"github.com/G6kco/CyberSpace/internal/labs"
	"github.com/G6kco/CyberSpace/internal/levels"
)

// LevelRepository stores levels built by administrators. A built level is
// one levels row, one assessments row and one assessment_versions row with
// questions_per_attempt set; its questions are 'scenario' groups whose
// children are the answers, each with one case-insensitive HMAC validator.
type LevelRepository struct {
	db *sql.DB
}

func NewLevelRepository(db *sql.DB) *LevelRepository {
	return &LevelRepository{db: db}
}

// levelColumns and levelFrom read a level through its first assessment and
// that assessment's newest version. Deleted levels kept for their student
// records are archived and never read here. Scanned by scanLevel.
const levelColumns = `l.id, l.sequence_no, l.name, a.title, v.instructions, v.duration_seconds,
    COALESCE(v.questions_per_attempt, 0), v.pass_percent, v.pass_score, v.total_points,
    v.status,
    (SELECT COUNT(*) FROM assessment_questions q
     WHERE q.assessment_version_id = v.id AND q.parent_question_id IS NULL),
    (SELECT COUNT(*) FROM attempts t
     JOIN assessment_access_grants g ON g.id = t.access_grant_id
     JOIN assessment_versions gv ON gv.id = g.assessment_version_id
     WHERE gv.assessment_id = a.id)`

const levelFrom = `
    FROM levels l
    JOIN assessments a ON a.id = (SELECT MIN(a2.id) FROM assessments a2 WHERE a2.level_id = l.id)
        AND l.status <> 'archived'
    JOIN assessment_versions v ON v.id = (
        SELECT MAX(v2.id) FROM assessment_versions v2 WHERE v2.assessment_id = a.id
    )`

func scanLevel(row rowScanner) (levels.Level, error) {
	var l levels.Level
	var durationSeconds int
	var passPercent sql.NullFloat64
	var passScore, total float64
	if err := row.Scan(&l.ID, &l.Sequence, &l.Name, &l.Title, &l.Instructions, &durationSeconds,
		&l.QuestionsPerAttempt, &passPercent, &passScore, &total, &l.Status,
		&l.QuestionCount, &l.Attempts); err != nil {
		return l, err
	}
	l.DurationMinutes = durationSeconds / 60
	l.Built = l.QuestionsPerAttempt > 0
	switch {
	case passPercent.Valid:
		l.PassPercent = passPercent.Float64
	case total > 0:
		l.PassPercent = math.Round(passScore/total*10000) / 100
	}
	if l.Status != levels.StatusPublished {
		l.Status = levels.StatusDraft
	}
	return l, nil
}

func (r *LevelRepository) List(ctx context.Context) ([]levels.Level, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+levelColumns+levelFrom+` ORDER BY l.sequence_no`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []levels.Level{}
	for rows.Next() {
		l, err := scanLevel(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	return list, rows.Err()
}

func (r *LevelRepository) Get(ctx context.Context, levelID uint64) (levels.Level, error) {
	var versionID uint64
	l, err := scanLevel(r.db.QueryRowContext(ctx,
		`SELECT `+levelColumns+levelFrom+` WHERE l.id = ?`, levelID))
	if errors.Is(err, sql.ErrNoRows) {
		return levels.Level{}, levels.ErrNotFound
	}
	if err != nil {
		return levels.Level{}, err
	}
	if err := r.db.QueryRowContext(ctx,
		`SELECT v.id`+levelFrom+` WHERE l.id = ?`, levelID).Scan(&versionID); err != nil {
		return levels.Level{}, err
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT q.id, q.code, q.prompt, q.pool, COALESCE(q.difficulty, ''), COALESCE(q.pcap_file, ''), COALESCE(ltv.yaml_spec, ''),
               (SELECT COUNT(*) FROM assessment_versions v
                JOIN assessment_versions every ON every.assessment_id = v.assessment_id
                JOIN assessment_questions same ON same.assessment_version_id = every.id AND same.code = q.code
                JOIN attempt_questions aq ON aq.question_id = same.id
                WHERE v.id = q.assessment_version_id)
        FROM assessment_questions q
        LEFT JOIN lab_template_versions ltv ON ltv.id = q.lab_template_version_id
        WHERE q.assessment_version_id = ? AND q.parent_question_id IS NULL
        ORDER BY q.sequence_no, q.id`,
		versionID)
	if err != nil {
		return levels.Level{}, err
	}
	index := map[uint64]int{}
	l.Questions = []levels.Question{}
	for rows.Next() {
		var q levels.Question
		var spec string
		if err := rows.Scan(&q.ID, &q.Code, &q.Prompt, &q.Type, &q.Difficulty, &q.Capture, &spec, &q.TimesDealt); err != nil {
			rows.Close()
			return levels.Level{}, err
		}
		if spec != "" {
			if parsed, err := labs.ParseSpec(spec); err == nil {
				q.Image = parsed.Image
			}
		}
		q.Answers, q.Files = []levels.Answer{}, []levels.File{}
		index[q.ID] = len(l.Questions)
		l.Questions = append(l.Questions, q)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return levels.Level{}, err
	}

	answers, err := r.db.QueryContext(ctx,
		`SELECT parent_question_id, id, prompt, points FROM assessment_questions
        WHERE assessment_version_id = ? AND parent_question_id IS NOT NULL
        ORDER BY parent_question_id, sequence_no, id`,
		versionID)
	if err != nil {
		return levels.Level{}, err
	}
	for answers.Next() {
		var parentID uint64
		var a levels.Answer
		if err := answers.Scan(&parentID, &a.ID, &a.Prompt, &a.Marks); err != nil {
			answers.Close()
			return levels.Level{}, err
		}
		if i, ok := index[parentID]; ok {
			l.Questions[i].Answers = append(l.Questions[i].Answers, a)
			l.Questions[i].Marks += a.Marks
		}
	}
	answers.Close()
	if err := answers.Err(); err != nil {
		return levels.Level{}, err
	}

	files, err := r.db.QueryContext(ctx,
		`SELECT f.question_id, f.id, f.original_name, f.size_bytes, f.stored_name
        FROM question_files f
        JOIN assessment_questions q ON q.id = f.question_id
        WHERE q.assessment_version_id = ?
        ORDER BY f.id`,
		versionID)
	if err != nil {
		return levels.Level{}, err
	}
	defer files.Close()
	for files.Next() {
		var questionID uint64
		var f levels.File
		if err := files.Scan(&questionID, &f.ID, &f.Name, &f.Size, &f.StoredName); err != nil {
			return levels.Level{}, err
		}
		if i, ok := index[questionID]; ok {
			l.Questions[i].Files = append(l.Questions[i].Files, f)
		}
	}
	if err := files.Err(); err != nil {
		return levels.Level{}, err
	}
	return l, r.loadRules(ctx, versionID, l.Questions, index)
}

func (r *LevelRepository) Create(ctx context.Context, adminID uint64, in levels.LevelInput) (uint64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	// A new level comes after every existing one. The unique sequence_no
	// rejects a concurrent create that read the same maximum.
	var sequence int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(sequence_no), 0) + 1 FROM levels WHERE status <> 'archived'`).Scan(&sequence); err != nil {
		return 0, err
	}
	slug, err := freeSlug(ctx, tx, in.Name)
	if err != nil {
		return 0, err
	}

	levelID, err := insertedID(tx.ExecContext(ctx,
		`INSERT INTO levels (name, slug, sequence_no, status) VALUES (?, ?, ?, 'draft')`,
		in.Name, slug, sequence))
	if err != nil {
		return 0, err
	}
	assessmentID, err := insertedID(tx.ExecContext(ctx,
		`INSERT INTO assessments (level_id, title, slug, created_by) VALUES (?, ?, ?, ?)`,
		levelID, in.Title, slug, adminID))
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO assessment_versions
        (assessment_id, version_no, instructions, duration_seconds, pass_score, pass_percent,
         total_points, max_attempts, questions_per_attempt, status, created_by)
        VALUES (?, 1, ?, ?, 0, ?, 0, 1, ?, 'draft', ?)`,
		assessmentID, in.Instructions, in.DurationMinutes*60, in.PassPercent,
		in.QuestionsPerAttempt, adminID); err != nil {
		return 0, err
	}
	return levelID, tx.Commit()
}

func (r *LevelRepository) Update(ctx context.Context, levelID uint64, in levels.LevelInput) error {
	return r.inDraft(ctx, levelID, func(tx *sql.Tx, d draft) error {
		if _, err := tx.ExecContext(ctx,
			`UPDATE levels SET name = ? WHERE id = ?`, in.Name, levelID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE assessments SET title = ? WHERE id = ?`, in.Title, d.assessmentID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`UPDATE assessment_versions
            SET instructions = ?, duration_seconds = ?, questions_per_attempt = ?, pass_percent = ?
            WHERE id = ?`,
			in.Instructions, in.DurationMinutes*60, in.QuestionsPerAttempt, in.PassPercent, d.versionID)
		return err
	})
}

func (r *LevelRepository) Delete(ctx context.Context, adminID, levelID uint64, now time.Time) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	d, err := lockLevel(ctx, tx, levelID)
	if err != nil {
		return nil, err
	}
	// Withdrawn first, so no test of the level can start after the count.
	if err := revokeAttendance(ctx, tx, adminID, d.assessmentID, "Level deleted", now); err != nil {
		return nil, err
	}
	var running int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM attempts t
        JOIN assessment_access_grants g ON g.id = t.access_grant_id
        JOIN assessment_versions v ON v.id = g.assessment_version_id
        WHERE v.assessment_id = ? AND t.status IN ('starting', 'in_progress')
        FOR SHARE`,
		d.assessmentID).Scan(&running); err != nil {
		return nil, err
	}
	if running > 0 {
		return nil, levels.ErrInUse
	}

	// Versions students were admitted to stay for the record; the others go
	// with their questions, answers, validators and files.
	const unrecorded = `assessment_id = ? AND NOT EXISTS (
        SELECT 1 FROM assessment_access_grants g WHERE g.assessment_version_id = v.id)`
	stored, err := storedNames(ctx, tx,
		`SELECT DISTINCT f.stored_name FROM question_files f
        JOIN assessment_questions q ON q.id = f.question_id
        JOIN assessment_versions v ON v.id = q.assessment_version_id
        WHERE v.`+unrecorded, d.assessmentID)
	if err != nil {
		return nil, err
	}
	for _, statement := range []string{
		`UPDATE assessments SET status = 'draft', current_version_id = NULL WHERE id = ?`,
		`UPDATE assessment_versions SET status = 'retired' WHERE assessment_id = ? AND status = 'published'`,
		`DELETE v FROM assessment_versions v WHERE v.` + unrecorded,
	} {
		if _, err := tx.ExecContext(ctx, statement, d.assessmentID); err != nil {
			return nil, err
		}
	}
	if stored, err = unusedFiles(ctx, tx, stored); err != nil {
		return nil, err
	}

	var kept int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM assessment_versions WHERE assessment_id = ?`, d.assessmentID).Scan(&kept); err != nil {
		return nil, err
	}
	if kept > 0 {
		// Its place in the order becomes free for a new level. Places are
		// unique, so archived levels take them from the top down.
		_, err = tx.ExecContext(ctx,
			`UPDATE levels l
            JOIN (SELECT COALESCE(MIN(sequence_no), 65536) - 1 AS place
                  FROM levels WHERE status = 'archived') free
            SET l.status = 'archived', l.sequence_no = free.place
            WHERE l.id = ?`, levelID)
	} else {
		if _, err := tx.ExecContext(ctx, `DELETE FROM assessments WHERE id = ?`, d.assessmentID); err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM levels WHERE id = ?`, levelID)
	}
	if err != nil {
		return nil, err
	}
	return stored, tx.Commit()
}

// revokeAttendance withdraws attendance taken but not yet used, for every
// version of an assessment.
func revokeAttendance(ctx context.Context, tx *sql.Tx, adminID, assessmentID uint64, reason string, now time.Time) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE assessment_access_grants g
        JOIN assessment_versions v ON v.id = g.assessment_version_id
        SET g.status = 'revoked', g.revoked_by = ?, g.revoked_at = ?, g.revocation_reason = ?
        WHERE v.assessment_id = ? AND g.status = 'approved'`,
		adminID, now, reason, assessmentID)
	return err
}

func (r *LevelRepository) Publish(ctx context.Context, levelID uint64, now time.Time) error {
	return r.inDraft(ctx, levelID, func(tx *sql.Tx, d draft) error {
		var questions, unanswered int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*),
                    COALESCE(SUM(NOT EXISTS (
                        SELECT 1 FROM assessment_questions c WHERE c.parent_question_id = q.id
                    )), 0)
            FROM assessment_questions q
            WHERE q.assessment_version_id = ? AND q.parent_question_id IS NULL`,
			d.versionID).Scan(&questions, &unanswered); err != nil {
			return err
		}
		switch {
		case questions < d.perAttempt:
			return fmt.Errorf("%w: each student is dealt %d questions but the level has %d",
				levels.ErrNotReady, d.perAttempt, questions)
		case unanswered > 0:
			return fmt.Errorf("%w: %d question(s) have no answers", levels.ErrNotReady, unanswered)
		}
		problem, err := dealingProblem(ctx, tx, d, true)
		if err != nil {
			return err
		}
		if problem != "" {
			return fmt.Errorf("%w: %s", levels.ErrNotReady, problem)
		}

		// The version's total is the highest maximum a student can be
		// dealt; each attempt stores its own maximum and pass mark.
		var total float64
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(marks), 0) FROM (
                SELECT (SELECT SUM(c.points) FROM assessment_questions c
                        WHERE c.parent_question_id = q.id) AS marks
                FROM assessment_questions q
                WHERE q.assessment_version_id = ? AND q.parent_question_id IS NULL
                ORDER BY marks DESC
                LIMIT ?
            ) top`,
			d.versionID, d.perAttempt).Scan(&total); err != nil {
			return err
		}
		passScore := math.Round(total*d.passPercent) / 100

		if _, err := tx.ExecContext(ctx,
			`UPDATE assessment_versions
            SET total_points = ?, pass_score = ?, status = 'published', published_at = ?
            WHERE id = ?`,
			total, passScore, now, d.versionID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE assessments SET status = 'published', current_version_id = ? WHERE id = ?`,
			d.versionID, d.assessmentID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE levels SET status = 'published' WHERE id = ?`, levelID)
		return err
	})
}

func (r *LevelRepository) Unpublish(ctx context.Context, adminID, levelID uint64, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	d, err := lockAnyLevel(ctx, tx, levelID)
	if err != nil {
		return err
	}
	if d.status != levels.StatusPublished {
		return fmt.Errorf("%w: the level is not published", levels.ErrInvalidInput)
	}
	// Attendance taken for the level must not start it once republished. It
	// is withdrawn first, so no test can start after the count.
	if err := revokeAttendance(ctx, tx, adminID, d.assessmentID, "Level unpublished", now); err != nil {
		return err
	}
	var attempts int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM attempts t
        JOIN assessment_access_grants g ON g.id = t.access_grant_id
        WHERE g.assessment_version_id = ?
        FOR SHARE`,
		d.versionID).Scan(&attempts); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE assessments SET status = 'draft', current_version_id = NULL WHERE id = ?`,
		d.assessmentID); err != nil {
		return err
	}
	draftID := d.versionID
	if attempts > 0 {
		// Attempts keep the version they were taken with, even those still
		// running, and the changes go to a copy.
		if _, err := tx.ExecContext(ctx,
			`UPDATE assessment_versions SET status = 'retired' WHERE id = ?`, d.versionID); err != nil {
			return err
		}
		if draftID, err = copyVersion(ctx, tx, adminID, d.versionID); err != nil {
			return err
		}
	} else if _, err := tx.ExecContext(ctx,
		`UPDATE assessment_versions SET status = 'draft', published_at = NULL WHERE id = ?`,
		d.versionID); err != nil {
		return err
	}
	if d.perAttempt == 0 {
		// An imported level becomes a built one that is dealt and passed as
		// before: one question per type, and the same share of the marks.
		if _, err := tx.ExecContext(ctx,
			`UPDATE assessment_versions d
            JOIN assessment_versions v ON v.id = ?
            SET d.questions_per_attempt = ?,
                d.pass_percent = ROUND(v.pass_score / v.total_points * 100, 2)
            WHERE d.id = ?`,
			d.versionID, len(assessments.Pools), draftID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE levels SET status = 'draft' WHERE id = ?`, levelID); err != nil {
		return err
	}
	return tx.Commit()
}

// copyVersion adds the next version of an assessment as a draft with the same
// settings, questions, answers, files and rules. Question codes are unique within a
// version, so they match a copy to its original. It returns the copy's ID.
func copyVersion(ctx context.Context, tx *sql.Tx, adminID, versionID uint64) (uint64, error) {
	copyID, err := insertedID(tx.ExecContext(ctx,
		`INSERT INTO assessment_versions
        (assessment_id, version_no, instructions, duration_seconds, pass_score, pass_percent,
         total_points, max_attempts, questions_per_attempt, status, created_by)
        SELECT v.assessment_id,
               (SELECT MAX(n.version_no) + 1 FROM assessment_versions n WHERE n.assessment_id = v.assessment_id),
               v.instructions, v.duration_seconds, 0, v.pass_percent,
               0, v.max_attempts, v.questions_per_attempt, 'draft', ?
        FROM assessment_versions v WHERE v.id = ?`,
		adminID, versionID))
	if err != nil {
		return 0, err
	}
	for _, statement := range []string{
		`INSERT INTO assessment_questions
        (assessment_version_id, code, prompt, answer_type, pool, difficulty,
         lab_template_version_id, pcap_file, points, max_submissions, sequence_no, is_required, metadata_json)
        SELECT ?, code, prompt, answer_type, pool, difficulty,
               lab_template_version_id, pcap_file, points, max_submissions, sequence_no, is_required, metadata_json
        FROM assessment_questions
        WHERE assessment_version_id = ? AND parent_question_id IS NULL
        ORDER BY id`,
		`INSERT INTO assessment_questions
        (assessment_version_id, parent_question_id, code, prompt, answer_type,
         points, max_submissions, sequence_no, is_required, metadata_json)
        SELECT np.assessment_version_id, np.id, c.code, c.prompt, c.answer_type,
               c.points, c.max_submissions, c.sequence_no, c.is_required, c.metadata_json
        FROM assessment_questions c
        JOIN assessment_questions p ON p.id = c.parent_question_id
        JOIN assessment_questions np ON np.assessment_version_id = ? AND np.code = p.code
        WHERE c.assessment_version_id = ?
        ORDER BY c.id`,
		`INSERT INTO answer_validators
        (question_id, sequence_no, validator_type, expected_hmac, validator_config)
        SELECT nq.id, a.sequence_no, a.validator_type, a.expected_hmac, a.validator_config
        FROM answer_validators a
        JOIN assessment_questions q ON q.id = a.question_id
        JOIN assessment_questions nq ON nq.assessment_version_id = ? AND nq.code = q.code
        WHERE q.assessment_version_id = ?`,
		`INSERT INTO question_files
        (question_id, stored_name, original_name, size_bytes, sha256, created_by, created_at)
        SELECT nq.id, f.stored_name, f.original_name, f.size_bytes, f.sha256, f.created_by, f.created_at
        FROM question_files f
        JOIN assessment_questions q ON q.id = f.question_id
        JOIN assessment_questions nq ON nq.assessment_version_id = ? AND nq.code = q.code
        WHERE q.assessment_version_id = ?
        ORDER BY f.id`,
		`INSERT INTO question_rules (question_id, user_id, action, created_by, created_at)
        SELECT nq.id, r.user_id, r.action, r.created_by, r.created_at
        FROM question_rules r
        JOIN assessment_questions q ON q.id = r.question_id
        JOIN assessment_questions nq ON nq.assessment_version_id = ? AND nq.code = q.code
        WHERE q.assessment_version_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, statement, copyID, versionID); err != nil {
			return 0, err
		}
	}
	return copyID, nil
}

func (r *LevelRepository) CreateQuestion(ctx context.Context, adminID, levelID uint64, in levels.QuestionInput) (uint64, error) {
	var questionID uint64
	err := r.inDraft(ctx, levelID, func(tx *sql.Tx, d draft) error {
		labID, err := labFor(ctx, tx, in.Image, adminID)
		if err != nil {
			return err
		}
		var sequence int
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(sequence_no), 0) + 1 FROM assessment_questions
            WHERE assessment_version_id = ? AND parent_question_id IS NULL`,
			d.versionID).Scan(&sequence); err != nil {
			return err
		}
		code := fmt.Sprintf("q-%02d", sequence)
		questionID, err = insertedID(tx.ExecContext(ctx,
			`INSERT INTO assessment_questions
            (assessment_version_id, code, prompt, answer_type, pool,
             lab_template_version_id, points, sequence_no)
            VALUES (?, ?, ?, 'group', COALESCE(NULLIF(?, ''), 'scenario'), ?, 0, ?)`,
			d.versionID, code, in.Prompt, in.Type, labID, sequence))
		if err != nil {
			return err
		}
		return saveAnswers(ctx, tx, d.versionID, questionID, code, in.Answers)
	})
	return questionID, err
}

func (r *LevelRepository) UpdateQuestion(ctx context.Context, adminID, levelID, questionID uint64, in levels.QuestionInput) error {
	return r.inDraft(ctx, levelID, func(tx *sql.Tx, d draft) error {
		code, err := questionCode(ctx, tx, d.versionID, questionID)
		if err != nil {
			return err
		}
		labID, err := labFor(ctx, tx, in.Image, adminID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE assessment_questions
            SET prompt = ?, pool = COALESCE(NULLIF(?, ''), pool), lab_template_version_id = ?
            WHERE id = ?`,
			in.Prompt, in.Type, labID, questionID); err != nil {
			return err
		}
		return saveAnswers(ctx, tx, d.versionID, questionID, code, in.Answers)
	})
}

func (r *LevelRepository) DeleteQuestion(ctx context.Context, levelID, questionID uint64) ([]string, error) {
	var stored []string
	err := r.inDraft(ctx, levelID, func(tx *sql.Tx, d draft) error {
		if _, err := questionCode(ctx, tx, d.versionID, questionID); err != nil {
			return err
		}
		var err error
		if stored, err = storedNames(ctx, tx,
			`SELECT stored_name FROM question_files WHERE question_id = ?`, questionID); err != nil {
			return err
		}
		// Answers, their validators and the files' rows cascade.
		if _, err := tx.ExecContext(ctx, `DELETE FROM assessment_questions WHERE id = ?`, questionID); err != nil {
			return err
		}
		stored, err = unusedFiles(ctx, tx, stored)
		return err
	})
	return stored, err
}

func (r *LevelRepository) RemoveCapture(ctx context.Context, levelID, questionID uint64) error {
	return r.inDraft(ctx, levelID, func(tx *sql.Tx, d draft) error {
		if _, err := questionCode(ctx, tx, d.versionID, questionID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE assessment_questions SET pcap_file = NULL WHERE id = ?`, questionID)
		return err
	})
}

func (r *LevelRepository) AddFile(ctx context.Context, adminID, levelID uint64, f levels.NewFile) (uint64, error) {
	var fileID uint64
	err := r.inDraft(ctx, levelID, func(tx *sql.Tx, d draft) error {
		if _, err := questionCode(ctx, tx, d.versionID, f.QuestionID); err != nil {
			return err
		}
		var err error
		fileID, err = insertedID(tx.ExecContext(ctx,
			`INSERT INTO question_files
            (question_id, stored_name, original_name, size_bytes, sha256, created_by)
            VALUES (?, ?, ?, ?, ?, ?)`,
			f.QuestionID, f.StoredName, f.OriginalName, f.Size, f.SHA256[:], adminID))
		return err
	})
	return fileID, err
}

func (r *LevelRepository) DeleteFile(ctx context.Context, levelID, questionID, fileID uint64) ([]string, error) {
	var stored []string
	err := r.inDraft(ctx, levelID, func(tx *sql.Tx, d draft) error {
		f, err := fileOf(ctx, tx, d.versionID, questionID, fileID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM question_files WHERE id = ?`, fileID); err != nil {
			return err
		}
		stored, err = unusedFiles(ctx, tx, []string{f.StoredName})
		return err
	})
	return stored, err
}

func (r *LevelRepository) File(ctx context.Context, levelID, questionID, fileID uint64) (levels.File, error) {
	var versionID uint64
	err := r.db.QueryRowContext(ctx, `SELECT v.id`+levelFrom+` WHERE l.id = ?`, levelID).Scan(&versionID)
	if errors.Is(err, sql.ErrNoRows) {
		return levels.File{}, levels.ErrNotFound
	}
	if err != nil {
		return levels.File{}, err
	}
	return fileOf(ctx, r.db, versionID, questionID, fileID)
}

// ---- Helpers ---------------------------------------------------------------

// draft is a built level's rows, locked for a change.
type draft struct {
	assessmentID uint64
	versionID    uint64
	status       string
	perAttempt   int
	passPercent  float64
}

// lockLevel locks a built level's version row. An imported level is refused
// until unpublishing has made it a built one.
func lockLevel(ctx context.Context, tx *sql.Tx, levelID uint64) (draft, error) {
	d, err := lockAnyLevel(ctx, tx, levelID)
	if err == nil && d.perAttempt == 0 {
		err = levels.ErrReadOnly
	}
	return d, err
}

// lockAnyLevel locks a level's version row. perAttempt is 0 for a level as it
// was imported.
func lockAnyLevel(ctx context.Context, tx *sql.Tx, levelID uint64) (draft, error) {
	var d draft
	var perAttempt sql.NullInt64
	var passPercent sql.NullFloat64
	err := tx.QueryRowContext(ctx,
		`SELECT a.id, v.id, v.status, v.questions_per_attempt, v.pass_percent`+levelFrom+`
        WHERE l.id = ?
        FOR UPDATE`,
		levelID).Scan(&d.assessmentID, &d.versionID, &d.status, &perAttempt, &passPercent)
	if errors.Is(err, sql.ErrNoRows) {
		return d, levels.ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.perAttempt, d.passPercent = int(perAttempt.Int64), passPercent.Float64
	return d, nil
}

// inDraft runs change in one transaction on a built level that is a draft.
func (r *LevelRepository) inDraft(ctx context.Context, levelID uint64, change func(*sql.Tx, draft) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	d, err := lockLevel(ctx, tx, levelID)
	if err != nil {
		return err
	}
	if d.status != levels.StatusDraft {
		return levels.ErrPublished
	}
	if err := change(tx, d); err != nil {
		return err
	}
	return tx.Commit()
}

// questionCode returns the code of a top-level question of the version.
func questionCode(ctx context.Context, tx *sql.Tx, versionID, questionID uint64) (string, error) {
	var code string
	err := tx.QueryRowContext(ctx,
		`SELECT code FROM assessment_questions
        WHERE id = ? AND assessment_version_id = ? AND parent_question_id IS NULL`,
		questionID, versionID).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		return "", levels.ErrNotFound
	}
	return code, err
}

// saveAnswers makes the question's answers exactly those given: listed
// existing answers are updated (their digest only when a new answer was
// entered), unlisted ones are deleted, and new ones are added.
func saveAnswers(
	ctx context.Context,
	tx *sql.Tx,
	versionID, questionID uint64,
	code string,
	answers []levels.AnswerInput,
) error {
	rows, err := tx.QueryContext(ctx,
		`SELECT id, code FROM assessment_questions WHERE parent_question_id = ?`, questionID)
	if err != nil {
		return err
	}
	existing := map[uint64]string{}
	used := map[string]bool{}
	for rows.Next() {
		var id uint64
		var childCode string
		if err := rows.Scan(&id, &childCode); err != nil {
			rows.Close()
			return err
		}
		existing[id] = childCode
		used[childCode] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	keep := map[uint64]bool{}
	for _, a := range answers {
		if a.ID == 0 {
			continue
		}
		if _, ok := existing[a.ID]; !ok {
			return fmt.Errorf("%w: answer %d does not belong to this question", levels.ErrInvalidInput, a.ID)
		}
		keep[a.ID] = true
	}
	for id := range existing {
		if !keep[id] {
			if _, err := tx.ExecContext(ctx, `DELETE FROM assessment_questions WHERE id = ?`, id); err != nil {
				return err
			}
		}
	}

	next := 1
	for i, a := range answers {
		sequence := i + 1
		if a.ID != 0 {
			if _, err := tx.ExecContext(ctx,
				`UPDATE assessment_questions SET prompt = ?, points = ?, sequence_no = ? WHERE id = ?`,
				a.Prompt, a.Marks, sequence, a.ID); err != nil {
				return err
			}
			if a.Digest != nil {
				if _, err := tx.ExecContext(ctx,
					`UPDATE answer_validators SET expected_hmac = ? WHERE question_id = ? AND sequence_no = 1`,
					a.Digest, a.ID); err != nil {
					return err
				}
			}
			continue
		}
		if a.Digest == nil {
			return fmt.Errorf("%w: answer %d needs its expected answer", levels.ErrInvalidInput, sequence)
		}
		childCode := ""
		for ; childCode == "" || used[childCode]; next++ {
			childCode = code + "-a" + strconv.Itoa(next)
		}
		used[childCode] = true
		childID, err := insertedID(tx.ExecContext(ctx,
			`INSERT INTO assessment_questions
            (assessment_version_id, parent_question_id, code, prompt, answer_type, points, sequence_no)
            VALUES (?, ?, ?, ?, 'flag', ?, ?)`,
			versionID, questionID, childCode, a.Prompt, a.Marks, sequence))
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO answer_validators (question_id, validator_type, expected_hmac)
            VALUES (?, 'case_insensitive_hmac', ?)`,
			childID, a.Digest); err != nil {
			return err
		}
	}
	return nil
}

// labFor returns the published lab template version for image, creating a
// template named after the image when none exists, or nil for no image.
// Questions sharing an image share its template.
func labFor(ctx context.Context, tx *sql.Tx, image string, adminID uint64) (any, error) {
	if image == "" {
		return nil, nil
	}
	var versionID uint64
	err := tx.QueryRowContext(ctx,
		`SELECT v.id FROM lab_templates t
        JOIN lab_template_versions v ON v.lab_template_id = t.id AND v.status = 'published'
        WHERE t.slug = ?`,
		image).Scan(&versionID)
	if err == nil {
		return versionID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	templateID, err := insertedID(tx.ExecContext(ctx,
		`INSERT INTO lab_templates (name, slug, description, status, created_by)
        VALUES (?, ?, ?, 'active', ?)`,
		image, image, "Lab image "+image, adminID))
	if err != nil {
		return nil, err
	}
	spec := "image: " + image + "\n"
	digest := sha256.Sum256([]byte(spec))
	versionID, err = insertedID(tx.ExecContext(ctx,
		`INSERT INTO lab_template_versions
        (lab_template_id, version_no, yaml_spec, spec_sha256, status, published_at, created_by)
        VALUES (?, 1, ?, ?, 'published', UTC_TIMESTAMP(6), ?)`,
		templateID, spec, digest[:], adminID))
	if err != nil {
		return nil, err
	}
	return versionID, nil
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func fileOf(ctx context.Context, q querier, versionID, questionID, fileID uint64) (levels.File, error) {
	var f levels.File
	err := q.QueryRowContext(ctx,
		`SELECT f.id, f.original_name, f.size_bytes, f.stored_name
        FROM question_files f
        JOIN assessment_questions q ON q.id = f.question_id
        WHERE f.id = ? AND f.question_id = ? AND q.assessment_version_id = ?`,
		fileID, questionID, versionID).Scan(&f.ID, &f.Name, &f.Size, &f.StoredName)
	if errors.Is(err, sql.ErrNoRows) {
		return f, levels.ErrNotFound
	}
	return f, err
}

func storedNames(ctx context.Context, tx *sql.Tx, query string, id uint64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// unusedFiles returns the names no question records any more. Versions of a
// level share files, so one may still be needed by another version.
func unusedFiles(ctx context.Context, tx *sql.Tx, names []string) ([]string, error) {
	var unused []string
	for _, name := range names {
		var used bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM question_files WHERE stored_name = ?)`, name).Scan(&used); err != nil {
			return nil, err
		}
		if !used {
			unused = append(unused, name)
		}
	}
	return unused, nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// freeSlug derives a slug from name that no level uses yet.
func freeSlug(ctx context.Context, tx *sql.Tx, name string) (string, error) {
	base := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "level"
	}
	if len(base) > 100 {
		base = strings.TrimRight(base[:100], "-")
	}
	slug := base
	for n := 2; ; n++ {
		var taken int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM levels WHERE slug = ?`, slug).Scan(&taken); err != nil {
			return "", err
		}
		if taken == 0 {
			return slug, nil
		}
		slug = base + "-" + strconv.Itoa(n)
	}
}
