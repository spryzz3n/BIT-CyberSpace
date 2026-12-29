package levels

import (
	"context"

	"github.com/G6kco/CyberSpace/internal/assessments"
)

// Whom a rule applies to.
const (
	ForNobody   = "off"
	ForAll      = "all"
	ForStudents = "students"
)

// maxRuleStudents bounds one rule's list of students.
const maxRuleStudents = 1000

// Rules are the exceptions to dealing a question at random. Default always
// deals it, Omit never does. A student named in one is not affected by the
// other being set for everyone.
type Rules struct {
	Default Audience `json:"default"`
	Omit    Audience `json:"omit"`
}

// Audience is whom a rule applies to; Students is set for ForStudents.
type Audience struct {
	For      string        `json:"for"`
	Students []RuleStudent `json:"students"`
}

type RuleStudent struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Email          string `json:"email"`
	RegisterNumber string `json:"registerNumber"`
}

// RulesInput replaces a question's rules.
type RulesInput struct {
	Default AudienceInput `json:"default"`
	Omit    AudienceInput `json:"omit"`
}

type AudienceInput struct {
	For string `json:"for"`
	// StudentIDs are public IDs, used for ForStudents.
	StudentIDs []string `json:"studentIds"`
}

// SetQuestionRules changes who is dealt a question. It is allowed on a
// published level too: the question itself does not change, and rules apply
// to tests started from then on.
func (s *Service) SetQuestionRules(ctx context.Context, actor assessments.Actor, levelID, questionID uint64, in RulesInput) error {
	in, err := cleanRules(in)
	if err == nil {
		err = s.repo.SetQuestionRules(ctx, actor.UserID, levelID, questionID, in)
	}
	s.audit(ctx, actor, "question.rules", levelID, map[string]any{"questionId": questionID, "rules": in}, err)
	return err
}

func cleanRules(in RulesInput) (RulesInput, error) {
	named := map[string]bool{}
	for _, a := range []*AudienceInput{&in.Default, &in.Omit} {
		switch a.For {
		case ForNobody, ForAll:
			a.StudentIDs = nil
			continue
		case ForStudents:
		default:
			return in, invalid("choose nobody, all students or specific students")
		}
		var ids []string
		seen := map[string]bool{}
		for _, id := range a.StudentIDs {
			if seen[id] {
				continue
			}
			if named[id] {
				return in, invalid("a student cannot have the question both as default and omitted")
			}
			seen[id] = true
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			return in, invalid("choose at least one student")
		}
		if len(ids) > maxRuleStudents {
			return in, invalid("choose at most %d students", maxRuleStudents)
		}
		for id := range seen {
			named[id] = true
		}
		a.StudentIDs = ids
	}
	if in.Default.For == ForAll && in.Omit.For == ForAll {
		return in, invalid("a question cannot be both default and omitted for all students")
	}
	return in, nil
}
