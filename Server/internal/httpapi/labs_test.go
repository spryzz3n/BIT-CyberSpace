package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/labs"
)

type stubLabRecords struct{ err error }

func (r *stubLabRecords) LabRecords(context.Context, string, int) ([]labs.Record, error) {
	return []labs.Record{{ID: 4, Status: "running", Student: "Asha"}}, r.err
}

func (r *stubLabRecords) LabStatus(_ context.Context, id uint64) (string, error) {
	if id != 4 {
		return "", labs.ErrNotFound
	}
	return "running", r.err
}

type stubLiveOutput struct{}

func (stubLiveOutput) RecentOutput(_ context.Context, _ string, _ int, w io.Writer) (labs.ContainerState, error) {
	_, err := io.WriteString(w, "listening\n")
	return labs.ContainerState{Running: true}, err
}

func TestLabRoutes(t *testing.T) {
	s := newAuthServer(t, "development")
	repo := &stubLabRecords{}
	s.application.Labs = labs.NewMonitor(repo, stubLiveOutput{}, labs.NewLogStore(t.TempDir(), time.Hour, zap.NewNop()))
	s.router = NewRouter(s.application)
	student := signInAs(t, s, "pupil@bitsathy.ac.in", "student")
	admin := signInAs(t, s, "staff@bitsathy.ac.in", "admin")

	const base = "/api/v1/admin/labs"
	for _, tt := range []struct {
		target  string
		session *http.Cookie
		want    int
		body    string
	}{
		{base, nil, http.StatusUnauthorized, ""},
		{base, student, http.StatusForbidden, ""},
		{base + "/4/output", nil, http.StatusUnauthorized, ""},
		{base + "/4/output", student, http.StatusForbidden, ""},
		{base, admin, http.StatusOK, `"student":"Asha"`},
		{base + "/4/output", admin, http.StatusOK, `"text":"listening\n","truncated":false,"live":true,"exitCode":null`},
		{base + "/5/output", admin, http.StatusNotFound, "not_found"},
	} {
		got := s.request(http.MethodGet, tt.target, tt.session, "", "")
		if got.Code != tt.want || !strings.Contains(got.Body.String(), tt.body) {
			t.Errorf("GET %s = %d %s; want %d %s", tt.target, got.Code, got.Body, tt.want, tt.body)
		}
	}

	repo.err = errors.New("secret detail")
	got := s.request(http.MethodGet, base, admin, "", "")
	if got.Code != http.StatusInternalServerError || strings.Contains(got.Body.String(), "secret detail") {
		t.Errorf("failed list = %d %s", got.Code, got.Body)
	}
}

func (r *stubLabRecords) AttemptRecords(context.Context, string, int) ([]labs.AttemptRecord, error) {
	return []labs.AttemptRecord{{ID: 3, Student: "Asha", LabIDs: []uint64{4}}}, r.err
}

func (r *stubLabRecords) AttemptRecord(_ context.Context, id uint64) (labs.AttemptRecord, error) {
	if id != 3 {
		return labs.AttemptRecord{}, labs.ErrNotFound
	}
	return labs.AttemptRecord{ID: 3, Student: "Asha"}, r.err
}

func (r *stubLabRecords) AttemptLabs(context.Context, uint64) ([]labs.Record, error) {
	return []labs.Record{}, r.err
}

func (r *stubLabRecords) AttemptActivity(context.Context, uint64) ([]labs.Activity, error) {
	return []labs.Activity{}, r.err
}

func TestLogAnalysisRoutes(t *testing.T) {
	s := newAuthServer(t, "development")
	store := labs.NewLogStore(t.TempDir(), time.Hour, zap.NewNop())
	if err := store.Save("cyberspace-lab-4", time.Now(), func(w io.Writer) error {
		_, err := io.WriteString(w, "GET /admin <script>\n")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s.application.Labs = labs.NewMonitor(&stubLabRecords{}, nil, store)
	s.router = NewRouter(s.application)
	student := signInAs(t, s, "pupil@bitsathy.ac.in", "student")
	admin := signInAs(t, s, "staff@bitsathy.ac.in", "admin")

	for _, tt := range []struct {
		target  string
		session *http.Cookie
		want    int
		body    string
	}{
		{"/api/v1/admin/logs", nil, http.StatusUnauthorized, ""},
		{"/api/v1/admin/logs", student, http.StatusForbidden, ""},
		{"/api/v1/admin/logs/3", student, http.StatusForbidden, ""},
		{"/api/v1/admin/labs/4/log", student, http.StatusForbidden, ""},
		{"/api/v1/admin/logs", admin, http.StatusOK, `"savedLogs":1`},
		{"/api/v1/admin/logs/3", admin, http.StatusOK, `"activity":[],"labRecords":[]`},
		{"/api/v1/admin/logs/9", admin, http.StatusNotFound, "not_found"},
		{"/api/v1/admin/labs/5/log", admin, http.StatusNotFound, "not_found"},
		{"/api/v1/admin/labs/4/log", admin, http.StatusOK, "GET /admin <script>\n"},
	} {
		got := s.request(http.MethodGet, tt.target, tt.session, "", "")
		if got.Code != tt.want || !strings.Contains(got.Body.String(), tt.body) {
			t.Errorf("GET %s = %d %s; want %d %s", tt.target, got.Code, got.Body, tt.want, tt.body)
		}
		// Student input in a log must never be shown as a page.
		if strings.HasSuffix(tt.target, "/labs/4/log") && tt.want == http.StatusOK &&
			(got.Header().Get("Content-Disposition") != "attachment" || got.Header().Get("X-Content-Type-Options") != "nosniff" ||
				!strings.HasPrefix(got.Header().Get("Content-Type"), "text/plain")) {
			t.Errorf("download headers = %v", got.Header())
		}
	}
}
