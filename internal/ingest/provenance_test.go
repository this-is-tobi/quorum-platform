package ingest

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
)

// A run says how it reached the platform: a CI job's submit token makes one of the provenance ci, with the claims the
// token carried and no uploader, and a person's session, or a token held in a person's name, makes an upload and names the
// person. The claims of a run that is no CI's are never kept, whatever the scope beside the person says.
func TestProvenanceOfARunIsWhoSentIt(t *testing.T) {
	person := uuid.New()
	claims := json.RawMessage(`{"repository":"example/project"}`)

	for _, tc := range []struct {
		name       string
		principal  authn.Principal
		provenance string
		uploader   *uuid.UUID
		claims     string
	}{
		{"a CI job's scope", authn.Principal{Name: "CI of example/project", Scope: &authn.Scope{Claims: claims}}, "ci", nil, string(claims)},
		{"a person's scope", authn.Principal{ID: person, Scope: &authn.Scope{Claims: claims}}, "upload", &person, ""},
		{"no scope", authn.Principal{ID: person}, "upload", &person, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provenance, uploader, kept := provenanceOf(tc.principal)

			if provenance != tc.provenance {
				t.Errorf("provenance %q, want %q", provenance, tc.provenance)
			}
			if (uploader == nil) != (tc.uploader == nil) || uploader != nil && *uploader != *tc.uploader {
				t.Errorf("uploader %v, want %v", uploader, tc.uploader)
			}
			if string(kept) != tc.claims {
				t.Errorf("claims %q, want %q", kept, tc.claims)
			}
		})
	}
}
