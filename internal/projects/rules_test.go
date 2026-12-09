package projects

import (
	"reflect"
	"testing"
)

// A change is held to the rules an addition is held to. A struct tag cannot name a constant, so the two sets of
// tags are written apart and this holds them to the same words, which a rule changed in one alone breaks.
func TestAChangeIsHeldToTheRulesOfAnAddition(t *testing.T) {
	added := reflect.TypeFor[createInput]().Field(0).Type
	changed := reflect.TypeFor[ProjectChange]()

	for _, field := range []string{"Name", "DefaultBranch"} {
		from, _ := added.FieldByName(field)
		to, found := changed.FieldByName(field)
		if !found {
			t.Fatalf("a change has no field %s", field)
		}
		for _, rule := range []string{"minLength", "maxLength", "pattern", "patternDescription"} {
			if from.Tag.Get(rule) != to.Tag.Get(rule) {
				t.Errorf("%s's %s is %q in a change and %q in an addition", field, rule, to.Tag.Get(rule), from.Tag.Get(rule))
			}
		}
		if to.Tag.Get("pattern") == "" {
			t.Errorf("%s has no pattern in a change", field)
		}
	}
	if _, found := changed.FieldByName("Slug"); found {
		t.Error("a change names a slug: it is never changed")
	}
}
