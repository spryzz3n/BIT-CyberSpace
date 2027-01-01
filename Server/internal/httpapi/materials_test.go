package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/materials"
)

type stubMaterialRepo struct {
	materials.Repository
	publishedOnly bool
	marked        map[uint64]bool
}

func (r *stubMaterialRepo) Levels(_ context.Context, _ uint64, publishedOnly bool) ([]materials.Level, error) {
	r.publishedOnly = publishedOnly
	return []materials.Level{}, nil
}
func (r *stubMaterialRepo) CreateLevel(context.Context, materials.LevelInput) (uint64, error) {
	return 1, nil
}
func (r *stubMaterialRepo) CreateMaterial(context.Context, uint64, materials.MaterialInput) (uint64, error) {
	return 1, nil
}
func (r *stubMaterialRepo) DeleteLevel(context.Context, uint64) error { return materials.ErrNotFound }
func (r *stubMaterialRepo) SetCompleted(_ context.Context, _, id uint64, done bool) error {
	r.marked[id] = done
	return nil
}

func TestMaterialRoutes(t *testing.T) {
	s := newAuthServer(t, "development")
	repo := &stubMaterialRepo{marked: map[uint64]bool{}}
	s.application.Materials = materials.NewService(repo, noAudit{}, zap.NewNop())
	s.router = NewRouter(s.application)
	student := signInAs(t, s, "pupil@bitsathy.ac.in", "student")
	admin := signInAs(t, s, "staff@bitsathy.ac.in", "admin")

	material := func(link string) string {
		return `{"section":"official","kind":"video","title":"T","url":"` + link + `"}`
	}
	const add = "/api/v1/admin/learning/levels/1/materials"
	for _, test := range []struct {
		name, method, target string
		session              *http.Cookie
		origin, body         string
		want                 int
	}{
		{"signed out", http.MethodGet, "/api/v1/learning", nil, "", "", http.StatusUnauthorized},
		{"student reads", http.MethodGet, "/api/v1/learning", student, "", "", http.StatusOK},
		{"student reads all", http.MethodGet, "/api/v1/admin/learning", student, "", "", http.StatusForbidden},
		{"student adds", http.MethodPost, add, student, testFrontendURL, material("https://a.b"), http.StatusForbidden},
		{"mark", http.MethodPut, "/api/v1/learning/materials/7", student, testFrontendURL, `{"completed":true}`, http.StatusNoContent},
		{"mark without value", http.MethodPut, "/api/v1/learning/materials/7", student, testFrontendURL, `{}`, http.StatusBadRequest},
		{"mark without origin", http.MethodPut, "/api/v1/learning/materials/8", student, "", `{"completed":true}`, http.StatusForbidden},
		{"admin reads", http.MethodGet, "/api/v1/admin/learning", admin, "", "", http.StatusOK},
		{"add level", http.MethodPost, "/api/v1/admin/learning/levels", admin, testFrontendURL, `{"number":3,"title":"Three"}`, http.StatusCreated},
		{"level without number", http.MethodPost, "/api/v1/admin/learning/levels", admin, testFrontendURL, `{"title":"Three"}`, http.StatusBadRequest},
		{"add", http.MethodPost, add, admin, testFrontendURL, material("https://a.b/c"), http.StatusCreated},
		{"script link", http.MethodPost, add, admin, testFrontendURL, material("javascript:alert(1)"), http.StatusBadRequest},
		{"no host", http.MethodPost, add, admin, testFrontendURL, material("https://"), http.StatusBadRequest},
		{"delete missing", http.MethodDelete, "/api/v1/admin/learning/levels/9", admin, testFrontendURL, "", http.StatusNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := s.request(test.method, test.target, test.session, test.origin, test.body); got.Code != test.want {
				t.Fatalf("status = %d, want %d: %s", got.Code, test.want, strings.TrimSpace(got.Body.String()))
			}
			if test.name == "student reads" && !repo.publishedOnly {
				t.Fatal("a student was shown drafts")
			}
		})
	}
	if len(repo.marked) != 1 || !repo.marked[7] {
		t.Fatalf("marked = %v", repo.marked)
	}
}
