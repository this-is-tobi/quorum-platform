package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// Run is a run as a read of it takes it: the row it is, the release it is of and how far along the
// reading is.
type Run struct {
	ID        uuid.UUID
	ProjectID uuid.UUID
	Number    int32
	Version   string
	Family    string

	// provenance and claims are how the result reached the platform, as the run keeps them, which the steps that follow
	// the read are told of.
	provenance string
	claims     []byte
	// after are the steps that follow the read, in order.
	after []AfterRead
	// started is when the reading began, which ingest_ms is measured from.
	started time.Time
	// summary is what the document says of itself, which the caller has made already for the
	// outcome it answers: read makes it when it is not given.
	summary *summary
}

// summary is what the platform keeps of a result besides its bytes and its occurrences: its
// view and source, which profiles it ran with and how many findings each has in each list, when it
// started and how long it took, the meta as it stands, what it reviewed of each file, and what it
// says of each profile that makes its silence about a finding no evidence.
type summary struct {
	view       string
	source     map[string]any
	profiles   []string
	counts     []ProfileCounts
	startedAt  *time.Time
	durationMs *int64
	meta       map[string]any
	files      coverage
	facts      map[string]profileFacts
}

// coverage is the rows of run_files, as the columns the unnest of a row of each takes.
type coverage struct {
	profiles, paths, statuses, reasons, gapReasons []string
	hasLeft, hasGap                                []bool
}

// profileFacts is what a run says of one of its profiles that makes its silence about a finding no
// evidence, whatever it says of the finding's file (PF14, PF62, PF66): the finder was asked nothing, so
// every file reads reviewed though no model read it; a gap of the profile names no file and can drop a
// finding without placing it in a file, which then reads reviewed; the scanners whose reports it read,
// without which a scanner's finding cannot be found again; and a public view that withheld discarded
// findings. A finding's history reads it from the run, and never the run's meta.
type profileFacts struct {
	AsksNothing bool `json:"asksNothing,omitempty"`
	// Gap is the reason of the first gap of the profile that names no file and can drop any finding
	// without placing it, a reason the platform does not know included.
	Gap string `json:"gap,omitempty"`
	// ScannerGap is the reason of the first gap of the profile that names no file and can drop a
	// scanner's finding without placing it: those of Gap, and those of the scanner reports.
	ScannerGap string `json:"scannerGap,omitempty"`
	// Scanners are the names the scanner reports the run read for the profile give, a report that could
	// not be read at all aside.
	Scanners []string `json:"scanners"`
	Withheld bool     `json:"withheld,omitempty"`
}

func objectOf(v any) map[string]any { o, _ := v.(map[string]any); return o }

func listOf(v any) []any { l, _ := v.([]any); return l }

// summarize reads what a document says of itself. The document has passed the schema and the
// cross-checks, so each shape is the one the release writes, and a value that is not is left out
// rather than read.
func summarize(doc map[string]any, view string) *summary {
	meta := objectOf(doc["meta"])
	sum := &summary{view: view, meta: meta, source: objectOf(meta["source"])}
	if started, ok := meta["startedAt"].(string); ok {
		if t, err := time.Parse(time.RFC3339Nano, started); err == nil {
			t = store.Timestamp(t.UTC())
			sum.startedAt = &t
		}
	}
	if d, ok := meta["durationMs"].(float64); ok {
		ms := int64(d)
		sum.durationMs = &ms
	}

	profiles := objectOf(meta["profiles"])
	for id := range profiles {
		sum.profiles = append(sum.profiles, id)
	}
	sort.Strings(sum.profiles)
	counted := map[string]*ProfileCounts{}
	for _, id := range sum.profiles {
		counted[id] = &ProfileCounts{Profile: id}
		if view == "public" {
			// A public view lists the scanner's discarded findings alone and states how many the profile
			// discarded: that is the number, since the finder's are withheld.
			if d, ok := objectOf(profiles[id])["discarded"].(float64); ok {
				counted[id].Discarded = int(d)
			}
		}
	}
	for _, list := range verdictLists {
		for _, item := range listOf(doc[list]) {
			c := counted[asString(objectOf(item)["profile"])]
			switch {
			case c == nil:
			case list == "kept":
				c.Kept++
			case list == "unreviewed":
				c.Unreviewed++
			case list == "discarded" && view != "public":
				c.Discarded++
			}
		}
	}
	sum.counts = make([]ProfileCounts, 0, len(sum.profiles))
	for _, id := range sum.profiles {
		sum.counts = append(sum.counts, *counted[id])
	}
	sum.files = coverageOf(meta, sum.profiles)
	sum.facts = factsOf(doc, sum.profiles, view)
	return sum
}

// The reasons of a gap that names no file which drop no finding without placing it (PF66): binary,
// submodule and secret list their files in meta.leftOut, each unreviewed in the coverage with that
// reason, too-large and reply-cut-off list their ranges in the coverage, and vote-failed names its file.
// The file's own coverage answers for them.
var placedReasons = map[string]bool{
	"binary": true, "submodule": true, "secret": true, "too-large": true, "reply-cut-off": true, "vote-failed": true,
}

// The reasons of a gap of a scanner report, which can leave a scanner's candidates unread and say nothing
// of the finder's findings (PF66).
var scannerReasons = map[string]bool{"report-unreadable": true, "report-partial": true, "issues-capped": true}

// factsOf is what the document says of each of its profiles that makes its silence no evidence. A gap
// that names no file is one when its reason can drop a finding without placing it: findings-capped,
// finding-unreadable, research-unusable, research-failed, provider-down, request-too-large, token-cap,
// review-deadline, interrupted, and a reason the platform does not know, which a later release may
// write; and, for a scanner's finding alone, a gap of a scanner report (PF62, PF66). A public view
// withheld discarded findings of a profile when it states more of them than it lists.
func factsOf(doc map[string]any, profiles []string, view string) map[string]profileFacts {
	meta := objectOf(doc["meta"])
	listed := map[string]int{}
	for _, item := range listOf(doc["discarded"]) {
		listed[asString(objectOf(item)["profile"])]++
	}
	facts := make(map[string]profileFacts, len(profiles))
	for _, id := range profiles {
		profile := objectOf(objectOf(meta["profiles"])[id])
		stated, _ := profile["discarded"].(float64)
		facts[id] = profileFacts{
			AsksNothing: profile["asksNothing"] == true, Scanners: []string{},
			Withheld: view == "public" && stated > float64(listed[id]),
		}
	}
	for _, item := range listOf(meta["incomplete"]) {
		gap := objectOf(item)
		reason := asString(gap["reason"])
		f, ok := facts[asString(gap["profile"])]
		if _, namesFile := gap["file"].(string); !ok || namesFile || placedReasons[reason] {
			continue
		}
		if f.ScannerGap == "" {
			f.ScannerGap = reason
		}
		if f.Gap == "" && !scannerReasons[reason] {
			f.Gap = reason
		}
		facts[asString(gap["profile"])] = f
	}
	for _, item := range listOf(objectOf(meta["context"])["reports"]) {
		report := objectOf(item)
		// A coverage report has no profile, and gives no finding.
		f, ok := facts[asString(report["profile"])]
		if !ok || report["format"] == "lcov" || report["status"] == "unreadable" {
			continue
		}
		if name := asString(report["scanner"]); !slices.Contains(f.Scanners, name) {
			f.Scanners = append(f.Scanners, name)
		}
		facts[asString(report["profile"])] = f
	}
	return facts
}

var verdictLists = []string{"kept", "discarded", "unreviewed"}

// count counts a kept verdict of the profile as new, when this run made its finding, or as seen before.
func (s *summary) count(profile string, created bool) {
	if s == nil {
		return
	}
	for i := range s.counts {
		if s.counts[i].Profile != profile {
			continue
		}
		if created {
			s.counts[i].New++
		} else {
			s.counts[i].Seen++
		}
		return
	}
}

func asString(v any) string { s, _ := v.(string); return s }

// coverageOf is what each profile reviewed of each file: the entry of its coverage, with whether a
// range was left and whether a gap of the profile names the file, with the first such gap's reason. A
// file a coverage lists twice is listed once, by its first entry.
func coverageOf(meta map[string]any, profiles []string) coverage {
	gaps := map[[2]string]string{}
	for _, item := range listOf(meta["incomplete"]) {
		gap := objectOf(item)
		file, ok := gap["file"].(string)
		key := [2]string{asString(gap["profile"]), file}
		if _, named := gaps[key]; ok && !named {
			gaps[key] = asString(gap["reason"])
		}
	}
	var rows coverage
	listed := map[[2]string]bool{}
	for _, id := range profiles {
		for _, item := range listOf(objectOf(objectOf(meta["profiles"])[id])["coverage"]) {
			entry := objectOf(item)
			file := asString(entry["file"])
			key := [2]string{id, file}
			if listed[key] {
				continue
			}
			listed[key] = true
			rows.profiles = append(rows.profiles, id)
			rows.paths = append(rows.paths, file)
			rows.statuses = append(rows.statuses, asString(entry["status"]))
			rows.reasons = append(rows.reasons, asString(entry["reason"]))
			rows.hasLeft = append(rows.hasLeft, len(listOf(entry["left"])) > 0)
			reason, named := gaps[key]
			rows.hasGap = append(rows.hasGap, named)
			rows.gapReasons = append(rows.gapReasons, reason)
		}
	}
	return rows
}

// marshal writes a value as JSON for a column, with no HTML escaping, which a column has no use for.
func marshal(v any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}

// countsOf reads the counts a run keeps, by profile, back as the list an outcome carries.
func countsOf(raw []byte) ([]ProfileCounts, error) {
	counts := []ProfileCounts{}
	if len(raw) == 0 {
		return counts, nil
	}
	var stored map[string]ProfileCounts
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, err
	}
	for id, c := range stored {
		c.Profile = id
		counts = append(counts, c)
	}
	slices.SortFunc(counts, func(a, b ProfileCounts) int {
		switch {
		case a.Profile < b.Profile:
			return -1
		case a.Profile > b.Profile:
			return 1
		}
		return 0
	})
	return counts, nil
}

// read writes what a result holds for a run that was stored unread, in the transaction q belongs
// to, which holds the project's row: its verdicts, as the occurrences of the project's findings, by the
// adapter of the run's family; then the run read, with its view, source, profiles, counts, meta and times,
// what it says of each profile that makes its silence no evidence, and what it reviewed of each file. doc
// has had U+0000 written as its label in every text and key, so that every value stored is one a column
// holds. It returns what the steps that follow the read decided.
func read(ctx context.Context, q *db.Queries, run Run, doc map[string]any) (Decided, error) {
	none := Decided{}
	sum := run.summary
	if sum == nil {
		sum = summarize(doc, viewOf(objectOf(doc["meta"])))
	}
	// The verdicts come first: which kept findings are new is known only once they are written, and the
	// counts the run keeps say it. The summary is shared, so the caller's outcome has them too.
	run.summary = sum
	if err := readFamily(ctx, q, run, doc); err != nil {
		return none, err
	}
	meta, err := marshal(sum.meta)
	if err != nil {
		return none, err
	}
	var source []byte
	if sum.source != nil {
		if source, err = marshal(sum.source); err != nil {
			return none, err
		}
	}
	stored := map[string]ProfileCounts{}
	for _, c := range sum.counts {
		stored[c.Profile] = c
	}
	counts, err := marshal(stored)
	if err != nil {
		return none, err
	}
	facts, err := marshal(sum.facts)
	if err != nil {
		return none, err
	}
	ingestMs, _ := int32Of(min(time.Since(run.started).Milliseconds(), math.MaxInt32))
	err = q.MarkRunRead(ctx, db.MarkRunReadParams{
		ID: run.ID, View: &sum.view, Source: source, Profiles: sum.profiles, Family: &run.Family, Meta: meta, Counts: counts,
		StartedAt: sum.startedAt, DurationMs: sum.durationMs, IngestMs: &ingestMs, ProfileFacts: facts,
	})
	if err != nil {
		return none, err
	}
	if len(sum.files.paths) > 0 {
		err = q.InsertRunFiles(ctx, db.InsertRunFilesParams{
			RunID: run.ID, Profiles: sum.files.profiles, Paths: sum.files.paths, Statuses: sum.files.statuses,
			Reasons: sum.files.reasons, HasLeft: sum.files.hasLeft, HasGap: sum.files.hasGap, GapReasons: sum.files.gapReasons,
		})
		if err != nil {
			return none, err
		}
	}
	return run.afterRead(ctx, q)
}

// afterRead runs the steps that follow the read of the run, in order, and stops at the first that fails. Each is told of the
// run as it was read, with its own copy of what is shared with the outcome. It returns what they decided between them.
func (r Run) afterRead(ctx context.Context, q *db.Queries) (Decided, error) {
	var decided Decided
	if len(r.after) == 0 {
		return decided, nil
	}
	claims, err := claimsOf(r.claims)
	if err != nil {
		return decided, fmt.Errorf("the claims of run #%d: %w", r.Number, err)
	}
	told := ReadRun{
		ID: r.ID, ProjectID: r.ProjectID, Number: r.Number, Provenance: r.provenance, Claims: claims,
		Profiles: slices.Clone(r.summary.profiles), Source: maps.Clone(r.summary.source),
	}
	for _, step := range r.after {
		did, err := step(ctx, q, told)
		if err != nil {
			return decided, err
		}
		decided = decided.plus(did)
	}
	return decided, nil
}

// ReadPending reads the runs that were stored unread whose release the platform now reads, in the
// order of their numbers, one run to a transaction taken with for update skip locked: several
// servers share the work, and a run is read once. The server runs it when it starts and again at
// each housekeeping tick, so that a run stored by a server that did not hold its release, during a
// rolling update, is read by one that does.
//
// A run is read under the limit of d, the cap the platform has now. One that fails the checks that follow the
// release's, a judgment's, the schema and the cross-checks, is set to refused with the problem's code
// and title, and is never read again; so is one stored under a larger cap and over this one, before it
// is unpacked, as an upload over the cap is. A run whose read fails for no fault of its result, bytes
// that are not the ones that were stored, a row the database refuses or a panic, is logged as an error with its
// project and its number and left unread for the next pass, which this pass goes on without. A run
// whose release the platform still does not read is left as it is. It returns the first failure of the
// database that is no run's, which leaves the runs it did not reach unread for the next pass.
func ReadPending(ctx context.Context, d Deps) error {
	versions, err := readableVersions(ctx, d)
	if err != nil || len(versions) == 0 {
		return err
	}
	if d.Limit <= 0 {
		d.Limit = config.DefaultMaxResultBytes
	}
	failed := []uuid.UUID{}
	for {
		more, err := readNext(ctx, d, versions, &failed)
		if err != nil {
			return err
		}
		if !more {
			return nil
		}
	}
}

// readableVersions is the releases that wrote the runs stored unread, those the platform now reads alone:
// what it reads is the contracts' to say, which hold a later patch to be read as the one before it.
func readableVersions(ctx context.Context, d Deps) ([]string, error) {
	var unread []string
	err := d.Store.WithOrg(ctx, func(q *db.Queries) error {
		var err error
		unread, err = q.UnreadVersions(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("the releases of the runs stored unread: %w", err)
	}
	return slices.DeleteFunc(unread, func(version string) bool {
		return d.Contracts.Classify(version).Kind != contracts.Held
	}), nil
}

// runFailure is a read of a run that failed for no fault of its result. It ends the run's transaction,
// which writes nothing, and the pass goes on without the run.
type runFailure struct{ err error }

func (f *runFailure) Error() string { return f.err.Error() }

func (f *runFailure) Unwrap() error { return f.err }

// readNext takes the next pending run the pass has not failed to read, if there is one, and reads it or
// refuses it. A run it fails to read is added to failed, and the pass goes on.
func readNext(ctx context.Context, d Deps, versions []string, failed *[]uuid.UUID) (more bool, err error) {
	var row db.NextPendingRunRow
	err = d.Store.WithOrg(ctx, func(q *db.Queries) error {
		var err error
		row, err = q.NextPendingRun(ctx, db.NextPendingRunParams{Versions: versions, Failed: *failed})
		if errors.Is(err, store.ErrNoRows) {
			more = false
			return nil
		}
		if err != nil {
			return err
		}
		more = true
		started := time.Now()
		if err := q.LockProject(ctx, row.ProjectID); err != nil {
			return err
		}
		if err := readRecovered(func() error { return readRun(ctx, q, d, row, started) }); err != nil {
			return &runFailure{err: err}
		}
		return nil
	})
	var failure *runFailure
	if errors.As(err, &failure) && ctx.Err() == nil {
		obs.Log(ctx).Error("a stored result could not be read", "project", row.ProjectID.String(), "run", row.Number, "error", failure.err.Error())
		*failed = append(*failed, row.ID)
		return true, nil
	}
	return more, err
}

// readRecovered is what read returned, or the panic it ended with as an error. A stored result is read again at each start, so one
// whose read ended the process would stop every replica for as long as it is stored.
func readRecovered(read func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = obs.Panicked(v)
		}
	}()
	return read()
}

// readRun reads a pending run, or refuses it, in the transaction q belongs to, which holds the run's
// project. It returns an error for a read that failed for no fault of the result.
func readRun(ctx context.Context, q *db.Queries, d Deps, row db.NextPendingRunRow, started time.Time) error {
	log := obs.Log(ctx)
	doc, refused, err := pendingDocument(d.Contracts, row, d.Limit)
	if err != nil {
		return err
	}
	if refused != nil {
		refusal, err := marshal(map[string]string{"code": refused.Code, "title": refused.Title})
		if err != nil {
			return err
		}
		if err := q.RefuseRun(ctx, db.RefuseRunParams{ID: row.ID, Refusal: refusal}); err != nil {
			return err
		}
		log.Info("a stored result was refused when read", "project", row.ProjectID.String(), "run", row.Number, "code", refused.Code)
		return nil
	}
	labelNUL(doc)
	meta := objectOf(doc["meta"])
	class := d.Contracts.Classify(row.QuorumVersion)
	run := Run{
		ID: row.ID, ProjectID: row.ProjectID, Number: row.Number, Version: row.QuorumVersion, Family: class.Family,
		provenance: row.Provenance, claims: row.Claims, after: d.AfterRead, started: started, summary: summarize(doc, viewOf(meta)),
	}
	decided, err := read(ctx, q, run, doc)
	if err != nil {
		return err
	}
	if err := recordRules(ctx, q, row.ProjectID, row.Number, decided, d.now()); err != nil {
		return err
	}
	log.Info("a stored result was read", "project", row.ProjectID.String(), "run", row.Number)
	return nil
}

// pendingDocument is a pending run's document, or the problem that refuses it. Its bytes were
// checked as far as its release goes when it was uploaded, and the rest now, under the cap the
// platform has now: that they are within it, told before they are unpacked; that they are what was
// stored, which is an error and never a refusal, since bytes that changed are the storage's doing and
// not the uploader's; that the document holds what the cap allows; that it is JSON that names the
// release the run says; and the checks of a release the platform holds.
func pendingDocument(c *contracts.Contracts, row db.NextPendingRunRow, limit int64) (map[string]any, *problem.Problem, error) {
	if int64(row.SizeBytes) > limit {
		return nil, tooLarge(limit), nil
	}
	body, err := gunzipped(row.BytesGz, row.SizeBytes, row.Digest)
	if err != nil {
		return nil, nil, fmt.Errorf("its stored bytes: %w", err)
	}
	switch err := precheck(body, limit); {
	case errors.Is(err, errTooComplex):
		return nil, tooComplex(), nil
	case err != nil:
		return nil, notJSON(), nil
	}
	decoded, err := decode(body)
	if err != nil {
		return nil, notJSON(), nil
	}
	meta, version, ok := versionOf(decoded)
	if !ok || version != row.QuorumVersion {
		return nil, notAResult(), nil
	}
	if class := c.Classify(version); class.Kind != contracts.Held {
		return nil, nil, fmt.Errorf("run #%d is of quorum %s, which the platform read when it was chosen and does not now", row.Number, version)
	}
	if _, refused, err := refusal(c, version, decoded, meta); err != nil || refused != nil {
		return nil, refused, err
	}
	return decoded.(map[string]any), nil, nil
}
