package materials

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/assessments"
)

const (
	maxNumber              = 999
	maxTitleLength         = 200
	maxPrerequisitesLength = 1000
	maxDescriptionLength   = 10000
	maxURLLength           = 2048
)

var (
	sections = []string{"official", "tips", "extra"}
	kinds    = []string{"video", "document", "practice"}
)

// Service applies the library's rules over storage.
type Service struct {
	repo    Repository
	auditor Auditor
	logger  *zap.Logger
}

func NewService(repo Repository, auditor Auditor, logger *zap.Logger) *Service {
	return &Service{repo: repo, auditor: auditor, logger: logger}
}

// Library is what a student sees: published levels and their own progress.
func (s *Service) Library(ctx context.Context, userID uint64) ([]Level, error) {
	return s.repo.Levels(ctx, userID, true)
}

// All is what an administrator sees, drafts included.
func (s *Service) All(ctx context.Context, userID uint64) ([]Level, error) {
	return s.repo.Levels(ctx, userID, false)
}

func (s *Service) SetCompleted(ctx context.Context, userID, materialID uint64, completed bool) error {
	return s.repo.SetCompleted(ctx, userID, materialID, completed)
}

func (s *Service) CreateLevel(ctx context.Context, actor assessments.Actor, in LevelInput) error {
	in, err := cleanLevel(in)
	var id uint64
	if err == nil {
		id, err = s.repo.CreateLevel(ctx, in)
	}
	s.audit(ctx, actor, "material_level.create", "material_level", id, in, err)
	return err
}

func (s *Service) UpdateLevel(ctx context.Context, actor assessments.Actor, levelID uint64, in LevelInput) error {
	in, err := cleanLevel(in)
	if err == nil {
		err = s.repo.UpdateLevel(ctx, levelID, in)
	}
	s.audit(ctx, actor, "material_level.update", "material_level", levelID, in, err)
	return err
}

func (s *Service) DeleteLevel(ctx context.Context, actor assessments.Actor, levelID uint64) error {
	err := s.repo.DeleteLevel(ctx, levelID)
	s.audit(ctx, actor, "material_level.delete", "material_level", levelID, nil, err)
	return err
}

func (s *Service) CreateMaterial(ctx context.Context, actor assessments.Actor, levelID uint64, in MaterialInput) error {
	in, err := cleanMaterial(in)
	var id uint64
	if err == nil {
		id, err = s.repo.CreateMaterial(ctx, levelID, in)
	}
	s.audit(ctx, actor, "material.create", "material", id, in, err)
	return err
}

func (s *Service) UpdateMaterial(ctx context.Context, actor assessments.Actor, materialID uint64, in MaterialInput) error {
	in, err := cleanMaterial(in)
	if err == nil {
		err = s.repo.UpdateMaterial(ctx, materialID, in)
	}
	s.audit(ctx, actor, "material.update", "material", materialID, in, err)
	return err
}

func (s *Service) DeleteMaterial(ctx context.Context, actor assessments.Actor, materialID uint64) error {
	err := s.repo.DeleteMaterial(ctx, materialID)
	s.audit(ctx, actor, "material.delete", "material", materialID, nil, err)
	return err
}

func cleanLevel(in LevelInput) (LevelInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Prerequisites = strings.TrimSpace(in.Prerequisites)
	in.Description = strings.TrimSpace(in.Description)
	switch {
	case in.Number < 1 || in.Number > maxNumber:
		return in, fmt.Errorf("%w: the level number must be between 1 and %d", ErrInvalidInput, maxNumber)
	case in.Title == "":
		return in, fmt.Errorf("%w: enter a title", ErrInvalidInput)
	}
	return in, errors.Join(
		atMost("the title", in.Title, maxTitleLength),
		atMost("the prerequisites", in.Prerequisites, maxPrerequisitesLength),
		atMost("the syllabus", in.Description, maxDescriptionLength))
}

func cleanMaterial(in MaterialInput) (MaterialInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.URL = strings.TrimSpace(in.URL)
	switch {
	case !slices.Contains(sections, in.Section):
		return in, fmt.Errorf("%w: choose a section", ErrInvalidInput)
	case !slices.Contains(kinds, in.Kind):
		return in, fmt.Errorf("%w: choose a type", ErrInvalidInput)
	case in.Title == "":
		return in, fmt.Errorf("%w: enter a title", ErrInvalidInput)
	}
	// Students click these links, so only web addresses are accepted, never
	// "javascript:" or similar.
	link, err := url.Parse(in.URL)
	if err != nil || (link.Scheme != "https" && link.Scheme != "http") || link.Hostname() == "" {
		return in, fmt.Errorf("%w: the link must start with https:// or http://", ErrInvalidInput)
	}
	return in, errors.Join(
		atMost("the title", in.Title, maxTitleLength),
		atMost("the link", in.URL, maxURLLength))
}

func atMost(what, value string, limit int) error {
	if utf8.RuneCountInString(value) > limit {
		return fmt.Errorf("%w: %s can have at most %d characters", ErrInvalidInput, what, limit)
	}
	return nil
}

func (s *Service) audit(ctx context.Context, actor assessments.Actor, action, entity string, id uint64, after any, err error) {
	outcome := "success"
	if err != nil {
		outcome = "failure"
		after = map[string]string{"error": err.Error()}
	}
	entry := assessments.AuditEntry{Actor: actor, Action: action, Outcome: outcome, EntityType: entity, After: after}
	if id != 0 {
		entry.EntityID = strconv.FormatUint(id, 10)
	}
	if auditErr := s.auditor.Audit(ctx, entry); auditErr != nil {
		s.logger.Error("Audit write failed", zap.String("action", action), zap.Error(auditErr))
	}
}

// Message is the user-facing text for a materials error.
func Message(err error) string {
	for _, known := range []error{ErrInvalidInput, ErrConflict} {
		if errors.Is(err, known) {
			text := strings.TrimPrefix(err.Error(), known.Error()+": ")
			return strings.ToUpper(text[:1]) + text[1:] + "."
		}
	}
	if errors.Is(err, ErrNotFound) {
		return "This level or material no longer exists."
	}
	return "Something went wrong. Try again."
}
