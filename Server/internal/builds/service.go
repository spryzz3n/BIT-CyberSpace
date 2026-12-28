package builds

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/assessments"
)

const (
	defaultMaxArchiveBytes = 100 << 20
	defaultBuildTimeout    = 15 * time.Minute
	defaultPollInterval    = 2 * time.Second
	// tryTimeout bounds starting a finished image once.
	tryTimeout = time.Minute
	// cleanupTimeout bounds recording an outcome during shutdown.
	cleanupTimeout  = 15 * time.Second
	listLimit       = 20
	maxNameLength   = 60   // lab_image_builds.name
	maxErrorLength  = 1000 // lab_image_builds.error
	maxLogBytes     = 512 << 10
	interruptedText = "The server restarted during the build. Retry it."
)

// namePattern is what Docker accepts as one part of an image name.
var namePattern = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)

// Config holds the build settings. Zero limits are replaced by defaults.
type Config struct {
	// Dir holds uploaded archives until they are built.
	Dir             string
	MaxArchiveBytes int64
	BuildTimeout    time.Duration
	PollInterval    time.Duration
}

// Service accepts archives and builds them. builder is nil when the API runs
// without Docker (development only); uploads are then refused.
type Service struct {
	repo    Repository
	builder Builder
	auditor Auditor
	logger  *zap.Logger
	cfg     Config

	// The running build's log lives in memory until the build ends.
	mu     sync.Mutex
	liveID uint64
	live   *logBuffer
}

func NewService(repo Repository, builder Builder, auditor Auditor, logger *zap.Logger, cfg Config) (*Service, error) {
	if cfg.Dir == "" {
		return nil, errors.New("builds: a directory is required")
	}
	if cfg.MaxArchiveBytes <= 0 {
		cfg.MaxArchiveBytes = defaultMaxArchiveBytes
	}
	if cfg.BuildTimeout <= 0 {
		cfg.BuildTimeout = defaultBuildTimeout
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = defaultPollInterval
	}
	return &Service{repo: repo, builder: builder, auditor: auditor, logger: logger, cfg: cfg}, nil
}

// MaxArchiveBytes is the largest archive one upload may carry.
func (s *Service) MaxArchiveBytes() int64 { return s.cfg.MaxArchiveBytes }

// ---- Administrator actions -------------------------------------------------

func (s *Service) List(ctx context.Context) (List, error) {
	list, err := s.repo.List(ctx, listLimit)
	if err != nil {
		return List{}, err
	}
	busy, err := s.repo.TestInProgress(ctx)
	return List{Available: s.builder != nil, WaitingForTest: busy, Builds: list}, err
}

// Get returns one build with its log, live while it runs.
func (s *Service) Get(ctx context.Context, id uint64) (Build, error) {
	b, err := s.repo.Get(ctx, id)
	if err != nil {
		return Build{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if b.Status == StatusRunning && s.liveID == id {
		b.Log = s.live.String()
	}
	return b, nil
}

// Create checks an uploaded archive and queues its build.
func (s *Service) Create(ctx context.Context, actor assessments.Actor, name string, body io.Reader) (Build, error) {
	name = strings.TrimSpace(name)
	b, err := s.create(ctx, actor, name, body)
	s.audit(ctx, actor, "image.build", b.ID, map[string]string{"image": b.Image}, err)
	return b, err
}

func (s *Service) create(ctx context.Context, actor assessments.Actor, name string, body io.Reader) (Build, error) {
	if s.builder == nil {
		return Build{}, ErrUnavailable
	}
	if len(name) > maxNameLength || !namePattern.MatchString(name) {
		return Build{}, invalid("the name must be 1 to %d lower-case letters, digits, dots or dashes, such as web-login", maxNameLength)
	}
	if err := os.MkdirAll(s.cfg.Dir, 0o750); err != nil {
		return Build{}, err
	}
	temp, err := os.CreateTemp(s.cfg.Dir, ".upload-*")
	if err != nil {
		return Build{}, err
	}
	defer os.Remove(temp.Name()) // no-op once renamed
	size, err := io.Copy(temp, io.LimitReader(body, s.cfg.MaxArchiveBytes+1))
	if err = errors.Join(err, temp.Close()); err != nil {
		return Build{}, err
	}
	if size > s.cfg.MaxArchiveBytes {
		return Build{}, ErrTooLarge
	}
	// Checked now, so mistakes are reported straight away rather than when
	// the build's turn comes.
	checked, err := openArchive(temp.Name())
	if err != nil {
		return Build{}, err
	}
	_ = checked.Close()

	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return Build{}, err
	}
	stored := hex.EncodeToString(random)
	if err := os.Rename(temp.Name(), s.path(stored)); err != nil {
		return Build{}, err
	}
	id, err := s.repo.Create(ctx, actor.UserID, name, stored)
	if err != nil {
		s.removeArchive(stored)
		return Build{}, err
	}
	return s.repo.Get(ctx, id)
}

// Retry queues a failed build again from the same archive.
func (s *Service) Retry(ctx context.Context, actor assessments.Actor, id uint64) (Build, error) {
	err := ErrUnavailable
	if s.builder != nil {
		err = s.repo.Retry(ctx, id)
	}
	s.audit(ctx, actor, "image.retry", id, nil, err)
	if err != nil {
		return Build{}, err
	}
	return s.repo.Get(ctx, id)
}

// Delete removes a build with its image and archive. Only images built here
// can be deleted, and never one a question uses.
func (s *Service) Delete(ctx context.Context, actor assessments.Actor, id uint64) error {
	b, err := s.delete(ctx, id)
	s.audit(ctx, actor, "image.delete", id, map[string]string{"image": b.Image}, err)
	return err
}

func (s *Service) delete(ctx context.Context, id uint64) (Build, error) {
	b, err := s.repo.Get(ctx, id)
	switch {
	case err != nil:
		return b, err
	case s.builder == nil:
		return b, ErrUnavailable
	case b.Status == StatusRunning:
		return b, ErrRunning
	case b.InUse:
		return b, ErrInUse
	}
	// The row goes last: if the image cannot be removed, the build stays
	// listed and can be deleted again.
	if b.Status == StatusSucceeded {
		if err := s.builder.RemoveImage(ctx, b.Image); err != nil {
			return b, err
		}
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return b, err
	}
	s.removeArchive(b.StoredName)
	return b, nil
}

// ---- Worker ----------------------------------------------------------------

// Run builds queued images one at a time until ctx is cancelled. It blocks,
// so callers start it in its own goroutine.
func (s *Service) Run(ctx context.Context) {
	if s.builder == nil {
		return
	}
	s.failInterrupted(ctx)
	for {
		found, err := s.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			s.logger.Error("Lab image build failed to run", zap.Error(err))
		}
		if found && err == nil && ctx.Err() == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.cfg.PollInterval):
		}
	}
}

// failInterrupted fails builds a crash or restart left marked running.
func (s *Service) failInterrupted(ctx context.Context) {
	running, err := s.repo.Running(ctx)
	if err != nil {
		s.logger.Error("Listing interrupted image builds failed", zap.Error(err))
	}
	for _, b := range running {
		if err := errors.Join(
			s.builder.RemoveImage(ctx, b.Image),
			s.repo.Finish(ctx, b.ID, interruptedText, b.Log),
		); err != nil {
			s.logger.Error("Failing an interrupted image build failed", zap.Uint64("build_id", b.ID), zap.Error(err))
		}
	}
}

// RunOnce builds the oldest queued image, reporting whether there was one.
// Nothing is started while a test is in progress.
func (s *Service) RunOnce(ctx context.Context) (bool, error) {
	busy, err := s.repo.TestInProgress(ctx)
	if err != nil || busy {
		return false, err
	}
	b, found, err := s.repo.ClaimNext(ctx)
	if err != nil || !found {
		return false, err
	}

	log := &logBuffer{}
	s.mu.Lock()
	s.liveID, s.live = b.ID, log
	s.mu.Unlock()

	failure := s.build(ctx, b, log)

	// Recorded even during shutdown, so the build is not left running.
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if failure != "" {
		if err := s.builder.RemoveImage(finishCtx, b.Image); err != nil {
			s.logger.Warn("Removing a failed lab image failed", zap.String("image", b.Image), zap.Error(err))
		}
	}
	if err := s.repo.Finish(finishCtx, b.ID, failure, log.String()); err != nil {
		return true, err
	}
	if failure == "" {
		s.removeArchive(b.StoredName) // it may hold flags and is not needed again
	}
	s.logger.Info("Lab image build finished", zap.String("image", b.Image), zap.Bool("succeeded", failure == ""))
	return true, nil
}

// build returns why the build failed, or nothing.
func (s *Service) build(ctx context.Context, b Build, log io.Writer) string {
	source, err := openArchive(s.path(b.StoredName))
	if err != nil {
		if !errors.Is(err, ErrInvalidInput) {
			s.logger.Error("Opening a lab image archive failed", zap.Error(err))
			return "The uploaded archive could not be read. Upload it again."
		}
		return Message(err)
	}
	defer source.Close()
	if len(source.compose.ignored) > 0 {
		fmt.Fprintf(log, "Not used from the compose file: %s\n", strings.Join(source.compose.ignored, ", "))
	}

	buildCtx, cancel := context.WithTimeout(ctx, s.cfg.BuildTimeout)
	defer cancel()
	reader, writer := io.Pipe()
	streamed := make(chan struct{})
	go func() {
		defer close(streamed)
		_ = writer.CloseWithError(source.writeTar(writer))
	}()
	err = s.builder.Build(buildCtx, Spec{Image: b.Image, Dockerfile: source.dockerfile, Args: source.compose.args}, reader, log)
	_ = reader.Close() // stops the stream if Docker did not read it all
	<-streamed
	switch {
	case ctx.Err() != nil:
		return interruptedText
	case buildCtx.Err() != nil:
		return fmt.Sprintf("The build took longer than %d minutes and was stopped.", int(s.cfg.BuildTimeout.Minutes()))
	case err != nil:
		return truncate(err.Error())
	}

	fmt.Fprintln(log, "\nStarting the image once to check that it keeps running...")
	tryCtx, cancelTry := context.WithTimeout(ctx, tryTimeout)
	defer cancelTry()
	err = s.builder.TryImage(tryCtx, b.Image, log)
	switch {
	case ctx.Err() != nil:
		return interruptedText
	case err != nil:
		return truncate(err.Error())
	}
	fmt.Fprintf(log, "%s is ready.\n", b.Image)
	return ""
}

// ---- Helpers ---------------------------------------------------------------

func (s *Service) path(stored string) string {
	return filepath.Join(s.cfg.Dir, filepath.Base(stored))
}

func (s *Service) removeArchive(stored string) {
	if err := os.Remove(s.path(stored)); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.logger.Error("Removing a lab image archive failed", zap.String("file", stored), zap.Error(err))
	}
}

func (s *Service) audit(ctx context.Context, actor assessments.Actor, action string, id uint64, after any, err error) {
	outcome, entityID := "success", ""
	if err != nil {
		outcome, after = "failure", map[string]string{"error": err.Error()}
	}
	if id != 0 {
		entityID = strconv.FormatUint(id, 10)
	}
	if auditErr := s.auditor.Audit(ctx, assessments.AuditEntry{
		Actor: actor, Action: action, Outcome: outcome, EntityType: "lab_image_build", EntityID: entityID, After: after,
	}); auditErr != nil {
		s.logger.Error("Audit write failed", zap.String("action", action), zap.Error(auditErr))
	}
}

func truncate(text string) string {
	if r := []rune(text); len(r) > maxErrorLength {
		return string(r[:maxErrorLength])
	}
	return text
}

// Message is the user-facing text for a build error.
func Message(err error) string {
	switch {
	case errors.Is(err, ErrNotFound):
		return "Not found."
	case errors.Is(err, ErrInvalidInput):
		return strings.TrimPrefix(err.Error(), ErrInvalidInput.Error()+": ")
	case errors.Is(err, ErrTooLarge):
		return "The archive is too large."
	case errors.Is(err, ErrUnavailable):
		return "Docker is not connected, so images cannot be built."
	case errors.Is(err, ErrInUse):
		return "A question uses this image, so it cannot be deleted."
	case errors.Is(err, ErrRunning):
		return "The build is still running."
	case errors.Is(err, ErrNotFailed):
		return "Only a failed build can be retried."
	default:
		return "The action failed."
	}
}

// logBuffer keeps the end of a build's output, where the error is.
type logBuffer struct {
	mu      sync.Mutex
	data    []byte
	dropped bool
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.data = append(l.data, p...)
	if extra := len(l.data) - maxLogBytes; extra > 0 {
		l.data = append([]byte(nil), l.data[extra:]...)
		l.dropped = true
	}
	return len(p), nil
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	// MySQL refuses invalid UTF-8, which any program may print.
	text := strings.ToValidUTF8(string(l.data), "?")
	if l.dropped {
		return "(the start of the log was dropped)\n" + text
	}
	return text
}
