package database

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/G6kco/CyberSpace/internal/labs"
)

func TestAttemptLog(t *testing.T) {
	f := newFlowFixture(t)
	ctx := context.Background()
	repo := NewLabRepository(f.db)
	asha, first := f.started(t, "asha")
	wireshark := f.dealt(t, asha, first, "wireshark")
	if _, err := f.service.Submit(ctx, asha, first, wireshark.Flags[0].ID, "wrong"); err != nil {
		t.Fatal(err)
	}
	f.solveAll(t, asha, first)
	if _, err := f.service.Finish(ctx, asha, first); err != nil {
		t.Fatal(err)
	}
	_, second := f.started(t, "ravi")

	all, err := repo.AttemptRecords(ctx, "", 10)
	if err != nil || len(all) != 2 || all[0].ID != second || all[1].ID != first {
		t.Fatalf("AttemptRecords() = %+v, %v; want the newest first", all, err)
	}
	if a := all[1]; a.Student == "" || a.RegisterNumber != "REG-asha" || a.Level != "Level 1" || a.Result != "passed" ||
		a.StartedAt == nil || a.EndedAt == nil || a.Submissions != a.Correct+1 || a.Correct == 0 || a.Score != a.MaxScore {
		t.Fatalf("finished attempt = %+v", a)
	}
	for search, want := range map[string]int{"REG-asha": 1, "nobody": 0, "%": 0} {
		if got, err := repo.AttemptRecords(ctx, search, 10); err != nil || len(got) != want {
			t.Fatalf("AttemptRecords(%q) = %d, %v; want %d", search, len(got), err, want)
		}
	}

	record, err := repo.AttemptRecord(ctx, first)
	if err != nil || record.ID != first {
		t.Fatalf("AttemptRecord() = %+v, %v", record, err)
	}
	if _, err := repo.AttemptRecord(ctx, 999999); !errors.Is(err, labs.ErrNotFound) {
		t.Fatalf("AttemptRecord(unknown) = %v", err)
	}

	activity, err := repo.AttemptActivity(ctx, first)
	if err != nil || len(activity) != record.Submissions+2 {
		t.Fatalf("AttemptActivity() = %+v, %v; want the answers, the start and the end", activity, err)
	}
	if a := activity[0]; a.Type != "started" || a.By == "" {
		t.Fatalf("first = %+v; want the start, by the administrator", a)
	}
	if a := activity[1]; a.Type != labs.ActivityAnswer || a.Correct || a.Question != wireshark.Code || a.Detail == "" {
		t.Fatalf("second = %+v; want the wrong answer", a)
	}
	if a := activity[len(activity)-1]; a.Type != "submitted" {
		t.Fatalf("last = %+v; want the end", a)
	}
	if other, err := repo.AttemptActivity(ctx, second); err != nil || len(other) != 1 {
		t.Fatalf("the other attempt's activity = %+v, %v; want only its start", other, err)
	}
}

func TestAttemptLabs(t *testing.T) {
	f := newLabFixture(t, "192.168.20.130", "192.168.20.131")
	ctx := context.Background()
	deadline := time.Now().UTC().Add(time.Hour)
	attemptID := f.attempt(t, deadline)
	lab := f.provision(t, attemptID)
	f.provision(t, f.attempt(t, deadline))

	got, err := f.repo.AttemptLabs(ctx, attemptID)
	if err != nil || len(got) != 1 || got[0].ID != lab {
		t.Fatalf("AttemptLabs() = %+v, %v; want only lab %d", got, err, lab)
	}
	record, err := f.repo.AttemptRecord(ctx, attemptID)
	if err != nil || len(record.LabIDs) != 1 || record.LabIDs[0] != lab {
		t.Fatalf("AttemptRecord() = %+v, %v", record, err)
	}
}
