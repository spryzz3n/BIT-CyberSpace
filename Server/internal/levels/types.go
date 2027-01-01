// Package levels lets administrators build assessment levels: a level is a
// bank of scenario questions, each with its answers and their marks, an
// optional lab image, and optional files to download. A student sitting the
// level is dealt QuestionsPerAttempt random questions and passes at
// PassPercent of the marks of the questions dealt to them. Rules can make a
// question always or never dealt, to everyone or to chosen students. When the
// questions are of several types, a student's are spread evenly over them.
//
// A level is edited only while it is a draft. Publishing it adds it to the
// student catalogue after the levels before it, and unpublishing makes it a
// draft again. Once students have taken it, unpublishing starts a new version
// instead, so each attempt keeps the questions it was taken with.
package levels

import (
	"context"
	"errors"
	"time"

	"github.com/G6kco/CyberSpace/internal/assessments"
)

var (
	// ErrNotFound covers levels, questions, answers and files that do not
	// exist or do not belong together.
	ErrNotFound = errors.New("not found")
	// ErrInvalidInput means the request itself is malformed.
	ErrInvalidInput = errors.New("invalid input")
	// ErrPublished means a published level was asked to change.
	ErrPublished = errors.New("level is published")
	// ErrReadOnly means the level was imported (Level 1) and has not been
	// unpublished here, which makes it a built level.
	ErrReadOnly = errors.New("level was not built in the level builder")
	// ErrInUse means students are taking the level right now, so it cannot
	// be deleted.
	ErrInUse = errors.New("level is in use")
	// ErrNotReady means the level cannot be published yet.
	ErrNotReady = errors.New("level is not ready to publish")
	// ErrTooLarge means an uploaded file exceeds the size limit.
	ErrTooLarge = errors.New("file too large")
	// ErrImagesUnavailable means Docker did not answer, so a lab image
	// could not be checked.
	ErrImagesUnavailable = errors.New("lab images could not be checked")
)

// Level statuses.
const (
	StatusDraft     = "draft"
	StatusPublished = "published"
)

// Level is one level as administrators see it. Expected answers never
// appear: they are stored only as keyed digests.
type Level struct {
	ID                  uint64  `json:"id"`
	Sequence            int     `json:"sequence"`
	Name                string  `json:"name"`
	Title               string  `json:"title"`
	Instructions        string  `json:"instructions"`
	DurationMinutes     int     `json:"durationMinutes"`
	QuestionsPerAttempt int     `json:"questionsPerAttempt"`
	PassPercent         float64 `json:"passPercent"`
	Status              string  `json:"status"`
	// Built is false for Level 1 as it was imported, dealing one question
	// per type. Unpublishing it makes it a built level.
	Built         bool `json:"built"`
	QuestionCount int  `json:"questionCount"`
	// Attempts counts those of every version.
	Attempts  int        `json:"attempts"`
	Questions []Question `json:"questions,omitempty"`
}

// Question is one scenario of a level.
type Question struct {
	ID     uint64 `json:"id"`
	Code   string `json:"code"`
	Prompt string `json:"prompt"`
	// Type is an assessments pool: wireshark, nmap or scenario.
	Type  string `json:"type"`
	Image string `json:"image"`
	// Capture names the capture file an imported question came with.
	Capture string `json:"capture"`
	// CapturePresent reports whether that file is on the server.
	CapturePresent bool `json:"capturePresent"`
	// Difficulty is easy, hard or empty; only imported questions have one.
	Difficulty string `json:"difficulty"`
	// TimesDealt counts attempts at every version of the level that were
	// dealt the question with this code.
	TimesDealt int      `json:"timesDealt"`
	Marks      float64  `json:"marks"`
	Answers    []Answer `json:"answers"`
	Files      []File   `json:"files"`
	Rules      Rules    `json:"rules"`
}

// Answer is one answer slot of a question, without its expected value.
type Answer struct {
	ID     uint64  `json:"id"`
	Prompt string  `json:"prompt"`
	Marks  float64 `json:"marks"`
}

// File is a file students download for a question.
type File struct {
	ID         uint64 `json:"id"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Present    bool   `json:"present"`
	StoredName string `json:"-"`
}

// LevelInput creates or updates a level's settings.
type LevelInput struct {
	Name                string  `json:"name"`
	Title               string  `json:"title"`
	Instructions        string  `json:"instructions"`
	DurationMinutes     int     `json:"durationMinutes"`
	QuestionsPerAttempt int     `json:"questionsPerAttempt"`
	PassPercent         float64 `json:"passPercent"`
}

// QuestionInput creates or replaces a question. Image is optional; an empty
// image means the question has no lab. An empty type is scenario for a new
// question and leaves an existing one's as it is.
type QuestionInput struct {
	Type    string        `json:"type"`
	Prompt  string        `json:"prompt"`
	Image   string        `json:"image"`
	Answers []AnswerInput `json:"answers"`
}

// AnswerInput is one answer slot. ID identifies an existing slot when
// editing; Answer may then be left empty to keep the stored answer.
type AnswerInput struct {
	ID     uint64  `json:"id"`
	Prompt string  `json:"prompt"`
	Answer string  `json:"answer"`
	Marks  float64 `json:"marks"`
	// Digest is the keyed digest of Answer, set by the service; nil keeps
	// the stored digest of an existing slot.
	Digest []byte `json:"-"`
}

// NewFile is an uploaded file already written to the files directory.
type NewFile struct {
	QuestionID   uint64
	StoredName   string
	OriginalName string
	Size         int64
	SHA256       [32]byte
}

// Repository is the storage the level builder needs. Every change runs in
// one transaction that locks the level. Changes to its content are refused
// unless it is a built draft.
type Repository interface {
	List(ctx context.Context) ([]Level, error)
	Get(ctx context.Context, levelID uint64) (Level, error)

	Create(ctx context.Context, adminID uint64, in LevelInput) (uint64, error)
	Update(ctx context.Context, levelID uint64, in LevelInput) error
	// Delete removes a level, published or not, and returns the stored names
	// of files nothing uses any more. A level with student records is
	// archived instead: it leaves every list but the records stay.
	Delete(ctx context.Context, adminID, levelID uint64, now time.Time) ([]string, error)
	Publish(ctx context.Context, levelID uint64, now time.Time) error
	// Unpublish makes a published level a draft. If students have taken it,
	// the draft is a copy and the version they took stays as it was. The
	// draft of an imported level is a built one.
	Unpublish(ctx context.Context, adminID, levelID uint64, now time.Time) error

	CreateQuestion(ctx context.Context, adminID, levelID uint64, in QuestionInput) (uint64, error)
	UpdateQuestion(ctx context.Context, adminID, levelID, questionID uint64, in QuestionInput) error
	// DeleteQuestion returns the stored names of files nothing uses any more.
	DeleteQuestion(ctx context.Context, levelID, questionID uint64) ([]string, error)
	// RemoveCapture detaches the capture file of an imported question. The
	// file stays on disk.
	RemoveCapture(ctx context.Context, levelID, questionID uint64) error
	// SetQuestionRules replaces who is always or never dealt the question,
	// on a draft or published level.
	SetQuestionRules(ctx context.Context, adminID, levelID, questionID uint64, in RulesInput) error

	AddFile(ctx context.Context, adminID, levelID uint64, f NewFile) (uint64, error)
	// DeleteFile returns the stored name if nothing uses the file any more.
	DeleteFile(ctx context.Context, levelID, questionID, fileID uint64) ([]string, error)
	File(ctx context.Context, levelID, questionID, fileID uint64) (File, error)
}

// ImageList is the lab images an administrator can choose from. Available is
// false when the API runs without Docker, where names cannot be checked.
type ImageList struct {
	Available bool     `json:"available"`
	Images    []string `json:"images"`
}

// Images tells which Docker images are on the lab host.
type Images interface {
	Images(ctx context.Context) ([]string, error)
	HasImage(ctx context.Context, name string) (bool, error)
}

// Auditor records administrator actions.
type Auditor interface {
	Audit(ctx context.Context, entry assessments.AuditEntry) error
}
