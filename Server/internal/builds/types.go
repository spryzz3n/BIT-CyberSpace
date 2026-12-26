// Package builds turns archives uploaded by administrators into Docker
// images for labs. An upload is checked, queued in the database, and built
// one at a time by the worker, which waits while any test is in progress:
// builds share the host with students' labs, the API and MySQL.
package builds

import (
	"context"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/G6kco/CyberSpace/internal/assessments"
)

var (
	ErrNotFound = errors.New("not found")
	// ErrInvalidInput wraps a message for the administrator.
	ErrInvalidInput = errors.New("invalid input")
	ErrTooLarge     = errors.New("archive too large")
	// ErrUnavailable means the API runs without Docker.
	ErrUnavailable = errors.New("docker is not connected")
	// ErrInUse means a question uses the image.
	ErrInUse = errors.New("image is in use")
	// ErrRunning means the build is running and cannot be deleted.
	ErrRunning = errors.New("build is running")
	// ErrNotFailed means a build that did not fail was asked to retry.
	ErrNotFailed = errors.New("build has not failed")
)

// Build statuses.
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
)

// Build is one uploaded archive and the image made from it.
type Build struct {
	ID         uint64     `json:"id"`
	Name       string     `json:"name"`
	Image      string     `json:"image"`
	Status     string     `json:"status"`
	Error      string     `json:"error,omitempty"`
	CreatedBy  string     `json:"createdBy"`
	CreatedAt  time.Time  `json:"createdAt"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	// InUse reports that a question uses the image, so it cannot be deleted.
	InUse bool `json:"inUse"`
	// Log is set only when one build is read.
	Log        string `json:"log,omitempty"`
	StoredName string `json:"-"`
}

// List is the newest builds. Available is false when the API runs without
// Docker; WaitingForTest means queued builds wait for a test to finish.
type List struct {
	Available      bool    `json:"available"`
	WaitingForTest bool    `json:"waitingForTest"`
	Builds         []Build `json:"builds"`
}

// ImageName is the image build id of name produces.
func ImageName(name string, id uint64) string {
	return "cyberspace/" + name + ":" + strconv.FormatUint(id, 10)
}

// Spec is what the Builder needs besides the build context.
type Spec struct {
	Image      string
	Dockerfile string
	Args       map[string]string
}

// Repository is the storage the service needs.
type Repository interface {
	Create(ctx context.Context, adminID uint64, name, storedName string) (uint64, error)
	Get(ctx context.Context, id uint64) (Build, error)
	List(ctx context.Context, limit int) ([]Build, error)
	// Retry queues a failed build again.
	Retry(ctx context.Context, id uint64) error
	Delete(ctx context.Context, id uint64) error

	TestInProgress(ctx context.Context) (bool, error)
	// ClaimNext marks the oldest queued build running and returns it.
	ClaimNext(ctx context.Context) (Build, bool, error)
	// Finish records the outcome; an empty failure means success.
	Finish(ctx context.Context, id uint64, failure, log string) error
	// Running lists builds marked running.
	Running(ctx context.Context) ([]Build, error)
}

// Builder is the container platform that builds images.
type Builder interface {
	// Build makes spec.Image from a tar build context, writing its output
	// to log.
	Build(ctx context.Context, spec Spec, tar io.Reader, log io.Writer) error
	// TryImage starts the image briefly without a network and fails when it
	// does not keep running.
	TryImage(ctx context.Context, image string, log io.Writer) error
	// RemoveImage deletes the image and anything TryImage left; a missing
	// image is not an error.
	RemoveImage(ctx context.Context, image string) error
}

// Auditor records administrator actions.
type Auditor interface {
	Audit(ctx context.Context, entry assessments.AuditEntry) error
}
