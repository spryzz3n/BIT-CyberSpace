// Package materials holds the learning library: links students study from,
// grouped into levels of their own. These levels are not the assessment
// levels; neither list affects the other.
package materials

import (
	"context"
	"errors"

	"github.com/G6kco/CyberSpace/internal/assessments"
)

var (
	// ErrInvalidInput wraps a message for the administrator.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound means the level or material does not exist, or the student
	// cannot see it.
	ErrNotFound = errors.New("not found")
	// ErrConflict means another level already has the number.
	ErrConflict = errors.New("conflict")
)

// Level is one level of the library with everything in it.
type Level struct {
	ID            uint64     `json:"id"`
	Number        int        `json:"number"`
	Title         string     `json:"title"`
	Prerequisites string     `json:"prerequisites"`
	Description   string     `json:"description"`
	Published     bool       `json:"published"`
	Materials     []Material `json:"materials"`
}

// Material is one link. Completed is the asking student's own mark.
type Material struct {
	ID        uint64 `json:"id"`
	Section   string `json:"section"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Completed bool   `json:"completed"`
}

// LevelInput is what an administrator enters for a level.
type LevelInput struct {
	Number        int    `json:"number"`
	Title         string `json:"title"`
	Prerequisites string `json:"prerequisites"`
	Description   string `json:"description"`
	Published     bool   `json:"published"`
}

// MaterialInput is what an administrator enters for a material.
type MaterialInput struct {
	Section string `json:"section"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	URL     string `json:"url"`
}

// Repository stores the library.
type Repository interface {
	// Levels lists levels by number with the user's own progress; only
	// published ones when publishedOnly is set.
	Levels(ctx context.Context, userID uint64, publishedOnly bool) ([]Level, error)
	CreateLevel(ctx context.Context, in LevelInput) (uint64, error)
	UpdateLevel(ctx context.Context, levelID uint64, in LevelInput) error
	DeleteLevel(ctx context.Context, levelID uint64) error
	CreateMaterial(ctx context.Context, levelID uint64, in MaterialInput) (uint64, error)
	UpdateMaterial(ctx context.Context, materialID uint64, in MaterialInput) error
	DeleteMaterial(ctx context.Context, materialID uint64) error
	// SetCompleted marks a material of a published level done or not done.
	SetCompleted(ctx context.Context, userID, materialID uint64, completed bool) error
}

// Auditor records administrators' changes.
type Auditor interface {
	Audit(ctx context.Context, entry assessments.AuditEntry) error
}
