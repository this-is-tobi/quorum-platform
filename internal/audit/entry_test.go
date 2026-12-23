package audit_test

import (
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/audit"
)

func unhex(t *testing.T, text string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The two entries of docs/30-security/40-the-audit-trail.md, whose hashes were computed apart from this code: what a reader who
// checks a chain with their own tool holds theirs to.
func TestTheHashOfTheVectors(t *testing.T) {
	person := uuid.MustParse("0b8f6a52-7f0e-4c1a-9a55-3f6d2b1c4e70")
	first := audit.Recorded{
		Seq: 1,
		At:  time.Date(2026, 1, 2, 4, 4, 5, 6000, time.FixedZone("an hour east", 3600)),
		Entry: audit.Entry{
			Actor: audit.Actor{Type: audit.Person, ID: person}, Action: audit.MemberRoleChanged,
			ObjectType: "person", ObjectID: "7c1d2e3f-4a5b-4c6d-8e7f-901a2b3c4d5e",
			Detail: map[string]any{"from": "viewer", "to": "admin"},
		},
	}
	second := audit.Recorded{
		Seq: 2,
		At:  time.Date(2026, 1, 2, 3, 5, 0, 0, time.UTC),
		Entry: audit.Entry{
			Actor: audit.Actor{Type: audit.Rule}, Action: audit.RulesApplied, ObjectType: "run", ObjectID: "12",
			Project: uuid.MustParse("5f0c9d1e-2b3a-4d5c-8f6e-7a8b9c0d1e2f"),
			Detail:  map[string]any{"resolved": 3, "unsuppressed": 0},
		},
		Prev: audit.Hash(unhex(t, "420fcb17d34cbac35be9976da3bb61548755e19dc64ec974847c449cd76bb64d")),
	}

	page, err := os.ReadFile("../../docs/30-security/40-the-audit-trail.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		entry           audit.Recorded
		canonical, hash string
	}{
		{
			first,
			`{"action":"member.role-changed","actor":{"id":"0b8f6a52-7f0e-4c1a-9a55-3f6d2b1c4e70","type":"person"},` +
				`"at":"2026-01-02T03:04:05.000006Z","detail":{"from":"viewer","to":"admin"},` +
				`"object":{"id":"7c1d2e3f-4a5b-4c6d-8e7f-901a2b3c4d5e","type":"person"},` +
				`"prev":"0000000000000000000000000000000000000000000000000000000000000000","project":null,"seq":1,"v":1}`,
			"420fcb17d34cbac35be9976da3bb61548755e19dc64ec974847c449cd76bb64d",
		},
		{
			second,
			`{"action":"rules.applied","actor":{"id":null,"type":"rule"},"at":"2026-01-02T03:05:00.000000Z",` +
				`"detail":{"resolved":3,"unsuppressed":0},"object":{"id":"12","type":"run"},` +
				`"prev":"420fcb17d34cbac35be9976da3bb61548755e19dc64ec974847c449cd76bb64d",` +
				`"project":"5f0c9d1e-2b3a-4d5c-8f6e-7a8b9c0d1e2f","seq":2,"v":1}`,
			"952e2d455bebf1d15bf606b62ff0514b65df04962cb737dc1067c8671fb886a8",
		},
	} {
		canonical, err := tc.entry.Canonical()
		if err != nil || string(canonical) != tc.canonical {
			t.Errorf("entry %d is written\n%s (%v)\nwant\n%s", tc.entry.Seq, canonical, err, tc.canonical)
		}
		sum, err := tc.entry.Sum()
		if err != nil || hex.EncodeToString(sum[:]) != tc.hash {
			t.Errorf("entry %d hashes to %x (%v), want %s", tc.entry.Seq, sum, err, tc.hash)
		}
		if !strings.Contains(string(page), tc.canonical+"\n") || !strings.Contains(string(page), tc.hash) {
			t.Errorf("the page does not show entry %d as it is hashed, with its hash", tc.entry.Seq)
		}
	}
}
