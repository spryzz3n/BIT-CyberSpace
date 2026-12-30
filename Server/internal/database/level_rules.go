package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/G6kco/CyberSpace/internal/levels"
)

const (
	ruleDefault = "default"
	ruleOmit    = "omit"
)

func (r *LevelRepository) SetQuestionRules(ctx context.Context, adminID, levelID, questionID uint64, in levels.RulesInput) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	d, err := lockLevel(ctx, tx, levelID)
	if err != nil {
		return err
	}
	if _, err := questionCode(ctx, tx, d.versionID, questionID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM question_rules WHERE question_id = ?`, questionID); err != nil {
		return err
	}
	for _, rule := range []struct {
		action   string
		audience levels.AudienceInput
	}{{ruleDefault, in.Default}, {ruleOmit, in.Omit}} {
		if rule.audience.For == levels.ForAll {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO question_rules (question_id, action, created_by) VALUES (?, ?, ?)`,
				questionID, rule.action, adminID); err != nil {
				return err
			}
		}
		for _, publicID := range rule.audience.StudentIDs {
			// Of either role: someone in a saved rule may have become an
			// administrator since, and is never dealt anything.
			result, err := tx.ExecContext(ctx,
				`INSERT INTO question_rules (question_id, user_id, action, created_by)
                SELECT ?, id, ?, ? FROM users WHERE public_id = ?`,
				questionID, rule.action, adminID, publicID)
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil {
				return err
			} else if n != 1 {
				return fmt.Errorf("%w: one of the chosen students no longer exists", levels.ErrInvalidInput)
			}
		}
	}

	// A draft may still get more questions; publishing checks that enough
	// are left.
	problem, err := dealingProblem(ctx, tx, d, d.status == levels.StatusPublished)
	if err != nil {
		return err
	}
	if problem != "" {
		return fmt.Errorf("%w: %s", levels.ErrInvalidInput, problem)
	}
	return tx.Commit()
}

// dealingProblem explains why the version's rules cannot be met for some
// student, or returns nothing. enough also asks that every student can still
// be dealt a full set.
func dealingProblem(ctx context.Context, tx *sql.Tx, d draft, enough bool) (string, error) {
	var questions int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM assessment_questions
        WHERE assessment_version_id = ? AND parent_question_id IS NULL`, d.versionID).Scan(&questions); err != nil {
		return "", err
	}
	// Rules for everyone (audience 0) come first.
	rows, err := tx.QueryContext(ctx,
		`SELECT r.audience, COALESCE(u.display_name, ''), r.question_id, r.action
        FROM question_rules r
        JOIN assessment_questions q ON q.id = r.question_id
        LEFT JOIN users u ON u.id = r.user_id
        WHERE q.assessment_version_id = ?
        ORDER BY r.audience, r.question_id`, d.versionID)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	everyone := map[uint64]string{}
	own := map[uint64]map[uint64]string{}
	names := map[uint64]string{0: "all students"}
	order := []uint64{0}
	for rows.Next() {
		var audience, questionID uint64
		var name, action string
		if err := rows.Scan(&audience, &name, &questionID, &action); err != nil {
			return "", err
		}
		if audience == 0 {
			everyone[questionID] = action
			continue
		}
		if own[audience] == nil {
			own[audience] = map[uint64]string{}
			names[audience] = name
			order = append(order, audience)
		}
		own[audience][questionID] = action
	}
	if err := rows.Err(); err != nil {
		return "", err
	}

	for _, audience := range order {
		count := map[string]int{}
		for questionID, action := range everyone {
			if own[audience][questionID] == "" {
				count[action]++
			}
		}
		for _, action := range own[audience] {
			count[action]++
		}
		if count[ruleDefault] > d.perAttempt {
			return fmt.Sprintf("%d questions would be default for %s, but each student gets only %d",
				count[ruleDefault], names[audience], d.perAttempt), nil
		}
		if left := questions - count[ruleOmit]; enough && left < d.perAttempt {
			return fmt.Sprintf("only %d question(s) would be left for %s, but each student gets %d",
				left, names[audience], d.perAttempt), nil
		}
	}
	return "", nil
}

// loadRules fills in the rules of a version's questions; index gives each
// question's place in the list.
func (r *LevelRepository) loadRules(ctx context.Context, versionID uint64, questions []levels.Question, index map[uint64]int) error {
	for i := range questions {
		off := levels.Audience{For: levels.ForNobody, Students: []levels.RuleStudent{}}
		questions[i].Rules = levels.Rules{Default: off, Omit: off}
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT r.question_id, r.action, COALESCE(u.public_id, ''), COALESCE(u.display_name, ''),
               COALESCE(u.email, ''), COALESCE(sp.register_number, '')
        FROM question_rules r
        JOIN assessment_questions q ON q.id = r.question_id
        LEFT JOIN users u ON u.id = r.user_id
        LEFT JOIN student_profiles sp ON sp.user_id = u.id
        WHERE q.assessment_version_id = ?
        ORDER BY u.display_name, r.id`, versionID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var questionID uint64
		var action string
		var student levels.RuleStudent
		if err := rows.Scan(&questionID, &action, &student.ID, &student.Name, &student.Email, &student.RegisterNumber); err != nil {
			return err
		}
		i, ok := index[questionID]
		if !ok {
			continue
		}
		audience := &questions[i].Rules.Default
		if action == ruleOmit {
			audience = &questions[i].Rules.Omit
		}
		if student.ID == "" {
			audience.For = levels.ForAll
			continue
		}
		audience.For = levels.ForStudents
		audience.Students = append(audience.Students, student)
	}
	return rows.Err()
}
