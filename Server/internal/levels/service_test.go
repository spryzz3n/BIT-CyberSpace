package levels

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/assessments"
	"github.com/G6kco/CyberSpace/internal/evaluation"
)

var (
	ctx     = context.Background()
	admin   = assessments.Actor{UserID: 99}
	testKey = bytes.Repeat([]byte("k"), 32)
)

// fakeRepo records what the service stores and audits. A method it does not
// define panics through the nil embedded interface.
type fakeRepo struct {
	Repository
	err       error
	levels    []LevelInput
	questions []QuestionInput
	files     []NewFile
	removed   []string // stored names returned by deletions
	audits    []assessments.AuditEntry
	level     Level
	published bool
}

func (r *fakeRepo) Get(context.Context, uint64) (Level, error) { return r.level, r.err }

func (r *fakeRepo) Publish(context.Context, uint64, time.Time) error {
	r.published = r.err == nil
	return r.err
}

// fakeImages is a lab host holding the named images.
type fakeImages struct {
	names []string
	err   error
	asked []string
}

func (i *fakeImages) Images(context.Context) ([]string, error) { return i.names, i.err }

func (i *fakeImages) HasImage(_ context.Context, name string) (bool, error) {
	i.asked = append(i.asked, name)
	return slices.Contains(i.names, name), i.err
}

func (r *fakeRepo) Create(_ context.Context, _ uint64, in LevelInput) (uint64, error) {
	r.levels = append(r.levels, in)
	return 2, r.err
}

func (r *fakeRepo) CreateQuestion(_ context.Context, _, _ uint64, in QuestionInput) (uint64, error) {
	r.questions = append(r.questions, in)
	return 5, r.err
}

func (r *fakeRepo) UpdateQuestion(_ context.Context, _, _, _ uint64, in QuestionInput) error {
	r.questions = append(r.questions, in)
	return r.err
}

func (r *fakeRepo) AddFile(_ context.Context, _, _ uint64, f NewFile) (uint64, error) {
	if r.err != nil {
		return 0, r.err
	}
	r.files = append(r.files, f)
	return 9, nil
}

func (r *fakeRepo) Delete(context.Context, uint64, uint64, time.Time) ([]string, error) {
	return r.removed, r.err
}

func (r *fakeRepo) File(context.Context, uint64, uint64, uint64) (File, error) {
	return File{Name: "notes.txt", StoredName: r.removed[0]}, r.err
}

func (r *fakeRepo) Audit(_ context.Context, entry assessments.AuditEntry) error {
	r.audits = append(r.audits, entry)
	return nil
}

func newTestService(t *testing.T, maxFileBytes int64) (*Service, *fakeRepo) {
	t.Helper()
	repo := &fakeRepo{}
	service, err := NewService(repo, repo, zap.NewNop(), Config{
		AnswerKey: testKey, FilesDir: t.TempDir(), MaxFileBytes: maxFileBytes,
	})
	if err != nil {
		t.Fatal(err)
	}
	return service, repo
}

func filesOnDisk(t *testing.T, s *Service) int {
	t.Helper()
	entries, err := os.ReadDir(s.cfg.FilesDir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestCreateChecksLevelSettings(t *testing.T) {
	valid := LevelInput{Name: " Level 2 ", DurationMinutes: 60, QuestionsPerAttempt: 3, PassPercent: 66.666}
	tests := []struct {
		name   string
		change func(*LevelInput)
		ok     bool
	}{
		{"valid", func(*LevelInput) {}, true},
		{"longest name", func(in *LevelInput) { in.Name = strings.Repeat("é", 120) }, true},
		{"name too long", func(in *LevelInput) { in.Name = strings.Repeat("é", 121) }, false},
		{"blank name", func(in *LevelInput) { in.Name = "  " }, false},
		{"longest duration", func(in *LevelInput) { in.DurationMinutes = 600 }, true},
		{"duration too long", func(in *LevelInput) { in.DurationMinutes = 601 }, false},
		{"no duration", func(in *LevelInput) { in.DurationMinutes = 0 }, false},
		{"most questions", func(in *LevelInput) { in.QuestionsPerAttempt = 50 }, true},
		{"too many questions", func(in *LevelInput) { in.QuestionsPerAttempt = 51 }, false},
		{"no questions", func(in *LevelInput) { in.QuestionsPerAttempt = 0 }, false},
		{"full pass mark", func(in *LevelInput) { in.PassPercent = 100 }, true},
		{"pass mark above 100", func(in *LevelInput) { in.PassPercent = 100.01 }, false},
		{"pass mark that rounds to zero", func(in *LevelInput) { in.PassPercent = 0.001 }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, repo := newTestService(t, 0)
			in := valid
			tt.change(&in)
			_, err := service.Create(ctx, admin, in)
			if tt.ok && err != nil || !tt.ok && !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Create() error = %v; want accepted = %v", err, tt.ok)
			}
			if stored := len(repo.levels) == 1; stored != tt.ok {
				t.Fatalf("stored = %v; want %v", stored, tt.ok)
			}
			if len(repo.audits) != 1 {
				t.Fatalf("audits = %+v; want the outcome recorded", repo.audits)
			}
		})
	}

	service, repo := newTestService(t, 0)
	if _, err := service.Create(ctx, admin, valid); err != nil {
		t.Fatal(err)
	}
	if got := repo.levels[0]; got.Name != "Level 2" || got.Title != "Level 2" || got.PassPercent != 66.67 {
		t.Fatalf("stored = %+v; want it trimmed, titled by name and rounded", got)
	}
}

func TestQuestionImagesAndMarks(t *testing.T) {
	answer := func(marks float64) []AnswerInput {
		return []AnswerInput{{Prompt: "Flag?", Answer: "x", Marks: marks}}
	}
	tests := []struct {
		name    string
		image   string
		answers []AnswerInput
		ok      bool
	}{
		{"no lab", "", answer(1), true},
		{"plain image", "scenario2", answer(1), true},
		{"registry with port and tag", "registry:5000/team/web-login:v1", answer(1), true},
		{"upper-case tag", "web:V1", answer(1), true},
		{"upper-case repository", "Web:v1", answer(1), false},
		{"space", "web app", answer(1), false},
		{"second YAML line", "web\nprivileged: true", answer(1), false},
		{"YAML comment", "web #x", answer(1), false},
		{"option instead of a name", "--privileged", answer(1), false},
		{"image name too long", strings.Repeat("a", 161), answer(1), false},
		{"highest marks", "", answer(1000), true},
		{"marks too high", "", answer(1000.01), false},
		{"no marks", "", answer(0), false},
		{"marks that round to zero", "", answer(0.004), false},
		{"negative marks", "", answer(-1), false},
		{"no answers", "", nil, false},
		{"too many answers", "", repeatAnswer(answer(1)[0], 21), false},
		{"answer too long", "", []AnswerInput{{Prompt: "Flag?", Answer: strings.Repeat("x", 257), Marks: 1}}, false},
		{"new slot without an answer", "", []AnswerInput{{Prompt: "Flag?", Marks: 1}}, false},
		{"slot listed twice", "", []AnswerInput{{ID: 1, Prompt: "a", Marks: 1}, {ID: 1, Prompt: "b", Marks: 1}}, false},
		{"slot without a prompt", "", []AnswerInput{{Answer: "x", Marks: 1}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, repo := newTestService(t, 0)
			_, err := service.CreateQuestion(ctx, admin, 2, QuestionInput{Prompt: "Find it", Image: tt.image, Answers: tt.answers})
			if tt.ok && err != nil || !tt.ok && !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("CreateQuestion() error = %v; want accepted = %v", err, tt.ok)
			}
			if stored := len(repo.questions) == 1; stored != tt.ok {
				t.Fatalf("stored = %v; want %v", stored, tt.ok)
			}
		})
	}
}

func repeatAnswer(a AnswerInput, n int) []AnswerInput {
	out := make([]AnswerInput, n)
	for i := range out {
		out[i] = a
	}
	return out
}

func TestExpectedAnswersAreKeptOnlyAsDigests(t *testing.T) {
	const secret = "FLAG{do-not-leak}"
	service, repo := newTestService(t, 0)
	in := QuestionInput{Prompt: "Find it", Answers: []AnswerInput{
		{Prompt: "Flag?", Answer: " " + secret + " ", Marks: 5},
		{ID: 3, Prompt: "Kept", Marks: 5}, // no answer: keep the stored one
	}}
	if err := service.UpdateQuestion(ctx, admin, 2, 5, in); err != nil {
		t.Fatal(err)
	}
	stored := repo.questions[0].Answers
	digest := evaluation.Digest(testKey, secret)
	if stored[0].Answer != "" || !bytes.Equal(stored[0].Digest, digest[:]) {
		t.Fatalf("stored answer = %+v; want only its digest", stored[0])
	}
	if stored[1].Digest != nil {
		t.Fatalf("untouched answer got digest %x; want nil to keep the stored one", stored[1].Digest)
	}

	// Refused and failed changes are audited too, and must not leak either.
	in.Answers[0] = AnswerInput{Prompt: "Flag?", Answer: secret, Marks: -1}
	if _, err := service.CreateQuestion(ctx, admin, 2, in); err == nil {
		t.Fatal("negative marks accepted")
	}
	in.Answers[0].Marks = 1
	in.Answers[0].Answer = secret
	repo.err = errors.New("storage down")
	if _, err := service.CreateQuestion(ctx, admin, 2, in); err == nil {
		t.Fatal("storage error swallowed")
	}

	log, err := json.Marshal(repo.audits)
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.audits) != 3 {
		t.Fatalf("audits = %s; want all three changes", log)
	}
	for _, leak := range []string{secret, "do-not-leak", hex.EncodeToString(digest[:])} {
		if strings.Contains(string(log), leak) {
			t.Fatalf("audit log contains %q: %s", leak, log)
		}
	}
}

func TestUploadedFileNames(t *testing.T) {
	long := strings.Repeat("é", 300)
	for in, want := range map[string]string{
		"capture.pcap":                       "capture.pcap",
		"../../etc/passwd":                   "passwd",
		`C:\Users\staff\notes.txt`:           "notes.txt",
		"a\r\nSet-Cookie: x\".txt":           "aSet-Cookie: x.txt",
		"  spaced name.txt ":                 "spaced name.txt",
		"..":                                 "",
		"/":                                  "",
		"":                                   "",
		"folder/":                            "folder",
		long + ".pcap":                       strings.Repeat("é", 250) + ".pcap",
		long + ".averyveryverylongextension": strings.Repeat("é", 255),
	} {
		got := cleanFileName(in)
		if got != want {
			t.Errorf("cleanFileName(%.40q) = %.40q; want %.40q", in, got, want)
		}
		if utf8.RuneCountInString(got) > maxFileNameLength {
			t.Errorf("cleanFileName(%.40q) is longer than the column", in)
		}
	}
}

func TestUploadStoresFileUnderRandomName(t *testing.T) {
	service, repo := newTestService(t, 10)
	file, err := service.UploadFile(ctx, admin, 2, 5, "../evil.sh", strings.NewReader("0123456789")) // exactly the limit
	if err != nil {
		t.Fatal(err)
	}
	if file.Name != "evil.sh" || file.Size != 10 || len(file.StoredName) != 32 || strings.Contains(file.StoredName, "evil") {
		t.Fatalf("file = %+v", file)
	}
	content, err := os.ReadFile(filepath.Join(service.cfg.FilesDir, file.StoredName))
	if err != nil || string(content) != "0123456789" {
		t.Fatalf("content = %q, %v", content, err)
	}
	if len(repo.files) != 1 || repo.files[0].QuestionID != 5 {
		t.Fatalf("recorded = %+v", repo.files)
	}
}

func TestRefusedUploadsLeaveNothingOnDisk(t *testing.T) {
	broken := errors.New("connection reset")
	for _, tt := range []struct {
		name, file string
		body       io.Reader
		repoErr    error
		want       error
	}{
		{"empty", "a.txt", strings.NewReader(""), nil, ErrInvalidInput},
		{"one byte too large", "a.txt", strings.NewReader("01234567890"), nil, ErrTooLarge},
		{"no name", "..", strings.NewReader("x"), nil, ErrInvalidInput},
		{"connection lost", "a.txt", io.MultiReader(strings.NewReader("x"), iotest.ErrReader(broken)), nil, broken},
		{"level already published", "a.txt", strings.NewReader("x"), ErrPublished, ErrPublished},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service, repo := newTestService(t, 10)
			repo.err = tt.repoErr
			if _, err := service.UploadFile(ctx, admin, 2, 5, tt.file, tt.body); !errors.Is(err, tt.want) {
				t.Fatalf("UploadFile() error = %v; want %v", err, tt.want)
			}
			if n := filesOnDisk(t, service); n != 0 {
				t.Fatalf("%d file(s) left on disk", n)
			}
			if len(repo.audits) != 1 || repo.audits[0].Outcome != "failure" {
				t.Fatalf("audits = %+v", repo.audits)
			}
		})
	}
}

func TestDeletingALevelRemovesItsFilesOnlyOnSuccess(t *testing.T) {
	service, repo := newTestService(t, 0)
	file, err := service.UploadFile(ctx, admin, 2, 5, "notes.txt", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	repo.removed = []string{file.StoredName}
	if _, name, err := service.FilePath(ctx, 2, 5, 9); err != nil || name != "notes.txt" {
		t.Fatalf("FilePath() = %q, %v", name, err)
	}

	repo.err = ErrInUse
	if err := service.Delete(ctx, admin, 2); !errors.Is(err, ErrInUse) || filesOnDisk(t, service) != 1 {
		t.Fatalf("refused delete: error = %v, files = %d; want the file kept", err, filesOnDisk(t, service))
	}
	repo.err = nil
	if err := service.Delete(ctx, admin, 2); err != nil || filesOnDisk(t, service) != 0 {
		t.Fatalf("delete: error = %v, files = %d", err, filesOnDisk(t, service))
	}
	if _, _, err := service.FilePath(ctx, 2, 5, 9); !errors.Is(err, ErrNotFound) {
		t.Fatalf("FilePath(missing) error = %v; want ErrNotFound", err)
	}
}

func TestQuestionIsSavedOnlyWhenItsImageIsOnTheServer(t *testing.T) {
	down := errors.New("dial unix /var/run/docker.sock: connection refused")
	for _, tt := range []struct {
		name   string
		images Images
		image  string
		want   error
	}{
		{"on the server", &fakeImages{names: []string{"web:v1"}}, "web:v1", nil},
		{"not on the server", &fakeImages{names: []string{"web:v1"}}, "web:v2", ErrInvalidInput},
		{"no lab", &fakeImages{err: down}, "", nil},
		{"docker down", &fakeImages{err: down}, "web:v1", ErrImagesUnavailable},
		{"running without docker", nil, "web:v1", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service, repo := newTestService(t, 0)
			service.cfg.Images = tt.images
			in := QuestionInput{Prompt: "p", Image: tt.image, Answers: []AnswerInput{{Prompt: "a", Answer: "b", Marks: 1}}}

			_, createErr := service.CreateQuestion(ctx, admin, 2, in)
			in.Answers[0].Answer = "b"
			updateErr := service.UpdateQuestion(ctx, admin, 2, 5, in)
			for action, err := range map[string]error{"create": createErr, "update": updateErr} {
				if !errors.Is(err, tt.want) {
					t.Errorf("%s error = %v; want %v", action, err, tt.want)
				}
			}
			want := 0
			if tt.want == nil {
				want = 2
			}
			if len(repo.questions) != want {
				t.Errorf("saved %d time(s); want %d", len(repo.questions), want)
			}
			if tt.want != nil && strings.Contains(Message(createErr), "docker.sock") {
				t.Errorf("Message() = %q; want no internal detail", Message(createErr))
			}
		})
	}
}

func TestPublishChecksImagesAgain(t *testing.T) {
	draft := Level{Built: true, Status: StatusDraft, Questions: []Question{
		{Image: "web:v1"}, {Image: ""}, {Image: "gone:v1"}, {Image: "gone:v1"}, {Image: "lost:v2"},
	}}

	service, repo := newTestService(t, 0)
	images := &fakeImages{names: []string{"web:v1"}}
	service.cfg.Images = images
	repo.level = draft
	err := service.Publish(ctx, admin, 2)
	if !errors.Is(err, ErrNotReady) || repo.published {
		t.Fatalf("Publish() = %v, published = %v; want ErrNotReady", err, repo.published)
	}
	if got := Message(err); got != "these lab images are not on the server: gone:v1, lost:v2" {
		t.Fatalf("Message() = %q; want each missing image once", got)
	}
	if len(images.asked) != 3 {
		t.Fatalf("asked Docker about %v; want each image once", images.asked)
	}

	images.err = errors.New("daemon stopped")
	if err := service.Publish(ctx, admin, 2); !errors.Is(err, ErrImagesUnavailable) || repo.published {
		t.Fatalf("Publish() with docker down = %v, published = %v", err, repo.published)
	}

	images.names, images.err = []string{"web:v1", "gone:v1", "lost:v2"}, nil
	if err := service.Publish(ctx, admin, 2); err != nil || !repo.published {
		t.Fatalf("Publish() = %v, published = %v; want published", err, repo.published)
	}
}

func TestImagesReportsWhetherDockerIsConnected(t *testing.T) {
	service, _ := newTestService(t, 0)
	if list, err := service.Images(ctx); err != nil || list.Available || list.Images == nil {
		t.Fatalf("Images() without docker = %+v, %v; want unavailable with an empty list", list, err)
	}
	service.cfg.Images = &fakeImages{names: []string{"web:v1"}}
	if list, err := service.Images(ctx); err != nil || !list.Available || !slices.Equal(list.Images, []string{"web:v1"}) {
		t.Fatalf("Images() = %+v, %v", list, err)
	}
	service.cfg.Images = &fakeImages{err: errors.New("daemon stopped")}
	if _, err := service.Images(ctx); !errors.Is(err, ErrImagesUnavailable) {
		t.Fatalf("Images() with docker down = %v; want ErrImagesUnavailable", err)
	}
}
