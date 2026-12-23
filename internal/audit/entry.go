package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Who acts.
const (
	// Person is someone signed in, from a page or from a terminal they allowed.
	Person = "person"
	// CI is a job that a trust binding let submit, named by the binding.
	CI = "ci"
	// Rule is a rule of the organization or of a project, which acts on what a run holds.
	Rule = "rule"
	// Platform is the platform itself, as when the deployment's setting makes the first admin.
	Platform = "platform"
)

// Actor is who did what an entry says. A person is named by the platform's id alone, so that a name changed or erased later
// leaves the chain whole.
type Actor struct {
	Type string
	// ID is the person's, or the trust binding's; none for a rule and the platform.
	ID uuid.UUID
}

// Action is what an entry says was done.
type Action string

// The acts the trail records.
const (
	SessionBegan             Action = "session.began"
	SessionEnded             Action = "session.ended"
	MemberRoleChanged        Action = "member.role-changed"
	TeamCreated              Action = "team.created"
	TeamRenamed              Action = "team.renamed"
	TeamDeleted              Action = "team.deleted"
	TeamMemberAdded          Action = "team.member-added"
	TeamMemberRemoved        Action = "team.member-removed"
	ProjectMemberRoleChanged Action = "project.member-role-changed"
	ProjectTeamRoleChanged   Action = "project.team-role-changed"
	ProjectCreated           Action = "project.created"
	ProjectChanged           Action = "project.changed"
	ProjectArchived          Action = "project.archived"
	ProjectRestored          Action = "project.restored"
	TrustBindingSaved        Action = "trust-binding.saved"
	TrustBindingRemoved      Action = "trust-binding.removed"
	RulesChanged             Action = "rules.changed"
	TriageSettingsChanged    Action = "triage-settings.changed"
	RunReceived              Action = "run.received"
	DeviceSignInAllowed      Action = "device-sign-in.allowed"
	DeviceSignInDenied       Action = "device-sign-in.denied"
	DecisionRecorded         Action = "decision.recorded"
	RulesApplied             Action = "rules.applied"
	MatchConfirmed           Action = "match.confirmed"
	MatchSplit               Action = "match.split"
	LabelAnswered            Action = "label.answered"
	ExportMade               Action = "export.made"
)

// What an act is done to.
const (
	ObjectPerson       = "person"
	ObjectTeam         = "team"
	ObjectProject      = "project"
	ObjectTrustBinding = "trust-binding"
	ObjectDeviceSignIn = "device-sign-in"
	ObjectOrganization = "organization"
	// ObjectRun and ObjectFinding are named by their number in the entry's project.
	ObjectRun     = "run"
	ObjectFinding = "finding"
)

// Kind is what a key of a detail holds.
type Kind int

const (
	// Text is a code, a slug, an id or a hash: never what a person or a model wrote at length.
	Text Kind = iota + 1
	// Whole is a whole number within 2^53.
	Whole
	// Flag is a yes or a no.
	Flag
)

// longest is the most characters a text of a detail holds.
const longest = 512

// Cut is a text as long as a detail holds, for what an identity provider says of a sign-in: a claim of its own that runs longer
// is no reason to refuse the person.
func Cut(text string) string {
	if characters := []rune(text); len(characters) > longest {
		return string(characters[:longest])
	}
	return text
}

// Details is the keys each action's detail may hold, and what each is. An entry holds codes, ids, numbers and hashes: a note, a
// claim, code, a prompt, a token or a file has no key to go in, and a key that is not listed is refused, so that one is added
// here, where it is read as what it is, a line that everyone who reads the trail sees for as long as it is kept.
var Details = map[Action]map[string]Kind{
	SessionBegan:             {"mode": Text, "acr": Text, "amr": Text, "stepUp": Flag},
	SessionEnded:             {},
	MemberRoleChanged:        {"from": Text, "to": Text, "bootstrap": Flag},
	TeamCreated:              {"team": Text},
	TeamRenamed:              {"team": Text},
	TeamDeleted:              {"team": Text, "people": Whole, "projects": Whole},
	TeamMemberAdded:          {"team": Text, "person": Text},
	TeamMemberRemoved:        {"team": Text, "person": Text},
	ProjectMemberRoleChanged: {"from": Text, "to": Text},
	ProjectTeamRoleChanged:   {"from": Text, "to": Text, "team": Text},
	ProjectCreated:           {"slug": Text},
	ProjectChanged:           {"slug": Text, "fields": Text},
	ProjectArchived:          {"slug": Text},
	ProjectRestored:          {"slug": Text},
	TrustBindingSaved:        {"binding": Text, "repositoryId": Text},
	TrustBindingRemoved:      {"binding": Text, "repositoryId": Text},
	RulesChanged:             {"resolveAfterRunsFrom": Whole, "resolveAfterRunsTo": Whole},
	TriageSettingsChanged: {
		"notExploitableDaysFrom": Whole, "notExploitableDaysTo": Whole, "suppressionDaysFrom": Whole, "suppressionDaysTo": Whole,
	},
	RunReceived:         {"run": Whole, "sha256": Text, "provenance": Text, "view": Text, "status": Text, "binding": Text},
	DeviceSignInAllowed: {},
	DeviceSignInDenied:  {},
	DecisionRecorded: {
		"finding": Whole, "axis": Text, "from": Text, "to": Text, "reason": Text, "expires": Text, "batch": Text,
	},
	RulesApplied:   {"run": Whole, "resolved": Whole, "reopened": Whole, "unsuppressed": Whole},
	MatchConfirmed: {"finding": Whole, "other": Whole},
	MatchSplit:     {"finding": Whole, "other": Whole},
	// What the person answered is not here: who reads the trail labels too.
	LabelAnswered: {"finding": Whole, "stage": Text},
	// What a file was asked for with is of its format: suppressed of SARIF's, and split of the bench cases'.
	ExportMade: {"format": Text, "suppressed": Flag, "split": Text, "results": Whole, "leftOut": Whole, "sha256": Text},
}

// Entry is one act, as the code that did it says it.
type Entry struct {
	Actor  Actor
	Action Action
	// ObjectType and ObjectID are what it was done to.
	ObjectType, ObjectID string
	// Project is the project it was done on, none for an act of the organization.
	Project uuid.UUID
	// Detail holds the keys Details lists for the action, and no other.
	Detail map[string]any
}

// check refuses an entry that holds anything its action does not list.
func (e Entry) check() error {
	keys, known := Details[e.Action]
	if !known {
		return fmt.Errorf("the trail records no action %q", e.Action)
	}
	switch e.Actor.Type {
	case Person, CI:
		if e.Actor.ID == uuid.Nil {
			return fmt.Errorf("%s by a %s with no id", e.Action, e.Actor.Type)
		}
	case Rule, Platform:
		if e.Actor.ID != uuid.Nil {
			return fmt.Errorf("%s by the %s, which has no id, names one", e.Action, e.Actor.Type)
		}
	default:
		return fmt.Errorf("%s by an actor of the type %q", e.Action, e.Actor.Type)
	}
	if e.ObjectType == "" || e.ObjectID == "" {
		return fmt.Errorf("%s names nothing it was done to", e.Action)
	}
	for key, value := range e.Detail {
		if err := holds(keys[key], value); err != nil {
			return fmt.Errorf("%s: %s: %w", e.Action, key, err)
		}
	}
	return nil
}

// holds says whether a value is what its key holds. A key the action does not list has no kind.
func holds(kind Kind, value any) error {
	switch v := value.(type) {
	case string:
		if n := utf8.RuneCountInString(v); kind == Text && n > longest {
			return fmt.Errorf("a text of %d characters, and the most is %d", n, longest)
		}
		if kind == Text {
			return nil
		}
	case int, int64:
		if kind == Whole {
			return nil
		}
	case bool:
		if kind == Flag {
			return nil
		}
	}
	if kind == 0 {
		return errors.New("the action lists no such key")
	}
	return fmt.Errorf("a value of the type %T, which the key does not hold", value)
}

// Hash is a SHA-256 of the chain: an entry's own, or the one of the entry before it, all zeros before the first.
type Hash [sha256.Size]byte

// Recorded is an entry as the chain holds it.
type Recorded struct {
	Entry
	// Seq is its number in the organization's chain, from 1 with no gap.
	Seq int64
	// At is when it was recorded, by the platform's clock, to the microsecond the database keeps.
	At time.Time
	// Prev is the hash of the entry before it, and Hash its own as the chain holds it, which Sum computes again.
	Prev, Hash Hash
}

// version is the first member a later form of an entry would change.
const version = 1

// Canonical is what the entry's hash is taken over: exactly nine members, an id that is none written as null.
func (r Recorded) Canonical() ([]byte, error) {
	detail := r.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	return Canonical(map[string]any{
		"v":       version,
		"seq":     r.Seq,
		"at":      r.At.UTC().Format("2006-01-02T15:04:05.000000Z"),
		"actor":   map[string]any{"type": r.Actor.Type, "id": orNull(r.Actor.ID)},
		"action":  string(r.Action),
		"object":  map[string]any{"type": r.ObjectType, "id": r.ObjectID},
		"project": orNull(r.Project),
		"detail":  detail,
		"prev":    hex.EncodeToString(r.Prev[:]),
	})
}

// Sum is the hash of the entry's content and of the entry before it.
func (r Recorded) Sum() (Hash, error) {
	canonical, err := r.Canonical()
	if err != nil {
		return Hash{}, err
	}
	return sha256.Sum256(canonical), nil
}

func orNull(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id.String()
}
