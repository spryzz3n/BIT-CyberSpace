package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/assessments"
	"github.com/G6kco/CyberSpace/internal/labs"
	"github.com/G6kco/CyberSpace/internal/levels"
	"github.com/G6kco/CyberSpace/internal/users"
)

// errInternal stands for a storage failure whose text must stay in the log.
var errInternal = errors.New("Error 1045: Access denied for user 'cyberspace'@'10.0.0.5'")

type failingAssessmentRepo struct {
	stubAssessmentRepo
	err error
}

func (r *failingAssessmentRepo) SubmitAnswer(context.Context, uint64, uint64, uint64, [32]byte, time.Time) (assessments.SubmitResult, error) {
	return assessments.SubmitResult{}, r.err
}

type failingLevelRepo struct {
	stubLevelRepo
	err error
}

func (r *failingLevelRepo) Publish(context.Context, uint64, time.Time) error { return r.err }

type failingUserRepo struct {
	users.Repository
	err error
}

func (r *failingUserRepo) CreateAdmin(context.Context, users.AdminInput) (users.Admin, error) {
	return users.Admin{}, r.err
}

func assertError(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body struct{ Code, Message string }
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", response.Body, err)
	}
	if response.Code != status || body.Code != code || body.Message == "" {
		t.Fatalf("response = %d %s; want %d %s with a message", response.Code, response.Body, status, code)
	}
	for _, detail := range []string{"1045", "cyberspace'", "10.0.0.5"} {
		if strings.Contains(response.Body.String(), detail) {
			t.Fatalf("response reveals an internal error: %s", response.Body)
		}
	}
}

func TestAssessmentErrorResponses(t *testing.T) {
	s := newAssessmentServer(t)
	repo := &failingAssessmentRepo{}
	service, err := assessments.NewService(repo, noLabs{}, zap.NewNop(), assessments.Config{
		AnswerKey: bytes.Repeat([]byte("k"), 32), SubmissionsPerMinute: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.application.Assessments = service
	s.router = NewRouter(s.application)
	student := signInAs(t, s, "pupil@bitsathy.ac.in", "student")

	for _, tt := range []struct {
		err    error
		status int
		code   string
	}{
		{assessments.ErrNotFound, http.StatusNotFound, "not_found"},
		{assessments.ErrInvalidInput, http.StatusBadRequest, "invalid_input"},
		{assessments.ErrTooManySubmissions, http.StatusTooManyRequests, "too_many_submissions"},
		{assessments.ErrAttemptClosed, http.StatusConflict, "attempt_closed"},
		{assessments.ErrAlreadySolved, http.StatusConflict, "already_solved"},
		{assessments.ErrNotEligible, http.StatusConflict, "not_eligible"},
		{assessments.ErrNoAttendance, http.StatusConflict, "no_attendance"},
		{assessments.ErrNotInLobby, http.StatusConflict, "not_in_lobby"},
		{assessments.ErrNoLab, http.StatusConflict, "no_lab"},
		{assessments.ErrLabActive, http.StatusConflict, "lab_active"},
		{labs.ErrNoFreeAddress, http.StatusServiceUnavailable, "no_lab_capacity"},
		{fmt.Errorf("submit: %w", assessments.ErrAttemptClosed), http.StatusConflict, "attempt_closed"},
		{errInternal, http.StatusInternalServerError, "internal_error"},
	} {
		t.Run(tt.err.Error(), func(t *testing.T) {
			repo.err = tt.err
			response := s.request(http.MethodPost, "/api/v1/student/attempts/7/answers", student, testFrontendURL,
				`{"questionId":1,"answer":"x"}`)
			assertError(t, response, tt.status, tt.code)
		})
	}
}

func TestLevelErrorResponses(t *testing.T) {
	s, _, dir := newLevelServer(t, 0)
	repo := &failingLevelRepo{}
	service, err := levels.NewService(repo, noAudit{}, zap.NewNop(), levels.Config{
		AnswerKey: bytes.Repeat([]byte("k"), 32), FilesDir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.application.Levels = service
	s.router = NewRouter(s.application)
	admin := signInAs(t, s, "staff@bitsathy.ac.in", "admin")

	for _, tt := range []struct {
		err    error
		status int
		code   string
	}{
		{levels.ErrNotFound, http.StatusNotFound, "not_found"},
		{levels.ErrPublished, http.StatusConflict, "level_published"},
		{levels.ErrReadOnly, http.StatusConflict, "level_read_only"},
		{levels.ErrInUse, http.StatusConflict, "level_in_use"},
		{fmt.Errorf("%w: add 2 more questions", levels.ErrNotReady), http.StatusConflict, "level_not_ready"},
		{levels.ErrImagesUnavailable, http.StatusServiceUnavailable, "images_unavailable"},
		{errInternal, http.StatusInternalServerError, "internal_error"},
	} {
		t.Run(tt.err.Error(), func(t *testing.T) {
			repo.err = tt.err
			response := s.request(http.MethodPost, "/api/v1/admin/levels/2/publish", admin, testFrontendURL, "")
			assertError(t, response, tt.status, tt.code)
			if errors.Is(tt.err, levels.ErrNotReady) && !strings.Contains(response.Body.String(), "add 2 more questions") {
				t.Fatalf("body = %s; want what is missing", response.Body)
			}
		})
	}
}

func TestAccountErrorResponses(t *testing.T) {
	s := newAuthServer(t, "development")
	repo := &failingUserRepo{}
	service, err := users.NewService(repo, noAudit{}, zap.NewNop(), users.Config{AllowedDomain: testAllowedDomain})
	if err != nil {
		t.Fatal(err)
	}
	s.application.Users = service
	s.router = NewRouter(s.application)
	admin := signInAs(t, s, "staff@bitsathy.ac.in", "admin")

	for _, tt := range []struct {
		err    error
		email  string
		status int
		code   string
	}{
		{nil, "new@elsewhere.example", http.StatusBadRequest, "invalid_input"},
		{users.ErrConflict, "new@" + testAllowedDomain, http.StatusConflict, "conflict"},
		{errInternal, "new@" + testAllowedDomain, http.StatusInternalServerError, "internal_error"},
	} {
		t.Run(tt.code, func(t *testing.T) {
			repo.err = tt.err
			response := s.request(http.MethodPost, "/api/v1/admin/admins", admin, testFrontendURL,
				`{"name":"New Admin","email":"`+tt.email+`"}`)
			assertError(t, response, tt.status, tt.code)
		})
	}
}
