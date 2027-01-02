package database

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/G6kco/CyberSpace/internal/labs"
)

// The log analysis queries: attempts, and what happened during one.

const attemptRecordQuery = `SELECT t.id, u.public_id, u.display_name, u.email,
        COALESCE(sp.register_number, ''), l.name, t.status, t.result,
        COALESCE(t.score_awarded, 0), COALESCE(t.max_score, 0), t.started_at, t.ended_at,
        (SELECT COUNT(*) FROM question_submissions s WHERE s.attempt_id = t.id),
        (SELECT COUNT(*) FROM question_submissions s WHERE s.attempt_id = t.id AND s.is_correct),
        COALESCE((SELECT GROUP_CONCAT(li.id) FROM lab_instances li WHERE li.attempt_id = t.id), '')
    FROM attempts t
    JOIN assessment_access_grants g ON g.id = t.access_grant_id
    JOIN assessment_versions v ON v.id = g.assessment_version_id
    JOIN assessments a ON a.id = v.assessment_id
    JOIN levels l ON l.id = a.level_id
    JOIN users u ON u.id = g.user_id
    LEFT JOIN student_profiles sp ON sp.user_id = u.id
`

func scanAttemptRecord(row interface{ Scan(...any) error }) (labs.AttemptRecord, error) {
	var a labs.AttemptRecord
	var started, ended sql.NullTime
	var labIDs string
	if err := row.Scan(&a.ID, &a.StudentID, &a.Student, &a.Email, &a.RegisterNumber, &a.Level,
		&a.Status, &a.Result, &a.Score, &a.MaxScore, &started, &ended,
		&a.Submissions, &a.Correct, &labIDs); err != nil {
		return a, err
	}
	a.StartedAt, a.EndedAt = timePtr(started), timePtr(ended)
	for _, id := range strings.Split(labIDs, ",") {
		if n, err := strconv.ParseUint(id, 10, 64); err == nil {
			a.LabIDs = append(a.LabIDs, n)
		}
	}
	return a, nil
}

func (r *LabRepository) AttemptRecords(ctx context.Context, search string, limit int) ([]labs.AttemptRecord, error) {
	pattern := "%" + escapeLike(search) + "%"
	rows, err := r.db.QueryContext(ctx, attemptRecordQuery+
		`WHERE (? = '' OR u.display_name LIKE ? OR u.email LIKE ? OR sp.register_number LIKE ?)
        ORDER BY t.id DESC
        LIMIT ?`,
		search, pattern, pattern, pattern, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	attempts := []labs.AttemptRecord{}
	for rows.Next() {
		a, err := scanAttemptRecord(rows)
		if err != nil {
			return nil, err
		}
		attempts = append(attempts, a)
	}
	return attempts, rows.Err()
}

func (r *LabRepository) AttemptRecord(ctx context.Context, attemptID uint64) (labs.AttemptRecord, error) {
	a, err := scanAttemptRecord(r.db.QueryRowContext(ctx, attemptRecordQuery+`WHERE t.id = ?`, attemptID))
	if errors.Is(err, sql.ErrNoRows) {
		return a, labs.ErrNotFound
	}
	return a, err
}

func (r *LabRepository) AttemptLabs(ctx context.Context, attemptID uint64) ([]labs.Record, error) {
	return r.labRecords(ctx, `WHERE li.attempt_id = ? ORDER BY li.id`, attemptID)
}

func (r *LabRepository) AttemptActivity(ctx context.Context, attemptID uint64) ([]labs.Activity, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT e.created_at, e.event_type, COALESCE(u.display_name, ''), '',
            COALESCE(JSON_UNQUOTE(JSON_EXTRACT(e.details_json, '$.reason')), ''), FALSE, 0
        FROM attempt_events e
        LEFT JOIN users u ON u.id = e.actor_user_id
        WHERE e.attempt_id = ?
        UNION ALL
        SELECT s.submitted_at, ?, '', COALESCE(parent.code, answer.code), answer.prompt,
            COALESCE(s.is_correct, FALSE), COALESCE(s.points_awarded, 0)
        FROM question_submissions s
        JOIN assessment_questions answer ON answer.id = s.question_id
        LEFT JOIN assessment_questions parent ON parent.id = answer.parent_question_id
        WHERE s.attempt_id = ?
        ORDER BY 1`,
		attemptID, labs.ActivityAnswer, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	activity := []labs.Activity{}
	for rows.Next() {
		var a labs.Activity
		if err := rows.Scan(&a.At, &a.Type, &a.By, &a.Question, &a.Detail, &a.Correct, &a.Points); err != nil {
			return nil, err
		}
		a.At = a.At.UTC()
		activity = append(activity, a)
	}
	return activity, rows.Err()
}
