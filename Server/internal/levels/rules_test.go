package levels

import (
	"errors"
	"slices"
	"testing"
)

func TestCleanRules(t *testing.T) {
	off, all := AudienceInput{For: ForNobody}, AudienceInput{For: ForAll}
	some := func(ids ...string) AudienceInput { return AudienceInput{For: ForStudents, StudentIDs: ids} }
	for _, tt := range []struct {
		name string
		in   RulesInput
		ok   bool
	}{
		{"both off", RulesInput{off, off}, true},
		{"default for all", RulesInput{all, off}, true},
		{"omit for all but one", RulesInput{some("a"), all}, true},
		{"different students", RulesInput{some("a"), some("b")}, true},
		{"both for all", RulesInput{all, all}, false},
		{"one student in both", RulesInput{some("a", "b"), some("b")}, false},
		{"no students", RulesInput{some(), off}, false},
		{"unknown audience", RulesInput{AudienceInput{For: "x"}, off}, false},
		{"missing", RulesInput{}, false},
	} {
		if _, err := cleanRules(tt.in); (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrInvalidInput)) {
			t.Errorf("%s: cleanRules() = %v; want ok %v", tt.name, err, tt.ok)
		}
	}
	got, _ := cleanRules(RulesInput{some("a", "a"), AudienceInput{For: ForNobody, StudentIDs: []string{"b"}}})
	if !slices.Equal(got.Default.StudentIDs, []string{"a"}) || got.Omit.StudentIDs != nil {
		t.Errorf("cleanRules() = %+v; want repeats and unused lists dropped", got)
	}
}
