package labs

import (
	"context"
	"io"
	"slices"
	"strings"
	"time"
)

const maxAttemptsListed = 200

// AttemptRecord is one attempt in the log analysis list.
type AttemptRecord struct {
	ID             uint64     `json:"id"`
	StudentID      string     `json:"studentId"`
	Student        string     `json:"student"`
	Email          string     `json:"email"`
	RegisterNumber string     `json:"registerNumber"`
	Level          string     `json:"level"`
	Status         string     `json:"status"`
	Result         string     `json:"result"`
	Score          float64    `json:"score"`
	MaxScore       float64    `json:"maxScore"`
	StartedAt      *time.Time `json:"startedAt"`
	EndedAt        *time.Time `json:"endedAt"`
	// Submissions counts answers sent, Correct those that were right.
	Submissions int `json:"submissions"`
	Correct     int `json:"correct"`
	// Labs counts the attempt's labs, SavedLogs those with a saved log.
	Labs      int      `json:"labs"`
	SavedLogs int      `json:"savedLogs"`
	LabIDs    []uint64 `json:"-"`
}

// Activity types besides the attempt's own events ("started", "submitted",
// "expired", ...).
const (
	ActivityAnswer     = "answer"
	ActivityLabStarted = "lab_started"
	ActivityLabStopped = "lab_stopped"
	ActivityLabFailed  = "lab_failed"
)

// Activity is one thing that happened during an attempt. Submitted answers
// are stored only as digests, so what was typed is not known.
type Activity struct {
	At   time.Time `json:"at"`
	Type string    `json:"type"`
	// By is who caused an attempt event, empty when the server did.
	By string `json:"by,omitempty"`
	// Question is the code of the question concerned.
	Question string `json:"question,omitempty"`
	// Detail is the answer's prompt, a reason, or why a lab failed.
	Detail  string  `json:"detail,omitempty"`
	Correct bool    `json:"correct"`
	Points  float64 `json:"points"`
}

// AttemptLog is everything recorded about one attempt. Each lab's output is
// read separately.
type AttemptLog struct {
	AttemptRecord
	Activity   []Activity `json:"activity"`
	LabRecords []Record   `json:"labRecords"`
}

// Attempts lists the newest attempts whose student matches search.
func (m *Monitor) Attempts(ctx context.Context, search string) ([]AttemptRecord, error) {
	attempts, err := m.repo.AttemptRecords(ctx, strings.TrimSpace(search), maxAttemptsListed)
	if err != nil {
		return nil, err
	}
	return attempts, m.countLogs(attempts)
}

// Attempt returns one attempt with its activity, oldest first, and its labs.
func (m *Monitor) Attempt(ctx context.Context, attemptID uint64) (AttemptLog, error) {
	record, err := m.repo.AttemptRecord(ctx, attemptID)
	if err != nil {
		return AttemptLog{}, err
	}
	one := []AttemptRecord{record}
	if err := m.countLogs(one); err != nil {
		return AttemptLog{}, err
	}
	out := AttemptLog{AttemptRecord: one[0]}
	if out.LabRecords, err = m.repo.AttemptLabs(ctx, attemptID); err != nil {
		return AttemptLog{}, err
	}
	if err := m.markOutput(out.LabRecords); err != nil {
		return AttemptLog{}, err
	}
	if out.Activity, err = m.repo.AttemptActivity(ctx, attemptID); err != nil {
		return AttemptLog{}, err
	}
	for _, lab := range out.LabRecords {
		out.Activity = append(out.Activity, Activity{At: lab.CreatedAt, Type: ActivityLabStarted, Question: lab.QuestionCode})
		if lab.StoppedAt != nil {
			end := Activity{At: *lab.StoppedAt, Type: ActivityLabStopped, Question: lab.QuestionCode}
			if lab.Status == "failed" {
				end.Type, end.Detail = ActivityLabFailed, lab.Error
			}
			out.Activity = append(out.Activity, end)
		}
	}
	slices.SortStableFunc(out.Activity, func(a, b Activity) int { return a.At.Compare(b.At) })
	return out, nil
}

// WriteLog writes the whole saved log of a lab to what open returns. open is
// not called, and ErrNotFound returned, when nothing is saved.
func (m *Monitor) WriteLog(instanceID uint64, open func() io.Writer) error {
	saved, err := m.logs.Saved()
	if err != nil {
		return err
	}
	if !saved[instanceID] {
		return ErrNotFound
	}
	return m.logs.Read(instanceID, open())
}

func (m *Monitor) countLogs(attempts []AttemptRecord) error {
	saved, err := m.logs.Saved()
	if err != nil {
		return err
	}
	for i := range attempts {
		attempts[i].Labs = len(attempts[i].LabIDs)
		for _, id := range attempts[i].LabIDs {
			if saved[id] {
				attempts[i].SavedLogs++
			}
		}
	}
	return nil
}
