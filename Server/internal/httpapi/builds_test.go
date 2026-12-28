package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"

	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/builds"
)

type stubBuildRepo struct {
	builds.Repository
	err error
}

func (r *stubBuildRepo) List(context.Context, int) ([]builds.Build, error) {
	return []builds.Build{}, r.err
}
func (r *stubBuildRepo) TestInProgress(context.Context) (bool, error) { return false, nil }
func (r *stubBuildRepo) Create(context.Context, uint64, string, string) (uint64, error) {
	return 4, r.err
}
func (r *stubBuildRepo) Get(context.Context, uint64) (builds.Build, error) {
	return builds.Build{ID: 4, Image: "cyberspace/web:4", Status: builds.StatusQueued}, nil
}
func (r *stubBuildRepo) Retry(context.Context, uint64) error  { return r.err }
func (r *stubBuildRepo) Delete(context.Context, uint64) error { return r.err }

type stubBuilder struct{}

func (stubBuilder) Build(context.Context, builds.Spec, io.Reader, io.Writer) error { return nil }
func (stubBuilder) TryImage(context.Context, string, io.Writer) error              { return nil }
func (stubBuilder) RemoveImage(context.Context, string) error                      { return nil }

func newBuildServer(t *testing.T) (*authServer, *stubBuildRepo) {
	t.Helper()
	server := newAuthServer(t, "development")
	repo := &stubBuildRepo{}
	service, err := builds.NewService(repo, stubBuilder{}, noAudit{}, zap.NewNop(),
		builds.Config{Dir: t.TempDir(), MaxArchiveBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	server.application.Builds = service
	server.router = NewRouter(server.application)
	return server, repo
}

func TestBuildRoutesAreForAdministrators(t *testing.T) {
	s, _ := newBuildServer(t)
	student := signInAs(t, s, "pupil@bitsathy.ac.in", "student")
	admin := signInAs(t, s, "staff@bitsathy.ac.in", "admin")
	const base = "/api/v1/admin/lab-builds"
	for _, tt := range []struct {
		method, target string
		session        *http.Cookie
		origin         string
		want           int
	}{
		{http.MethodGet, base, nil, "", http.StatusUnauthorized},
		{http.MethodGet, base, student, "", http.StatusForbidden},
		{http.MethodPost, base + "?name=web", student, testFrontendURL, http.StatusForbidden},
		{http.MethodGet, base + "/4", student, "", http.StatusForbidden},
		{http.MethodDelete, base + "/4", student, testFrontendURL, http.StatusForbidden},
		{http.MethodDelete, base + "/4", admin, "", http.StatusForbidden},
		{http.MethodPost, base + "?name=web", admin, testFrontendURL, http.StatusBadRequest}, // no file
		{http.MethodGet, base, admin, "", http.StatusOK},
		{http.MethodGet, base + "/4", admin, "", http.StatusOK},
		{http.MethodPost, base + "/4/retry", admin, testFrontendURL, http.StatusOK},
		{http.MethodDelete, base + "/4", admin, testFrontendURL, http.StatusNoContent},
	} {
		if got := s.request(tt.method, tt.target, tt.session, tt.origin, ""); got.Code != tt.want {
			t.Errorf("%s %s = %d %s; want %d", tt.method, tt.target, got.Code, got.Body, tt.want)
		}
	}
}

func TestBuildUploads(t *testing.T) {
	s, _ := newBuildServer(t)
	admin := signInAs(t, s, "staff@bitsathy.ac.in", "admin")
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	_, _ = w.Create("Dockerfile")
	_ = w.Close()

	const target = "/api/v1/admin/lab-builds?name="
	if got := s.upload(target+"web", admin, "lab.zip", archive.Bytes()); got.Code != http.StatusCreated {
		t.Fatalf("upload = %d %s; want 201", got.Code, got.Body)
	}
	assertError(t, s.upload(target+"Web", admin, "lab.zip", archive.Bytes()), http.StatusBadRequest, "invalid_input")
	assertError(t, s.upload(target+"web", admin, "lab.zip", []byte("x")), http.StatusBadRequest, "invalid_input")
	assertError(t, s.upload(target+"web", admin, "lab.zip", make([]byte, 1025)), http.StatusRequestEntityTooLarge, "file_too_large")
	assertError(t, s.upload(target+"web", admin, "lab.zip", make([]byte, 3<<20)), http.StatusRequestEntityTooLarge, "file_too_large")
}

func TestBuildErrorResponses(t *testing.T) {
	s, repo := newBuildServer(t)
	admin := signInAs(t, s, "staff@bitsathy.ac.in", "admin")
	for _, tt := range []struct {
		err    error
		status int
		code   string
	}{
		{builds.ErrNotFound, http.StatusNotFound, "not_found"},
		{builds.ErrUnavailable, http.StatusServiceUnavailable, "builds_unavailable"},
		{builds.ErrInUse, http.StatusConflict, "image_in_use"},
		{builds.ErrRunning, http.StatusConflict, "build_running"},
		{builds.ErrNotFailed, http.StatusConflict, "build_not_failed"},
		{errInternal, http.StatusInternalServerError, "internal_error"},
	} {
		repo.err = tt.err
		assertError(t, s.request(http.MethodPost, "/api/v1/admin/lab-builds/4/retry", admin, testFrontendURL, ""), tt.status, tt.code)
	}
}
