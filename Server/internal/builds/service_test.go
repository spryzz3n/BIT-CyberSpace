package builds

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/assessments"
)

var admin = assessments.Actor{UserID: 9}

// fakeRepo keeps builds in memory.
type fakeRepo struct {
	builds []*Build
	busy   bool
	audits []assessments.AuditEntry
}

func (r *fakeRepo) find(id uint64) *Build {
	for _, b := range r.builds {
		if b.ID == id {
			return b
		}
	}
	return nil
}

func (r *fakeRepo) Create(_ context.Context, _ uint64, name, stored string) (uint64, error) {
	id := uint64(len(r.builds) + 1)
	r.builds = append(r.builds, &Build{ID: id, Name: name, Image: ImageName(name, id), Status: StatusQueued, StoredName: stored})
	return id, nil
}

func (r *fakeRepo) Get(_ context.Context, id uint64) (Build, error) {
	if b := r.find(id); b != nil {
		return *b, nil
	}
	return Build{}, ErrNotFound
}

func (r *fakeRepo) List(context.Context, int) ([]Build, error) { return nil, nil }

func (r *fakeRepo) Retry(_ context.Context, id uint64) error {
	b := r.find(id)
	if b.Status != StatusFailed {
		return ErrNotFailed
	}
	b.Status, b.Error = StatusQueued, ""
	return nil
}

func (r *fakeRepo) Delete(_ context.Context, id uint64) error {
	for i, b := range r.builds {
		if b.ID == id {
			r.builds = append(r.builds[:i], r.builds[i+1:]...)
		}
	}
	return nil
}

func (r *fakeRepo) TestInProgress(context.Context) (bool, error) { return r.busy, nil }

func (r *fakeRepo) ClaimNext(context.Context) (Build, bool, error) {
	for _, b := range r.builds {
		if b.Status == StatusQueued {
			b.Status = StatusRunning
			return *b, true, nil
		}
	}
	return Build{}, false, nil
}

func (r *fakeRepo) Finish(ctx context.Context, id uint64, failure, log string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	b := r.find(id)
	b.Status, b.Error, b.Log = StatusSucceeded, failure, log
	if failure != "" {
		b.Status = StatusFailed
	}
	return nil
}

func (r *fakeRepo) Running(context.Context) ([]Build, error) {
	var out []Build
	for _, b := range r.builds {
		if b.Status == StatusRunning {
			out = append(out, *b)
		}
	}
	return out, nil
}

func (r *fakeRepo) Audit(_ context.Context, e assessments.AuditEntry) error {
	r.audits = append(r.audits, e)
	return nil
}

type fakeBuilder struct {
	build    func(ctx context.Context, tar io.Reader, log io.Writer) error
	tryErr   error
	built    []Spec
	tried    []string
	removed  []string
	removeEr error
}

func (b *fakeBuilder) Build(ctx context.Context, spec Spec, tar io.Reader, log io.Writer) error {
	b.built = append(b.built, spec)
	if b.build != nil {
		return b.build(ctx, tar, log)
	}
	_, err := io.Copy(io.Discard, tar)
	return err
}

func (b *fakeBuilder) TryImage(_ context.Context, image string, _ io.Writer) error {
	b.tried = append(b.tried, image)
	return b.tryErr
}

func (b *fakeBuilder) RemoveImage(_ context.Context, image string) error {
	b.removed = append(b.removed, image)
	return b.removeEr
}

func newTestService(t *testing.T, builder Builder) (*Service, *fakeRepo) {
	t.Helper()
	repo := &fakeRepo{}
	s, err := NewService(repo, builder, repo, zap.NewNop(), Config{
		Dir: t.TempDir(), MaxArchiveBytes: 4096, PollInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, repo
}

func upload(t *testing.T, s *Service, name string) (Build, error) {
	t.Helper()
	return s.Create(context.Background(), admin, name, bytes.NewReader(makeZip(t, entry{name: "Dockerfile", body: "FROM x"})))
}

func archives(t *testing.T, s *Service) int {
	t.Helper()
	files, err := os.ReadDir(s.cfg.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(files)
}

func TestUploadIsBuiltTriedAndCleanedUp(t *testing.T) {
	builder := &fakeBuilder{build: func(_ context.Context, tar io.Reader, log io.Writer) error {
		_, _ = io.WriteString(log, "Step 1/1 : FROM x \xff\n")
		_, err := io.Copy(io.Discard, tar)
		return err
	}}
	s, repo := newTestService(t, builder)
	b, err := upload(t, s, " web-login ")
	if err != nil || b.Image != "cyberspace/web-login:1" || b.Status != StatusQueued {
		t.Fatalf("Create() = %+v, %v", b, err)
	}

	if found, err := s.RunOnce(context.Background()); !found || err != nil {
		t.Fatalf("RunOnce() = %v, %v", found, err)
	}
	b, _ = s.Get(context.Background(), 1)
	if b.Status != StatusSucceeded || !strings.Contains(b.Log, "Step 1/1 : FROM x ?") || !strings.Contains(b.Log, "is ready") {
		t.Fatalf("build = %+v", b)
	}
	if len(builder.tried) != 1 || len(builder.removed) != 0 {
		t.Fatalf("tried %v, removed %v", builder.tried, builder.removed)
	}
	if archives(t, s) != 0 {
		t.Fatal("the archive was kept after a successful build")
	}
	if len(repo.audits) != 1 || repo.audits[0].Action != "image.build" || repo.audits[0].Actor.UserID != 9 {
		t.Fatalf("audits = %+v", repo.audits)
	}
}

func TestRefusedUploadsLeaveNothing(t *testing.T) {
	good := makeZip(t, entry{name: "Dockerfile"})
	for name, tt := range map[string]struct {
		image string
		body  []byte
		want  error
	}{
		"upper case":  {"Web", good, ErrInvalidInput},
		"with a tag":  {"web:v1", good, ErrInvalidInput},
		"with a path": {"other/web", good, ErrInvalidInput},
		"empty name":  {"", good, ErrInvalidInput},
		"long name":   {strings.Repeat("a", 61), good, ErrInvalidInput},
		"not a zip":   {"web", []byte("x"), ErrInvalidInput},
		"too large":   {"web", make([]byte, 4097), ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			s, repo := newTestService(t, &fakeBuilder{})
			if _, err := s.Create(context.Background(), admin, tt.image, bytes.NewReader(tt.body)); !errors.Is(err, tt.want) {
				t.Fatalf("Create() error = %v; want %v", err, tt.want)
			}
			if archives(t, s) != 0 || len(repo.builds) != 0 {
				t.Fatal("a refused upload left something behind")
			}
		})
	}

	s, _ := newTestService(t, nil)
	if _, err := upload(t, s, "web"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Create() without docker = %v; want ErrUnavailable", err)
	}
}

func TestFailedBuildCanBeRetried(t *testing.T) {
	for name, builder := range map[string]*fakeBuilder{
		// Docker may stop reading the archive early; that must not hang.
		"build fails":     {build: func(context.Context, io.Reader, io.Writer) error { return errors.New("no such package") }},
		"lab stops early": {tryErr: errors.New("no such package")},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := newTestService(t, builder)
			if _, err := upload(t, s, "web"); err != nil {
				t.Fatal(err)
			}
			if _, err := s.RunOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			b, _ := s.Get(context.Background(), 1)
			if b.Status != StatusFailed || b.Error != "no such package" {
				t.Fatalf("build = %+v; want failed with the reason", b)
			}
			if len(builder.removed) != 1 || archives(t, s) != 1 {
				t.Fatalf("removed %v, %d archive(s); want the image gone and the archive kept", builder.removed, archives(t, s))
			}

			builder.build, builder.tryErr = nil, nil
			if _, err := s.Retry(context.Background(), admin, 1); err != nil {
				t.Fatal(err)
			}
			if _, err := s.RunOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			if b, _ := s.Get(context.Background(), 1); b.Status != StatusSucceeded {
				t.Fatalf("build after retry = %+v", b)
			}
			if _, err := s.Retry(context.Background(), admin, 1); !errors.Is(err, ErrNotFailed) {
				t.Fatalf("Retry() of a finished build = %v; want ErrNotFailed", err)
			}
		})
	}
}

func TestBuildsWaitWhileATestIsInProgress(t *testing.T) {
	builder := &fakeBuilder{}
	s, repo := newTestService(t, builder)
	if _, err := upload(t, s, "web"); err != nil {
		t.Fatal(err)
	}
	repo.busy = true
	if found, err := s.RunOnce(context.Background()); found || err != nil || len(builder.built) != 0 {
		t.Fatalf("RunOnce() during a test = %v, %v, built %v", found, err, builder.built)
	}
	repo.busy = false
	if found, _ := s.RunOnce(context.Background()); !found {
		t.Fatal("the build did not start after the test")
	}
}

func TestSlowAndInterruptedBuildsAreStopped(t *testing.T) {
	started := make(chan struct{}, 1)
	builder := &fakeBuilder{build: func(ctx context.Context, _ io.Reader, log io.Writer) error {
		_, _ = io.WriteString(log, "working")
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}}
	s, repo := newTestService(t, builder)
	if _, err := upload(t, s, "web"); err != nil {
		t.Fatal(err)
	}

	s.cfg.BuildTimeout = 10 * time.Millisecond
	_, _ = s.RunOnce(context.Background())
	if b := repo.find(1); b.Status != StatusFailed || !strings.Contains(b.Error, "took longer") {
		t.Fatalf("slow build = %+v", b)
	}
	<-started

	// Stopping the server records the build and keeps its archive.
	s.cfg.BuildTimeout = time.Minute
	repo.find(1).Status = StatusQueued
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	<-started
	if b, _ := s.Get(context.Background(), 1); b.Log != "working" {
		t.Errorf("log while running = %q; want it live", b.Log)
	}
	if err := s.Delete(context.Background(), admin, 1); !errors.Is(err, ErrRunning) {
		t.Errorf("Delete() while running = %v; want ErrRunning", err)
	}
	cancel()
	<-done
	if b := repo.find(1); b.Status != StatusFailed || b.Error != interruptedText || archives(t, s) != 1 {
		t.Fatalf("interrupted build = %+v", b)
	}

	// A crash leaves it running; the next start fails it.
	repo.find(1).Status = StatusRunning
	s.failInterrupted(context.Background())
	if b := repo.find(1); b.Status != StatusFailed || b.Error != interruptedText {
		t.Fatalf("build after a crash = %+v", b)
	}
}

func TestDeleteKeepsImagesInUse(t *testing.T) {
	builder := &fakeBuilder{}
	s, repo := newTestService(t, builder)
	if _, err := upload(t, s, "web"); err != nil {
		t.Fatal(err)
	}
	_, _ = s.RunOnce(context.Background())
	b := repo.find(1)

	b.InUse = true
	if err := s.Delete(context.Background(), admin, 1); !errors.Is(err, ErrInUse) || len(builder.removed) != 0 {
		t.Fatalf("Delete() of a used image = %v, removed %v", err, builder.removed)
	}
	b.InUse, builder.removeEr = false, errors.New("container is using it")
	if err := s.Delete(context.Background(), admin, 1); err == nil || repo.find(1) == nil {
		t.Fatalf("Delete() = %v; want the build kept when its image cannot be removed", err)
	}
	builder.removeEr = nil
	if err := s.Delete(context.Background(), admin, 1); err != nil || repo.find(1) != nil {
		t.Fatalf("Delete() = %v; want the build gone", err)
	}
}

func TestLogKeepsItsEnd(t *testing.T) {
	log := &logBuffer{}
	for range 3 {
		_, _ = log.Write(bytes.Repeat([]byte("x"), maxLogBytes/2))
	}
	_, _ = log.Write([]byte("the error"))
	if got := log.String(); len(got) > maxLogBytes+100 || !strings.HasSuffix(got, "the error") || !strings.HasPrefix(got, "(the start") {
		t.Fatalf("log of %d bytes starts %.20q", len(got), got)
	}
}
