// Package ingest takes a quorum result by upload: it checks the bytes against the schema of the
// release that wrote them, keeps them exactly as they came, and reads what a run holds, in one
// transaction. A result of a release the platform does not hold yet is kept unread, and read once
// it does; one of a pre-release or a build is kept unread, and no update reads it.
//
// Every refusal names its cause and nothing of the document: a size, a place in it written as quorum
// writes the places of its own refusals, a rule in fixed words. A result is untrusted input, and
// what it holds never reaches a response or a log.
package ingest

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/archive"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// The statuses of a run, and of an upload's outcome.
const (
	StatusRead         = "read"
	StatusStoredUnread = "stored-unread"
	StatusRefused      = "refused"
	StatusDuplicate    = "duplicate"
)

// ViewPublic is the view of a result that withholds what a person would not share: a full result is the other.
const ViewPublic = "public"

// RunRef says which run an upload is, and what it is.
type RunRef struct {
	Number        int            `json:"number" doc:"The run's number in its project: the order the project received its results."`
	QuorumVersion string         `json:"quorumVersion" doc:"The quorum release that wrote the result, as the result names it."`
	View          string         `json:"view,omitempty" enum:"full,public" doc:"Whether the result is a full one or a public view. Empty while nothing was read of it."`
	Source        map[string]any `json:"source,omitempty" doc:"Where the review's diff came from, as the result records it. Empty while nothing was read of it."`
	Status        string         `json:"status" enum:"read,stored-unread,refused" doc:"What became of the result: read, stored unread for a version the platform does not read, or refused when it was read."`
}

// ProfileCounts is what a run holds of one profile.
type ProfileCounts struct {
	Profile    string `json:"profile" doc:"The profile's id."`
	Kept       int    `json:"kept" doc:"The findings the panel kept."`
	New        int    `json:"new" doc:"Of the kept findings, those whose finding this run made: no run read before this one had found it. Counted when the run is read."`
	Seen       int    `json:"seen" doc:"Of the kept findings, those whose finding the project held already, found by another run. Counted when the run is read."`
	Unreviewed int    `json:"unreviewed" doc:"The findings the review left unreviewed."`
	Discarded  int    `json:"discarded" doc:"The findings the panel discarded. In a public view, the count the result states, which includes the finder's, withheld from the view."`
}

// ProjectRef names a project beside what is said of it: its slug, which routes and filters name it by, and the name
// people read. It is declared here so that the packages that name a project beside what they count of it, an upload's
// outcome and the aggregates across projects, share one type, and this package imports none of them.
type ProjectRef struct {
	Slug string `json:"slug" doc:"The project's slug."`
	Name string `json:"name" doc:"The name people read, as the admin who added the project wrote it."`
}

// CIClaims is what the CI job that submitted a run was, as the forge's token said it and the platform verified it: the
// claims a trust binding is matched on, and the job's own. The token service keeps them in this shape with the submit
// token, and a run keeps them as they were kept. Nothing here is the person's: the actor is the account the forge
// named, and no person of the platform.
type CIClaims struct {
	Forge             string `json:"forge" doc:"The forge: github."`
	Host              string `json:"host" doc:"The host of the forge's repositories: github.com for GitHub's own issuer, and the issuer's own host for any other."`
	Repository        string `json:"repository" doc:"The repository, owner/name, as the forge named it when the job ran."`
	RepositoryID      int64  `json:"repositoryId" doc:"The repository's numeric id, which a rename does not change."`
	Workflow          string `json:"workflow" doc:"The workflow's file, from the repository's root: .github/workflows/quorum.yml."`
	Ref               string `json:"ref" doc:"The ref the job ran on: refs/heads/main, or refs/pull/<n>/merge."`
	Event             string `json:"event" doc:"The event that started the job: push, pull_request, workflow_dispatch or schedule."`
	PullRequest       int    `json:"pullRequest,omitempty" doc:"The pull request's number, read from refs/pull/<n>/merge or refs/pull/<n>/head. Absent for any other ref."`
	Commit            string `json:"commit" doc:"The commit the job ran on, 40 hexadecimal characters."`
	RunID             int64  `json:"runId" doc:"The forge's id of the workflow run."`
	RunAttempt        int64  `json:"runAttempt" doc:"Which attempt of the workflow run the job was."`
	Actor             string `json:"actor,omitempty" doc:"The account that started the run, as the forge named it."`
	RunnerEnvironment string `json:"runnerEnvironment,omitempty" doc:"github-hosted or self-hosted."`
}

// Deps is what the upload, the routes of the runs and the reading of what was stored unread are given rather than make.
type Deps struct {
	// Store is the database.
	Store *store.Store
	// Contracts are the quorum releases the platform holds, which a result is checked against and read by.
	Contracts *contracts.Contracts
	// Metrics are the counters the routes of the uploads keep. Upload and ReadPending name none.
	Metrics *obs.Metrics
	// Limit is the cap on a result, in bytes. Register and ReadPending read a limit of none as the platform's default.
	Limit int64
	// AfterRead are the steps that follow the read of a run, in the order they are given: the read of an upload and the read of
	// a result that was stored unread both run them, so that no path reads a run without them.
	AfterRead []AfterRead
	// Clock is the time the audit trail dates a run by. Default: time.Now.
	Clock func() time.Time
}

func (d Deps) now() time.Time {
	if d.Clock == nil {
		return time.Now()
	}
	return d.Clock()
}

// ReadRun is a run that has just been read, as the steps that follow its read are told of it.
type ReadRun struct {
	ID        uuid.UUID
	ProjectID uuid.UUID
	Number    int32
	// Provenance is how the result reached the platform: upload, or ci.
	Provenance string
	// Claims is what the CI job that submitted the run was, for a run of the provenance ci, and none for any other.
	Claims *CIClaims
	// Profiles are the profiles the run ran with, in the order of their ids.
	Profiles []string
	// Source is where the review's diff came from, as the result records it, and none when it records none.
	Source map[string]any
}

// AfterRead is a step that follows the read of a run. It runs in the transaction that reads the run, once the run is read,
// through the same q: what it writes is kept with the run and given back with it, and an error it returns ends the transaction,
// so that the upload is refused, or the stored result is left unread for the next pass, and nothing is half read. It returns what
// it decided by itself, which the audit trail counts.
type AfterRead func(ctx context.Context, q *db.Queries, run ReadRun) (Decided, error)

// Decided is how many findings the rules decided after the read of a run: each has its decision, and the audit trail one entry
// for them all.
type Decided struct{ Resolved, Reopened, Unsuppressed int }

func (d Decided) plus(o Decided) Decided {
	return Decided{Resolved: d.Resolved + o.Resolved, Reopened: d.Reopened + o.Reopened, Unsuppressed: d.Unsuppressed + o.Unsuppressed}
}

// recordRules writes to the audit trail what the rules decided after the read of a run, and nothing when they decided nothing.
func recordRules(ctx context.Context, q *db.Queries, project uuid.UUID, number int32, decided Decided, at time.Time) error {
	if decided == (Decided{}) {
		return nil
	}
	return audit.Append(ctx, q, at, audit.Entry{
		Actor: audit.Actor{Type: audit.Rule}, Action: audit.RulesApplied, ObjectType: audit.ObjectRun, ObjectID: strconv.Itoa(int(number)), Project: project,
		Detail: map[string]any{"run": int(number), "resolved": decided.Resolved, "reopened": decided.Reopened, "unsuppressed": decided.Unsuppressed},
	})
}

// Outcome is what an upload came to.
type Outcome struct {
	Run       RunRef          `json:"run"`
	Project   ProjectRef      `json:"project" doc:"The project the result was uploaded to: the slug of the address and the name people read, so that a job's log can say where its result went."`
	Status    string          `json:"status" enum:"read,stored-unread,duplicate" doc:"read: a new run, read. stored-unread: a new run kept unread, for a version the platform does not read, which the note says. duplicate: these bytes are a run of the project already."`
	Duplicate bool            `json:"duplicate" doc:"True when these exact bytes are a run of the project already: nothing changed."`
	Gaps      int             `json:"gaps" doc:"The gaps the result lists (meta.incomplete): what the review could not cover. Zero for a result stored unread."`
	Profiles  []ProfileCounts `json:"profiles" nullable:"false" doc:"What the run holds of each profile, empty while nothing was read of it."`
	Note      string          `json:"note,omitempty" doc:"The platform's words for a result that was kept unread."`
}

func tooLarge(limit int64) *problem.Problem {
	return problem.New(http.StatusRequestEntityTooLarge, "upload.too-large", "The result is over the platform's cap of "+api.Size(limit)+".")
}

func notJSON() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "upload.not-json", "The file is not JSON.")
}

func tooComplex() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "upload.too-complex",
		"The result holds more values, or nests deeper, than the platform reads in one upload.")
}

func notAResult() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "upload.not-a-result",
		"The file is not a quorum result: it has no meta.version, or one that is no semantic version.")
}

func olderRelease(version, first string) *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "upload.older-release",
		"The result is of quorum "+version+", older than "+first+", the first release this platform reads: review again with quorum "+first+" or later.")
}

func judged() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "upload.judged",
		"A judgment's result measures the panel, not the code: upload a review's result.")
}

// notValid is the refusal of a document at a place, with a cross-check's words when it has some.
// The place is written by the contracts, the words are fixed, and nothing here is the document's.
func notValid(version string, invalid *contracts.ValidationError) *problem.Problem {
	where := invalid.Path
	if where == "" {
		where = "the top of the file"
	}
	title := "The result is not one quorum " + version + " writes, at " + where
	if invalid.Words != "" {
		title += ": " + invalid.Words
	}
	return problem.New(http.StatusUnprocessableEntity, "upload.not-valid", title+".")
}

// decode reads the bytes as JSON the way a browser reads them, numbers as doubles, so that a
// document is held to the values quorum's own JSON.parse would see. Text after the document is no
// JSON, and neither is a number no double holds.
func decode(body []byte) (any, error) {
	var doc any
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// versionOf is the release a decoded document names: its meta.version, when the document is an
// object whose meta is one and the version a semantic version.
func versionOf(doc any) (meta map[string]any, version string, ok bool) {
	root, isObject := doc.(map[string]any)
	if !isObject {
		return nil, "", false
	}
	meta, isObject = root["meta"].(map[string]any)
	if !isObject {
		return nil, "", false
	}
	version, isString := meta["version"].(string)
	return meta, version, isString && contracts.IsVersion(version)
}

// viewOf is the view a document says it is: the public view's when its meta.view says so.
func viewOf(meta map[string]any) string {
	if meta["view"] == "public" {
		return "public"
	}
	return "full"
}

// refusal is the check of a document of a release held that follows the release's own: that it is
// no judgment's, that it is one the release's schema holds and that no cross-check refuses, in that
// order. It returns the view the schema was read with, and the problem when the document fails.
// Upload and a pending read make the same checks.
func refusal(c *contracts.Contracts, version string, doc any, meta map[string]any) (view string, refused *problem.Problem, err error) {
	if _, present := meta["judged"]; present {
		return "", judged(), nil
	}
	view = viewOf(meta)
	for _, check := range []func(string, string, any) error{c.Validate, c.Check} {
		err := check(version, view, doc)
		var invalid *contracts.ValidationError
		switch {
		case err == nil:
		case errors.As(err, &invalid):
			return "", notValid(version, invalid), nil
		default:
			return "", nil, err
		}
	}
	return view, nil, nil
}

// note is the platform's words for a result kept unread: its version is no release's, which nothing
// will read, or the release is newer than every one held, or is one between two held that the platform
// does not hold, and either of those an update can read.
func note(c *contracts.Contracts, version string, class contracts.Class) string {
	if !contracts.Released(version) {
		return "Stored, not read: quorum " + version + " is not a release, and this platform reads releases only."
	}
	first, last := c.Range()
	reason := "is newer than this platform"
	if class.Kind != contracts.Newer {
		reason = "is a release this platform does not hold"
	}
	return "Stored, not read: quorum " + version + " " + reason + ", which reads " + contracts.Span(first, last) + ". It is read once the platform is updated."
}

// int32Of is n as a column of four bytes holds it, and whether it fits.
func int32Of(n int64) (int32, bool) {
	if n < 0 || n > math.MaxInt32 {
		return 0, false
	}
	return int32(n), true
}

// errDuplicate ends the transaction that found, once it held the project, that the bytes were
// stored already.
var errDuplicate = errors.New("the bytes are a run of the project already")

// Upload takes a result: the checks of Decision 16 in their order, then, in one transaction, the run
// with its exact bytes and, for a release the platform holds, what was read of it, and what the steps
// that follow a read do, and the run's entry of the audit trail. body is the operation's raw body, which Huma read through a limit of one byte
// more than the cap.
//
// A refusal is a *problem.Problem and holds nothing of the document. A duplicate, a run of the project
// that holds these exact bytes, is answered with that run and changes nothing. A result of a
// release the platform does not hold is stored, with its bytes and nothing more read of it.
func Upload(ctx context.Context, d Deps, p authn.Principal, project string, body []byte) (Outcome, error) {
	s, c, limit := d.Store, d.Contracts, d.Limit
	started := time.Now()
	// 1. The size. A column holds a size of 2 GiB at most, which no cap the platform's settings allow reaches.
	sizeBytes, fits := int32Of(int64(len(body)))
	if int64(len(body)) > limit || !fits {
		return Outcome{}, tooLarge(limit)
	}

	// 2. The digest.
	digest := sha256.Sum256(body)
	var projectID uuid.UUID
	var named ProjectRef
	var existing *db.RunByDigestRow
	err := s.WithOrgRead(ctx, func(q *db.Queries) error {
		found, err := q.ProjectToUpload(ctx, project)
		if err != nil {
			return err
		}
		projectID, named = found.ID, ProjectRef{Slug: project, Name: found.Name}
		// The route's check holds a submit token to the project of its address, and this holds it again where the
		// project is read, so that the boundary stands though a caller skipped the check.
		if heldToAnother(p, projectID) {
			return authz.TokenScope()
		}
		// An early refusal, before the result is parsed: the check that decides is the one made once the
		// project's row is held, which sees an archive that committed in between.
		if found.Archived {
			return archive.Problem(project)
		}
		row, err := q.RunByDigest(ctx, db.RunByDigestParams{ProjectID: projectID, Digest: digest[:]})
		if err == nil {
			existing = &row
		}
		if errors.Is(err, store.ErrNoRows) {
			return nil
		}
		return err
	})
	switch {
	case errors.Is(err, store.ErrNoRows):
		return Outcome{}, authz.ProjectNotFound()
	case err != nil:
		return Outcome{}, err
	case existing != nil:
		return duplicate(*existing, named)
	}

	// 3. JSON, which is read in two passes: the first counts what the document holds and holds none of it, so
	// that a document that would cost the platform more memory than its cap's worth is refused before it is
	// decoded, and the second decodes what the first passed.
	switch err := precheck(body, limit); {
	case errors.Is(err, errTooComplex):
		return Outcome{}, tooComplex()
	case err != nil:
		return Outcome{}, notJSON()
	}
	doc, err := decode(body)
	if err != nil {
		return Outcome{}, notJSON()
	}
	// 4. A result.
	meta, version, ok := versionOf(doc)
	if !ok {
		return Outcome{}, notAResult()
	}
	// 5. The release.
	class := c.Classify(version)
	first, _ := c.Range()
	if class.Kind == contracts.Older {
		return Outcome{}, olderRelease(version, first)
	}
	held := class.Kind == contracts.Held

	var view string
	if held {
		// 6 to 8. A judgment's, the schema, the cross-checks.
		var refused *problem.Problem
		if view, refused, err = refusal(c, version, doc, meta); err != nil {
			return Outcome{}, err
		} else if refused != nil {
			return Outcome{}, refused
		}
	}

	gz, err := gzipped(body)
	if err != nil {
		return Outcome{}, err
	}
	var summed *summary
	if held {
		// The checks are made on the document as it came: a character that quorum counts once is counted
		// once. What is stored is the document with the label in place of U+0000, which a table cannot hold.
		labelNUL(doc)
		summed = summarize(doc.(map[string]any), view)
	}

	provenance, uploader, claims := provenanceOf(p)
	outcome := Outcome{Project: named, Profiles: []ProfileCounts{}}
	err = s.WithOrg(ctx, func(q *db.Queries) error {
		taken, err := q.TakeRunNumber(ctx, projectID)
		if err != nil {
			return err
		}
		// A request holds the authority it was admitted with while its body is read, which may take minutes. A submit
		// token that ended since, or whose binding was replaced or taken away, writes no run: it is asked for again
		// here, with its row held, as the project's archive is below.
		binding, err := holdToken(ctx, q, p)
		if err != nil {
			return err
		}
		// The row is held exclusively now, so that an archive that committed before is seen here and one that
		// comes after waits: no result lands on a project archived before it. The transaction ends, and the
		// number it took is given back.
		if taken.ArchivedAt != nil {
			return archive.Problem(project)
		}
		number := taken.Number
		// Held, the project's row is held now: two of the same bytes that arrived together are told apart here.
		if row, err := q.RunByDigest(ctx, db.RunByDigestParams{ProjectID: projectID, Digest: digest[:]}); err == nil {
			existing = &row
			return errDuplicate
		} else if !errors.Is(err, store.ErrNoRows) {
			return err
		}
		inserted, err := q.InsertRun(ctx, db.InsertRunParams{
			ProjectID: projectID, Number: number, Provenance: provenance, UploadedBy: uploader, Claims: claims,
			QuorumVersion: version, Digest: digest[:], BytesGz: gz, SizeBytes: sizeBytes,
		})
		if err != nil {
			return err
		}
		outcome.Run = RunRef{Number: int(number), QuorumVersion: version, Status: StatusStoredUnread}
		outcome.Status = StatusStoredUnread
		received := audit.Entry{
			Actor: p.Actor(), Action: audit.RunReceived, ObjectType: audit.ObjectRun, ObjectID: strconv.Itoa(int(number)), Project: projectID,
			Detail: map[string]any{"run": int(number), "sha256": hex.EncodeToString(digest[:]), "provenance": provenance, "status": StatusStoredUnread},
		}
		if binding != "" {
			received.Detail["binding"] = binding
		}
		if !held {
			outcome.Note = note(c, version, class)
			return audit.Append(ctx, q, d.now(), received)
		}
		run := Run{
			ID: inserted.ID, ProjectID: projectID, Number: number, Version: version, Family: class.Family,
			provenance: provenance, claims: claims, after: d.AfterRead, started: started, summary: summed,
		}
		decided, err := read(ctx, q, run, doc.(map[string]any))
		if err != nil {
			return err
		}
		outcome.Run.Status, outcome.Run.View, outcome.Run.Source, outcome.Status = StatusRead, summed.view, summed.source, StatusRead
		outcome.Profiles, outcome.Gaps = summed.counts, gapsOf(summed.meta)
		received.Detail["status"], received.Detail["view"] = StatusRead, summed.view
		if err := audit.Append(ctx, q, d.now(), received); err != nil {
			return err
		}
		return recordRules(ctx, q, projectID, number, decided, d.now())
	})
	if errors.Is(err, errDuplicate) {
		return duplicate(*existing, named)
	}
	if err != nil {
		return Outcome{}, err
	}
	return outcome, nil
}

// heldToAnother says whether p is a submit token, a CI job's or a person's, held to a project that is not the one asked for.
func heldToAnother(p authn.Principal, project uuid.UUID) bool {
	return p.Scope != nil && project != p.Scope.Project
}

// holdToken makes a submit token live, and holds its row, for the transaction that writes its run. It returns the name of the
// trust binding that issued it, none for a person's. A session holds no scope and has no token: it is read at each request as it is.
func holdToken(ctx context.Context, q *db.Queries, p authn.Principal) (binding string, err error) {
	if p.Scope == nil {
		return "", nil
	}
	binding, err = q.HoldLiveSubmitToken(ctx, p.Scope.TokenID)
	if errors.Is(err, store.ErrNoRows) {
		return "", authn.TokenInvalid()
	}
	return binding, err
}

// provenanceOf is how a result reached the platform, from who sent it. A CI job's submit token makes a run of the
// provenance ci that keeps the claims the token carries, as they are, and names no uploader, since no person of the
// platform sent it. A person's session, or the token they allowed a terminal to hold, makes an upload, and names them.
func provenanceOf(p authn.Principal) (provenance string, uploader *uuid.UUID, claims []byte) {
	if p.Scope != nil && p.ID == uuid.Nil {
		return "ci", nil, p.Scope.Claims
	}
	if p.ID != uuid.Nil {
		uploader = &p.ID
	}
	return "upload", uploader, nil
}

// gapsOf is how many gaps a result lists, as the database counts them in run_gaps: the length of meta.incomplete, none
// for a meta that holds no list.
func gapsOf(meta map[string]any) int {
	list, _ := meta["incomplete"].([]any)
	return len(list)
}

// duplicate is the answer for bytes that are a run of the project already: that run, and nothing changed.
func duplicate(row db.RunByDigestRow, project ProjectRef) (Outcome, error) {
	ref := RunRef{Number: int(row.Number), QuorumVersion: row.QuorumVersion, Status: row.Status}
	if row.View != nil {
		ref.View = *row.View
	}
	if len(row.Source) > 0 {
		if err := json.Unmarshal(row.Source, &ref.Source); err != nil {
			return Outcome{}, fmt.Errorf("the source of run #%d: %w", row.Number, err)
		}
	}
	profiles, err := countsOf(row.Counts)
	if err != nil {
		return Outcome{}, fmt.Errorf("the counts of run #%d: %w", row.Number, err)
	}
	return Outcome{Run: ref, Project: project, Status: StatusDuplicate, Duplicate: true, Gaps: int(row.Gaps), Profiles: profiles}, nil
}

// gzipped compresses the bytes of a result, which are kept exact.
func gzipped(body []byte) ([]byte, error) {
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	if _, err := zw.Write(body); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// gunzipped is the bytes of a run as they were uploaded: gunzipped to the size the run says and no
// further, and checked against the digest it was stored with. Bytes that are not the ones that were
// stored are an error, and never served or read.
func gunzipped(gz []byte, size int32, digest []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(zr, int64(size)+1))
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(body); int64(len(body)) != int64(size) || !bytes.Equal(sum[:], digest) {
		return nil, errors.New("they are not the bytes that were stored")
	}
	return body, nil
}
