package database

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/G6kco/CyberSpace/internal/builds"
	"github.com/G6kco/CyberSpace/internal/levels"
)

func TestBuildRepositoryLifecycle(t *testing.T) {
	f := newBuilderFixture(t, 0)
	ctx := context.Background()
	repo := NewBuildRepository(f.flow.db)
	add := func(name, digit string) uint64 {
		t.Helper()
		id, err := repo.Create(ctx, f.flow.admin.UserID, name, strings.Repeat(digit, 32))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	web, ssh := add("web", "a"), add("ssh", "b")

	// The oldest runs first; only a failed build can be retried.
	b, found, err := repo.ClaimNext(ctx)
	if err != nil || !found || b.ID != web || b.Status != builds.StatusRunning || b.StartedAt == nil {
		t.Fatalf("ClaimNext() = %+v, %v, %v; want web running", b, found, err)
	}
	if running, err := repo.Running(ctx); err != nil || len(running) != 1 || running[0].ID != web {
		t.Fatalf("Running() = %+v, %v", running, err)
	}
	if err := repo.Delete(ctx, web); !errors.Is(err, builds.ErrRunning) {
		t.Fatalf("Delete() of a running build = %v; want ErrRunning", err)
	}
	if err := repo.Finish(ctx, web, "no such package", "log text"); err != nil {
		t.Fatal(err)
	}
	if b, err := repo.Get(ctx, web); err != nil || b.Status != builds.StatusFailed || b.Error != "no such package" ||
		b.Log != "log text" || b.FinishedAt == nil || b.CreatedBy == "" {
		t.Fatalf("Get() = %+v, %v", b, err)
	}
	if err := repo.Retry(ctx, ssh); !errors.Is(err, builds.ErrNotFailed) {
		t.Fatalf("Retry() of a queued build = %v; want ErrNotFailed", err)
	}
	if err := repo.Retry(ctx, web); err != nil {
		t.Fatal(err)
	}
	if b, _, err := repo.ClaimNext(ctx); err != nil || b.ID != web || b.Error != "" || b.Log != "" {
		t.Fatalf("ClaimNext() after retry = %+v, %v", b, err)
	}
	if err := repo.Finish(ctx, web, "", "done"); err != nil {
		t.Fatal(err)
	}

	// The image is in use once a question names it.
	image := builds.ImageName("web", web)
	levelID := f.level(t, 1, 50)
	questionID := f.question(t, levelID, image, answer("Flag", "x", 5))
	list, err := repo.List(ctx, 10)
	if err != nil || len(list) != 2 || list[0].ID != ssh || list[0].InUse || !list[1].InUse || list[1].Image != image {
		t.Fatalf("List() = %+v, %v; want ssh, then web in use", list, err)
	}
	if err := f.levels.UpdateQuestion(ctx, f.flow.admin, levelID, questionID, levels.QuestionInput{
		Prompt: "p", Answers: []levels.AnswerInput{answer("Flag", "x", 5)},
	}); err != nil {
		t.Fatal(err)
	}
	if b, _ := repo.Get(ctx, web); b.InUse {
		t.Fatal("image still in use after the question dropped it")
	}

	if err := repo.Delete(ctx, web); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, web); !errors.Is(err, builds.ErrNotFound) {
		t.Fatalf("Get() after Delete() = %v; want ErrNotFound", err)
	}
	if err := repo.Retry(ctx, web); !errors.Is(err, builds.ErrNotFound) {
		t.Fatalf("Retry() after Delete() = %v; want ErrNotFound", err)
	}
}

func TestTestInProgressFollowsAttempts(t *testing.T) {
	flow := newFlowFixture(t)
	repo := NewBuildRepository(flow.db)
	ctx := context.Background()
	check := func(when string, want bool) {
		t.Helper()
		if got, err := repo.TestInProgress(ctx); err != nil || got != want {
			t.Fatalf("TestInProgress() %s = %v, %v; want %v", when, got, err, want)
		}
	}
	check("before a test", false)
	userID, attemptID := flow.started(t, "ola")
	check("during a test", true)
	if _, err := flow.service.Finish(ctx, userID, attemptID); err != nil {
		t.Fatal(err)
	}
	check("after a test", false)
}
