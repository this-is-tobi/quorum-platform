package ingest

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// Concurrent is how many uploads are read at once: the fifth is told to wait.
	Concurrent = 4
	// bodyReadTimeout is how long an upload's body may take to arrive, over Huma's default of
	// five seconds, which a result of the cap's size over a slow link would not make.
	bodyReadTimeout = 2 * time.Minute
)

// The closed set an upload's metric is labelled with.
const (
	outcomeBusy    = "busy"
	outcomeError   = "error"
	outcomeRefused = "refused"
)

// Refusal is why a run was refused when it was read.
type Refusal struct {
	Code  string `json:"code" doc:"The problem's dotted code."`
	Title string `json:"title" doc:"The problem's title: the sentence a person reads."`
}

// RunRow is a run as the list of a project's runs shows it.
type RunRow struct {
	Number        int            `json:"number" doc:"The run's number in its project."`
	Provenance    string         `json:"provenance" enum:"upload,ci,runner" doc:"How the result reached the platform."`
	UploadedBy    string         `json:"uploadedBy" doc:"The name of the person who uploaded it, empty when it was not a person."`
	Claims        *CIClaims      `json:"claims,omitempty" doc:"What the CI job that submitted it was, for a run whose provenance is ci."`
	Source        map[string]any `json:"source,omitempty" doc:"Where the review's diff came from. Empty while nothing was read of the result."`
	QuorumVersion string         `json:"quorumVersion" doc:"The quorum release that wrote the result."`
	View          string         `json:"view,omitempty" enum:"full,public" doc:"A full result or a public view. Empty while nothing was read of it."`
	Status        string         `json:"status" enum:"read,stored-unread,refused" doc:"read, stored unread for a version the platform does not read, or refused when it was read."`
	ReceivedAt    time.Time      `json:"receivedAt" doc:"When the platform received the result."`
	Kept          int            `json:"kept" doc:"The findings the panel kept, over every profile."`
	New           int            `json:"new" doc:"Of its kept, the findings it found first."`
	Gaps          *int           `json:"gaps,omitempty" doc:"The gaps its result lists (meta.incomplete). Absent for a run that was not read."`
	DurationMs    *int64         `json:"durationMs,omitempty" doc:"How long the review took, as the result states it."`
	TokensIn      *int64         `json:"tokensIn,omitempty" doc:"meta.usage.inputTokens. Absent in a public view and when the result holds none."`
	TokensOut     *int64         `json:"tokensOut,omitempty" doc:"meta.usage.outputTokens. Absent in a public view and when the result holds none."`
}

// RunProfile is what a run holds of one profile: the counts of its findings, and the votes the panel cast on them.
type RunProfile struct {
	Profile    string `json:"profile" doc:"The profile's id."`
	Kept       int    `json:"kept" doc:"The findings the panel kept."`
	Unreviewed int    `json:"unreviewed" doc:"The findings the review left unreviewed."`
	Discarded  int    `json:"discarded" doc:"The findings the panel discarded. In a public view, the count the result states, which includes the finder's, withheld from the view."`
	Votes      int    `json:"votes" doc:"The votes the panel cast on the findings it was asked about, one for each lens of each finding, a vote that gave no answer included. A public view lists the votes of the findings it holds alone."`
}

// RunFiles is a run's coverage, each file of each profile in one of five places.
type RunFiles struct {
	Whole      int `json:"whole" doc:"Reviewed, nothing left and no gap."`
	Part       int `json:"part" doc:"Partial, or reviewed with a range left."`
	Excluded   int `json:"excluded" doc:"Left out of the review."`
	Unreviewed int `json:"unreviewed" doc:"Any other status."`
	Gap        int `json:"gap" doc:"Reviewed, no range left, and a gap of the profile names the file."`
}

// RunFilesOf is the files of a run as the database counts them.
func RunFilesOf(row db.RunFileCountsRow) RunFiles {
	return RunFiles{Whole: int(row.Whole), Part: int(row.Part), Excluded: int(row.Excluded), Unreviewed: int(row.Unreviewed), Gap: int(row.Gap)}
}

// RunCounts is how many runs a project holds over every page of its list, by what became of them.
type RunCounts struct {
	Total        int `json:"total" doc:"Every run of the project."`
	StoredUnread int `json:"storedUnread" doc:"Of them, the runs stored unread."`
	Refused      int `json:"refused" doc:"Of them, the runs refused when they were read."`
}

// RunPage is a page of a project's runs, the newest first.
type RunPage struct {
	Rows   []RunRow  `json:"rows" nullable:"false" doc:"The page's runs, the newest first."`
	Next   string    `json:"next,omitempty" doc:"The cursor that reads the next page. Absent on the last."`
	Counts RunCounts `json:"counts" doc:"The project's runs by what became of them, over every page and not the page's alone."`
}

// Unread says why a run stored, not read, is not read: the version of quorum that wrote it, whether that is no
// release's, and whether the release is newer than the newest this platform holds.
type Unread struct {
	Version     string `json:"version" doc:"The version of quorum that wrote the result."`
	Newer       bool   `json:"newer" doc:"Its release is newer than the newest this platform holds. False for one between releases it holds, and for a version that is no release."`
	NotReleased bool   `json:"notReleased" doc:"Its version is a pre-release or a build, which no release of the platform reads: the result stays unread."`
}

// RunView is a run, with its meta as it was stored.
type RunView struct {
	Number        int            `json:"number" doc:"The run's number in its project."`
	Provenance    string         `json:"provenance" enum:"upload,ci,runner" doc:"How the result reached the platform."`
	UploadedBy    string         `json:"uploadedBy" doc:"The name of the person who uploaded it, empty when it was not a person."`
	Claims        *CIClaims      `json:"claims,omitempty" doc:"What the CI job that submitted it was, for a run whose provenance is ci: the claims its forge's token made, as the platform verified them."`
	Source        map[string]any `json:"source,omitempty" doc:"Where the review's diff came from."`
	QuorumVersion string         `json:"quorumVersion" doc:"The quorum release that wrote the result."`
	View          string         `json:"view,omitempty" enum:"full,public" doc:"A full result or a public view."`
	Status        string         `json:"status" enum:"read,stored-unread,refused" doc:"read, stored unread for a version the platform does not read, or refused when it was read."`
	Refusal       *Refusal       `json:"refusal,omitempty" doc:"Why the run was refused when it was read, for a run that was."`
	Unread        *Unread        `json:"unread,omitempty" doc:"Why the run is not read, for a run stored, not read."`
	Files         *RunFiles      `json:"files,omitempty" doc:"What the run reviewed of its files, one for each profile's coverage of a path, as the graph of each run's coverage counts them. Absent for a run that was not read."`
	Profiles      []RunProfile   `json:"profiles" nullable:"false" doc:"What the run holds of each profile, in the order the result lists them. Empty while nothing was read of it."`
	StartedAt     *time.Time     `json:"startedAt,omitempty" doc:"When the review started, as the result says."`
	DurationMs    *int64         `json:"durationMs,omitempty" doc:"How long the review took."`
	ReceivedAt    time.Time      `json:"receivedAt" doc:"When the platform received the result."`
	IngestMs      *int32         `json:"ingestMs,omitempty" doc:"How long reading the result took, in milliseconds."`
	Meta          map[string]any `json:"meta,omitempty" doc:"The result's meta, as it was stored, with U+0000 written as <U+0000>."`
}

type uploadInput struct {
	Project string `path:"project" doc:"The project's slug."`
	RawBody []byte `contentType:"application/json"`
}

type uploadOutput struct {
	Status int
	Body   Outcome
}

type runsInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Cursor  string `query:"cursor" maxLength:"200" doc:"The next of a page before, as that page gave it."`
	Limit   int32  `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"How many runs a page holds."`
}

type runsOutput struct{ Body RunPage }

type runInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Run     int32  `path:"run" minimum:"1" doc:"The run's number in the project."`
}

type runOutput struct{ Body RunView }

type resultOutput struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

func busy() *problem.Problem {
	return problem.New(http.StatusTooManyRequests, "upload.busy",
		"The platform is reading "+strconv.Itoa(Concurrent)+" results already: try again in a few seconds.")
}

func runNotFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "run.not-found", "No such run.")
}

// gate lets four uploads through at once and answers the fifth 429 upload.busy, before its body
// is read: the platform holds at most four results in memory, whatever is asked of it.
func gate(metrics *obs.Metrics) func(huma.Context, func(huma.Context)) {
	return api.AtMost(Concurrent, func() *problem.Problem {
		metrics.Uploads.WithLabelValues(outcomeBusy).Inc()
		return busy().WithHeader("Retry-After", "5")
	})
}

// outcomeLabel is the label an upload's result counts under, from the closed set.
func outcomeLabel(o Outcome, err error) string {
	var refused *problem.Problem
	switch {
	case errors.As(err, &refused):
		return outcomeRefused
	case err != nil:
		return outcomeError
	default:
		return o.Status
	}
}

// uploadStatus is the status an outcome is answered with: 201 for a new run read, 202 for one kept
// unread, 200 for bytes that were a run already.
func uploadStatus(o Outcome) int {
	switch o.Status {
	case StatusDuplicate:
		return http.StatusOK
	case StatusStoredUnread:
		return http.StatusAccepted
	default:
		return http.StatusCreated
	}
}

// Register adds the routes of the runs: the upload, which needs runs.upload, and the list of a
// project's runs, a run and its exact bytes, which need runs.read. d.Limit is the cap on a result;
// Huma stops the read at the cap plus one byte, so that a body of exactly the cap is read whole and
// one byte more is refused.
func Register(a huma.API, reg *routes.Registry, d Deps) {
	if d.Limit <= 0 {
		d.Limit = config.DefaultMaxResultBytes
	}
	s, c, metrics, limit := d.Store, d.Contracts, d.Metrics, d.Limit
	schemas := a.OpenAPI().Components.Schemas
	outcomeSchema := schemas.Schema(reflect.TypeFor[Outcome](), true, "")
	described := func(description string) *huma.Response {
		return &huma.Response{Description: description, Content: map[string]*huma.MediaType{"application/json": {Schema: outcomeSchema}}}
	}
	// Huma adds the answer of an error to an operation that names no response of its own, and this
	// one names two more than its default.
	failure := &huma.Response{
		Description: "Error",
		Content:     map[string]*huma.MediaType{"application/problem+json": {Schema: schemas.Schema(reflect.TypeFor[problem.Problem](), true, "")}},
	}
	// Huma marks the body of an operation with a RawBody required, and refuses an empty one in its own words:
	// the pointer is kept to say, once it is registered, that an empty file is no more required than another
	// is valid, and is refused by the platform's checks as the file that is no JSON it is.
	requestBody := &huma.RequestBody{Description: "The result's bytes, exactly as quorum wrote them with -f json."}
	api.RegisterBearer(a, reg, huma.Operation{
		OperationID: "upload-run",
		Method:      http.MethodPost,
		Path:        "/v1/projects/{project}/runs",
		Summary:     "Upload a quorum result",
		Description: "The body is the result's bytes, as quorum wrote them with -f json. They are checked against the schema of the " +
			"release that wrote them, kept exactly, and read. Answers 201 for a new run, 200 for bytes that are a run of the project already, " +
			"and 202 for a result the platform does not read, which is kept: one of a release it does not hold yet is read once it does, " +
			"one of a pre-release or a build of quorum never. " +
			"A project that is archived takes no new result: 409 project.archived. " +
			"The route takes a person's session, or a submit token as `Authorization: Bearer`, which a CI job is given at POST /v1/token and which " +
			"submits to its own project alone: the run is then of the provenance `ci` and keeps the claims of the job. A request with an " +
			"Authorization header is read by it alone, and a cookie beside it is not read: 401 auth.token-invalid for a token that is unknown, " +
			"has ended or is none, and 403 auth.token-scope for a token of another project.",
		Tags:            []string{"runs"},
		DefaultStatus:   http.StatusCreated,
		MaxBodyBytes:    limit + 1,
		BodyReadTimeout: bodyReadTimeout,
		Metadata:        map[string]any{api.UploadOperation: true},
		Middlewares:     huma.Middlewares{gate(metrics)},
		// The body is read as bytes and never parsed by Huma, which would hold it to a schema of its own
		// and refuse, in its words, what the platform's checks refuse in theirs.
		SkipValidateBody: true,
		RequestBody:      requestBody,
		Responses: map[string]*huma.Response{
			"200":     described("These exact bytes are a run of the project already: that run, and nothing changed."),
			"202":     described("The result is stored, unread: one of a release the platform does not hold yet is read once it holds the release, one of a pre-release or a build of quorum never."),
			"default": failure,
		},
	}, authz.RunsUpload, func(ctx context.Context, in *uploadInput) (*uploadOutput, error) {
		principal, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		started := time.Now()
		outcome, err := Upload(ctx, d, principal, in.Project, in.RawBody)
		metrics.Uploads.WithLabelValues(outcomeLabel(outcome, err)).Inc()
		if err != nil {
			return nil, err
		}
		// The time to read a result: bytes that were a run already, or a result stored unread, were not read.
		if outcome.Status == StatusRead {
			metrics.IngestSeconds.Observe(time.Since(started).Seconds())
		}
		return &uploadOutput{Status: uploadStatus(outcome), Body: outcome}, nil
	})
	requestBody.Required = false

	api.Register(a, reg, huma.Operation{
		OperationID: "list-runs",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/runs",
		Summary:     "The runs of a project, the newest first, a page at a time",
		Tags:        []string{"runs"},
	}, authz.RunsRead, func(ctx context.Context, in *runsInput) (*runsOutput, error) {
		after, err := parseRunCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		var rows []db.ListRunsRow
		var found []db.RunFoundFirstRow
		var counts db.RunCountsRow
		// One snapshot, so that the counts of every page add up to the pages.
		err = s.WithOrgSnapshot(ctx, func(q *db.Queries) error {
			id, err := q.ProjectIDBySlug(ctx, in.Project)
			if err != nil {
				return err
			}
			// One row more than the page, to know whether another page follows.
			if rows, err = q.ListRuns(ctx, db.ListRunsParams{ProjectID: id, After: after, RowLimit: in.Limit + 1}); err != nil {
				return err
			}
			// The findings each run found first are counted as the graphs count them, in the list's snapshot.
			numbers := make([]int32, len(rows))
			for i, r := range rows {
				numbers[i] = r.Number
			}
			if found, err = q.RunFoundFirst(ctx, db.RunFoundFirstParams{ProjectID: id, Runs: numbers}); err != nil {
				return err
			}
			counts, err = q.RunCounts(ctx, id)
			return err
		})
		if errors.Is(err, store.ErrNoRows) {
			return nil, authz.ProjectNotFound()
		}
		if err != nil {
			return nil, err
		}
		page := RunPage{Rows: []RunRow{}, Counts: RunCounts{Total: int(counts.Total), StoredUnread: int(counts.StoredUnread), Refused: int(counts.Refused)}}
		if len(rows) > int(in.Limit) {
			rows = rows[:in.Limit]
			page.Next = runCursor(rows[len(rows)-1].Number)
		}
		foundFirst := make(map[int32]int32, len(found))
		for _, f := range found {
			foundFirst[f.Number] = f.FoundFirst
		}
		for _, r := range rows {
			row, err := runRowOf(r)
			if err != nil {
				return nil, err
			}
			row.New = int(foundFirst[r.Number])
			page.Rows = append(page.Rows, row)
		}
		return &runsOutput{Body: page}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "get-run",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/runs/{run}",
		Summary:     "A run, with its meta as it was stored",
		Tags:        []string{"runs"},
	}, authz.RunsRead, func(ctx context.Context, in *runInput) (*runOutput, error) {
		var row db.GetRunRow
		var votes []db.RunVotesRow
		var files []db.RunFileCountsRow
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			id, err := q.ProjectIDBySlug(ctx, in.Project)
			if err != nil {
				return err
			}
			if row, err = q.GetRun(ctx, db.GetRunParams{ProjectID: id, Number: in.Run}); err != nil {
				return err
			}
			if votes, err = q.RunVotes(ctx, db.RunVotesParams{ProjectID: id, Number: in.Run}); err != nil {
				return err
			}
			files, err = q.RunFileCounts(ctx, db.RunFileCountsParams{ProjectID: id, Runs: []int32{in.Run}})
			return err
		})
		if errors.Is(err, store.ErrNoRows) {
			// The project and the run are two reads of one transaction: which one is missing tells.
			return nil, notFoundOf(ctx, s, in.Project)
		}
		if err != nil {
			return nil, err
		}
		view, err := runViewOf(row, votes, files, c)
		if err != nil {
			return nil, err
		}
		return &runOutput{Body: view}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "get-run-result",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/runs/{run}/result",
		Summary:     "The exact bytes of a run's result, as they were uploaded",
		Tags:        []string{"runs"},
		Responses: map[string]*huma.Response{
			"200": {
				Description: "The result as it was uploaded, byte for byte, as an attachment named run-<number>.json.",
				Content:     map[string]*huma.MediaType{"application/json": {Schema: &huma.Schema{Type: "string", Format: "binary"}}},
			},
		},
	}, authz.RunsRead, func(ctx context.Context, in *runInput) (*resultOutput, error) {
		var stored db.GetRunBytesRow
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			id, err := q.ProjectIDBySlug(ctx, in.Project)
			if err != nil {
				return err
			}
			stored, err = q.GetRunBytes(ctx, db.GetRunBytesParams{ProjectID: id, Number: in.Run})
			return err
		})
		if errors.Is(err, store.ErrNoRows) {
			return nil, notFoundOf(ctx, s, in.Project)
		}
		if err != nil {
			return nil, err
		}
		body, err := gunzipped(stored.BytesGz, stored.SizeBytes, stored.Digest)
		if err != nil {
			return nil, fmt.Errorf("the bytes of run #%d of %s: %w", in.Run, in.Project, err)
		}
		return &resultOutput{
			ContentType:        "application/json",
			ContentDisposition: fmt.Sprintf(`attachment; filename="run-%d.json"`, in.Run),
			Body:               body,
		}, nil
	})
}

// notFoundOf says which of the project and the run a request named is missing: the project when
// it does not exist, else the run.
func notFoundOf(ctx context.Context, s *store.Store, project string) error {
	err := s.WithOrgRead(ctx, func(q *db.Queries) error {
		_, err := q.ProjectIDBySlug(ctx, project)
		return err
	})
	switch {
	case errors.Is(err, store.ErrNoRows):
		return authz.ProjectNotFound()
	case err != nil:
		return err
	}
	return runNotFound()
}

// claimsOf reads the claims a run keeps of the CI job that submitted it, nil when the column is null: a run that nobody's
// CI submitted has none.
func claimsOf(raw []byte) (*CIClaims, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	claims := &CIClaims{}
	if err := json.Unmarshal(raw, claims); err != nil {
		return nil, err
	}
	return claims, nil
}

// objectColumn reads a jsonb column that holds an object, nil when the column is null.
func objectColumn(raw []byte) (map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, err
	}
	return object, nil
}

// runRowOf is a run as the list shows it. What only a read run holds (its gaps, its time) is left out of one that
// was not read, and the tokens of a public view, which withholds them. The findings it found first are not the stored
// counts': the list counts them at every read, as the graphs do, since a run read after a later one can take a finding's
// first run from it.
func runRowOf(r db.ListRunsRow) (RunRow, error) {
	row := RunRow{
		Number: int(r.Number), Provenance: r.Provenance, UploadedBy: r.UploadedBy, QuorumVersion: r.QuorumVersion, Status: r.Status,
		ReceivedAt: r.ReceivedAt,
	}
	var err error
	if row.Claims, err = claimsOf(r.Claims); err != nil {
		return RunRow{}, err
	}
	if row.Source, err = objectColumn(r.Source); err != nil {
		return RunRow{}, err
	}
	if r.View != nil {
		row.View = *r.View
	}
	counts, err := countsOf(r.Counts)
	if err != nil {
		return RunRow{}, err
	}
	for _, c := range counts {
		row.Kept += c.Kept
	}
	if r.Status != StatusRead {
		return row, nil
	}
	gaps := int(r.Gaps)
	row.Gaps, row.DurationMs = &gaps, r.DurationMs
	if row.View != ViewPublic {
		row.TokensIn, row.TokensOut, _ = UsageOf(r.Usage)
	}
	return row, nil
}

// UsageOf reads a run's usage as its result states it: tokens as whole numbers, the cost when it is stated.
// A usage that is no object, or a number that is no number, is none.
func UsageOf(raw []byte) (in, out *int64, cost *float64) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	var usage struct {
		InputTokens  *float64 `json:"inputTokens"`
		OutputTokens *float64 `json:"outputTokens"`
		CostUsd      *float64 `json:"costUsd"`
	}
	if json.Unmarshal(raw, &usage) != nil {
		return nil, nil, nil
	}
	whole := func(n *float64) *int64 {
		if n == nil || math.IsNaN(*n) || math.IsInf(*n, 0) || *n < 0 || *n > math.MaxInt64/2 {
			return nil
		}
		v := int64(math.Round(*n))
		return &v
	}
	return whole(usage.InputTokens), whole(usage.OutputTokens), usage.CostUsd
}

// runCursor is the place after which a page of runs begins: the number of the last run of the page before.
func runCursor(number int32) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(int(number))))
}

func notARunCursor() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: cursor: it is not one this platform gave.")
}

// parseRunCursor reads a cursor a page gave, and refuses anything else.
func parseRunCursor(text string) (*int32, error) {
	if text == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return nil, notARunCursor()
	}
	number, err := strconv.ParseInt(string(raw), 10, 32)
	if err != nil || number < 1 || runCursor(int32(number)) != text {
		return nil, notARunCursor()
	}
	after := int32(number)
	return &after, nil
}

// runProfilesOf is what a run holds of each profile, in the order its result lists them: the counts the run
// kept, and the votes the database holds for the profile's findings.
func runProfilesOf(row db.GetRunRow, votes []db.RunVotesRow) ([]RunProfile, error) {
	counts, err := countsOf(row.Counts)
	if err != nil {
		return nil, err
	}
	byProfile := map[string]ProfileCounts{}
	for _, c := range counts {
		byProfile[c.Profile] = c
	}
	cast := map[string]int{}
	for _, v := range votes {
		cast[v.Profile] = int(v.Votes)
	}
	profiles := make([]RunProfile, 0, len(row.Profiles))
	for _, id := range row.Profiles {
		c := byProfile[id]
		profiles = append(profiles, RunProfile{Profile: id, Kept: c.Kept, Unreviewed: c.Unreviewed, Discarded: c.Discarded, Votes: cast[id]})
	}
	return profiles, nil
}

func runViewOf(row db.GetRunRow, votes []db.RunVotesRow, files []db.RunFileCountsRow, held *contracts.Contracts) (RunView, error) {
	view := RunView{
		Number: int(row.Number), Provenance: row.Provenance, UploadedBy: row.UploadedBy, QuorumVersion: row.QuorumVersion,
		Status: row.Status, StartedAt: row.StartedAt, DurationMs: row.DurationMs, ReceivedAt: row.ReceivedAt, IngestMs: row.IngestMs,
	}
	if row.View != nil {
		view.View = *row.View
	}
	var err error
	if view.Claims, err = claimsOf(row.Claims); err != nil {
		return RunView{}, err
	}
	if view.Profiles, err = runProfilesOf(row, votes); err != nil {
		return RunView{}, err
	}
	if view.Source, err = objectColumn(row.Source); err != nil {
		return RunView{}, err
	}
	if view.Meta, err = objectColumn(row.Meta); err != nil {
		return RunView{}, err
	}
	if row.Status == StatusRead {
		view.Files = &RunFiles{}
		if len(files) > 0 {
			*view.Files = RunFilesOf(files[0])
		}
	}
	if row.Status == StatusStoredUnread {
		view.Unread = &Unread{Version: row.QuorumVersion, Newer: held.Newer(row.QuorumVersion), NotReleased: !contracts.Released(row.QuorumVersion)}
	}
	if len(row.Refusal) > 0 {
		view.Refusal = &Refusal{}
		if err := json.Unmarshal(row.Refusal, view.Refusal); err != nil {
			return RunView{}, err
		}
	}
	return view, nil
}
