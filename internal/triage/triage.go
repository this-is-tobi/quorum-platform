// Package triage records what people decide of a finding. A decision is a row that is only ever added: it
// names the decision it follows, so that each of a finding's three axes, the judgement, the lifecycle and the
// suppression, is one chain, and what holds an axis now is the decision no other follows. Two people deciding at
// once cannot both follow the same decision: the second meets a unique key and is told what the first decided.
//
// A decision keeps the occurrence of the finding in the run its person names, the one they were shown, or
// the finding's last occurrence when they name none, with that run; and who decided it and how long it
// took. A not exploitable judgement expires: after the days the organization set (180 until an admin sets others), counted from
// the time it is recorded, it reads as undecided. An admin may decide that one never expires.
//
// A suppression takes a finding out of the queue until it ends: after the days the organization set for it, or
// when its re-check fires, which a person chooses: the row the finding cites changed, or its file did. The re-check
// is a rule, run by the read of a run (package rules), and what it writes is a decision of its own kind: it
// lifts the suppression, and it names the run that made it do so. A suppression is of one finding.
package triage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/archive"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// The three axes a person decides on. A batch decides the first two.
const (
	AxisJudgement   = "judgement"
	AxisLifecycle   = "lifecycle"
	AxisSuppression = "suppression"
)

// The values of the judgement axis, and of the lifecycle axis.
const (
	Undecided      = "undecided"
	True           = "true"
	False          = "false"
	NotExploitable = "not-exploitable"
	Open           = "open"
	Resolved       = "resolved"
)

// The values of the suppression axis: a finding no one suppressed, or whose suppression was lifted, is none.
const (
	SuppressionNone = "none"
	Suppressed      = "suppressed"
)

// The re-checks of a suppression: the row the finding cites, or its file.
const (
	RecheckRow  = "row"
	RecheckFile = "file"
)

// The kinds of who made a decision.
const (
	DeciderPerson = "person"
	DeciderRule   = "rule"
)

// The reasons a judgement gives: a false one, and a not exploitable one.
const (
	WrongClaim       = "wrong-claim"
	CheckedElsewhere = "checked-elsewhere"
	NotInExecutePath = "not-in-execute-path"
	NotControllable  = "not-controllable"
	Mitigated        = "mitigated"
)

const (
	// maxLocations is how many places a checked elsewhere judgement may name.
	maxLocations = 16
	// maxLocationBytes bounds each place, which is a path and a range of lines.
	maxLocationBytes = 1024
	// maxNoteCodePoints is the longest note a person may write.
	maxNoteCodePoints = 2000
	// maxElapsedMs is the longest time to a decision that is kept: a day.
	maxElapsedMs = 86_400_000
	// day is what the organization's expiries count in.
	day = 24 * time.Hour
)

// location is a place a checked elsewhere judgement names: a path, a colon, and the lines from the first to the last.
var location = regexp.MustCompile(`^(.+):([0-9]{1,9})-([0-9]{1,9})$`)

// DecisionInput is what a person decides.
type DecisionInput struct {
	Axis      string   `json:"axis" enum:"judgement,lifecycle,suppression" doc:"The axis the decision is on. A batch decides the judgement and the lifecycle alone."`
	Value     string   `json:"value" doc:"On the judgement axis undecided, true, false or not-exploitable; on the lifecycle axis open or resolved; on the suppression axis none or suppressed."`
	Reason    string   `json:"reason,omitempty" doc:"Why, for a false judgement wrong-claim or checked-elsewhere, for a not exploitable one not-in-execute-path, not-controllable or mitigated. No other decision takes one."`
	Locations []string `json:"locations,omitempty" maxItems:"16" doc:"For checked-elsewhere alone, 1 to 16 places of the code that refutes the finding, each path:start-end."`
	Note      string   `json:"note,omitempty" maxLength:"2000" doc:"What the person wants the next to know: at most 2,000 characters, a person's text, to be drawn as text."`
	Follows   *string  `json:"follows,omitempty" format:"uuid" nullable:"true" doc:"The id of the decision of this axis the person was shown, or none when they were shown none. When it is not the decision that holds the axis, the answer is 409 decision.conflict."`
	Run       *int64   `json:"run,omitempty" minimum:"1" doc:"The number of the run whose occurrence of the finding the person was shown: the decision keeps that occurrence as its evidence. When it is left out, the decision keeps the finding's last occurrence at the time it is recorded, which is not what the person saw if a run was read since their page loaded. A run that holds no occurrence of the finding is 422 decision.invalid."`
	ElapsedMs *int64   `json:"elapsedMs,omitempty" doc:"How long the person took, from the finding's page loading to the decision, in milliseconds. Kept from 0 to 86,400,000."`
	Recheck   string   `json:"recheck,omitempty" enum:"row,file" doc:"For a suppression alone: what lifts it before its days are over, a change of the row of the code the finding cites (row) or of its file (file). Left out, the suppression holds until its date. A re-check of the row keeps the row the person was shown."`
	Never     bool     `json:"never,omitempty" doc:"True when the decision never expires, which only an admin decides (403 decision.never-needs-admin for another role) and only of a not exploitable judgement or of a suppression with a re-check (any other decision is 422 decision.invalid; a suppression that never expires with none is 422 decision.never-needs-recheck). The decision then has no expiresAt."`
}

// Decider is who made a decision.
type Decider struct {
	Name string `json:"name" doc:"The person's name, or their subject when the identity provider gave no name."`
}

// Decision is a decision as the API shows it.
type Decision struct {
	ID           uuid.UUID     `json:"id" format:"uuid" doc:"The decision's id, which the next decision of its axis names in follows."`
	Axis         string        `json:"axis" enum:"judgement,lifecycle,suppression" doc:"The axis the decision is on."`
	Value        string        `json:"value" doc:"On the judgement axis undecided, true, false or not-exploitable; on the lifecycle axis open or resolved; on the suppression axis none or suppressed."`
	Reason       string        `json:"reason,omitempty" doc:"Why, for a false judgement or a not exploitable one."`
	Locations    []string      `json:"locations,omitempty" nullable:"false" doc:"The places a checked elsewhere judgement names."`
	Note         string        `json:"note,omitempty" doc:"What the person wrote with it, a person's text."`
	Decider      Decider       `json:"decider" doc:"Who made it: the person's name, and none for a rule, which no person made."`
	DeciderType  string        `json:"deciderType" enum:"person,rule" doc:"Whether a person or a rule made it. A rule's is the lifting of a suppression whose re-check fired, the resolving of a finding that complete runs no longer see, or its reopening when a run found it again."`
	Recheck      string        `json:"recheck,omitempty" enum:"row,file" doc:"For a suppression, what lifts it before its days are over; for the lifting a rule made of one, the re-check that fired."`
	Run          int           `json:"run,omitempty" doc:"For the lifting a rule made, the number of the run whose reading fired it."`
	After        int           `json:"after,omitempty" doc:"For the resolving a rule made, how many complete runs it waited for."`
	Branch       string        `json:"branch,omitempty" doc:"For the resolving a rule made, the default branch the complete runs were on when it resolved."`
	Absences     []RuleAbsence `json:"absences,omitempty" nullable:"false" doc:"For the resolving a rule made, the last complete runs that did not see the finding, the oldest first."`
	FoundIn      int           `json:"foundIn,omitempty" doc:"For the reopening a rule made, the number of the run that found the finding again."`
	CreatedAt    time.Time     `json:"createdAt" doc:"When it was made."`
	ExpiresAt    *time.Time    `json:"expiresAt,omitempty" doc:"When it stops holding: a not exploitable judgement's or a suppression's, the days the organization had set when it was made after it. Absent for a decision that does not expire, and for one an admin decided never expires."`
	Supersedes   *uuid.UUID    `json:"supersedes,omitempty" format:"uuid" doc:"The decision of the axis it followed, when it followed one."`
	SupersededBy *uuid.UUID    `json:"supersededBy,omitempty" format:"uuid" doc:"The decision that follows it, which only a finding's page shows. Read from the decision that names this one: nothing writes it."`
	Batch        *BatchRef     `json:"batch,omitempty" doc:"The batch it was recorded in, when it was one of many findings decided together."`
}

// RuleAbsence is a complete run that did not see a finding the rule resolved: the run's number, and the finding's file the run
// reviewed whole.
type RuleAbsence struct {
	Run  int    `json:"run" doc:"The run's number in the project."`
	File string `json:"file" doc:"The finding's file, which the run reviewed whole."`
}

// RuleEvidence is what a rule keeps of why it made a lifecycle decision, as the column evidence holds it: for the resolving, how many
// complete runs it waited for, the branch they were on and the last of them that did not see the finding; for the reopening, the run
// that found the finding again.
type RuleEvidence struct {
	After    int           `json:"after,omitempty"`
	Branch   string        `json:"branch,omitempty"`
	Absences []RuleAbsence `json:"absences,omitempty"`
	FoundIn  int           `json:"foundIn,omitempty"`
}

// BatchRef names the batch a decision was recorded in, and how many decisions it made on the same project.
type BatchRef struct {
	ID   uuid.UUID `json:"id" format:"uuid" doc:"The batch's id, one for the request that recorded it."`
	Size int       `json:"size" doc:"How many decisions the batch recorded on the finding's project. A batch may reach other projects, which this says nothing of."`
}

// Expired says when a not exploitable judgement, or a suppression, stopped holding.
type Expired struct {
	On time.Time `json:"on" doc:"The time it expired."`
}

// JudgementState is what holds a finding's judgement now.
type JudgementState struct {
	Value     string   `json:"value" enum:"undecided,true,false,not-exploitable" doc:"The judgement: undecided until a person decides, and again once a not exploitable one expired."`
	Reason    string   `json:"reason,omitempty" doc:"Why it is false or not exploitable."`
	Locations []string `json:"locations,omitempty" nullable:"false" doc:"The places a checked elsewhere judgement names."`
	Expired   *Expired `json:"expired,omitempty" doc:"Present when the judgement reads as undecided because a not exploitable one expired."`
}

// SuppressionState is what holds a finding's suppression now.
type SuppressionState struct {
	Value   string   `json:"value" enum:"none,suppressed" doc:"The suppression: none until a person suppresses the finding, and again once it was lifted or ended."`
	Expired *Expired `json:"expired,omitempty" doc:"Present when the finding reads as not suppressed because its suppression's days are over."`
}

// SuppressionOf is what holds a finding's suppression, from the decision that does and whether its days are over: none when no
// decision holds it, and none, with when it ended, when a suppression's time has come.
func SuppressionOf(value string, expiresAt *time.Time, expired bool) SuppressionState {
	switch {
	case expired && expiresAt != nil:
		return SuppressionState{Value: SuppressionNone, Expired: &Expired{On: *expiresAt}}
	case value == "":
		return SuppressionState{Value: SuppressionNone}
	}
	return SuppressionState{Value: value}
}

// Conflict is the answer to a decision that did not follow the one that holds its axis: 409 decision.conflict,
// with the decision that won, so that the person sees what they lost to.
type Conflict struct {
	problem.Problem
	Current Decision `json:"current" doc:"The decision that holds the axis now."`
}

// MarshalJSON writes the problem and the decision beside it. The problem's own would write the problem alone,
// since a struct holding a problem has its method.
func (c Conflict) MarshalJSON() ([]byte, error) {
	if c.Type == "" {
		c.Type = "about:blank"
	}
	return json.Marshal(struct {
		Type    string   `json:"type"`
		Title   string   `json:"title"`
		Status  int      `json:"status"`
		Code    string   `json:"code"`
		Detail  string   `json:"detail,omitempty"`
		Current Decision `json:"current"`
	}{c.Type, c.Title, c.Status, c.Code, c.Detail, c.Current})
}

// FindingNotFound is the answer for a finding the project does not hold.
func FindingNotFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "finding.not-found", "No such finding.")
}

// Merged is the answer to a decision on a finding that was confirmed as another's, its alias: 409 finding.merged. The
// finding that answers for it is named by its number in the detail, since the decision is that one's to record.
func Merged(into int32) *problem.Problem {
	p := problem.New(http.StatusConflict, "finding.merged", "This finding was merged into another; record the decision on that one.")
	p.Detail = fmt.Sprintf("It was merged into finding %d.", into)
	return p
}

func conflict(current Decision) *Conflict {
	return &Conflict{
		Problem: *problem.New(http.StatusConflict, "decision.conflict", "Someone decided this finding since you opened it."),
		Current: current,
	}
}

// noSuchRun is the refusal of a run the person names that cannot be the one they were shown: it has no such
// number, or it holds no occurrence of the finding.
func noSuchRun() *problem.Problem {
	return invalid("run", "the number of a run that holds an occurrence of this finding")
}

func invalid(field, rule string) *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "decision.invalid", field+": "+rule)
}

// NeverNeedsRecheck is the answer to a suppression that never expires and has no re-check: 422
// decision.never-needs-recheck. Without a date or a re-check nothing would ever end it. It is the last of the refusals of a
// never that recordOne reads: after the merge's 409 and after the role's 403.
func NeverNeedsRecheck() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "decision.never-needs-recheck", "A suppression that never expires needs a re-check: its row or its file.")
}

// NeverNeedsAdmin is the answer to a decision that never expires, made by a role that may not decide so: 403
// decision.never-needs-admin.
func NeverNeedsAdmin() *problem.Problem {
	return problem.New(http.StatusForbidden, "decision.never-needs-admin", "Only an admin decides that a decision never expires.")
}

// onlyTheDocumentsFields refuses a body that holds a field the document does not list, 422 decision.invalid. Huma reads the
// body into the Go type and drops what the type does not name, so a misspelt field would be a decision recorded without what the
// person meant by it. raw is the body Huma has parsed into into already, so that only an unknown field can fail the strict read
// here, and the words hold none of what the person sent.
func onlyTheDocumentsFields(raw []byte, into any) *problem.Problem {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return invalid("body", "only the fields the API document lists")
	}
	return nil
}

// choice is a decision that passed the rules of Decision 19, in the types the table keeps.
type choice struct {
	axis, value string
	reason      *string
	locations   []string
	note        *string
	follows     *uuid.UUID
	run         *int32
	elapsedMs   *int32
	never       bool
	recheck     string
}

// expires says whether a decision of the choice has a time it stops holding: a not exploitable judgement does, and so does a
// suppression. A decision that expires takes the organization's days, or none when an admin decided it never does.
func (c choice) expires() bool {
	return (c.axis == AxisJudgement && c.value == NotExploitable) || (c.axis == AxisSuppression && c.value == Suppressed)
}

// check holds an input to Decision 19: a judgement is undecided or true, or false for a wrong claim or for code
// checked elsewhere, which it must name, or not exploitable for one of three reasons; a lifecycle decision
// resolves or reopens; a suppression is none or suppressed, and a suppression holds until its days are over or its re-check fires;
// no other decision takes a reason or places, and none but a decision that expires takes never. A suppression that never expires
// needs a re-check, which nothing else would end it for: recordOne refuses that, after what the finding and the role say. The words
// are `<field>: <rule>`, and hold nothing the person sent.
func check(in DecisionInput) (choice, *problem.Problem) {
	c := choice{axis: in.Axis, value: in.Value}
	switch in.Axis {
	case AxisJudgement:
		reasons := map[string][]string{
			Undecided: nil, True: nil,
			False:          {WrongClaim, CheckedElsewhere},
			NotExploitable: {NotInExecutePath, NotControllable, Mitigated},
		}
		allowed, known := reasons[in.Value]
		switch {
		case !known:
			return c, invalid("value", "the judgement is undecided, true, false or not-exploitable")
		case len(allowed) == 0 && in.Reason != "":
			return c, invalid("reason", in.Value+" takes none")
		case len(allowed) > 0 && !slices.Contains(allowed, in.Reason):
			return c, invalid("reason", in.Value+" needs "+words(allowed))
		}
	case AxisLifecycle:
		switch {
		case in.Value != Open && in.Value != Resolved:
			return c, invalid("value", "the lifecycle is open or resolved")
		case in.Reason != "":
			return c, invalid("reason", "a lifecycle decision takes none")
		}
	case AxisSuppression:
		switch {
		case in.Value != SuppressionNone && in.Value != Suppressed:
			return c, invalid("value", "the suppression is none or suppressed")
		case in.Reason != "":
			return c, invalid("reason", "a suppression takes none")
		}
	default:
		return c, invalid("axis", "judgement, lifecycle or suppression")
	}
	switch {
	case in.Recheck == "":
	case !c.takesRecheck():
		return c, invalid("recheck", "only a suppression takes one")
	case in.Recheck != RecheckRow && in.Recheck != RecheckFile:
		return c, invalid("recheck", "row or file")
	default:
		c.recheck = in.Recheck
	}
	if in.Never {
		if !c.expires() {
			return c, invalid("never", "only a not-exploitable judgement or a suppression takes it")
		}
		c.never = true
	}
	if in.Reason != "" {
		c.reason = &in.Reason
	}

	if in.Reason == CheckedElsewhere {
		if len(in.Locations) < 1 || len(in.Locations) > maxLocations || !allLocations(in.Locations) {
			return c, invalid("locations", "checked-elsewhere needs 1 to 16, each path:start-end")
		}
		c.locations = in.Locations
	} else if len(in.Locations) > 0 {
		return c, invalid("locations", "only checked-elsewhere takes places")
	}

	switch {
	case strings.ContainsRune(in.Note, 0):
		return c, invalid("note", "it may not hold U+0000")
	case utf8.RuneCountInString(in.Note) > maxNoteCodePoints:
		return c, invalid("note", "at most 2000 characters")
	case in.Note != "":
		c.note = &in.Note
	}

	var refused *problem.Problem
	if c.follows, refused = followsOf(in.Follows); refused != nil {
		return c, refused
	}
	if c.run, refused = runOf(in.Run); refused != nil {
		return c, refused
	}
	c.elapsedMs = Elapsed(in.ElapsedMs)
	return c, nil
}

// takesRecheck says whether a decision of the choice may name a re-check: a suppression does, and the lifting of one does not.
func (c choice) takesRecheck() bool { return c.axis == AxisSuppression && c.value == Suppressed }

// Elapsed is how long a person took as it is kept: in milliseconds, from none to a day, and none for a person who did not
// say. It is what a decision and the answer to a proposal keep, so that the two are measured alike. Only a decision's is read: the
// dashboards' median is of decisions' decision_ms alone, and a proposal's answer keeps its own for a measure that is not made.
func Elapsed(ms *int64) *int32 {
	if ms == nil {
		return nil
	}
	elapsed := int32(min(max(*ms, 0), maxElapsedMs))
	return &elapsed
}

// followsOf reads the id of the decision a person was shown, none when they were shown none.
func followsOf(text *string) (*uuid.UUID, *problem.Problem) {
	if text == nil {
		return nil, nil
	}
	id, err := uuid.Parse(*text)
	if err != nil {
		return nil, invalid("follows", "the id of the decision you were shown, or none")
	}
	return &id, nil
}

// runOf reads the number of the run a person was shown, none when they name none.
func runOf(number *int64) (*int32, *problem.Problem) {
	if number == nil {
		return nil, nil
	}
	if *number < 1 || *number > math.MaxInt32 {
		return nil, noSuchRun()
	}
	run := int32(*number)
	return &run, nil
}

// words writes a list as a sentence does: a, b or c.
func words(list []string) string {
	return strings.Join(list[:len(list)-1], ", ") + " or " + list[len(list)-1]
}

// allLocations says whether every place is a path, a colon and a range of lines that runs forward from the
// first, short enough to keep and with no control character in it.
func allLocations(places []string) bool {
	for _, place := range places {
		if _, _, _, ok := Location(place); !ok {
			return false
		}
	}
	return true
}

// Location reads a place that a checked elsewhere judgement names: the path, its first line and its last.
func Location(place string) (file string, start, end int, ok bool) {
	m := location.FindStringSubmatch(place)
	if m == nil || len(place) > maxLocationBytes || strings.IndexFunc(place, unicode.IsControl) >= 0 {
		return "", 0, 0, false
	}
	start, _ = strconv.Atoi(m[2])
	end, _ = strconv.Atoi(m[3])
	return m[1], start, end, start >= 1 && end >= start
}

// evidenceVote is a vote as the person was shown it: the lens, its answer and why it gave none.
type evidenceVote struct {
	Lens    string          `json:"lens"`
	Keep    bool            `json:"keep"`
	Failure json.RawMessage `json:"failure"`
}

// evidenceOccurrence is the occurrence the person was shown, as Decision 19 lists it.
type evidenceOccurrence struct {
	List         string         `json:"list"`
	Line         *int32         `json:"line"`
	CitedLine    *int32         `json:"citedLine"`
	Summary      string         `json:"summary"`
	Evidence     *string        `json:"evidence"`
	EvidenceRow  *int32         `json:"evidenceRow"`
	QuoteMatched *bool          `json:"quoteMatched"`
	KeptVotes    *int32         `json:"keptVotes"`
	TotalVotes   *int32         `json:"totalVotes"`
	Confidence   *string        `json:"confidence"`
	Function     *string        `json:"function"`
	Votes        []evidenceVote `json:"votes"`
}

// evidence is what a decision keeps of the finding: the run and the exact bytes of its result, the occurrence,
// and the proof, which no validator gives in this version. It is what the person was shown when they named the
// run their page showed, and the finding's last occurrence at the time of the decision when they named none.
type evidence struct {
	Run        int32              `json:"run"`
	Digest     string             `json:"digest"`
	Occurrence evidenceOccurrence `json:"occurrence"`
	Validation any                `json:"validation"`
}

// Trigger is what a decision keeps of why it holds or why it was made, as the column trigger holds it: for a suppression, its
// re-check, and for a re-check of the row the digest of the row the person was shown; for the lifting a rule made, the re-check
// that fired and the run whose reading fired it.
type Trigger struct {
	Recheck string `json:"recheck,omitempty"`
	Row     string `json:"row,omitempty"`
	Run     int    `json:"run,omitempty"`
}

// RowDigest is the SHA-256, in hexadecimal, of the row of code an occurrence cites: the row of its evidence that evidenceRow
// names, or the whole evidence when it names none, without the white space that ends it. An occurrence that shows no evidence
// cites the empty row.
func RowDigest(evidence *string, evidenceRow *int32) string {
	var row string
	if evidence != nil {
		row = *evidence
		if lines := strings.Split(row, "\n"); evidenceRow != nil && *evidenceRow >= 0 && int(*evidenceRow) < len(lines) {
			row = lines[*evidenceRow]
		}
	}
	sum := sha256.Sum256([]byte(strings.TrimRightFunc(row, unicode.IsSpace)))
	return hex.EncodeToString(sum[:])
}

// shown is the occurrence of a finding that a decision keeps, as the bytes of its evidence, and the digest of the row it cites.
type shown struct {
	evidence []byte
	row      string
}

// snapshot is the occurrence of the finding that a decision keeps, in the form Decision 19 lists: the one of the
// run the person names as the one their page showed, or, when they name none, the finding's last occurrence
// when the decision is recorded. A run that holds no occurrence of the finding is the person's mistake, 422.
func snapshot(ctx context.Context, q *db.Queries, finding uuid.UUID, run *int32) (shown, error) {
	o, err := q.FindingOccurrence(ctx, db.FindingOccurrenceParams{Finding: finding, Run: run})
	if errors.Is(err, store.ErrNoRows) && run != nil {
		return shown{}, noSuchRun()
	}
	if err != nil {
		return shown{}, err
	}
	votes, err := q.OccurrenceVotes(ctx, o.ID)
	if err != nil {
		return shown{}, err
	}
	kept := evidence{
		Run: o.Run, Digest: hex.EncodeToString(o.Digest),
		Occurrence: evidenceOccurrence{
			List: o.List, Line: o.Line, CitedLine: o.CitedLine, Summary: o.Summary, Evidence: o.Evidence, EvidenceRow: o.EvidenceRow,
			QuoteMatched: o.QuoteMatched, KeptVotes: o.KeptVotes, TotalVotes: o.TotalVotes, Confidence: o.Confidence, Function: o.Function,
			Votes: make([]evidenceVote, len(votes)),
		},
	}
	for i, v := range votes {
		kept.Occurrence.Votes[i] = evidenceVote{Lens: v.Lens, Keep: v.Keep, Failure: v.Failure}
	}
	bytes, err := json.Marshal(kept)
	return shown{evidence: bytes, row: RowDigest(o.Evidence, o.EvidenceRow)}, err
}

// DecisionOf is a decision as the API shows it, from the row of a decision and the decision that follows
// it, if its reader knows one.
func DecisionOf(row db.FindingDecisionsRow, supersededBy *uuid.UUID) (Decision, error) {
	d := Decision{
		ID: row.ID, Axis: row.Axis, Value: row.Value, Decider: Decider{Name: row.Decider}, DeciderType: row.DeciderType, CreatedAt: row.CreatedAt,
		ExpiresAt: row.ExpiresAt, Supersedes: row.Supersedes, SupersededBy: supersededBy,
	}
	if len(row.Trigger) > 0 {
		var trigger Trigger
		if err := json.Unmarshal(row.Trigger, &trigger); err != nil {
			return d, err
		}
		d.Recheck, d.Run = trigger.Recheck, trigger.Run
	}
	if len(row.RuleEvidence) > 0 {
		var evidence RuleEvidence
		if err := json.Unmarshal(row.RuleEvidence, &evidence); err != nil {
			return d, err
		}
		d.After, d.Branch, d.Absences, d.FoundIn = evidence.After, evidence.Branch, evidence.Absences, evidence.FoundIn
	}
	if row.Reason != nil {
		d.Reason = *row.Reason
	}
	if row.Note != nil {
		d.Note = *row.Note
	}
	if row.Batch != nil {
		d.Batch = &BatchRef{ID: *row.Batch, Size: int(row.BatchSize)}
	}
	var err error
	d.Locations, err = locationsOf(row.Locations)
	return d, err
}

// locationsOf reads the places a decision keeps as a jsonb array, none when it keeps none.
func locationsOf(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var places []string
	err := json.Unmarshal(raw, &places)
	return places, err
}

// JudgementOf is what holds a finding's judgement, from the decision that does and whether it expired: undecided
// when no decision holds it, and undecided, with when it expired, when a not exploitable one has.
func JudgementOf(value string, reason *string, locations []byte, expiresAt *time.Time, expired bool) (JudgementState, error) {
	switch {
	case expired && expiresAt != nil:
		return JudgementState{Value: Undecided, Expired: &Expired{On: *expiresAt}}, nil
	case value == "":
		return JudgementState{Value: Undecided}, nil
	}
	state := JudgementState{Value: value}
	if reason != nil {
		state.Reason = *reason
	}
	var err error
	state.Locations, err = locationsOf(locations)
	return state, err
}

// errConflict ends the transaction of a decision that did not follow the one that holds its axis, which
// writes nothing, and carries the decision that does.
type errConflict struct{ current Decision }

func (e *errConflict) Error() string {
	return "the decision does not follow the one that holds its axis"
}

// Record is a person's decision: it holds the input to Decision 19's rules, finds the finding, and in one
// transaction checks that the decision follows the one that holds its axis, keeps the occurrence of the run
// the person names, or the finding's last when they name none, and adds the row. A decision that follows
// another than the one that holds its axis, or that another decision beat to the same one, is a *Conflict
// with the decision that holds the axis.
//
// The decision is dated at now, never before the one it follows, so that a chain reads in the order of its
// times whatever the clocks of the servers say. A not exploitable judgement expires after the days the organization
// had set when it was recorded, unless an admin decided that it never does.
func Record(ctx context.Context, s *store.Store, person authn.Principal, project string, number int32, in DecisionInput, now time.Time) (Decision, error) {
	c, refused := check(in)
	if refused != nil {
		return Decision{}, refused
	}
	var out Decision
	err := s.WithOrg(ctx, func(q *db.Queries) error {
		projectID, err := q.ProjectIDBySlug(ctx, project)
		if errors.Is(err, store.ErrNoRows) {
			return authz.ProjectNotFound()
		} else if err != nil {
			return err
		}
		out, err = recordOne(ctx, q, person, projectID, project, number, c, nil, now)
		return err
	})
	var lost *errConflict
	if errors.As(err, &lost) {
		return Decision{}, conflict(lost.current)
	}
	return out, err
}

// recordChecked is a decision of a project whose id the caller already checked, recorded in a transaction of its own,
// which is how each item of a batch is: the batch resolved and authorized each distinct project once, so an item does
// not resolve its slug again. A decision that lost its axis is an *errConflict.
func recordChecked(ctx context.Context, s *store.Store, person authn.Principal, project string, projectID uuid.UUID, number int32, c choice, batch *uuid.UUID, now time.Time) (Decision, error) {
	var out Decision
	err := s.WithOrg(ctx, func(q *db.Queries) error {
		var err error
		out, err = recordOne(ctx, q, person, projectID, project, number, c, batch, now)
		return err
	})
	return out, err
}

// expiryOf is the time a decision made at the time at stops holding: the days the organization has set for it, in the transaction q
// belongs to, after at, for a decision that expires, and none for one that does not or that an admin decided never does.
func expiryOf(ctx context.Context, q *db.Queries, c choice, at time.Time) (*time.Time, error) {
	if !c.expires() || c.never {
		return nil, nil
	}
	held, err := SettingsOf(ctx, q)
	if err != nil {
		return nil, err
	}
	days := held.NotExploitableDays
	if c.axis == AxisSuppression {
		days = held.SuppressionDays
	}
	end := at.Add(time.Duration(days) * day)
	return &end, nil
}

// triggerOf is what a suppression keeps of its re-check, as the column trigger holds it, and none for a decision that has none: a
// re-check of the row keeps the digest of the row the person was shown, which the rule compares the rows of later runs with.
func triggerOf(c choice, seen shown) ([]byte, error) {
	if c.recheck == "" {
		return nil, nil
	}
	trigger := Trigger{Recheck: c.recheck}
	if c.recheck == RecheckRow {
		trigger.Row = seen.row
	}
	return json.Marshal(trigger)
}

// recordOne records one decision in the transaction q belongs to, of the finding the project numbers number, as the
// choice, which the rules held, says: the finding's decision on the axis it follows, the occurrence of the run it
// names. batch is the id of the batch the decision is one of, none for a decision made on its own.
//
// The first thing it does is read that the project is not archived, its row held for share until the transaction
// ends: an archive that committed first refuses the decision and one that comes later waits for it. A decision
// updates no row of the project, so two decisions share the lock.
//
// The second is the finding's row, read for key share, which is held until the transaction ends and which a confirm's
// lock for update waits for: a finding that was merged into another, its alias, takes no decision (409 finding.merged),
// and a decision that comes while a confirm has the row waits for it and reads the merge it made, while one that has
// the row first holds the confirm back until it is recorded, so that a decision never lands after the merge.
//
// A decision that never expires is read next, after the merge's refusal and before anything is written: only a role that holds
// settings.write decides one (403 decision.never-needs-admin), which is read in this transaction, so that the role is one
// snapshot with the rest. An admin's suppression that never expires and names no re-check is refused last of the three (422
// decision.never-needs-recheck): a decision on an alias is 409 whatever it says of never, and a triager's never is 403 with or
// without a re-check.
//
// A decision that follows another than the one that holds its axis, or that another decision beat to the same one, is
// an *errConflict with the decision that holds it.
//
// The decision's entry of the audit trail is written last, so that neither is there without the other.
func recordOne(ctx context.Context, q *db.Queries, person authn.Principal, projectID uuid.UUID, project string, number int32, c choice, batch *uuid.UUID, now time.Time) (Decision, error) {
	if archived, err := archive.IsArchived(ctx, q, projectID); err != nil {
		return Decision{}, err
	} else if archived {
		return Decision{}, archive.Problem(project)
	}
	found, err := q.LockFindingToDecide(ctx, db.LockFindingToDecideParams{ProjectID: projectID, Number: number})
	if errors.Is(err, store.ErrNoRows) {
		return Decision{}, FindingNotFound()
	} else if err != nil {
		return Decision{}, err
	}
	if found.MergedInto != nil {
		into, err := q.FindingNumber(ctx, *found.MergedInto)
		if err != nil {
			return Decision{}, err
		}
		return Decision{}, Merged(into)
	}
	finding := found.ID

	if c.never {
		if mayDecideNever, err := authz.HoldsIn(ctx, q, person, authz.SettingsWrite, projectID); err != nil {
			return Decision{}, err
		} else if !mayDecideNever {
			return Decision{}, NeverNeedsAdmin()
		}
		if c.axis == AxisSuppression && c.recheck == "" {
			return Decision{}, NeverNeedsRecheck()
		}
	}

	head, err := q.CurrentDecision(ctx, db.CurrentDecisionParams{FindingID: finding, Axis: c.axis})
	holds := err == nil
	if err != nil && !errors.Is(err, store.ErrNoRows) {
		return Decision{}, err
	}
	switch {
	case !holds && c.follows != nil:
		return Decision{}, invalid("follows", "this finding has no decision on that axis to follow")
	case holds && (c.follows == nil || *c.follows != head.ID):
		current, err := DecisionOf(db.FindingDecisionsRow(head), nil)
		if err != nil {
			return Decision{}, err
		}
		return Decision{}, &errConflict{current: current}
	}

	at := store.Timestamp(now)
	var supersedes *uuid.UUID
	if holds {
		supersedes = &head.ID
		if !at.After(head.CreatedAt) {
			at = head.CreatedAt.Add(store.Precision)
		}
	}
	expires, err := expiryOf(ctx, q, c, at)
	if err != nil {
		return Decision{}, err
	}
	var places []byte
	if c.locations != nil {
		if places, err = json.Marshal(c.locations); err != nil {
			return Decision{}, err
		}
	}
	seen, err := snapshot(ctx, q, finding, c.run)
	if err != nil {
		return Decision{}, err
	}
	trigger, err := triggerOf(c, seen)
	if err != nil {
		return Decision{}, err
	}
	id, err := q.InsertDecision(ctx, db.InsertDecisionParams{
		FindingID: finding, Axis: c.axis, Value: c.value, DeciderID: &person.ID, Evidence: seen.evidence, CreatedAt: at,
		Reason: c.reason, Locations: places, Note: c.note, ExpiresAt: expires, Supersedes: supersedes, DecisionMs: c.elapsedMs, Batch: batch,
		Trigger: trigger,
	})
	if errors.Is(err, store.ErrNoRows) {
		// Another decision followed the same one between the read and the insert, and holds the axis now.
		won, err := q.CurrentDecision(ctx, db.CurrentDecisionParams{FindingID: finding, Axis: c.axis})
		if err != nil {
			return Decision{}, err
		}
		current, err := DecisionOf(db.FindingDecisionsRow(won), nil)
		if err != nil {
			return Decision{}, err
		}
		return Decision{}, &errConflict{current: current}
	} else if err != nil {
		return Decision{}, err
	}
	name := person.Name
	if name == "" {
		name = person.Subject
	}
	out := Decision{
		ID: id, Axis: c.axis, Value: c.value, Decider: Decider{Name: name}, DeciderType: DeciderPerson, Recheck: c.recheck,
		CreatedAt: at, ExpiresAt: expires, Supersedes: supersedes, Locations: c.locations,
	}
	if c.reason != nil {
		out.Reason = *c.reason
	}
	if c.note != nil {
		out.Note = *c.note
	}
	if batch != nil {
		out.Batch = &BatchRef{ID: *batch, Size: 1}
	}
	from := defaults[c.axis]
	if holds {
		from = head.Value
	}
	return out, audit.Append(ctx, q, now, decisionAct(person, projectID, number, from, out))
}

// defaults is what each axis of a finding says while no decision holds it.
var defaults = map[string]string{AxisJudgement: Undecided, AxisLifecycle: Open, AxisSuppression: SuppressionNone}

// decisionAct is the entry of the audit trail for a decision: the finding, the axis, what it said before and says now, and the
// reason and the end the decision has. The note and the places are the decision's own, which the trail does not repeat.
func decisionAct(person authn.Principal, project uuid.UUID, number int32, from string, d Decision) audit.Entry {
	detail := map[string]any{"finding": int(number), "axis": d.Axis, "from": from, "to": d.Value}
	if d.Reason != "" {
		detail["reason"] = d.Reason
	}
	if d.ExpiresAt != nil {
		detail["expires"] = d.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if d.Batch != nil {
		detail["batch"] = d.Batch.ID.String()
	}
	return audit.Entry{
		Actor: person.Actor(), Action: audit.DecisionRecorded, ObjectType: audit.ObjectFinding, ObjectID: strconv.Itoa(int(number)),
		Project: project, Detail: detail,
	}
}

type recordInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Finding int32  `path:"finding" minimum:"1" doc:"The finding's number in the project."`
	Body    DecisionInput
	// RawBody is the body as it came, which is read once more to refuse a field the document does not list.
	RawBody []byte
}

type recordOutput struct{ Body Decision }

// Register adds the routes of a decision and of a batch of decisions, which need decisions.write. checker is asked,
// for a batch, of each project it names. clock is the time decisions and the audit trail are dated by.
func Register(a huma.API, reg *routes.Registry, s *store.Store, checker Checker, clock func() time.Time) {
	schemas := a.OpenAPI().Components.Schemas
	// Three refusals share the status: a decision that lost its axis carries the one that won (Conflict), and a
	// project that is archived or a finding that was merged into another is a plain problem. Each body matches
	// exactly one of the two schemas.
	conflicted := &huma.Response{
		Description: "Either someone else decided this axis of the finding since the person's page loaded (decision.conflict: " +
			"the decision that holds it now is current), or the project is archived and takes no decision (project.archived), " +
			"or the finding was merged into another, which takes the decision instead (finding.merged).",
		Content: map[string]*huma.MediaType{"application/problem+json": {Schema: &huma.Schema{OneOf: []*huma.Schema{
			schemas.Schema(reflect.TypeFor[Conflict](), true, ""),
			schemas.Schema(reflect.TypeFor[problem.Problem](), true, ""),
		}}}},
	}
	failure := &huma.Response{
		Description: "Error",
		Content:     map[string]*huma.MediaType{"application/problem+json": {Schema: schemas.Schema(reflect.TypeFor[problem.Problem](), true, "")}},
	}
	api.Register(a, reg, huma.Operation{
		OperationID: "record-decision",
		Method:      http.MethodPost,
		Path:        "/v1/projects/{project}/findings/{finding}/decisions",
		Summary:     "Record a decision on a finding",
		Description: "A decision is added and never changed: it names, in follows, the decision of its axis the person was shown, or none. " +
			"A judgement is undecided or true, false for a wrong claim or for code checked elsewhere, or not exploitable for one of three reasons, " +
			"which expires after the days the organization set, 180 until an admin sets others, and which an admin may decide never expires " +
			"(never: true, of a not exploitable judgement or of a suppression with a re-check alone; a triager's is 403 decision.never-needs-admin); " +
			"a lifecycle decision resolves or reopens. A suppression takes a finding out of the queue until its days are over, which are the " +
			"organization's too, or until its re-check lifts it: the row the finding cites changed (recheck: row) or its file did (recheck: file); " +
			"a suppression that never expires and has no re-check is 422 decision.never-needs-recheck. A field the document does not list is refused. The rules answer 422 decision.invalid in their words, and a " +
			"decision that does not follow the one that holds its axis answers 409 decision.conflict, with that decision. " +
			"A project that is archived takes no decision: 409 project.archived. A finding that was merged into another, " +
			"its alias, takes none either: 409 finding.merged, which names the finding that answers for it.",
		Tags:          []string{"findings"},
		DefaultStatus: http.StatusCreated,
		// The rules are the platform's and answer in their own words, as decision.invalid: Huma's check of the
		// body would answer the same refusals in its own, so the body's schema documents them and the code holds them.
		SkipValidateBody: true,
		Responses:        map[string]*huma.Response{"409": conflicted, "default": failure},
	}, authz.DecisionsWrite, func(ctx context.Context, in *recordInput) (*recordOutput, error) {
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		if refused := onlyTheDocumentsFields(in.RawBody, &DecisionInput{}); refused != nil {
			return nil, refused
		}
		decision, err := Record(ctx, s, person, in.Project, in.Finding, in.Body, clock())
		if err != nil {
			return nil, err
		}
		return &recordOutput{Body: decision}, nil
	})

	registerBatch(a, reg, s, checker, failure, clock)
	registerSettings(a, reg, s, failure, clock)
}
