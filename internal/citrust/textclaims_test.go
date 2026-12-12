package citrust

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// A claim Claims carries as text is refused when it holds a NUL, before any key is asked for, and what is refused is the
// list textClaims names. A claim added to Claims and left out of the list would reach the database's refusal of a NUL as
// a failure of the platform's, so each text field of Claims is held to the list, and a field the test cannot name by
// its claim is a failure that asks for it to be named.
func TestEveryTextClaimOfClaimsIsHeldToTheNULRefusal(t *testing.T) {
	registered := map[string]string{"Issuer": "iss", "Subject": "sub", "JTI": "jti"}
	// Claims calls workflow_ref Workflow, and no other field is named other than the GitHub claim's own.
	renamed := map[string]string{"Workflow": "WorkflowRef"}
	github := map[string]string{}
	for field := range reflect.TypeFor[githubClaims]().Fields() {
		if field.Type.Kind() == reflect.String {
			github[field.Name], _, _ = strings.Cut(field.Tag.Get("json"), ",")
		}
	}

	for field := range reflect.TypeFor[Claims]().Fields() {
		if field.Type.Kind() != reflect.String {
			continue
		}
		claim := registered[field.Name]
		if claim == "" {
			name := field.Name
			if other, found := renamed[name]; found {
				name = other
			}
			claim = github[name]
		}
		switch {
		case claim == "":
			t.Errorf("Claims.%s is text and the test does not know its claim: name it in the test, and in textClaims", field.Name)
		case !slices.Contains(textClaims, claim):
			t.Errorf("Claims.%s is the claim %q, which textClaims does not list: a NUL in it is no refusal", field.Name, claim)
		}
	}
	for field, claim := range github {
		if !slices.Contains(textClaims, claim) {
			t.Errorf("the GitHub claim %q (%s) is text and textClaims does not list it", claim, field)
		}
	}
}
