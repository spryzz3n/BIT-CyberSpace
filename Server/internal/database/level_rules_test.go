package database

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/G6kco/CyberSpace/internal/levels"
)

func TestQuestionRulesDecideWhatIsDealt(t *testing.T) {
	f := newBuilderFixture(t, 0)
	ctx := context.Background()
	levelID := f.level(t, 2, 50)
	var ids []uint64
	for _, name := range []string{"one", "two", "three", "four", "five"} {
		ids = append(ids, f.question(t, levelID, "", answer(name, "x", 10)))
	}
	off, all := levels.AudienceInput{For: levels.ForNobody}, levels.AudienceInput{For: levels.ForAll}
	only := func(publicIDs ...string) levels.AudienceInput {
		return levels.AudienceInput{For: levels.ForStudents, StudentIDs: publicIDs}
	}
	set := func(question int, always, omit levels.AudienceInput) error {
		return f.levels.SetQuestionRules(ctx, f.flow.admin, levelID, ids[question], levels.RulesInput{Default: always, Omit: omit})
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// dealt starts the level and reports which questions were dealt.
	dealt := func(userID uint64, publicID string) map[uint64]bool {
		t.Helper()
		view, err := f.flow.service.Attempt(ctx, userID, f.flow.start(t, userID, publicID))
		if err != nil || len(view.Questions) != 2 {
			t.Fatalf("Attempt() = %+v, %v; want two questions", view, err)
		}
		got := map[uint64]bool{}
		for _, q := range view.Questions {
			got[q.ID] = true
		}
		return got
	}

	asha, ashaID := f.flow.student(t, "asha")
	ravi, raviID := f.flow.student(t, "ravi")

	// Question 0 is for everyone but Ravi, who also always gets question 1.
	// Questions 2 and 3 are for nobody, except that Asha may get 3.
	must(set(0, all, only(raviID)))
	must(set(1, only(raviID), off))
	must(set(2, off, all))
	must(set(3, only(ashaID), all))

	// Never more defaults than are dealt, for everyone or for one student.
	if err := set(4, all, off); !errors.Is(err, levels.ErrInvalidInput) || !strings.Contains(err.Error(), "asha") {
		t.Fatalf("a third default for Asha = %v; want refused, naming the student", err)
	}
	if err := set(4, only("nobody"), off); !errors.Is(err, levels.ErrInvalidInput) {
		t.Fatalf("a rule for an unknown student = %v; want ErrInvalidInput", err)
	}
	// Someone who became an administrator must not block saving a rule.
	exec(t, f.flow.db, `UPDATE users SET role = 'admin' WHERE id = ?`, ravi)
	must(set(0, all, only(raviID)))
	exec(t, f.flow.db, `UPDATE users SET role = 'student' WHERE id = ?`, ravi)
	level, err := f.levels.Get(ctx, levelID)
	must(err)
	if got := level.Questions[4].Rules; got.Default.For != levels.ForNobody || got.Omit.For != levels.ForNobody {
		t.Fatalf("a refused rule was kept: %+v", got)
	}
	if got := level.Questions[0].Rules; got.Default.For != levels.ForAll || got.Omit.For != levels.ForStudents ||
		len(got.Omit.Students) != 1 || got.Omit.Students[0].ID != raviID || got.Omit.Students[0].RegisterNumber != "REG-ravi" {
		t.Fatalf("stored rules = %+v", got)
	}

	must(f.levels.Publish(ctx, f.flow.admin, levelID))

	if got := dealt(asha, ashaID); !got[ids[0]] || !got[ids[3]] {
		t.Fatalf("Asha was dealt %v; want both defaults", got)
	}
	// Omitted 0, 2 and 3 leave exactly the default and question 4.
	if got := dealt(ravi, raviID); !got[ids[1]] || !got[ids[4]] {
		t.Fatalf("Ravi was dealt %v; want the default and the only one left", got)
	}

	// On a published level a rule may change, but must leave enough.
	if err := set(4, off, only(raviID)); !errors.Is(err, levels.ErrInvalidInput) {
		t.Fatalf("omitting Ravi's last question = %v; want ErrInvalidInput", err)
	}
	must(set(0, off, off))
	must(set(1, off, all))
	must(set(4, all, off))
	for _, name := range []string{"a", "b", "c", "d"} {
		id, publicID := f.flow.student(t, name)
		if got := dealt(id, publicID); !got[ids[4]] || !got[ids[0]] {
			t.Fatalf("%s was dealt %v; want the two questions not omitted", name, got)
		}
	}

	// A new version keeps the rules.
	must(f.levels.Unpublish(ctx, f.flow.admin, levelID))
	level, err = f.levels.Get(ctx, levelID)
	must(err)
	if got := level.Questions; got[4].Rules.Default.For != levels.ForAll || got[3].Rules.Omit.For != levels.ForAll ||
		len(got[3].Rules.Default.Students) != 1 {
		t.Fatalf("rules of the new version = %+v", got)
	}

	// A draft may omit too many for now, but cannot be published so.
	if err := f.levels.SetQuestionRules(ctx, f.flow.admin, levelID, level.Questions[0].ID,
		levels.RulesInput{Default: off, Omit: all}); err != nil {
		t.Fatalf("omitting in a draft = %v", err)
	}
	if err := f.levels.Publish(ctx, f.flow.admin, levelID); !errors.Is(err, levels.ErrNotReady) {
		t.Fatalf("Publish() with one question left = %v; want ErrNotReady", err)
	}
}

func TestUnsetRulesDealAtRandom(t *testing.T) {
	f := newBuilderFixture(t, 0)
	ctx := context.Background()
	levelID := f.level(t, 2, 50)
	fixed := f.question(t, levelID, "", answer("fixed", "x", 10))
	for _, name := range []string{"b", "c", "d"} {
		f.question(t, levelID, "", answer(name, "x", 10))
	}
	if err := f.levels.SetQuestionRules(ctx, f.flow.admin, levelID, fixed, levels.RulesInput{
		Default: levels.AudienceInput{For: levels.ForAll}, Omit: levels.AudienceInput{For: levels.ForNobody},
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.levels.Publish(ctx, f.flow.admin, levelID); err != nil {
		t.Fatal(err)
	}
	// One default: every student gets it, and the other one varies.
	others := map[uint64]bool{}
	for i := range 16 {
		userID, attemptID := f.flow.started(t, "s"+string(rune('a'+i)))
		view, err := f.flow.service.Attempt(ctx, userID, attemptID)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, q := range view.Questions {
			if q.ID == fixed {
				found = true
			} else {
				others[q.ID] = true
			}
		}
		if !found || len(view.Questions) != 2 {
			t.Fatalf("student %d was dealt %+v; want the default and one more", i, view.Questions)
		}
	}
	if len(others) < 2 {
		t.Fatalf("the other question was always the same: %v", others)
	}
}
