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
