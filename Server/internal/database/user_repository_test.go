package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/G6kco/CyberSpace/internal/assessments"
	"github.com/G6kco/CyberSpace/internal/auth"
	"github.com/G6kco/CyberSpace/internal/database/dbtest"
	"github.com/G6kco/CyberSpace/internal/users"
)

func student(reg, name, email, dept string) users.StudentRow {
	return users.StudentRow{Sheet: "IV", Row: 2, RegisterNumber: reg, Name: name, Email: email, Department: dept}
}

func TestImportStudentsCreatesUpdatesAndSkips(t *testing.T) {
	db := dbtest.Open(t)
	repo := NewUserRepository(db)
	ctx := context.Background()

	insertUserWithRole(t, db, "staff@bitsathy.ac.in", "admin")
	// A suspended student with no profile, and one with a profile.
	suspended := insertUserWithRole(t, db, "old@bitsathy.ac.in", "student")
	exec(t, db, `UPDATE users SET status = 'suspended' WHERE id = ?`, suspended)
	owner := insertUserWithRole(t, db, "owner@bitsathy.ac.in", "student")
	exec(t, db, `INSERT INTO student_profiles (user_id, register_number, department, programme, graduation_year)
        VALUES (?, 'R-OWNED', 'CSE', 'B.E.', 2026)`, owner)

	rows := []users.StudentRow{
		student("R1", "ONE", "one@bitsathy.ac.in", "IT"),
		student("R2", "TWO", "two@bitsathy.ac.in", "IT"),
		student("R-OLD", "OLD NAME", "old@bitsathy.ac.in", "MECH"),
		student("R-STAFF", "STAFF", "staff@bitsathy.ac.in", "IT"),
		student("R-OWNED", "THIEF", "thief@bitsathy.ac.in", "IT"),
		// The owner keeps their register number; their department changes.
		student("R-OWNED", "User owner@bitsathy.ac.in", "owner@bitsathy.ac.in", "ECE"),
	}
	result, err := repo.ImportStudents(ctx, rows)
	if err != nil {
		t.Fatalf("ImportStudents() error = %v", err)
	}
	if result.Created != 2 || result.Updated != 2 || result.Unchanged != 0 || len(result.Skipped) != 2 {
		t.Fatalf("result = %+v", result)
	}
	if result.Skipped[0].Reason != "This email belongs to an administrator" ||
		result.Skipped[1].Reason != "Register number already belongs to owner@bitsathy.ac.in" {
		t.Fatalf("skipped = %+v", result.Skipped)
	}

	var name, role, status, reg, dept, publicID string
	err = db.QueryRow(`SELECT u.display_name, u.role, u.status, u.public_id, sp.register_number, sp.department
        FROM users u JOIN student_profiles sp ON sp.user_id = u.id WHERE u.email = 'two@bitsathy.ac.in'`).
		Scan(&name, &role, &status, &publicID, &reg, &dept)
	if err != nil || name != "TWO" || role != "student" || status != "active" || reg != "R2" || dept != "IT" || len(publicID) != 26 {
		t.Fatalf("created student = %q %q %q %q %q %q, %v", name, role, status, publicID, reg, dept, err)
	}
	err = db.QueryRow(`SELECT u.display_name, u.status, sp.register_number, sp.department
        FROM users u JOIN student_profiles sp ON sp.user_id = u.id WHERE u.id = ?`, suspended).
		Scan(&name, &status, &reg, &dept)
	if err != nil || name != "OLD NAME" || status != "suspended" || reg != "R-OLD" || dept != "MECH" {
		t.Fatalf("updated student = %q %q %q %q, %v; want the profile added and the suspension kept", name, status, reg, dept, err)
	}
	var programme string
	err = db.QueryRow(`SELECT department, programme FROM student_profiles WHERE user_id = ?`, owner).Scan(&dept, &programme)
	if err != nil || dept != "ECE" || programme != "B.E." {
		t.Fatalf("owner profile = %q %q, %v", dept, programme, err)
	}

	// Uploading the same list again changes nothing.
	again, err := repo.ImportStudents(ctx, rows)
	if err != nil || again.Created != 0 || again.Updated != 0 || again.Unchanged != 4 || len(again.Skipped) != 2 {
		t.Fatalf("second import = %+v, %v", again, err)
	}
}

func TestImportStudentsInChunks(t *testing.T) {
	db := dbtest.Open(t)
	repo := NewUserRepository(db)

	rows := make([]users.StudentRow, 2*importChunk+7)
	for i := range rows {
		rows[i] = student(fmt.Sprintf("R%04d", i), fmt.Sprintf("S %d", i), fmt.Sprintf("s%04d@bitsathy.ac.in", i), "IT")
	}
	result, err := repo.ImportStudents(context.Background(), rows)
	if err != nil || result.Created != len(rows) {
		t.Fatalf("ImportStudents() = %+v, %v", result, err)
	}
	var mismatched int
	err = db.QueryRow(`SELECT COUNT(*) FROM users u JOIN student_profiles sp ON sp.user_id = u.id
        WHERE CONCAT('s', SUBSTRING(sp.register_number, 2), '@bitsathy.ac.in') <> u.email`).Scan(&mismatched)
	if err != nil || mismatched != 0 {
		t.Fatalf("%d profiles attached to the wrong user, %v", mismatched, err)
	}
}

func insertAdmin(t *testing.T, db *sql.DB, email string) auth.User {
	t.Helper()
	user := insertUser(t, db, email, "active")
	exec(t, db, `UPDATE users SET role = 'admin' WHERE id = ?`, user.ID)
	user.Role = "admin"
	return user
}

func TestCreateAdminAndList(t *testing.T) {
	db := dbtest.Open(t)
	repo := NewUserRepository(db)
	ctx := context.Background()
	insertUserWithRole(t, db, "pupil@bitsathy.ac.in", "student")

	admin, err := repo.CreateAdmin(ctx, users.AdminInput{Name: "Dr Staff", Email: "staff@bitsathy.ac.in"})
	if err != nil || admin.ID == 0 || admin.Name != "Dr Staff" || admin.Status != "active" || len(admin.PublicID) != 26 {
		t.Fatalf("CreateAdmin() = %+v, %v", admin, err)
	}
	for _, email := range []string{"staff@bitsathy.ac.in", "STAFF@bitsathy.ac.in", "pupil@bitsathy.ac.in"} {
		if _, err := repo.CreateAdmin(ctx, users.AdminInput{Name: "Again", Email: email}); !errors.Is(err, users.ErrConflict) {
			t.Errorf("CreateAdmin(%s) error = %v; want ErrConflict", email, err)
		} else if pointed := strings.Contains(err.Error(), "Make administrator"); pointed != (email == "pupil@bitsathy.ac.in") {
			t.Errorf("CreateAdmin(%s) error = %v; want only a student's to point to the Students page", email, err)
		}
	}

	admins, err := repo.Admins(ctx)
	if err != nil || len(admins) != 1 || admins[0].Email != "staff@bitsathy.ac.in" {
		t.Fatalf("Admins() = %+v, %v", admins, err)
	}
}

func TestSuspendingEndsSessionsUntilSignInAgain(t *testing.T) {
	db := openTestDatabase(t)
	repo, authRepo, ctx := NewUserRepository(db), NewAuthRepository(db), context.Background()
	adminID := insertUserWithRole(t, db, "boss@bitsathy.ac.in", "admin")
	target := insertUser(t, db, "ola@bitsathy.ac.in", "active")
	old := sha256.Sum256([]byte("old"))
	expires := time.Now().UTC().Add(time.Hour)
	if err := authRepo.CreateSession(ctx, target.ID, old, expires); err != nil {
		t.Fatal(err)
	}
	set := func(status string) {
		t.Helper()
		account, err := repo.SetStatus(ctx, adminID, target.PublicID, status)
		if err != nil || account.ID != target.ID || account.Email != target.Email || account.Role != "student" {
			t.Fatalf("SetStatus(%s) = %+v, %v", status, account, err)
		}
	}

	set(users.StatusSuspended)
	set(users.StatusSuspended) // repeating it is harmless
	if _, err := authRepo.ResolveSession(ctx, old); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("session of a suspended account = %v; want ErrUnauthenticated", err)
	}
	if _, err := authRepo.FindOrBindUser(ctx, "google-ola", target.Email); !errors.Is(err, auth.ErrAccessDenied) {
		t.Fatalf("sign-in while suspended = %v; want ErrAccessDenied", err)
	}

	set(users.StatusActive)
	if _, err := authRepo.ResolveSession(ctx, old); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("old session after reactivation = %v; want ErrUnauthenticated", err)
	}
	if _, err := authRepo.FindOrBindUser(ctx, "google-ola", target.Email); err != nil {
		t.Fatalf("sign-in after reactivation = %v", err)
	}
}

func TestSetStatusRefusals(t *testing.T) {
	db := openTestDatabase(t)
	repo, ctx := NewUserRepository(db), context.Background()
	boss := insertAdmin(t, db, "boss@bitsathy.ac.in")
	gone := insertUser(t, db, "gone@bitsathy.ac.in", "archived")

	if _, err := repo.SetStatus(ctx, boss.ID, "NOBODY", users.StatusSuspended); !errors.Is(err, users.ErrNotFound) {
		t.Errorf("unknown account = %v; want ErrNotFound", err)
	}
	if _, err := repo.SetStatus(ctx, boss.ID, boss.PublicID, users.StatusSuspended); !errors.Is(err, users.ErrConflict) {
		t.Errorf("own account = %v; want ErrConflict", err)
	}
	if _, err := repo.SetStatus(ctx, boss.ID, gone.PublicID, users.StatusActive); !errors.Is(err, users.ErrConflict) {
		t.Errorf("archived account = %v; want ErrConflict", err)
	}
}

func TestAdministratorsCannotSuspendEachOther(t *testing.T) {
	db := openTestDatabase(t)
	repo, ctx := NewUserRepository(db), context.Background()
	for round := range 5 {
		a := insertAdmin(t, db, fmt.Sprintf("a%d@bitsathy.ac.in", round))
		b := insertAdmin(t, db, fmt.Sprintf("b%d@bitsathy.ac.in", round))
		errs := make([]error, 2)
		var wg sync.WaitGroup
		wg.Go(func() { _, errs[0] = repo.SetStatus(ctx, a.ID, b.PublicID, users.StatusSuspended) })
		wg.Go(func() { _, errs[1] = repo.SetStatus(ctx, b.ID, a.PublicID, users.StatusSuspended) })
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("both suspensions = %v, %v; want exactly one to succeed", errs[0], errs[1])
		}
	}
}

func TestSuspensionAndTests(t *testing.T) {
	f := newFlowFixture(t)
	repo, ctx := NewUserRepository(f.db), context.Background()

	// A student taking a test must finish, or be ended, first.
	userID, attemptID := f.started(t, "ola")
	var publicID string
	if err := f.db.QueryRow(`SELECT public_id FROM users WHERE id = ?`, userID).Scan(&publicID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetStatus(ctx, f.admin.UserID, publicID, users.StatusSuspended); !errors.Is(err, users.ErrConflict) {
		t.Fatalf("SetStatus() during a test = %v; want ErrConflict", err)
	}
	if _, err := f.service.Finish(ctx, userID, attemptID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetStatus(ctx, f.admin.UserID, publicID, users.StatusSuspended); err != nil {
		t.Fatal(err)
	}

	// Suspended between being looked up and being started.
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := lockUser(ctx, tx, userID); !errors.Is(err, assessments.ErrNotFound) {
		t.Fatalf("lockUser() of a suspended student = %v; want ErrNotFound", err)
	}
}

func TestRoleChangeKeepsProfileAndResults(t *testing.T) {
	f := newFlowFixture(t)
	repo, records, ctx := NewUserRepository(f.db), NewAssessmentRepository(f.db), context.Background()
	userID, publicID := f.student(t, "ola")
	attemptID := f.start(t, userID, publicID)

	if _, err := repo.SetRole(ctx, f.admin.UserID, publicID, users.RoleAdmin); !errors.Is(err, users.ErrConflict) {
		t.Fatalf("SetRole() during a test = %v; want ErrConflict", err)
	}
	f.solveAll(t, userID, attemptID)
	if _, err := f.service.Finish(ctx, userID, attemptID); err != nil {
		t.Fatal(err)
	}
	account, err := repo.SetRole(ctx, f.admin.UserID, publicID, users.RoleAdmin)
	if err != nil || account.ID != userID || account.Role != users.RoleStudent {
		t.Fatalf("SetRole(admin) = %+v, %v; want the old role", account, err)
	}

	// Off the Students page, but the attempt stays readable with their details.
	if list, err := records.StudentRecords(ctx, "ola", 10); err != nil || len(list) != 0 {
		t.Fatalf("student records of an administrator = %+v, %v", list, err)
	}
	attempts, err := records.ListAttempts(ctx, false, 10)
	if err != nil || len(attempts) != 1 || attempts[0].Student.RegisterNumber != "REG-ola" || attempts[0].Result != "passed" {
		t.Fatalf("attempts after promotion = %+v, %v", attempts, err)
	}

	// A new student list neither changes them nor hands out their number.
	result, err := repo.ImportStudents(ctx, []users.StudentRow{
		student("REG-ola", "OLA", "ola@example.edu", "IT"),
		student("REG-ola", "THIEF", "thief@example.edu", "IT"),
	})
	if err != nil || result.Created != 0 || result.Updated != 0 || len(result.Skipped) != 2 {
		t.Fatalf("import with a promoted student = %+v, %v", result, err)
	}

	if _, err := repo.SetRole(ctx, f.admin.UserID, publicID, users.RoleStudent); err != nil {
		t.Fatal(err)
	}
	list, err := records.StudentRecords(ctx, "REG-ola", 10)
	if err != nil || len(list) != 1 || list[0].LevelsPassed != 1 || list[0].LastAttempt == nil {
		t.Fatalf("student records after demotion = %+v, %v; want profile and results back", list, err)
	}
}

func TestRoleChangeWithdrawsAttendance(t *testing.T) {
	f := newFlowFixture(t)
	repo, records, ctx := NewUserRepository(f.db), NewAssessmentRepository(f.db), context.Background()
	userID, publicID := f.student(t, "ola")
	if _, err := f.service.Heartbeat(ctx, userID); err != nil {
		t.Fatal(err)
	}
	if r := f.service.MarkAttendance(ctx, f.admin, []string{publicID}); !r[0].OK {
		t.Fatalf("MarkAttendance() = %+v", r)
	}
	var versionID uint64
	if err := f.db.QueryRow(`SELECT assessment_version_id FROM assessment_access_grants WHERE user_id = ?`, userID).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	set := func(role string) {
		t.Helper()
		if _, err := repo.SetRole(ctx, f.admin.UserID, publicID, role); err != nil {
			t.Fatalf("SetRole(%s) = %v", role, err)
		}
		var approved, revokedByAdmin int
		if err := f.db.QueryRow(`SELECT COALESCE(SUM(status = 'approved'), 0), COALESCE(SUM(status = 'revoked' AND revoked_by = ?), 0)
            FROM assessment_access_grants WHERE user_id = ?`, f.admin.UserID, userID).Scan(&approved, &revokedByAdmin); err != nil {
			t.Fatal(err)
		}
		if approved != 0 || revokedByAdmin == 0 {
			t.Fatalf("after SetRole(%s): %d approved, %d revoked", role, approved, revokedByAdmin)
		}
	}

	set(users.RoleAdmin)
	if entries, err := f.service.Lobby(ctx); err != nil || len(entries) != 0 {
		t.Fatalf("lobby after promotion = %+v, %v", entries, err)
	}
	// Attendance recorded by a request that looked them up before the change.
	now := time.Now().UTC()
	if err := records.MarkAttendance(ctx, f.admin.UserID, userID, versionID, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	set(users.RoleStudent)
	if r := f.service.Start(ctx, f.admin, []string{publicID}); r[0].OK {
		t.Fatal("a demoted account started a test with attendance from before")
	}
}

func TestRoleChangeEndsSessions(t *testing.T) {
	db := openTestDatabase(t)
	repo, authRepo, ctx := NewUserRepository(db), NewAuthRepository(db), context.Background()
	boss := insertAdmin(t, db, "boss@bitsathy.ac.in")
	target := insertUser(t, db, "ola@bitsathy.ac.in", "active")
	session := func(name string) [32]byte {
		t.Helper()
		token := hash(name)
		if err := authRepo.CreateSession(ctx, target.ID, token, time.Now().UTC().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return token
	}
	set := func(role string) {
		t.Helper()
		if _, err := repo.SetRole(ctx, boss.ID, target.PublicID, role); err != nil {
			t.Fatalf("SetRole(%s) = %v", role, err)
		}
	}

	asStudent := session("student")
	set(users.RoleStudent) // already a student: nothing happens
	if _, err := authRepo.ResolveSession(ctx, asStudent); err != nil {
		t.Fatalf("session after a change to the same role = %v", err)
	}
	set(users.RoleAdmin)
	asAdmin := session("admin")
	if user, err := authRepo.ResolveSession(ctx, asAdmin); err != nil || user.Role != "admin" {
		t.Fatalf("new session = %+v, %v; want an administrator", user, err)
	}
	set(users.RoleStudent)
	for _, old := range [][32]byte{asStudent, asAdmin} {
		if _, err := authRepo.ResolveSession(ctx, old); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("old session = %v; want ErrUnauthenticated", err)
		}
	}
}

func TestAdministratorWithoutProfileBecomesStudent(t *testing.T) {
	db := openTestDatabase(t)
	repo, records, ctx := NewUserRepository(db), NewAssessmentRepository(db), context.Background()
	boss := insertAdmin(t, db, "boss@bitsathy.ac.in")
	staff := insertAdmin(t, db, "staff@bitsathy.ac.in")
	if _, err := repo.SetRole(ctx, boss.ID, staff.PublicID, users.RoleStudent); err != nil {
		t.Fatal(err)
	}

	list, err := records.StudentRecords(ctx, "", 10)
	if err != nil || len(list) != 1 || list[0].Email != staff.Email || list[0].RegisterNumber != "" {
		t.Fatalf("student records = %+v, %v; want them listed without a register number", list, err)
	}
	if _, err := records.StudentByPublicID(ctx, staff.PublicID); err != nil {
		t.Fatalf("StudentByPublicID() = %v", err)
	}
	// The next student list adds the register number.
	result, err := repo.ImportStudents(ctx, []users.StudentRow{student("R9", "STAFF", staff.Email, "IT")})
	if err != nil || result.Updated != 1 {
		t.Fatalf("import = %+v, %v", result, err)
	}
	if list, err = records.StudentRecords(ctx, "R9", 10); err != nil || len(list) != 1 {
		t.Fatalf("student records after import = %+v, %v", list, err)
	}
}

func TestSetRoleRefusalsAndStatus(t *testing.T) {
	db := openTestDatabase(t)
	repo, ctx := NewUserRepository(db), context.Background()
	boss := insertAdmin(t, db, "boss@bitsathy.ac.in")
	former := insertUser(t, db, "former@bitsathy.ac.in", "active")
	away := insertUser(t, db, "away@bitsathy.ac.in", "suspended")
	gone := insertUser(t, db, "gone@bitsathy.ac.in", "archived")

	if _, err := repo.SetRole(ctx, boss.ID, "NOBODY", users.RoleAdmin); !errors.Is(err, users.ErrNotFound) {
		t.Errorf("unknown account = %v; want ErrNotFound", err)
	}
	for name, try := range map[string]struct {
		actor  uint64
		target string
	}{
		"own account":                {boss.ID, boss.PublicID},
		"archived account":           {boss.ID, gone.PublicID},
		"actor no longer an admin":   {former.ID, away.PublicID},
		"actor changes an admin too": {former.ID, boss.PublicID},
	} {
		role := users.RoleAdmin
		if try.target == boss.PublicID {
			role = users.RoleStudent
		}
		if _, err := repo.SetRole(ctx, try.actor, try.target, role); !errors.Is(err, users.ErrConflict) {
			t.Errorf("%s = %v; want ErrConflict", name, err)
		}
	}
	if _, err := repo.SetStatus(ctx, former.ID, boss.PublicID, users.StatusSuspended); !errors.Is(err, users.ErrConflict) {
		t.Errorf("suspension by a former administrator = %v; want ErrConflict", err)
	}

	if _, err := repo.SetRole(ctx, boss.ID, away.PublicID, users.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	var role, status string
	if err := db.QueryRow(`SELECT role, status FROM users WHERE id = ?`, away.ID).Scan(&role, &status); err != nil ||
		role != "admin" || status != "suspended" {
		t.Fatalf("suspended account = %s, %s, %v; want a suspended administrator", role, status, err)
	}
}

func TestAdministratorsCannotRemoveEachOther(t *testing.T) {
	db := openTestDatabase(t)
	repo, ctx := NewUserRepository(db), context.Background()
	demote := func(actor, target auth.User) error {
		_, err := repo.SetRole(ctx, actor.ID, target.PublicID, users.RoleStudent)
		return err
	}
	suspend := func(actor, target auth.User) error {
		_, err := repo.SetStatus(ctx, actor.ID, target.PublicID, users.StatusSuspended)
		return err
	}
	for round := range 10 {
		a := insertAdmin(t, db, fmt.Sprintf("a%d@bitsathy.ac.in", round))
		b := insertAdmin(t, db, fmt.Sprintf("b%d@bitsathy.ac.in", round))
		answer := demote
		if round%2 == 1 {
			answer = suspend
		}
		errs := make([]error, 2)
		var wg sync.WaitGroup
		wg.Go(func() { errs[0] = demote(a, b) })
		wg.Go(func() { errs[1] = answer(b, a) })
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("round %d = %v, %v; want exactly one to succeed", round, errs[0], errs[1])
		}
	}
}
