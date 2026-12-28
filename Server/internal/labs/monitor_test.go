package labs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
)

type fakeRecords struct {
	records []Record
	search  string
}

func (f *fakeRecords) LabRecords(_ context.Context, search string, _ int) ([]Record, error) {
	f.search = search
	return f.records, nil
}

func (f *fakeRecords) LabStatus(_ context.Context, id uint64) (string, error) {
	for _, r := range f.records {
		if r.ID == id {
			return r.Status, nil
		}
	}
	return "", ErrNotFound
}

type fakeLive struct {
	text  map[string]string
	state ContainerState
	err   error
}

func (f *fakeLive) RecentOutput(_ context.Context, container string, _ int, w io.Writer) (ContainerState, error) {
	if f.err != nil {
		return ContainerState{}, f.err
	}
	text, ok := f.text[container]
	if !ok {
		return ContainerState{}, ErrNotFound
	}
	_, err := io.WriteString(w, text)
	return f.state, err
}

func newTestMonitor(t *testing.T, live LiveOutput) (*Monitor, *fakeRecords, *LogStore) {
	t.Helper()
	store := NewLogStore(t.TempDir(), time.Hour, zap.NewNop())
	for id, at := range map[int][]time.Duration{70: {0}, 7: {time.Minute, 0}} {
		for _, offset := range at {
			text := fmt.Sprintf("lab %d after %s\n", id, offset)
			if err := store.Save(fmt.Sprintf("cyberspace-lab-%d", id), createdAt.Add(offset), writes(text)); err != nil {
				t.Fatal(err)
			}
		}
	}
	repo := &fakeRecords{records: []Record{
		{ID: 90, Status: "running"}, {ID: 80, Status: "stopped"}, {ID: 70, Status: "stopped"}, {ID: 7, Status: "failed"},
	}}
	return NewMonitor(repo, live, store), repo, store
}

func TestMonitorListTellsWhichLabsHaveOutput(t *testing.T) {
	monitor, repo, _ := newTestMonitor(t, nil)
	records, err := monitor.List(context.Background(), "  asha ")
	if err != nil {
		t.Fatal(err)
	}
	got := map[uint64]bool{}
	for _, r := range records {
		got[r.ID] = r.HasOutput
	}
	if repo.search != "asha" || !got[90] || got[80] || !got[70] || !got[7] {
		t.Fatalf("search %q, output = %v", repo.search, got)
	}
}

func TestMonitorOutput(t *testing.T) {
	live := &fakeLive{
		text:  map[string]string{"cyberspace-lab-90": "\x1b[32mready\x1b[0m\r\n"},
		state: ContainerState{Running: true},
	}
	monitor, repo, _ := newTestMonitor(t, live)
	output := func(id uint64) Output {
		t.Helper()
		out, err := monitor.Output(context.Background(), id)
		if err != nil {
			t.Fatalf("Output(%d) error = %v", id, err)
		}
		return out
	}

	if out := output(90); out.Text != "ready\n" || !out.Live || out.ExitCode != nil || out.Truncated {
		t.Fatalf("live output = %+v", out)
	}
	live.state = ContainerState{ExitCode: 3}
	if out := output(90); out.ExitCode == nil || *out.ExitCode != 3 {
		t.Fatalf("output of an ended program = %+v", out)
	}
	live.text["cyberspace-lab-90"] = strings.Repeat("x\n", maxLiveLines)
	if out := output(90); !out.Truncated {
		t.Fatal("a full tail was not reported as truncated")
	}

	// Lab 7 must not pick up lab 70's file; its retries come oldest first.
	want := "--- container 1 of 2 ---\nlab 7 after 0s\n--- container 2 of 2 ---\nlab 7 after 1m0s\n"
	if out := output(7); out.Text != want || out.Live {
		t.Fatalf("saved output = %+v", out)
	}
	if out := output(80); out.Text != "" || out.Live {
		t.Fatalf("output of a silent lab = %+v", out)
	}

	// A lab whose container was just removed is read from its saved log.
	repo.records[2].Status = "stopping"
	if out := output(70); out.Text != "lab 70 after 0s\n" || out.Live {
		t.Fatalf("output after removal = %+v", out)
	}

	if _, err := monitor.Output(context.Background(), 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Output(unknown) error = %v", err)
	}
	live.err = errors.New("docker is down")
	if _, err := monitor.Output(context.Background(), 90); !errors.Is(err, live.err) {
		t.Fatalf("Output() error = %v; want Docker's", err)
	}
}

func TestMonitorKeepsTheEndOfLongOutput(t *testing.T) {
	monitor, _, store := newTestMonitor(t, nil)
	err := store.Save("cyberspace-lab-80", createdAt, func(w io.Writer) error {
		for i := range 200_000 {
			if _, err := fmt.Fprintf(w, "line %d\n", i); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := monitor.Output(context.Background(), 80)
	if err != nil || !out.Truncated || len(out.Text) > maxOutputBytes ||
		!strings.HasPrefix(out.Text, "line ") || !strings.HasSuffix(out.Text, "line 199999\n") {
		t.Fatalf("Output() = %d bytes, truncated %v, %v", len(out.Text), out.Truncated, err)
	}
}
