package labs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func (f *fakeRecords) AttemptRecords(_ context.Context, search string, _ int) ([]AttemptRecord, error) {
	f.search = search
	return []AttemptRecord{{ID: 1, LabIDs: []uint64{7, 70, 80}}, {ID: 2}}, nil
}

func (f *fakeRecords) AttemptRecord(_ context.Context, id uint64) (AttemptRecord, error) {
	if id != 1 {
		return AttemptRecord{}, ErrNotFound
	}
	return AttemptRecord{ID: 1, LabIDs: []uint64{7, 70, 80}}, nil
}

func (f *fakeRecords) AttemptLabs(context.Context, uint64) ([]Record, error) {
	stopped := createdAt.Add(time.Hour)
	return []Record{
		{ID: 7, Status: "failed", QuestionCode: "a", CreatedAt: createdAt.Add(time.Second), StoppedAt: &stopped, Error: "no image"},
		{ID: 80, Status: "stopped", QuestionCode: "b", CreatedAt: createdAt.Add(time.Second), StoppedAt: &stopped},
	}, nil
}

func (f *fakeRecords) AttemptActivity(context.Context, uint64) ([]Activity, error) {
	return []Activity{{At: createdAt, Type: "started"}, {At: createdAt.Add(time.Minute), Type: ActivityAnswer}}, nil
}

func TestMonitorAttempts(t *testing.T) {
	monitor, repo, _ := newTestMonitor(t, nil)
	ctx := context.Background()
	list, err := monitor.Attempts(ctx, " asha ")
	if err != nil || repo.search != "asha" || list[0].Labs != 3 || list[0].SavedLogs != 2 || list[1].Labs != 0 {
		t.Fatalf("Attempts() = %+v, %v; search %q", list, err, repo.search)
	}

	got, err := monitor.Attempt(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, a := range got.Activity {
		order = append(order, a.Type+a.Question+a.Detail)
	}
	want := []string{"started", "lab_starteda", "lab_startedb", "answer", "lab_failedano image", "lab_stoppedb"}
	for i := range want {
		if len(order) != len(want) || order[i] != want[i] {
			t.Fatalf("activity = %v; want %v", order, want)
		}
	}
	if !got.LabRecords[0].LogSaved || got.LabRecords[1].LogSaved || got.LabRecords[1].HasOutput {
		t.Fatalf("labs = %+v; want only lab 7 with a log", got.LabRecords)
	}
	if _, err := monitor.Attempt(ctx, 9); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Attempt(unknown) = %v", err)
	}
}
