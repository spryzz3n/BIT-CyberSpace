package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"

	"github.com/G6kco/CyberSpace/internal/materials"
)

// MaterialRepository stores the learning library.
type MaterialRepository struct{ db *sql.DB }

var _ materials.Repository = (*MaterialRepository)(nil)

func NewMaterialRepository(db *sql.DB) *MaterialRepository { return &MaterialRepository{db: db} }

func (r *MaterialRepository) Levels(ctx context.Context, userID uint64, publishedOnly bool) ([]materials.Level, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT l.id, l.number, l.title, l.prerequisites, l.description, l.published,
		        m.id, m.section, m.kind, m.title, m.url, p.material_id IS NOT NULL
		 FROM material_levels l
		 LEFT JOIN materials m ON m.level_id = l.id
		 LEFT JOIN material_progress p ON p.material_id = m.id AND p.user_id = ?
		 WHERE l.published OR NOT ?
		 ORDER BY l.number, FIELD(m.section, 'official', 'tips', 'extra'), m.id`, userID, publishedOnly)
	if err != nil {
		return nil, fmt.Errorf("list materials: %w", err)
	}
	defer rows.Close()

	levels := []materials.Level{}
	for rows.Next() {
		var l materials.Level
		var id sql.Null[uint64]
		var section, kind, title, url sql.NullString
		var completed bool
		if err := rows.Scan(&l.ID, &l.Number, &l.Title, &l.Prerequisites, &l.Description, &l.Published,
			&id, &section, &kind, &title, &url, &completed); err != nil {
			return nil, fmt.Errorf("read materials: %w", err)
		}
		if len(levels) == 0 || levels[len(levels)-1].ID != l.ID {
			l.Materials = []materials.Material{}
			levels = append(levels, l)
		}
		if id.Valid {
			last := &levels[len(levels)-1]
			last.Materials = append(last.Materials, materials.Material{
				ID: id.V, Section: section.String, Kind: kind.String,
				Title: title.String, URL: url.String, Completed: completed,
			})
		}
	}
	return levels, rows.Err()
}

func (r *MaterialRepository) CreateLevel(ctx context.Context, in materials.LevelInput) (uint64, error) {
	return r.insert(ctx,
		`INSERT INTO material_levels (number, title, prerequisites, description, published) VALUES (?, ?, ?, ?, ?)`,
		in.Number, in.Title, in.Prerequisites, in.Description, in.Published)
}

func (r *MaterialRepository) UpdateLevel(ctx context.Context, levelID uint64, in materials.LevelInput) error {
	return r.change(ctx, `SELECT 1 FROM material_levels WHERE id = ?`, levelID,
		`UPDATE material_levels SET number = ?, title = ?, prerequisites = ?, description = ?, published = ? WHERE id = ?`,
		in.Number, in.Title, in.Prerequisites, in.Description, in.Published, levelID)
}

func (r *MaterialRepository) DeleteLevel(ctx context.Context, levelID uint64) error {
	return r.change(ctx, `SELECT 1 FROM material_levels WHERE id = ?`, levelID,
		`DELETE FROM material_levels WHERE id = ?`, levelID)
}

func (r *MaterialRepository) CreateMaterial(ctx context.Context, levelID uint64, in materials.MaterialInput) (uint64, error) {
	return r.insert(ctx, `INSERT INTO materials (level_id, section, kind, title, url) VALUES (?, ?, ?, ?, ?)`,
		levelID, in.Section, in.Kind, in.Title, in.URL)
}

func (r *MaterialRepository) UpdateMaterial(ctx context.Context, materialID uint64, in materials.MaterialInput) error {
	return r.change(ctx, `SELECT 1 FROM materials WHERE id = ?`, materialID,
		`UPDATE materials SET section = ?, kind = ?, title = ?, url = ? WHERE id = ?`,
		in.Section, in.Kind, in.Title, in.URL, materialID)
}

func (r *MaterialRepository) DeleteMaterial(ctx context.Context, materialID uint64) error {
	return r.change(ctx, `SELECT 1 FROM materials WHERE id = ?`, materialID,
		`DELETE FROM materials WHERE id = ?`, materialID)
}

func (r *MaterialRepository) SetCompleted(ctx context.Context, userID, materialID uint64, completed bool) error {
	const visible = `SELECT 1 FROM materials m JOIN material_levels l ON l.id = m.level_id WHERE m.id = ? AND l.published`
	if completed {
		// Marking twice keeps the first time.
		return r.change(ctx, visible, materialID,
			`INSERT INTO material_progress (user_id, material_id) VALUES (?, ?)
			 ON DUPLICATE KEY UPDATE completed_at = completed_at`, userID, materialID)
	}
	return r.change(ctx, visible, materialID,
		`DELETE FROM material_progress WHERE user_id = ? AND material_id = ?`, userID, materialID)
}

func (r *MaterialRepository) insert(ctx context.Context, query string, args ...any) (uint64, error) {
	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, materialError(err)
	}
	id, err := result.LastInsertId()
	return uint64(id), err
}

// change runs a statement after checking that its target exists: MySQL
// reports no affected rows both for a missing row and an unchanged one.
func (r *MaterialRepository) change(ctx context.Context, exists string, id uint64, query string, args ...any) error {
	var found int
	err := r.db.QueryRowContext(ctx, exists, id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return materials.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("find material: %w", err)
	}
	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return materialError(err)
	}
	return nil
}

func materialError(err error) error {
	if isDuplicate(err, "uq_material_levels_number") {
		return fmt.Errorf("%w: another level already has this number", materials.ErrConflict)
	}
	// 1452: the level or material was deleted meanwhile.
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1452 {
		return materials.ErrNotFound
	}
	return fmt.Errorf("save material: %w", err)
}
