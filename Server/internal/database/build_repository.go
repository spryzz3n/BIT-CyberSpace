package database

import (
	"context"
	"database/sql"
	"errors"

	"github.com/G6kco/CyberSpace/internal/builds"
)

// BuildRepository stores the lab images administrators have built.
type BuildRepository struct {
	db *sql.DB
}

func NewBuildRepository(db *sql.DB) *BuildRepository {
	return &BuildRepository{db: db}
}

// buildSelect reads builds without their logs. A question refers to its
// image through a lab template whose slug is the image name. Questions kept
// only for the record, in a retired version or a deleted level, need it no
// longer once every attempt of theirs has ended.
const buildSelect = `SELECT b.id, b.name, b.stored_name, b.status, COALESCE(b.error, ''),
        u.display_name, b.created_at, b.started_at, b.finished_at,
        EXISTS (
            SELECT 1 FROM lab_templates t
            JOIN lab_template_versions v ON v.lab_template_id = t.id
            JOIN assessment_questions q ON q.lab_template_version_id = v.id
            JOIN assessment_versions av ON av.id = q.assessment_version_id
            JOIN assessments a ON a.id = av.assessment_id
            JOIN levels l ON l.id = a.level_id
            WHERE t.slug = CONCAT('cyberspace/', b.name, ':', b.id)
              AND (
                  (av.status <> 'retired' AND l.status <> 'archived')
                  OR EXISTS (
                      SELECT 1 FROM assessment_access_grants g
                      JOIN attempts at ON at.access_grant_id = g.id
                      WHERE g.assessment_version_id = av.id AND at.status IN ('starting', 'in_progress')
                  )
              )
        )
    FROM lab_image_builds b
    JOIN users u ON u.id = b.created_by`

func scanBuild(row rowScanner) (builds.Build, error) {
	var b builds.Build
	err := row.Scan(&b.ID, &b.Name, &b.StoredName, &b.Status, &b.Error,
		&b.CreatedBy, &b.CreatedAt, &b.StartedAt, &b.FinishedAt, &b.InUse)
	b.Image = builds.ImageName(b.Name, b.ID)
	return b, err
}

func (r *BuildRepository) Create(ctx context.Context, adminID uint64, name, storedName string) (uint64, error) {
	return insertedID(r.db.ExecContext(ctx,
		`INSERT INTO lab_image_builds (name, stored_name, created_by, created_at)
        VALUES (?, ?, ?, UTC_TIMESTAMP(6))`,
		name, storedName, adminID))
}

func (r *BuildRepository) Get(ctx context.Context, id uint64) (builds.Build, error) {
	b, err := scanBuild(r.db.QueryRowContext(ctx, buildSelect+` WHERE b.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return builds.Build{}, builds.ErrNotFound
	}
	if err != nil {
		return builds.Build{}, err
	}
	err = r.db.QueryRowContext(ctx,
		`SELECT COALESCE(log, '') FROM lab_image_builds WHERE id = ?`, id).Scan(&b.Log)
	if errors.Is(err, sql.ErrNoRows) { // deleted in between
		return builds.Build{}, builds.ErrNotFound
	}
	return b, err
}

func (r *BuildRepository) List(ctx context.Context, limit int) ([]builds.Build, error) {
	return r.query(ctx, buildSelect+` ORDER BY b.id DESC LIMIT ?`, limit)
}

func (r *BuildRepository) Running(ctx context.Context) ([]builds.Build, error) {
	return r.query(ctx, buildSelect+` WHERE b.status = ? ORDER BY b.id`, builds.StatusRunning)
}

func (r *BuildRepository) query(ctx context.Context, query string, args ...any) ([]builds.Build, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []builds.Build{}
	for rows.Next() {
		b, err := scanBuild(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

func (r *BuildRepository) Retry(ctx context.Context, id uint64) error {
	return r.change(ctx, id, builds.ErrNotFailed,
		`UPDATE lab_image_builds
        SET status = 'queued', error = NULL, log = NULL, started_at = NULL, finished_at = NULL
        WHERE id = ? AND status = 'failed'`, id)
}

func (r *BuildRepository) Delete(ctx context.Context, id uint64) error {
	return r.change(ctx, id, builds.ErrRunning,
		`DELETE FROM lab_image_builds WHERE id = ? AND status <> 'running'`, id)
}

// change runs a statement that applies only in some statuses, returning
// refused when the build exists but is in another one.
func (r *BuildRepository) change(ctx context.Context, id uint64, refused error, query string, args ...any) error {
	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 1 {
		return err
	}
	var exists bool
	if err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM lab_image_builds WHERE id = ?)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return builds.ErrNotFound
	}
	return refused
}

func (r *BuildRepository) TestInProgress(ctx context.Context) (bool, error) {
	var busy bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM attempts WHERE status IN ('starting', 'in_progress'))`).Scan(&busy)
	return busy, err
}

func (r *BuildRepository) ClaimNext(ctx context.Context) (builds.Build, bool, error) {
	var id uint64
	err := r.db.QueryRowContext(ctx,
		`SELECT id FROM lab_image_builds WHERE status = 'queued' ORDER BY id LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return builds.Build{}, false, nil
	}
	if err != nil {
		return builds.Build{}, false, err
	}
	// The status is checked again: the build may just have been deleted.
	result, err := r.db.ExecContext(ctx,
		`UPDATE lab_image_builds SET status = 'running', started_at = UTC_TIMESTAMP(6)
        WHERE id = ? AND status = 'queued'`, id)
	if err != nil {
		return builds.Build{}, false, err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return builds.Build{}, false, err
	}
	b, err := r.Get(ctx, id)
	return b, err == nil, err
}

func (r *BuildRepository) Finish(ctx context.Context, id uint64, failure, log string) error {
	status, reason := builds.StatusSucceeded, any(nil)
	if failure != "" {
		status, reason = builds.StatusFailed, failure
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE lab_image_builds SET status = ?, error = ?, log = ?, finished_at = UTC_TIMESTAMP(6)
        WHERE id = ? AND status = 'running'`,
		status, reason, log, id)
	return err
}
