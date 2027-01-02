package labs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	// maxOutputBytes bounds the output shown for one lab; the end is kept.
	maxOutputBytes = 512 << 10
	// maxLiveLines bounds what is read from a busy container at once.
	maxLiveLines  = 2000
	maxLabsListed = 200
	outputTimeout = 10 * time.Second
)

// Record is one lab as administrators see it.
type Record struct {
	ID             uint64     `json:"id"`
	AttemptID      uint64     `json:"attemptId"`
	Status         string     `json:"status"`
	Student        string     `json:"student"`
	Email          string     `json:"email"`
	RegisterNumber string     `json:"registerNumber"`
	Level          string     `json:"level"`
	QuestionCode   string     `json:"questionCode"`
	Image          string     `json:"image"`
	IP             string     `json:"ip"`
	CreatedAt      time.Time  `json:"createdAt"`
	StoppedAt      *time.Time `json:"stoppedAt"`
	// Error is why the lab could not start.
	Error string `json:"error,omitempty"`
	// HasOutput means there may be output to read: the lab is active, or
	// what it printed was saved.
	HasOutput bool `json:"hasOutput"`
	// LogSaved means the lab has ended and its log can be downloaded.
	LogSaved bool `json:"logSaved"`
}

// Active reports whether a lab with this status may have a container.
func Active(status string) bool {
	switch status {
	case "queued", "provisioning", "running", "stopping":
		return true
	}
	return false
}

// Output is what one lab printed. Each line starts with its UTC time.
type Output struct {
	Text string `json:"text"`
	// Truncated means only the end is included.
	Truncated bool `json:"truncated"`
	// Live means it was read from the lab's container just now.
	Live bool `json:"live"`
	// ExitCode is set when the container still exists but its program has
	// ended, so the lab does not work although it was not removed.
	ExitCode *int `json:"exitCode"`
}

// ContainerState is whether a container's program still runs.
type ContainerState struct {
	Running  bool
	ExitCode int
}

// LiveOutput reads the last lines existing containers printed. It returns
// ErrNotFound when there is no such container.
type LiveOutput interface {
	RecentOutput(ctx context.Context, container string, lines int, w io.Writer) (ContainerState, error)
}

// RecordRepository is the storage the Monitor needs.
type RecordRepository interface {
	// LabRecords lists active labs, then finished ones, newest first. An
	// empty search matches every student.
	LabRecords(ctx context.Context, search string, limit int) ([]Record, error)
	// LabStatus returns ErrNotFound for an unknown lab.
	LabStatus(ctx context.Context, instanceID uint64) (string, error)
	// AttemptRecords lists attempts newest first. An empty search matches
	// every student.
	AttemptRecords(ctx context.Context, search string, limit int) ([]AttemptRecord, error)
	// AttemptRecord returns ErrNotFound for an unknown attempt.
	AttemptRecord(ctx context.Context, attemptID uint64) (AttemptRecord, error)
	// AttemptLabs lists the attempt's labs, oldest first.
	AttemptLabs(ctx context.Context, attemptID uint64) ([]Record, error)
	// AttemptActivity lists the attempt's events and submitted answers.
	AttemptActivity(ctx context.Context, attemptID uint64) ([]Activity, error)
}

// Monitor shows administrators the labs and what they print.
type Monitor struct {
	repo RecordRepository
	live LiveOutput
	logs *LogStore
}

// NewMonitor takes a nil live when the API runs without Docker; saved output
// can still be read.
func NewMonitor(repo RecordRepository, live LiveOutput, logs *LogStore) *Monitor {
	return &Monitor{repo: repo, live: live, logs: logs}
}

func (m *Monitor) List(ctx context.Context, search string) ([]Record, error) {
	records, err := m.repo.LabRecords(ctx, strings.TrimSpace(search), maxLabsListed)
	if err != nil {
		return nil, err
	}
	return records, m.markOutput(records)
}

func (m *Monitor) markOutput(records []Record) error {
	saved, err := m.logs.Saved()
	if err != nil {
		return err
	}
	for i, r := range records {
		records[i].LogSaved = saved[r.ID]
		records[i].HasOutput = saved[r.ID] || Active(r.Status)
	}
	return nil
}

// Output returns what the lab printed: from its container while there is one,
// otherwise from the saved log.
func (m *Monitor) Output(ctx context.Context, instanceID uint64) (Output, error) {
	ctx, cancel := context.WithTimeout(ctx, outputTimeout)
	defer cancel()

	status, err := m.repo.LabStatus(ctx, instanceID)
	if err != nil {
		return Output{}, err
	}
	if Active(status) && m.live != nil {
		tail := &tailBuffer{}
		state, err := m.live.RecentOutput(ctx, ContainerName(instanceID), maxLiveLines, tail)
		if err == nil {
			out := tail.output()
			out.Live = true
			out.Truncated = out.Truncated || tail.lines >= maxLiveLines
			if !state.Running {
				out.ExitCode = &state.ExitCode
			}
			return out, nil
		}
		// Not created yet, or removed a moment ago and so already saved.
		if !errors.Is(err, ErrNotFound) {
			return Output{}, err
		}
	}
	tail := &tailBuffer{}
	if err := m.logs.Read(instanceID, tail); err != nil {
		return Output{}, err
	}
	return tail.output(), nil
}

// tailBuffer keeps the last maxOutputBytes written to it.
type tailBuffer struct {
	data    []byte
	lines   int // written, including those dropped
	dropped bool
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.data = append(t.data, p...)
	t.lines += bytes.Count(p, []byte{'\n'})
	// Trimmed only now and then, so many small writes stay cheap.
	if len(t.data) > 2*maxOutputBytes {
		t.trim()
	}
	return len(p), nil
}

func (t *tailBuffer) trim() {
	if extra := len(t.data) - maxOutputBytes; extra > 0 {
		t.data = append([]byte(nil), t.data[extra:]...)
		t.dropped = true
	}
}

// terminalCodes are the escape sequences programs print for colours.
var terminalCodes = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func (t *tailBuffer) output() Output {
	t.trim()
	data := t.data
	if t.dropped {
		// Start at a whole line.
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			data = data[i+1:]
		}
	}
	text := terminalCodes.ReplaceAllString(strings.ToValidUTF8(string(data), "?"), "")
	text = strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
	return Output{Text: text, Truncated: t.dropped}
}
