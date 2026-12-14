// Package triage records what people decide of a finding. A decision is a row that is only ever added: it
// names the decision it follows, so that each of a finding's two axes, the judgement and the lifecycle, is
// one chain, and what holds an axis now is the decision no other follows. Two people deciding at once
// cannot both follow the same decision: the second meets a unique key and is told what the first decided.
//
// A decision keeps the occurrence of the finding in the run its person names, the one they were shown, or
// the finding's last occurrence when they name none, with that run; and who decided it and how long it
// took. A not exploitable judgement expires: after the days the organization set (180 until an admin sets others), counted from
// the time it is recorded, it reads as undecided. An admin may decide that one never expires.
package triage

import (
	"bytes"
	"context"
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
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// The two axes a person decides on. A third, the suppression of a finding, is reserved by the table's check
// constraint and is not decided in this version.
const (
	AxisJudgement = "judgement"
	AxisLifecycle = "lifecycle"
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
	Axis      string   `json:"axis" enum:"judgement,lifecycle" doc:"The axis the decision is on."`
	Value     string   `json:"value" doc:"On the judgement axis undecided, true, false or not-exploitable; on the lifecycle axis open or resolved."`
	Reason    string   `json:"reason,omitempty" doc:"Why, for a false judgement wrong-claim or checked-elsewhere, for a not exploitable one not-in-execute-path, not-controllable or mitigated. No other decision takes one."`
	Locations []string `json:"locations,omitempty" maxItems:"16" doc:"For checked-elsewhere alone, 1 to 16 places of the code that refutes the finding, each path:start-end."`
	Note      string   `json:"note,omitempty" maxLength:"2000" doc:"What the person wants the next to know: at most 2,000 characters, a person's text, to be drawn as text."`
	Follows   *string  `json:"follows,omitempty" format:"uuid" nullable:"true" doc:"The id of the decision of this axis the person was shown, or none when they were shown none. When it is not the decision that holds the axis, the answer is 409 decision.conflict."`
	Run       *int64   `json:"run,omitempty" minimum:"1" doc:"The number of the run whose occurrence of the finding the person was shown: the decision keeps that occurrence as its evidence. When it is left out, the decision keeps the finding's last occurrence at the time it is recorded, which is not what the person saw if a run was read since their page loaded. A run that holds no occurrence of the finding is 422 decision.invalid."`
	ElapsedMs *int64   `json:"elapsedMs,omitempty" doc:"How long the person took, from the finding's page loading to the decision, in milliseconds. Kept from 0 to 86,400,000."`
	Never     bool     `json:"never,omitempty" doc:"True when the decision never expires, which only an admin decides (403 decision.never-needs-admin for another role) and only of a not exploitable judgement (any other decision is 422 decision.invalid). The decision then has no expiresAt."`
}

// Decider is who made a decision.
type Decider struct {
	Name string `json:"name" doc:"The person's name, or their subject when the identity provider gave no name."`
}

// Decision is a decision as the API shows it.
type Decision struct {
	ID           uuid.UUID  `json:"id" format:"uuid" doc:"The decision's id, which the next decision of its axis names in follows."`
	Axis         string     `json:"axis" enum:"judgement,lifecycle" doc:"The axis the decision is on."`
	Value        string     `json:"value" doc:"On the judgement axis undecided, true, false or not-exploitable; on the lifecycle axis open or resolved."`
	Reason       string     `json:"reason,omitempty" doc:"Why, for a false judgement or a not exploitable one."`
	Locations    []string   `json:"locations,omitempty" nullable:"false" doc:"The places a checked elsewhere judgement names."`
	Note         string     `json:"note,omitempty" doc:"What the person wrote with it, a person's text."`
	Decider      Decider    `json:"decider" doc:"Who made it."`
	CreatedAt    time.Time  `json:"createdAt" doc:"When it was made."`
	ExpiresAt    *time.Time `json:"expiresAt,omitempty" doc:"When it stops holding: a not exploitable judgement's, the days the organization had set when it was made after it. Absent for a decision that does not expire, and for one an admin decided never expires."`
	Supersedes   *uuid.UUID `json:"supersedes,omitempty" format:"uuid" doc:"The decision of the axis it followed, when it followed one."`
	SupersededBy *uuid.UUID `json:"supersededBy,omitempty" format:"uuid" doc:"The decision that follows it, which only a finding's page shows. Read from the decision that names this one: nothing writes it."`
	Batch        *BatchRef  `json:"batch,omitempty" doc:"The batch it was recorded in, when it was one of many findings decided together."`
}

// BatchRef names the batch a decision was recorded in, and how many decisions it holds.
type BatchRef struct {
	ID   uuid.UUID `json:"id" format:"uuid" doc:"The batch's id, one for the request that recorded it."`
	Size int       `json:"size" doc:"How many decisions the batch recorded."`
}

// Expired says when a not exploitable judgement stopped holding.
type Expired struct {
	On time.Time `json:"on" doc:"The time the judgement expired."`
}

// JudgementState is what holds a finding's judgement now.
type JudgementState struct {
	Value     string   `json:"value" enum:"undecided,true,false,not-exploitable" doc:"The judgement: undecided until a person decides, and again once a not exploitable one expired."`
	Reason    string   `json:"reason,omitempty" doc:"Why it is false or not exploitable."`
	Locations []string `json:"locations,omitempty" nullable:"false" doc:"The places a checked elsewhere judgement names."`
	Expired   *Expired `json:"expired,omitempty" doc:"Present when the judgement reads as undecided because a not exploitable one expired."`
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

// ProjectNotFound is the answer for a project no one added.
func ProjectNotFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "project.not-found", "No such project.")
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
}

// expires says whether a decision of the choice has a time it stops holding: a not exploitable judgement does. A decision that
// expires takes the organization's days, or none when an admin decided it never does.
func (c choice) expires() bool { return c.axis == AxisJudgement && c.value == NotExploitable }

// check holds an input to Decision 19: a judgement is undecided or true, or false for a wrong claim or for code
// checked elsewhere, which it must name, or not exploitable for one of three reasons; a lifecycle decision
// resolves or reopens; no other decision takes a reason or places, and none but a decision that expires takes never.
// The words are `<field>: <rule>`, and hold nothing the person sent.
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
	default:
		return c, invalid("axis", "judgement or lifecycle")
	}
	if in.Never {
		if !c.expires() {
			return c, invalid("never", "only a not-exploitable judgement takes it")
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
		m := location.FindStringSubmatch(place)
		if m == nil || len(place) > maxLocationBytes || strings.IndexFunc(place, unicode.IsControl) >= 0 {
			return false
		}
		start, _ := strconv.Atoi(m[2])
		end, _ := strconv.Atoi(m[3])
		if start < 1 || end < start {
			return false
		}
	}
	return true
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

// snapshot is the occurrence of the finding that a decision keeps, in the form Decision 19 lists: the one of the
// run the person names as the one their page showed, or, when they name none, the finding's last occurrence
// when the decision is recorded. A run that holds no occurrence of the finding is the person's mistake, 422.
func snapshot(ctx context.Context, q *db.Queries, finding uuid.UUID, run *int32) ([]byte, error) {
	o, err := q.FindingOccurrence(ctx, db.FindingOccurrenceParams{Finding: finding, Run: run})
	if errors.Is(err, store.ErrNoRows) && run != nil {
		return nil, noSuchRun()
	}
	if err != nil {
		return nil, err
	}
	votes, err := q.OccurrenceVotes(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	shown := evidence{
		Run: o.Run, Digest: hex.EncodeToString(o.Digest),
		Occurrence: evidenceOccurrence{
			List: o.List, Line: o.Line, CitedLine: o.CitedLine, Summary: o.Summary, Evidence: o.Evidence, EvidenceRow: o.EvidenceRow,
			QuoteMatched: o.QuoteMatched, KeptVotes: o.KeptVotes, TotalVotes: o.TotalVotes, Confidence: o.Confidence, Function: o.Function,
			Votes: make([]evidenceVote, len(votes)),
		},
	}
	for i, v := range votes {
		shown.Occurrence.Votes[i] = evidenceVote{Lens: v.Lens, Keep: v.Keep, Failure: v.Failure}
	}
	return json.Marshal(shown)
}

// DecisionOf is a decision as the API shows it, from the row of a decision and the decision that follows
// it, if its reader knows one.
func DecisionOf(row db.FindingDecisionsRow, supersededBy *uuid.UUID) (Decision, error) {
	d := Decision{
		ID: row.ID, Axis: row.Axis, Value: row.Value, Decider: Decider{Name: row.Decider}, CreatedAt: row.CreatedAt,
		ExpiresAt: row.ExpiresAt, Supersedes: row.Supersedes, SupersededBy: supersededBy,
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
			return ProjectNotFound()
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

// expiryOf is the time a decision made at the time at stops holding: the days the organization has set, in the transaction q
// belongs to, after at, for a decision that expires, and none for one that does not or that an admin decided never does.
func expiryOf(ctx context.Context, q *db.Queries, c choice, at time.Time) (*time.Time, error) {
	if !c.expires() || c.never {
		return nil, nil
	}
	held, err := SettingsOf(ctx, q)
	if err != nil {
		return nil, err
	}
	end := at.Add(time.Duration(held.NotExploitableDays) * day)
	return &end, nil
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
// snapshot with the rest.
//
// A decision that follows another than the one that holds its axis, or that another decision beat to the same one, is
// an *errConflict with the decision that holds it.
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
		if mayDecideNever, err := authz.HoldsIn(ctx, q, person, authz.SettingsWrite); err != nil {
			return Decision{}, err
		} else if !mayDecideNever {
			return Decision{}, NeverNeedsAdmin()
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
	shown, err := snapshot(ctx, q, finding, c.run)
	if err != nil {
		return Decision{}, err
	}
	id, err := q.InsertDecision(ctx, db.InsertDecisionParams{
		FindingID: finding, Axis: c.axis, Value: c.value, DeciderID: &person.ID, Evidence: shown, CreatedAt: at,
		Reason: c.reason, Locations: places, Note: c.note, ExpiresAt: expires, Supersedes: supersedes, DecisionMs: c.elapsedMs, Batch: batch,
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
		ID: id, Axis: c.axis, Value: c.value, Decider: Decider{Name: name}, CreatedAt: at, ExpiresAt: expires,
		Supersedes: supersedes, Locations: c.locations,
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
	return out, nil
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
// for a batch, of each project it names. clock is the time decisions are dated by.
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
			"(never: true, of a not exploitable judgement alone; a triager's is 403 decision.never-needs-admin); a lifecycle decision resolves or " +
			"reopens. A field the document does not list is refused. The rules answer 422 decision.invalid in their words, and a " +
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
	registerSettings(a, reg, s, failure)
}
