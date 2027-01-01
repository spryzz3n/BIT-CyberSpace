package database

import (
	"context"
	"errors"
	"testing"

	"github.com/G6kco/CyberSpace/internal/levels"
	"github.com/G6kco/CyberSpace/internal/materials"
)

func TestLearningMaterials(t *testing.T) {
	f := newBuilderFixture(t, 0)
	ctx := context.Background()
	repo := NewMaterialRepository(f.flow.db)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	list := func(userID uint64, publishedOnly bool, want int) []materials.Level {
		t.Helper()
		got, err := repo.Levels(ctx, userID, publishedOnly)
		if err != nil || len(got) != want {
			t.Fatalf("Levels() = %+v, %v; want %d levels", got, err, want)
		}
		return got
	}

	// A test level appears in no library, and the reverse.
	testLevel := f.level(t, 1, 50)
	list(1, false, 0)

	third, err := repo.CreateLevel(ctx, materials.LevelInput{Number: 3, Title: "Third"})
	must(err)
	first, err := repo.CreateLevel(ctx, materials.LevelInput{Number: 1, Title: "First", Published: true})
	must(err)
	if _, err := repo.CreateLevel(ctx, materials.LevelInput{Number: 1, Title: "Again"}); !errors.Is(err, materials.ErrConflict) {
		t.Fatalf("a repeated number = %v; want ErrConflict", err)
	}
	if err := repo.UpdateLevel(ctx, third, materials.LevelInput{Number: 1, Title: "Third"}); !errors.Is(err, materials.ErrConflict) {
		t.Fatalf("changing to a taken number = %v; want ErrConflict", err)
	}
	if all, err := f.levels.List(ctx); err != nil || len(all) != 1 || all[0].ID != testLevel {
		t.Fatalf("test levels = %+v, %v; want only the one built", all, err)
	}

	link := materials.MaterialInput{Section: "extra", Kind: "video", Title: "Extra", URL: "https://example.com/e"}
	_, err = repo.CreateMaterial(ctx, first, link)
	must(err)
	link.Section, link.Title = "official", "Official"
	official, err := repo.CreateMaterial(ctx, first, link)
	must(err)
	hidden, err := repo.CreateMaterial(ctx, third, link)
	must(err)
	if _, err := repo.CreateMaterial(ctx, 999999, link); !errors.Is(err, materials.ErrNotFound) {
		t.Fatalf("adding to a missing level = %v; want ErrNotFound", err)
	}

	// Progress is each student's own, repeatable, and only for what they see.
	asha, _ := f.flow.student(t, "asha")
	ravi, _ := f.flow.student(t, "ravi")
	must(repo.SetCompleted(ctx, asha, official, true))
	must(repo.SetCompleted(ctx, asha, official, true))
	must(repo.SetCompleted(ctx, ravi, official, false))
	if err := repo.SetCompleted(ctx, asha, hidden, true); !errors.Is(err, materials.ErrNotFound) {
		t.Fatalf("marking a draft's material = %v; want ErrNotFound", err)
	}
	got := list(asha, true, 1)[0].Materials
	if len(got) != 2 || got[0].ID != official || !got[0].Completed || got[1].Completed {
		t.Fatalf("asha sees %+v; want the official one first and done", got)
	}
	if list(ravi, true, 1)[0].Materials[0].Completed {
		t.Fatal("ravi was given asha's progress")
	}

	// Editing keeps progress, and saving without a change is not an error.
	link.Title = "Renamed"
	must(repo.UpdateMaterial(ctx, official, link))
	must(repo.UpdateMaterial(ctx, official, link))
	if m := list(asha, true, 1)[0].Materials[0]; m.Title != "Renamed" || !m.Completed {
		t.Fatalf("after an edit = %+v", m)
	}
	must(repo.SetCompleted(ctx, asha, official, false))
	if list(asha, true, 1)[0].Materials[0].Completed {
		t.Fatal("the mark was not removed")
	}

	// Deleting a level takes its materials and marks, and no test level.
	must(repo.SetCompleted(ctx, asha, official, true))
	must(repo.DeleteLevel(ctx, first))
	if err := repo.DeleteMaterial(ctx, official); !errors.Is(err, materials.ErrNotFound) {
		t.Fatalf("material of a deleted level = %v; want ErrNotFound", err)
	}
	must(repo.DeleteMaterial(ctx, hidden))
	if left := list(asha, false, 1); left[0].ID != third || len(left[0].Materials) != 0 {
		t.Fatalf("left = %+v", left)
	}
	must(f.levels.Delete(ctx, f.flow.admin, testLevel))
	if _, err := f.levels.Get(ctx, testLevel); !errors.Is(err, levels.ErrNotFound) {
		t.Fatalf("deleted test level = %v", err)
	}
	list(asha, false, 1)
}
