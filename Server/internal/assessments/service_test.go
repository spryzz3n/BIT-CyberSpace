package assessments

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/evaluation"
	"github.com/G6kco/CyberSpace/internal/labs"
)

// These tests cover the service's own rules over a fake repository, so they
// run without MySQL. The SQL side is tested in internal/database.

var (
	testNow   = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	testKey   = bytes.Repeat([]byte("k"), 32)
	testAdmin = Actor{UserID: 99}
)

type fakeAttempt struct {
	view  AttemptView
	owner uint64
}

type finished struct {
	attemptID, actorID uint64
	mode               string
}

// fakeRepo answers from its fields and records changes. A method it does not
// define panics through the nil embedded interface.
type fakeRepo struct {
	Repository
	catalog  []Assessment
	states   map[uint64]StudentState
	students map[string]Student
	attempts map[uint64]fakeAttempt
	records  []StudentRecord
	due      []uint64

	startLabs []QuestionLab
	finishErr map[uint64]error

	attendanceUntil map[uint64]time.Time
	started         []StartRequest
	finished        []finished
	submitted       [][32]byte
	audits          []AuditEntry
}

func (r *fakeRepo) Catalog(context.Context) ([]Assessment, error) { return r.catalog, nil }

func (r *fakeRepo) StudentState(_ context.Context, userID uint64, _ time.Time) (StudentState, error) {
	return r.states[userID], nil
}

func (r *fakeRepo) StudentByPublicID(_ context.Context, id string) (Student, error) {
	student, ok := r.students[id]
	if !ok {
		return Student{}, ErrNotFound
	}
	return student, nil
}

func (r *fakeRepo) StudentRecords(context.Context, string, int) ([]StudentRecord, error) {
	return r.records, nil
}

func (r *fakeRepo) MarkAttendance(_ context.Context, _, userID, _ uint64, _, until time.Time) error {
	r.attendanceUntil[userID] = until
	return nil
}

func (r *fakeRepo) StartAttempt(_ context.Context, req StartRequest) (Started, error) {
	r.started = append(r.started, req)
	return Started{AttemptID: 500 + req.UserID, Labs: r.startLabs}, nil
}

func (r *fakeRepo) Attempt(_ context.Context, id uint64) (AttemptView, uint64, error) {
	attempt, ok := r.attempts[id]
	if !ok {
		return AttemptView{}, 0, ErrNotFound
	}
	return attempt.view, attempt.owner, nil
}

func (r *fakeRepo) SubmitAnswer(_ context.Context, attemptID, userID, _ uint64, digest [32]byte, _ time.Time) (SubmitResult, error) {
	if r.attempts[attemptID].owner != userID {
		return SubmitResult{}, ErrNotFound
	}
	r.submitted = append(r.submitted, digest)
	return SubmitResult{}, nil
}

func (r *fakeRepo) FinishAttempt(_ context.Context, id, actorID uint64, mode, _ string, _ time.Time) (AttemptSummary, error) {
	if err := r.finishErr[id]; err != nil {
		return AttemptSummary{}, err
	}
	r.finished = append(r.finished, finished{id, actorID, mode})
	return AttemptSummary{ID: id}, nil
}

func (r *fakeRepo) DueAttempts(context.Context, time.Time) ([]uint64, error) { return r.due, nil }

func (r *fakeRepo) Audit(_ context.Context, entry AuditEntry) error {
	r.audits = append(r.audits, entry)
	return nil
}

type fakeLabs struct {
	provisionErr map[uint64]error // by question
	stopErr      error
	provisioned  []uint64
	stopped      []uint64
}

func (l *fakeLabs) RequestProvision(_ context.Context, _, questionID, _ uint64) (uint64, error) {
	if err := l.provisionErr[questionID]; err != nil {
		return 0, err
	}
	l.provisioned = append(l.provisioned, questionID)
	return 1, nil
}

func (l *fakeLabs) RequestStop(_ context.Context, attemptID uint64) error {
	l.stopped = append(l.stopped, attemptID)
	return l.stopErr
}

// newTestService has two published levels and students s1 to s3 (IDs 1 to
// 3), all new, at a fixed time.
func newTestService(t *testing.T) (*Service, *fakeRepo, *fakeLabs) {
	t.Helper()
	repo := &fakeRepo{
		catalog: []Assessment{
			{LevelID: 1, LevelName: "Level 1", VersionID: 11, DurationSeconds: 3600, TotalPoints: 100},
			{LevelID: 2, LevelName: "Level 2", VersionID: 22, DurationSeconds: 1800, TotalPoints: 40},
		},
		states: map[uint64]StudentState{},
		students: map[string]Student{
			"s1": {ID: 1, PublicID: "s1"}, "s2": {ID: 2, PublicID: "s2"}, "s3": {ID: 3, PublicID: "s3"},
		},
		attempts:        map[uint64]fakeAttempt{},
		finishErr:       map[uint64]error{},
		attendanceUntil: map[uint64]time.Time{},
	}
	engine := &fakeLabs{provisionErr: map[uint64]error{}}
	service, err := NewService(repo, engine, zap.NewNop(), Config{
		AnswerKey: testKey, PcapDir: t.TempDir(), FilesDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return testNow }
	return service, repo, engine
}

func TestNewServiceRefusesShortAnswerKey(t *testing.T) {
	_, err := NewService(&fakeRepo{}, &fakeLabs{}, zap.NewNop(), Config{AnswerKey: testKey[:31]})
	if !errors.Is(err, evaluation.ErrShortKey) {
		t.Fatalf("NewService() error = %v; want ErrShortKey", err)
	}
}

func TestOverviewStatus(t *testing.T) {
	failed := func(ago time.Duration) StudentState {
		return StudentState{LastFailure: map[uint64]time.Time{1: testNow.Add(-ago)}}
	}
	tests := []struct {
		name      string
		state     StudentState
		noLevels  bool
		status    string
		level     string
		untilFrom time.Duration // cooldown end, from now
	}{
		{name: "new student", status: StatusEligible, level: "Level 1"},
		{name: "no published level", noLevels: true, status: StatusUnavailable},
		{name: "passed the first level", state: StudentState{PassedLevels: map[uint64]bool{1: true}}, status: StatusEligible, level: "Level 2"},
		{name: "passed every level", state: StudentState{PassedLevels: map[uint64]bool{1: true, 2: true}}, status: StatusCompleted},
		{name: "one second of cooldown left", state: failed(24*time.Hour - time.Second), status: StatusCooldown, level: "Level 1", untilFrom: time.Second},
		{name: "cooldown just over", state: failed(24 * time.Hour), status: StatusEligible, level: "Level 1"},
		{
			name: "old failure of a level since passed",
			state: StudentState{
				PassedLevels: map[uint64]bool{1: true},
				LastFailure:  map[uint64]time.Time{1: testNow.Add(-time.Hour)},
			},
			status: StatusEligible, level: "Level 2",
		},
		{name: "running attempt", state: StudentState{ActiveAttemptID: 7}, status: StatusInProgress, level: "Level 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, repo, _ := newTestService(t)
			repo.states[1] = tt.state
			if tt.noLevels {
				repo.catalog = nil
			}
			got, err := service.Overview(context.Background(), 1)
			if err != nil {
				t.Fatal(err)
			}
			level := ""
			if got.Assessment != nil {
				level = got.Assessment.LevelName
			}
			if got.Status != tt.status || level != tt.level {
				t.Fatalf("status, level = %q, %q; want %q, %q", got.Status, level, tt.status, tt.level)
			}
			if tt.untilFrom == 0 && got.CooldownUntil != nil {
				t.Fatalf("CooldownUntil = %v; want none", got.CooldownUntil)
			}
			if tt.untilFrom != 0 && (got.CooldownUntil == nil || !got.CooldownUntil.Equal(testNow.Add(tt.untilFrom))) {
				t.Fatalf("CooldownUntil = %v; want %v from now", got.CooldownUntil, tt.untilFrom)
			}
			if got.History == nil {
				t.Fatal("History = nil; want an empty list in the response")
			}
		})
	}
}

func TestHeartbeatListsOnlyEligibleStudents(t *testing.T) {
	service, repo, _ := newTestService(t)
	ctx := context.Background()

	if overview, err := service.Heartbeat(ctx, 1); err != nil || !overview.InLobby {
		t.Fatalf("eligible heartbeat = %+v, %v; want in lobby", overview, err)
	}
	// The administrator starts the test: the next heartbeat leaves the portal.
	repo.states[1] = StudentState{ActiveAttemptID: 7}
	overview, err := service.Heartbeat(ctx, 1)
	if err != nil || overview.InLobby || overview.ActiveAttemptID == nil || *overview.ActiveAttemptID != 7 {
		t.Fatalf("heartbeat after start = %+v, %v; want attempt 7, not in lobby", overview, err)
	}
	if service.presence.isOnline(1, testNow, time.Minute) {
		t.Fatal("student still listed in the portal after their test started")
	}
}

func TestMarkAttendanceNeedsPresenceAndLastsFourHours(t *testing.T) {
	service, repo, _ := newTestService(t)
	ctx := context.Background()
	if _, err := service.Heartbeat(ctx, 1); err != nil {
		t.Fatal(err)
	}

	results := service.MarkAttendance(ctx, testAdmin, []string{"s1", "s2"})
	if !results[0].OK || results[1].OK || results[1].Error != Message(ErrNotInLobby) {
		t.Fatalf("results = %+v; want s1 marked and s2 refused as absent", results)
	}
	if got := repo.attendanceUntil[1]; !got.Equal(testNow.Add(4 * time.Hour)) {
		t.Fatalf("attendance valid until %v; want 4 hours from now", got)
	}

	// 31 seconds without a heartbeat is no longer present.
	service.now = func() time.Time { return testNow.Add(31 * time.Second) }
	if results := service.MarkAttendance(ctx, testAdmin, []string{"s1"}); results[0].OK {
		t.Fatal("attendance taken for a student who left the portal")
	}
}

func TestBulkStartContinuesPastFailures(t *testing.T) {
	service, repo, _ := newTestService(t)
	present := StudentState{AttendanceVersions: map[uint64]bool{11: true}}
	repo.states[1], repo.states[3] = present, present
	// s2 has attendance for another level only, which does not count.
	repo.states[2] = StudentState{AttendanceVersions: map[uint64]bool{22: true}}

	results := service.Start(context.Background(), testAdmin, []string{"s2", "s1", "ghost", "s1", "s3"})

	want := []ActionResult{
		{StudentID: "s2", Error: Message(ErrNoAttendance)},
		{StudentID: "s1", OK: true},
		{StudentID: "ghost", Error: Message(ErrNotFound)},
		{StudentID: "s3", OK: true},
	}
	if len(results) != len(want) {
		t.Fatalf("results = %+v; want one per distinct student", results)
	}
	for i, w := range want {
		if results[i].StudentID != w.StudentID || results[i].OK != w.OK || results[i].Error != w.Error {
			t.Errorf("result %d = %+v; want %+v", i, results[i], w)
		}
	}
	if len(repo.started) != 2 {
		t.Fatalf("started = %+v; want s1 and s3 once each", repo.started)
	}
	if got := repo.started[0]; got.AdminID != 99 || got.UserID != 1 || got.VersionID != 11 || got.DurationSeconds != 3600 || !got.Now.Equal(testNow) {
		t.Errorf("start request = %+v", got)
	}

	outcomes := []string{}
	for _, entry := range repo.audits {
		if entry.Action != "attempt.start" || entry.Actor.UserID != 99 {
			t.Errorf("audit = %+v", entry)
		}
		outcomes = append(outcomes, entry.EntityID+":"+entry.Outcome)
	}
	if got := strings.Join(outcomes, " "); got != "s2:failure s1:success ghost:failure s3:success" {
		t.Errorf("audited %q; want every outcome", got)
	}
}

func TestStartKeepsAttemptWhenALabCannotBeQueued(t *testing.T) {
	service, repo, engine := newTestService(t)
	repo.states[1] = StudentState{AttendanceVersions: map[uint64]bool{11: true}}
	repo.startLabs = []QuestionLab{{QuestionID: 31, LabTemplateVersionID: 1}, {QuestionID: 32, LabTemplateVersionID: 2}}
	engine.provisionErr[31] = labs.ErrNoFreeAddress

	result := service.Start(context.Background(), testAdmin, []string{"s1"})[0]

	if !result.OK || result.AttemptID == nil || *result.AttemptID != 501 {
		t.Fatalf("result = %+v; want attempt 501 started", result)
	}
	if !strings.HasPrefix(result.Warning, "1 of 2 lab(s) could not be queued") {
		t.Fatalf("Warning = %q", result.Warning)
	}
	if len(engine.provisioned) != 1 || engine.provisioned[0] != 32 {
		t.Fatalf("provisioned = %v; want the second lab still queued", engine.provisioned)
	}
}

func TestAttemptIsPrivateAndHidesQuestionsOnceClosed(t *testing.T) {
	service, repo, _ := newTestService(t)
	ctx := context.Background()
	view := AttemptView{
		AttemptSummary: AttemptSummary{ID: 7, Status: "in_progress"},
		Questions:      []DealtQuestion{{ID: 31, PcapFile: "a.pcap"}, {ID: 32}},
	}
	repo.attempts[7] = fakeAttempt{view, 1}

	got, err := service.Attempt(ctx, 1, 7)
	if err != nil || len(got.Questions) != 2 || !got.Questions[0].HasPcap || got.Questions[1].HasPcap {
		t.Fatalf("own attempt = %+v, %v", got, err)
	}
	if _, err := service.Attempt(ctx, 2, 7); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another student's attempt error = %v; want ErrNotFound", err)
	}

	view.Status = "evaluated"
	repo.attempts[7] = fakeAttempt{view, 1}
	if got, err := service.Attempt(ctx, 1, 7); err != nil || got.Questions != nil {
		t.Fatalf("closed attempt = %+v, %v; want no questions", got, err)
	}
}

func TestDownloadsAreLimitedToDealtQuestions(t *testing.T) {
	service, repo, _ := newTestService(t)
	ctx := context.Background()
	stored := strings.Repeat("a", 32)
	for _, path := range []string{
		filepath.Join(service.cfg.FilesDir, stored),
		filepath.Join(service.cfg.PcapDir, "scenario2.pcap"),
	} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	view := AttemptView{
		AttemptSummary: AttemptSummary{ID: 7, Status: "in_progress"},
		Questions: []DealtQuestion{
			{ID: 31, Pool: "wireshark", PcapFile: "scenario2.pcap"},
			{ID: 32, Pool: PoolScenario, Files: []FileView{
				{ID: 5, Name: "notes.txt", StoredName: stored},
				{ID: 6, Name: "lost.txt", StoredName: strings.Repeat("b", 32)},
				{ID: 8, Name: "escape.txt", StoredName: "../../" + stored},
			}},
			{ID: 33, Pool: "wireshark", PcapFile: "missing.pcap"},
		},
	}
	repo.attempts[7] = fakeAttempt{view, 1}
	closed := view
	closed.Status = "evaluated"
	repo.attempts[8] = fakeAttempt{closed, 1}

	tests := []struct {
		name         string
		user, id     uint64
		file, pcap   uint64
		wantName     string
		wantErr      error
		insideFolder string
	}{
		{name: "dealt file", user: 1, id: 7, file: 5, wantName: "notes.txt", insideFolder: service.cfg.FilesDir},
		{name: "stored name cannot leave the folder", user: 1, id: 7, file: 8, wantName: "escape.txt", insideFolder: service.cfg.FilesDir},
		{name: "file of a question not dealt", user: 1, id: 7, file: 55, wantErr: ErrNotFound},
		{name: "file missing on disk", user: 1, id: 7, file: 6, wantErr: ErrNotFound},
		{name: "another student's file", user: 2, id: 7, file: 5, wantErr: ErrNotFound},
		{name: "file after the attempt", user: 1, id: 8, file: 5, wantErr: ErrAttemptClosed},
		{name: "dealt capture", user: 1, id: 7, pcap: 31, wantName: "scenario2.pcap", insideFolder: service.cfg.PcapDir},
		{name: "question without a capture", user: 1, id: 7, pcap: 32, wantErr: ErrNotFound},
		{name: "capture missing on disk", user: 1, id: 7, pcap: 33, wantErr: ErrNotFound},
		{name: "another student's capture", user: 2, id: 7, pcap: 31, wantErr: ErrNotFound},
		{name: "capture after the attempt", user: 1, id: 8, pcap: 31, wantErr: ErrAttemptClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var path, name string
			var err error
			if tt.file != 0 {
				path, name, err = service.File(ctx, tt.user, tt.id, tt.file)
			} else {
				path, name, err = service.Pcap(ctx, tt.user, tt.id, tt.pcap)
			}
			if !errors.Is(err, tt.wantErr) || name != tt.wantName {
				t.Fatalf("got %q, %v; want %q, %v", name, err, tt.wantName, tt.wantErr)
			}
			if tt.wantErr == nil && filepath.Dir(path) != tt.insideFolder {
				t.Fatalf("path = %q; want it inside %q", path, tt.insideFolder)
			}
		})
	}
}

func TestSubmitChecksAnswerAndRate(t *testing.T) {
	service, repo, _ := newTestService(t)
	ctx := context.Background()
	repo.attempts[7] = fakeAttempt{AttemptView{}, 1}

	for _, answer := range []string{"", "  \t ", strings.Repeat("é", 257)} {
		if _, err := service.Submit(ctx, 1, 7, 71, answer); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("Submit(%d characters) error = %v; want ErrInvalidInput", len([]rune(answer)), err)
		}
	}
	// Refused answers above did not use up any of the 20.
	for i := range 20 {
		if _, err := service.Submit(ctx, 1, 7, 71, " FLAG{Abc} "); err != nil {
			t.Fatalf("submission %d error = %v", i+1, err)
		}
	}
	if repo.submitted[0] != evaluation.Digest(testKey, "flag{abc}") {
		t.Error("stored digest differs from the same answer in another case and spacing")
	}
	if _, err := service.Submit(ctx, 1, 7, 71, "x"); !errors.Is(err, ErrTooManySubmissions) {
		t.Fatalf("21st submission error = %v; want ErrTooManySubmissions", err)
	}
	service.now = func() time.Time { return testNow.Add(time.Minute) }
	if _, err := service.Submit(ctx, 1, 7, 71, "x"); err != nil {
		t.Fatalf("submission a minute later error = %v", err)
	}
}

func TestFinishIsOwnerOnlyAndSurvivesLabStopFailure(t *testing.T) {
	service, repo, engine := newTestService(t)
	ctx := context.Background()
	repo.attempts[7] = fakeAttempt{AttemptView{}, 1}
	engine.stopErr = errors.New("database busy")

	if _, err := service.Finish(ctx, 2, 7); !errors.Is(err, ErrNotFound) || len(repo.finished) != 0 {
		t.Fatalf("finish by another student: error = %v, finished = %v", err, repo.finished)
	}
	// The sweep stops the lab later, so the student still gets the result.
	if _, err := service.Finish(ctx, 1, 7); err != nil {
		t.Fatalf("Finish() error = %v", err)
	}
	if len(repo.finished) != 1 || repo.finished[0] != (finished{7, 1, FinishSubmit}) || len(engine.stopped) != 1 {
		t.Fatalf("finished = %v, stopped = %v", repo.finished, engine.stopped)
	}
}

func TestRevokeRequiresReasonAndEndIsAudited(t *testing.T) {
	service, repo, _ := newTestService(t)
	ctx := context.Background()
	for _, reason := range []string{"", "   ", strings.Repeat("x", 501)} {
		if _, err := service.Revoke(ctx, testAdmin, 7, reason); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("Revoke(%d characters) error = %v; want ErrInvalidInput", len(reason), err)
		}
	}
	if len(repo.finished) != 0 {
		t.Fatalf("finished = %v; want nothing revoked without a reason", repo.finished)
	}
	if _, err := service.Revoke(ctx, testAdmin, 7, "Phone in the room"); err != nil {
		t.Fatal(err)
	}
	repo.finishErr[8] = ErrAttemptClosed
	if _, err := service.End(ctx, testAdmin, 8); !errors.Is(err, ErrAttemptClosed) {
		t.Fatalf("End(closed) error = %v", err)
	}
	if len(repo.audits) != 2 || repo.audits[0].Action != "attempt.revoke" || repo.audits[0].Outcome != "success" ||
		repo.audits[1].Action != "attempt.end" || repo.audits[1].Outcome != "failure" {
		t.Fatalf("audits = %+v", repo.audits)
	}
}

func TestExpireDueContinuesPastFailures(t *testing.T) {
	service, repo, engine := newTestService(t)
	repo.due = []uint64{1, 2, 3}
	repo.finishErr[1] = errors.New("deadlock")
	repo.finishErr[2] = ErrAttemptClosed // the student finished first

	service.ExpireDue(context.Background())

	if len(repo.finished) != 1 || repo.finished[0] != (finished{3, 0, FinishExpire}) {
		t.Fatalf("finished = %v; want attempt 3 expired", repo.finished)
	}
	if len(engine.stopped) != 1 || engine.stopped[0] != 3 {
		t.Fatalf("stopped = %v; want only attempt 3's labs", engine.stopped)
	}
}

func TestRestartLabRefusals(t *testing.T) {
	service, repo, engine := newTestService(t)
	questions := []DealtQuestion{{ID: 31, LabTemplateVersionID: 4}, {ID: 32}}
	repo.attempts[7] = fakeAttempt{AttemptView{AttemptSummary: AttemptSummary{Status: "in_progress"}, Questions: questions}, 1}
	repo.attempts[8] = fakeAttempt{AttemptView{AttemptSummary: AttemptSummary{Status: "evaluated"}, Questions: questions}, 1}

	for _, tt := range []struct {
		name              string
		attempt, question uint64
		labErr, want      error
	}{
		{"running attempt", 7, 31, nil, nil},
		{"lab still running", 7, 31, labs.ErrLabActive, ErrLabActive},
		{"question without a lab", 7, 32, nil, ErrNoLab},
		{"question not dealt", 7, 33, nil, ErrNoLab},
		{"closed attempt", 8, 31, nil, ErrAttemptClosed},
		{"unknown attempt", 9, 31, nil, ErrNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			engine.provisionErr = map[uint64]error{31: tt.labErr}
			if err := service.RestartLab(context.Background(), testAdmin, tt.attempt, tt.question); !errors.Is(err, tt.want) {
				t.Fatalf("RestartLab() error = %v; want %v", err, tt.want)
			}
		})
	}
	if len(engine.provisioned) != 1 {
		t.Fatalf("provisioned = %v; want one restart", engine.provisioned)
	}
}

func TestStudentRecordsShowCooldownOnlyWhileItLasts(t *testing.T) {
	service, repo, _ := newTestService(t)
	attempt := func(status, result string, ago time.Duration) *AttemptSummary {
		ended := testNow.Add(-ago)
		return &AttemptSummary{Status: status, Result: result, EndedAt: &ended}
	}
	repo.records = []StudentRecord{
		{LastAttempt: attempt("evaluated", "failed", time.Hour)},
		{LastAttempt: attempt("revoked", "pending", time.Hour)},
		{LastAttempt: attempt("evaluated", "failed", 24*time.Hour)},
		{LastAttempt: attempt("evaluated", "passed", time.Hour)},
		{},
	}
	records, err := service.StudentRecords(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, true, false, false, false} {
		if got := records[i].CooldownUntil != nil; got != want {
			t.Errorf("record %d in cooldown = %v; want %v", i, got, want)
		}
	}
	if !records[0].CooldownUntil.Equal(testNow.Add(23 * time.Hour)) {
		t.Errorf("CooldownUntil = %v; want 23 hours from now", records[0].CooldownUntil)
	}
}

func TestMessageHidesInternalErrors(t *testing.T) {
	if got := Message(errors.New("Error 1045: Access denied for user 'cyberspace'")); got != "The action failed." {
		t.Fatalf("Message() = %q; want the generic text", got)
	}
}
