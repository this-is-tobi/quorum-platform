package ingest_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	titleNotJSON    = "The file is not JSON."
	titleNotAResult = "The file is not a quorum result: it has no meta.version, or one that is no semantic version."
	titleJudged     = "A judgment's result measures the panel, not the code: upload a review's result."
	titleBusy       = "The platform is reading 4 results already: try again in a few seconds."
)

func titleOlder(version string) string {
	return "The result is of quorum " + version + ", older than 0.18.0, the first release this platform reads: review again with quorum 0.18.0 or later."
}

// notValid is the title of a refusal at a path, with the words of a cross-check when it has any.
func notValid(version, path, words string) string {
	title := "The result is not one quorum " + version + " writes, at " + path
	if words != "" {
		title += ": " + words
	}
	return title + "."
}

func TestTheChecksRefuseInTheirOrder(t *testing.T) {
	const limit = 8192
	e := newEnv(t, platformtest.Options{MaxResultBytes: limit})

	cases := []struct {
		name   string
		body   []byte
		status int
		code   string
		title  string
	}{
		{"a body of limit + 1 bytes", bytes.Repeat([]byte("a"), limit+1), 413, "upload.too-large", "The result is over the platform's cap of 8.0 KiB."},
		{"a body over the cap that is a result", append(fixtureBytes(t, "minimal.json"), bytes.Repeat([]byte(" "), limit)...), 413, "upload.too-large", "The result is over the platform's cap of 8.0 KiB."},
		{"not json", []byte("not json"), 422, "upload.not-json", titleNotJSON},
		{"json with something after it", []byte(`{} {}`), 422, "upload.not-json", titleNotJSON},
		{"nothing at all", []byte{}, 422, "upload.not-json", titleNotJSON},
		{"a number no float holds", []byte(`{"meta":{"version":1e999}}`), 422, "upload.not-json", titleNotJSON},
		{"an object with nothing in it", []byte(`{}`), 422, "upload.not-a-result", titleNotAResult},
		{"an array", []byte(`[]`), 422, "upload.not-a-result", titleNotAResult},
		{"null", []byte(`null`), 422, "upload.not-a-result", titleNotAResult},
		{"a string", []byte(`"a result"`), 422, "upload.not-a-result", titleNotAResult},
		{"a meta that is no object", []byte(`{"meta":1}`), 422, "upload.not-a-result", titleNotAResult},
		{"a meta with no version", []byte(`{"meta":{}}`), 422, "upload.not-a-result", titleNotAResult},
		{"a version that is a number", []byte(`{"meta":{"version":18}}`), 422, "upload.not-a-result", titleNotAResult},
		{"a version of latest", withVersion(t, "minimal.json", "latest"), 422, "upload.not-a-result", titleNotAResult},
		{"a version with a v", withVersion(t, "minimal.json", "v0.18.0"), 422, "upload.not-a-result", titleNotAResult},
		{"a version of two parts", withVersion(t, "minimal.json", "0.18"), 422, "upload.not-a-result", titleNotAResult},
		{"a version of 65 characters", withVersion(t, "minimal.json", "1.0.0-"+repeat("a", 59)), 422, "upload.not-a-result", titleNotAResult},
		{"a result of 0.17.0", fixtureBytes(t, "older.json"), 422, "upload.older-release", titleOlder("0.17.0")},
		{"a judged result", fixtureBytes(t, "judged.json"), 422, "upload.judged", titleJudged},
		{"a result older and judged", variant(t, "judged.json", func(d map[string]any) { put(d, "0.17.0", "meta", "version") }), 422, "upload.older-release", titleOlder("0.17.0")},
		{"a judged result the schema refuses", variant(t, "judged.json", func(d map[string]any) { put(d, 7.0, "kept", 0, "votes", 0, "angle") }), 422, "upload.judged", titleJudged},
		{
			"a result whose vote's angle is a number",
			variant(t, "minimal.json", func(d map[string]any) { put(d, 7.0, "kept", 0, "votes", 0, "angle") }),
			422, "upload.not-valid", notValid("0.18.0", "kept.0.votes.0.angle", ""),
		},
		{
			"a result that names a profile meta.profiles lacks",
			variant(t, "minimal.json", func(d map[string]any) { put(d, "other", "kept", 0, "profile") }),
			422, "upload.not-valid", notValid("0.18.0", "kept.0.profile", "must be a profile of the result"),
		},
		{
			"the schema before the cross-checks",
			variant(t, "minimal.json", func(d map[string]any) {
				put(d, "other", "kept", 0, "profile")
				put(d, "x", "kept", 0, "line")
			}),
			422, "upload.not-valid", notValid("0.18.0", "kept.0.line", ""),
		},
		{
			"a result with a key the schema does not know, which the path never names",
			variant(t, "minimal.json", func(d map[string]any) { put(d, 1.0, "meta", "some key") }),
			422, "upload.not-valid", notValid("0.18.0", "meta", ""),
		},
		{
			"a key under a record, which the path writes as a star",
			variant(t, "minimal.json", func(d map[string]any) {
				put(d, map[string]any{"model": 5.0, "served": []any{}}, "meta", "calls", "my provider")
			}),
			422, "upload.not-valid", notValid("0.18.0", "meta.calls.*.model", ""),
		},
		{
			"the view the result names, and the schema of it",
			variant(t, "minimal.json", func(d map[string]any) { put(d, "public", "meta", "view") }),
			422, "upload.not-valid", notValid("0.18.0", "kept.0.votes.0", ""),
		},
		{
			"a profile id of the wrong shape",
			variant(t, "minimal.json", func(d map[string]any) {
				put(d, at(d, "meta", "profiles", "code-review"), "meta", "profiles", "Code Review")
			}),
			422, "upload.not-valid", notValid("0.18.0", "meta.profiles", ""),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.upload("alpha", tc.body)

			requireProblem(t, rec, tc.status, tc.code, tc.title)
		})
	}
	if n := e.count("select count(*) from runs"); n != 0 {
		t.Errorf("the refused uploads left %d runs, want none", n)
	}
	if next := e.count("select next_run from projects where slug = 'alpha'"); next != 1 {
		t.Errorf("the refused uploads moved the project's next number to %d, want 1", next)
	}
}

func TestABodyOfExactlyTheCapIsRead(t *testing.T) {
	const limit = 8192
	e := newEnv(t, platformtest.Options{MaxResultBytes: limit})
	compact := bytes.TrimSpace(encode(t, fixture(t, "minimal.json")))
	padded := append(bytes.Clone(compact), bytes.Repeat([]byte(" "), limit-len(compact))...)
	if len(padded) != limit {
		t.Fatalf("the body is %d bytes, want exactly the cap, %d", len(padded), limit)
	}

	rec := e.upload("alpha", padded)

	if rec.Code != http.StatusCreated {
		t.Errorf("a body of exactly the cap answered %d %q, want 201", rec.Code, rec.Body)
	}
}

func TestAResultOfQuorum0190IsReadWithTheBudgetsAndSlotsItAdds(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := variant(t, "minimal.json", func(d map[string]any) {
		put(d, "0.19.0", "meta", "version")
		put(d, map[string]any{"code-review": map[string]any{
			"research": map[string]any{
				"provider": "local", "window": 32768.0, "replyTokens": 14400.0, "findings": 8.0, "findingsWithoutThinking": 12.0, "maxFindings": 50.0,
				"rooms":     map[string]any{"one": 20000.0, "part": -12.0},
				"worstPart": map[string]any{"tokens": 9000.0, "holds": 3.0},
			},
			"lenses": map[string]any{"real": map[string]any{"provider": "local", "window": 32768.0, "replyTokens": 600.0, "room": 24000.0}},
		}}, "meta", "budgets")
		put(d, map[string]any{"local": map[string]any{"limit": "auto", "start": 16.0, "lowest": 16.0, "highest": 16.0, "cuts": 0.0, "headers": false, "slots": 40.0}}, "meta", "concurrency")
	})

	rec := e.upload("alpha", body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
	}
	out := decodeBody(t, rec)
	if out["status"] != "read" || at(out, "run", "quorumVersion") != "0.19.0" || at(out, "run", "status") != "read" {
		t.Errorf("body %v, want a run of quorum 0.19.0, read", out)
	}
	if n := e.count("select count(*) from findings"); n != 1 {
		t.Errorf("%d findings stored, want the result's 1", n)
	}
	view := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	if at(view, "meta", "budgets", "code-review", "research", "replyTokens") != 14400.0 || at(view, "meta", "concurrency", "local", "slots") != 40.0 {
		t.Errorf("meta = %v, want its budgets and its lane's slots kept as they were written", view["meta"])
	}
}

func TestAResultOfQuorum0200IsReadWithTheTrainedWindowItAdds(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := variant(t, "minimal.json", func(d map[string]any) {
		put(d, "0.20.0", "meta", "version")
		put(d, []any{map[string]any{"provider": "local", "setting": "window", "from": "32768", "to": "8192", "cause": "loaded-window", "trained": true}}, "meta", "adaptations")
		put(d, map[string]any{"code-review": map[string]any{
			"research": map[string]any{"provider": "local", "window": 8192.0, "findings": 8.0, "findingsWithoutThinking": 12.0, "maxFindings": 50.0},
			"lenses":   map[string]any{"real": map[string]any{"provider": "local", "window": 8192.0, "replyTokens": 600.0, "room": 4000.0}},
		}}, "meta", "budgets")
	})

	rec := e.upload("alpha", body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
	}
	out := decodeBody(t, rec)
	if out["status"] != "read" || at(out, "run", "quorumVersion") != "0.20.0" || at(out, "run", "status") != "read" {
		t.Errorf("body %v, want a run of quorum 0.20.0, read", out)
	}
	if n := e.count("select count(*) from findings"); n != 1 {
		t.Errorf("%d findings stored, want the result's 1", n)
	}
	view := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	if at(view, "meta", "adaptations", 0, "trained") != true || at(view, "meta", "budgets", "code-review", "lenses", "real", "room") != 4000.0 {
		t.Errorf("meta = %v, want its trained window and its budgets kept as they were written", view["meta"])
	}
}

func TestAResultIsStoredAsARunOfTheProject(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "minimal.json")

	rec := e.upload("alpha", body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
	}
	out := decodeBody(t, rec)
	run := out["run"].(map[string]any)
	if out["status"] != "read" || out["duplicate"] != false || run["number"] != 1.0 || run["quorumVersion"] != "0.18.0" || run["view"] != "full" || run["status"] != "read" {
		t.Errorf("body %v, want run #1 of quorum 0.18.0, a full result, read", out)
	}
	if source, _ := run["source"].(map[string]any); source["kind"] != "range" {
		t.Errorf("run.source = %v, want the result's range", run["source"])
	}
	profiles := out["profiles"].([]any)
	if len(profiles) != 1 || profiles[0].(map[string]any)["profile"] != "code-review" ||
		profiles[0].(map[string]any)["kept"] != 1.0 || profiles[0].(map[string]any)["unreviewed"] != 0.0 || profiles[0].(map[string]any)["discarded"] != 0.0 {
		t.Errorf("profiles = %v, want code-review with 1 kept, 0 unreviewed and 0 discarded", profiles)
	}

	view := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	if view["number"] != 1.0 || view["provenance"] != "upload" || view["uploadedBy"] != "Tia" || view["status"] != "read" ||
		view["quorumVersion"] != "0.18.0" || view["view"] != "full" || view["durationMs"] != 4200.0 {
		t.Errorf("the run is %v, want run #1 uploaded by Tia, read, of quorum 0.18.0", view)
	}
	started, err := time.Parse(time.RFC3339Nano, view["startedAt"].(string))
	if err != nil || !started.Equal(time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("startedAt = %v (%v), want the result's", view["startedAt"], err)
	}
	if _, ok := view["refusal"]; ok {
		t.Errorf("a read run has a refusal: %v", view["refusal"])
	}
	if meta, _ := view["meta"].(map[string]any); meta["version"] != "0.18.0" || at(meta, "profiles", "code-review", "failOn") != "none" {
		t.Errorf("meta = %v, want the result's", view["meta"])
	}
	if view["ingestMs"] == nil || view["receivedAt"] == nil {
		t.Errorf("the run lacks when it was received and how long it took to read: %v", view)
	}

	var coverage, byFile int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&coverage}, "select count(*) from run_files where profile = 'code-review' and path = 'src/handler.ts' and status = 'reviewed' and not has_left and not has_gap")
		o.Scan([]any{&byFile}, "select count(*) from run_files")
	})
	if coverage != 1 || byFile != 1 {
		t.Errorf("the run holds %d coverage rows (%d for the file), want the one", byFile, coverage)
	}
	if n := e.count("select count(*) from runs where claims is not null"); n != 0 {
		t.Errorf("%d runs hold claims, want none: an upload is no CI's submission, so its claims are null", n)
	}
}

func TestAStartedAtIsKeptAtTheDatabasesPrecision(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := variant(t, "minimal.json", func(d map[string]any) { put(d, "2026-11-30T10:00:00.123456789Z", "meta", "startedAt") })

	rec := e.upload("alpha", body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q", rec.Code, rec.Body)
	}
	view := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	got, err := time.Parse(time.RFC3339Nano, view["startedAt"].(string))
	want := store.Timestamp(time.Date(2026, 11, 30, 10, 0, 0, 123456789, time.UTC))
	if err != nil || !got.Equal(want) {
		t.Errorf("startedAt = %v (%v), want %v: the database keeps microseconds", got, err, want)
	}
}

func TestAStartedAtNoTimeIsKeptAsNone(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := variant(t, "minimal.json", func(d map[string]any) { put(d, "yesterday", "meta", "startedAt") })

	rec := e.upload("alpha", body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q: a start the schema takes as a string is no reason to refuse", rec.Code, rec.Body)
	}
	if view := decodeBody(t, e.get("/v1/projects/alpha/runs/1")); view["startedAt"] != nil {
		t.Errorf("startedAt = %v, want none", view["startedAt"])
	}
}

func TestTheSameBytesTwiceAreOneRun(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "minimal.json")
	first := e.upload("alpha", body)
	if first.Code != http.StatusCreated {
		t.Fatalf("the first answered %d %q", first.Code, first.Body)
	}

	second := e.upload("alpha", body)

	if second.Code != http.StatusOK {
		t.Fatalf("the second answered %d %q, want 200", second.Code, second.Body)
	}
	out := decodeBody(t, second)
	if out["duplicate"] != true || out["status"] != "duplicate" || at(out, "run", "number") != 1.0 {
		t.Errorf("body %v, want run #1 again, flagged as a duplicate", out)
	}
	if n := e.count("select count(*) from runs"); n != 1 {
		t.Errorf("%d runs, want the one", n)
	}
	if next := e.count("select next_run from projects where slug = 'alpha'"); next != 2 {
		t.Errorf("the project's next number is %d, want 2: a duplicate takes none", next)
	}
	if n := e.count("select count(*) from run_files"); n != 1 {
		t.Errorf("%d coverage rows, want the first read's alone", n)
	}

	// The same bytes with another whitespace are another result.
	other := append(bytes.Clone(body), '\n')
	if rec := e.upload("alpha", other); rec.Code != http.StatusCreated || at(decodeBody(t, rec), "run", "number") != 2.0 {
		t.Errorf("the same result with a line break more answered %d %q, want run #2", rec.Code, rec.Body)
	}
}

func TestAnUnreadRunsDuplicateIsOneRunToo(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "newer.json")
	if rec := e.upload("alpha", body); rec.Code != http.StatusAccepted {
		t.Fatalf("the first answered %d %q", rec.Code, rec.Body)
	}

	rec := e.upload("alpha", body)

	out := decodeBody(t, rec)
	if rec.Code != http.StatusOK || out["duplicate"] != true || at(out, "run", "status") != "stored-unread" {
		t.Errorf("answered %d %v, want 200, a duplicate of the run stored unread", rec.Code, out)
	}
}

func TestADuplicateIsAnsweredBeforeTheBytesAreRead(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "minimal.json")
	if rec := e.upload("alpha", body); rec.Code != http.StatusCreated {
		t.Fatalf("the first answered %d %q", rec.Code, rec.Body)
	}
	// The release the platform held when the run was read no longer exists for it to read again: a
	// duplicate is told by the digest alone, before the JSON is looked at.
	outcome, err := ingest.Upload(background, ingest.Deps{Store: e.Store, Limit: 1 << 20}, e.person, "alpha", body)

	if err != nil || outcome.Status != "duplicate" || outcome.Run.Number != 1 {
		t.Errorf("Upload = %+v, %v, want the duplicate of run #1 with no contracts to read it with", outcome, err)
	}
}

func TestTheSameResultInTwoProjectsIsTwoRuns(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "minimal.json")

	first, second := e.upload("alpha", body), e.upload("beta", body)

	for name, rec := range map[string]*httptest.ResponseRecorder{"alpha": first, "beta": second} {
		out := decodeBody(t, rec)
		if rec.Code != http.StatusCreated || out["duplicate"] != false || at(out, "run", "number") != 1.0 {
			t.Errorf("%s answered %d %v, want run #1 of its own", name, rec.Code, out)
		}
	}
	if n := e.count("select count(*) from runs"); n != 2 {
		t.Errorf("%d runs, want one for each project", n)
	}
}

func TestAPublicViewIsCheckedAgainstTheViewsSchemaAndMarkedPublic(t *testing.T) {
	e := newEnv(t, platformtest.Options{})

	rec := e.upload("alpha", fixtureBytes(t, "public-view.json"))

	if rec.Code != http.StatusCreated {
		t.Fatalf("a public view answered %d %q, want 201", rec.Code, rec.Body)
	}
	out := decodeBody(t, rec)
	if at(out, "run", "view") != "public" {
		t.Errorf("run.view = %v, want public", at(out, "run", "view"))
	}
	profile := out["profiles"].([]any)[0].(map[string]any)
	if profile["kept"] != 1.0 || profile["unreviewed"] != 0.0 || profile["discarded"] != 4.0 {
		t.Errorf("the profile's counts are %v, want 1 kept and, read from meta.profiles.code-review.discarded, 4 discarded: the view lists 1 and withheld the finder's", profile)
	}
	if view := decodeBody(t, e.get("/v1/projects/alpha/runs/1")); view["view"] != "public" {
		t.Errorf("the run view's view = %v, want public", view["view"])
	}
	if status, _, view := e.run("alpha", 1); status != "read" || view == nil || *view != "public" {
		t.Errorf("the run is %q with the view %v, want read and public", status, view)
	}

	t.Run("a full result that says it is a view", func(t *testing.T) {
		rec := e.upload("alpha", fixtureBytes(t, "forged.json"))

		requireProblem(t, rec, 422, "upload.not-valid", notValid("0.18.0", "kept.0.votes.0", ""))
	})

	t.Run("a view that does not say it is one is read as a full result", func(t *testing.T) {
		body := variant(t, "public-view.json", func(d map[string]any) { remove(d, "meta", "view") })

		rec := e.upload("alpha", body)

		// The first place in the order of places: the discarded list comes before the kept.
		requireProblem(t, rec, 422, "upload.not-valid", notValid("0.18.0", "discarded.0.votes.0", ""))
	})
}

func TestTheExactBytesAndTheirDigestAreKeptAndServedBack(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// Another layout than the one the platform would write: carriage returns, a tab, a final line break.
	body := []byte(strings.ReplaceAll(string(fixtureBytes(t, "minimal.json")), "\n", "\r\n") + "\t\r\n")
	if rec := e.upload("alpha", body); rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q", rec.Code, rec.Body)
	}

	rec := e.get("/v1/projects/alpha/runs/1/result")

	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), body) {
		t.Fatalf("answered %d with %d bytes, want 200 and the %d bytes that were uploaded, as they were", rec.Code, rec.Body.Len(), len(body))
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="run-1.json"` {
		t.Errorf("Content-Disposition = %q, want an attachment named run-1.json", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}

	var digest string
	var size int
	var gz []byte
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&digest, &size, &gz}, "select encode(digest, 'hex'), size_bytes, bytes_gz from runs")
	})
	if digest != sha(body) || size != len(body) {
		t.Errorf("the run keeps the digest %s and size %d, want %s and %d", digest, size, sha(body), len(body))
	}
	if bytes.Equal(gz, body) {
		t.Error("the bytes are kept as they are, not gzipped")
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	if kept, err := io.ReadAll(zr); err != nil || !bytes.Equal(kept, body) {
		t.Errorf("the gzipped bytes read back as %d bytes (%v), want the upload's", len(kept), err)
	}

	if rec := e.get("/v1/projects/alpha/runs/2/result"); rec.Code != http.StatusNotFound {
		t.Errorf("the bytes of a run that does not exist answered %d, want 404", rec.Code)
	}
}

func TestTheBytesAreServedOnlyThroughTheProjectTheRunIsOf(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	if rec := e.upload("alpha", fixtureBytes(t, "minimal.json")); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}

	for _, target := range []string{"/v1/projects/beta/runs/1", "/v1/projects/beta/runs/1/result"} {
		requireProblem(t, e.get(target), 404, "run.not-found", "No such run.")
	}
	requireProblem(t, e.get("/v1/projects/nowhere/runs/1"), 404, "project.not-found", "No such project.")
	requireProblem(t, e.get("/v1/projects/nowhere/runs"), 404, "project.not-found", "No such project.")
	requireProblem(t, e.get("/v1/projects/nowhere/runs/1/result"), 404, "project.not-found", "No such project.")
	if rec := e.get("/v1/projects/alpha/runs/one"); rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
		t.Errorf("a run named one answered %d, want a refusal of the request", rec.Code)
	}
}

func TestUploadingToAProjectThatDoesNotExistIsNotFound(t *testing.T) {
	e := newEnv(t, platformtest.Options{})

	rec := e.upload("nowhere", fixtureBytes(t, "minimal.json"))

	requireProblem(t, rec, 404, "project.not-found", "No such project.")
}

func TestOnlyATriagerOrAnAdminUploads(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "minimal.json")

	if rec := e.Do("POST", "/v1/projects/alpha/runs", e.viewer, string(body)); rec.Code != http.StatusForbidden {
		t.Errorf("a viewer's upload answered %d, want 403", rec.Code)
	}
	if rec := e.Do("POST", "/v1/projects/alpha/runs", nil, string(body)); rec.Code != http.StatusUnauthorized {
		t.Errorf("an upload with no session answered %d, want 401", rec.Code)
	}
	if rec := e.Do("POST", "/v1/projects/alpha/runs", e.admin, string(body)); rec.Code != http.StatusCreated {
		t.Errorf("an admin's upload answered %d, want 201", rec.Code)
	}
	if n := e.count("select count(*) from runs"); n != 1 {
		t.Errorf("%d runs, want the admin's alone", n)
	}
}

func TestARunIsListedNewestFirstWithItsWords(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	for n := 1; n <= 3; n++ {
		if rec := e.upload("alpha", distinct(t, "minimal.json", n)); rec.Code != http.StatusCreated {
			t.Fatal(rec.Body)
		}
	}
	if rec := e.upload("alpha", fixtureBytes(t, "newer.json")); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Body)
	}

	rec := e.get("/v1/projects/alpha/runs")

	var page struct {
		Rows []map[string]any
		Next string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK || len(page.Rows) != 4 || page.Next != "" {
		t.Fatalf("answered %d %q (%v), want the four runs and no next page", rec.Code, rec.Body, err)
	}
	rows := page.Rows
	var numbers []float64
	for _, row := range rows {
		numbers = append(numbers, row["number"].(float64))
	}
	if numbers[0] != 4 || numbers[1] != 3 || numbers[2] != 2 || numbers[3] != 1 {
		t.Errorf("the runs are listed %v, want the newest first", numbers)
	}
	if rows[0]["status"] != "stored-unread" || rows[0]["quorumVersion"] != "9.0.0" || rows[0]["kept"] != 0.0 {
		t.Errorf("run #4 is %v, want stored unread, of quorum 9.0.0, with no kept finding", rows[0])
	}
	if rows[0]["view"] != nil || rows[0]["source"] != nil {
		t.Errorf("run #4 states a view and a source (%v, %v), which nothing read", rows[0]["view"], rows[0]["source"])
	}
	if rows[1]["status"] != "read" || rows[1]["kept"] != 1.0 || rows[1]["view"] != "full" || at(rows[1], "source", "kind") != "range" || rows[1]["receivedAt"] == nil {
		t.Errorf("run #3 is %v, want read, full, 1 kept, with its source and the time it was received", rows[1])
	}
	if rec := e.get("/v1/projects/beta/runs"); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"rows":[],"counts":{"total":0,"storedUnread":0,"refused":0}}` {
		t.Errorf("another project's runs answered %d %q, want an empty page", rec.Code, rec.Body)
	}
}

// runsPage reads a page of a project's runs, the numbers it lists and the cursor it gives.
func (e *env) runsPage(query string) (numbers []int, next string, rec *httptest.ResponseRecorder) {
	e.T.Helper()
	rec = e.get("/v1/projects/alpha/runs" + query)
	var page struct {
		Rows []struct{ Number int }
		Next string
	}
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			e.T.Fatalf("body %q: %v", rec.Body, err)
		}
	}
	for _, r := range page.Rows {
		numbers = append(numbers, r.Number)
	}
	return numbers, page.Next, rec
}

func TestTheRunsAreBoundedAndReadAPageAtATime(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	for n := 1; n <= 5; n++ {
		if rec := e.upload("alpha", distinct(t, "minimal.json", n)); rec.Code != http.StatusCreated {
			t.Fatal(rec.Body)
		}
	}

	first, next, _ := e.runsPage("?limit=2")
	if fmt.Sprint(first) != "[5 4]" || next == "" {
		t.Fatalf("the first page lists %v with the cursor %q, want runs 5 and 4 and a next page", first, next)
	}
	second, next, _ := e.runsPage("?limit=2&cursor=" + next)
	if fmt.Sprint(second) != "[3 2]" || next == "" {
		t.Fatalf("the second page lists %v with the cursor %q, want runs 3 and 2 and a next page", second, next)
	}
	last, next, _ := e.runsPage("?limit=2&cursor=" + next)
	if fmt.Sprint(last) != "[1]" || next != "" {
		t.Errorf("the last page lists %v with the cursor %q, want run 1 and no next page", last, next)
	}
	if exact, next, _ := e.runsPage("?limit=5"); len(exact) != 5 || next != "" {
		t.Errorf("a page as long as the project's runs lists %v with the cursor %q, want them all and no next page", exact, next)
	}
	if all, next, _ := e.runsPage(""); len(all) != 5 || next != "" {
		t.Errorf("the default page lists %v with the cursor %q, want the five", all, next)
	}

	t.Run("a limit outside 1 to 200 or a cursor this platform did not give is refused", func(t *testing.T) {
		for _, query := range []string{"?limit=0", "?limit=201", "?limit=-1", "?limit=many", "?cursor=!!", "?cursor=MA", "?cursor=" + base64.RawURLEncoding.EncodeToString([]byte("x"))} {
			rec := e.get("/v1/projects/alpha/runs" + query)
			if rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
				t.Errorf("%s answered %d %q, want a refusal", query, rec.Code, rec.Body)
			}
		}
		if rec := e.get("/v1/projects/alpha/runs?limit=200"); rec.Code != http.StatusOK {
			t.Errorf("a limit of 200 answered %d", rec.Code)
		}
		requireProblem(t, e.get("/v1/projects/alpha/runs?cursor=MA"), http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: cursor: it is not one this platform gave.")
	})

	t.Run("a run read between two pages leaves them whole", func(t *testing.T) {
		_, next, _ := e.runsPage("?limit=2")
		if rec := e.upload("alpha", distinct(t, "minimal.json", 6)); rec.Code != http.StatusCreated {
			t.Fatal(rec.Body)
		}
		page, _, _ := e.runsPage("?limit=2&cursor=" + next)
		if fmt.Sprint(page) != "[3 2]" {
			t.Errorf("the page after the cursor lists %v, want runs 3 and 2 whatever was read since", page)
		}
	})
}

func TestRunNumbersFollowTheOrderTheProjectReceivedThem(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	for n := 1; n <= 5; n++ {
		rec := e.upload("alpha", distinct(t, "minimal.json", n))
		if rec.Code != http.StatusCreated || at(decodeBody(t, rec), "run", "number") != float64(n) {
			t.Fatalf("upload %d answered %d %q, want run #%d", n, rec.Code, rec.Body, n)
		}
	}

	t.Run("at once, each number is taken once, in the order the times say", func(t *testing.T) {
		// Four at once: the platform reads no more, and answers the fifth that it is busy.
		bodies := map[int][]byte{}
		for n := 6; n <= 9; n++ {
			bodies[n] = distinct(t, "minimal.json", n)
		}
		var wg sync.WaitGroup
		for n, body := range bodies {
			wg.Go(func() {
				if rec := e.upload("alpha", body); rec.Code != http.StatusCreated {
					t.Errorf("upload %d answered %d %q", n, rec.Code, rec.Body)
				}
			})
		}
		wg.Wait()

		rows := e.runsByNumber()
		if len(rows) != 9 {
			t.Fatalf("%d runs, want 9", len(rows))
		}
		for i, row := range rows {
			if row.Number != i+1 {
				t.Errorf("the runs hold the numbers %v, want 1 to 9 each once", rows)
				break
			}
			if i > 0 && row.ReceivedAt.Before(rows[i-1].ReceivedAt) {
				t.Errorf("run #%d was received at %v, before run #%d at %v", row.Number, row.ReceivedAt, rows[i-1].Number, rows[i-1].ReceivedAt)
			}
		}
	})
}

type received struct {
	Number     int
	ReceivedAt time.Time
}

func (e *env) runsByNumber() []received {
	e.T.Helper()
	var raw string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&raw}, "select coalesce(json_agg(json_build_object('Number', number, 'ReceivedAt', received_at) order by number)::text, '[]') from runs")
	})
	var rows []received
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		e.T.Fatal(err)
	}
	return rows
}

func TestTheFifthUploadAtOnceIsRefusedBusy(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	release := e.LockProject("alpha")

	// Four uploads are begun and wait for the project's row, which a test holds: each holds a
	// place among the four the platform reads at once.
	var wg sync.WaitGroup
	results := make([]*httptest.ResponseRecorder, 4)
	for i := range results {
		body := distinct(t, "minimal.json", i+1)
		wg.Go(func() { results[i] = e.upload("alpha", body) })
	}
	conn := e.DB.Super(t)
	platformtest.WaitFor(t, func() bool {
		var waiting int
		err := conn.QueryRow(background,
			"select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and state = 'active'", e.DB.Name).Scan(&waiting)
		return err == nil && waiting >= 4
	})

	// The fifth is answered at once. Were it let through it would wait for the row too, so it is
	// given a time to be refused in, and a platform that reads five at once fails here and does not hang.
	body := distinct(t, "minimal.json", 5)
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- e.upload("alpha", body) }()
	var fifth *httptest.ResponseRecorder
	select {
	case fifth = <-answered:
	case <-time.After(10 * time.Second):
		t.Fatal("the fifth upload was neither answered nor refused within 10 seconds, though four hold the places")
	}

	requireProblem(t, fifth, 429, "upload.busy", titleBusy)
	if got := fifth.Header().Get("Retry-After"); got != "5" {
		t.Errorf("Retry-After = %q, want 5", got)
	}

	release()
	wg.Wait()
	numbers := map[float64]bool{}
	for i, rec := range results {
		if rec.Code != http.StatusCreated {
			t.Errorf("upload %d answered %d %q, want 201: a place was held for it", i+1, rec.Code, rec.Body)
			continue
		}
		numbers[at(decodeBody(t, rec), "run", "number").(float64)] = true
	}
	if len(numbers) != 4 {
		t.Errorf("the four were numbered %v, want four numbers of their own", numbers)
	}
	if rec := e.upload("alpha", distinct(t, "minimal.json", 6)); rec.Code != http.StatusCreated {
		t.Errorf("an upload after the four answered %d %q, want 201: their places are free again", rec.Code, rec.Body)
	}
}

func TestTwoUploadsOfTheSameBytesAtOnceAreOneRun(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	release := e.LockProject("alpha")
	body := fixtureBytes(t, "minimal.json")

	// Both find no run of the bytes before they wait for the project's row, which a test holds: it is the
	// check made again once the row is held that tells the second it is the first's.
	var wg sync.WaitGroup
	results := make([]*httptest.ResponseRecorder, 2)
	for i := range results {
		wg.Go(func() { results[i] = e.upload("alpha", body) })
	}
	conn := e.DB.Super(t)
	platformtest.WaitFor(t, func() bool {
		var waiting int
		err := conn.QueryRow(background,
			"select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and state = 'active'", e.DB.Name).Scan(&waiting)
		return err == nil && waiting >= 2
	})
	release()
	wg.Wait()

	codes := map[int]int{}
	for _, rec := range results {
		codes[rec.Code]++
		if number := at(decodeBody(t, rec), "run", "number"); number != 1.0 {
			t.Errorf("an upload answered run %v, want run #1", number)
		}
	}
	if codes[http.StatusCreated] != 1 || codes[http.StatusOK] != 1 {
		t.Errorf("the two answered %v, want one 201 and one 200 duplicate", codes)
	}
	if n := e.count("select count(*) from runs"); n != 1 {
		t.Errorf("%d runs, want the one", n)
	}
}

func TestTwoUploadsToOneProjectAtOnceBothLand(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	release := e.LockProject("alpha")

	// Both read the project as active and wait for its row to take a number, which a test holds. Each then holds
	// the row in turn: were either to hold it for share first, the second's wait to update it would be a deadlock
	// the database ends one with.
	var wg sync.WaitGroup
	results := make([]*httptest.ResponseRecorder, 2)
	for i := range results {
		body := distinct(t, "minimal.json", i+1)
		wg.Go(func() { results[i] = e.upload("alpha", body) })
	}
	conn := e.DB.Super(t)
	platformtest.WaitFor(t, func() bool {
		var waiting int
		err := conn.QueryRow(background,
			"select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and state = 'active'", e.DB.Name).Scan(&waiting)
		return err == nil && waiting >= 2
	})
	release()
	wg.Wait()

	numbers := map[float64]bool{}
	for i, rec := range results {
		if rec.Code != http.StatusCreated {
			t.Errorf("upload %d answered %d %q, want 201", i+1, rec.Code, rec.Body)
			continue
		}
		numbers[at(decodeBody(t, rec), "run", "number").(float64)] = true
	}
	if !numbers[1] || !numbers[2] || len(numbers) != 2 {
		t.Errorf("the two were numbered %v, want runs #1 and #2", numbers)
	}
	if n := e.count("select count(*) from runs"); n != 2 {
		t.Errorf("%d runs, want the two", n)
	}
}

// noise is n hexadecimal digits that repeat nothing, which compress little.
func noise(n int) string {
	var out strings.Builder
	for i := 0; out.Len() < n; i++ {
		out.WriteString(sha(fmt.Append(nil, i)))
	}
	return out.String()[:n]
}

func TestALongPathAndALongProfileAreReadAsAnyOther(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// Git allows a path of 4 KiB, and a profile's id has no bound: a key that held either whole would be past
	// what an index of the database holds, 2704 bytes, once compressed, so the text is one that compresses little.
	var segments []string
	for text := noise(4096); text != ""; text = text[32:] {
		segments = append(segments, text[:32])
	}
	path := "src/" + strings.Join(segments, "/") + "/handler.ts"
	profile := "p" + noise(2999)
	body := variant(t, "minimal.json", func(d map[string]any) {
		profiles := at(d, "meta", "profiles").(map[string]any)
		profiles[profile] = profiles["code-review"]
		delete(profiles, "code-review")
		put(d, []any{map[string]any{"file": path, "status": "reviewed"}}, "meta", "profiles", profile, "coverage")
		put(d, profile, "kept", 0, "profile")
		put(d, path, "kept", 0, "file")
	})
	if len(path) < 4096 {
		t.Fatalf("the path is %d bytes, want 4 KiB", len(path))
	}

	rec := e.upload("alpha", body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
	}
	if run := decodeBody(t, e.get("/v1/projects/alpha/runs/1")); run["status"] != "read" || at(run, "meta", "profiles", profile) == nil {
		t.Errorf("the run is %v, want it read with its profile", run["status"])
	}
	if n := e.count("select count(*) from run_files where profile = $1 and path = $2 and status = 'reviewed'", profile, path); n != 1 {
		t.Errorf("%d coverage rows of the path, want 1", n)
	}
	if n := e.count("select count(*) from findings where profile = $1 and file = $2", profile, path); n != 1 {
		t.Errorf("%d findings of the path, want 1", n)
	}
}

// ingestObservations is how many times the time to read a result was observed.
func ingestObservations(t *testing.T, e *env) uint64 {
	t.Helper()
	families, err := e.Metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		if family.GetName() == "quorum_platform_ingest_seconds" {
			return family.GetMetric()[0].GetHistogram().GetSampleCount()
		}
	}
	t.Fatal("no quorum_platform_ingest_seconds is gathered")
	return 0
}

func TestTheTimeToReadIsObservedForAResultReadAlone(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "minimal.json")

	for _, step := range []struct {
		name   string
		body   []byte
		status int
	}{
		{"a result read", body, http.StatusCreated},
		{"the same bytes again, which are read no more", body, http.StatusOK},
		{"a result of a release the platform does not hold, which is stored unread", fixtureBytes(t, "newer.json"), http.StatusAccepted},
	} {
		if rec := e.upload("alpha", step.body); rec.Code != step.status {
			t.Fatalf("%s answered %d %q, want %d", step.name, rec.Code, rec.Body, step.status)
		}
	}

	if n := ingestObservations(t, e); n != 1 {
		t.Errorf("the time to read was observed %d times, want once: for the result read alone", n)
	}
}

const titleTooComplex = "The result holds more values, or nests deeper, than the platform reads in one upload."

// repeatedList is a JSON list of n of the item.
func repeatedList(item string, n int) string {
	return "[" + strings.TrimSuffix(strings.Repeat(item+",", n), ",") + "]"
}

func TestHostileJSONIsRefusedBeforeItIsDecoded(t *testing.T) {
	// A cap of 64 KiB allows one value for each 32 bytes of it: 2048.
	const limit = 64 << 10
	e := newEnv(t, platformtest.Options{MaxResultBytes: limit})
	keys := make([]string, 2100)
	for i := range keys {
		keys[i] = fmt.Sprintf(`"k%d":0`, i)
	}

	cases := []struct{ name, body string }{
		{"a list of 2049 empty objects, so far in 6 KiB", repeatedList("{}", 2049)},
		{"an object of 2100 keys", "{" + strings.Join(keys, ",") + "}"},
		{"a list of 2100 numbers", repeatedList("1.5", 2100)},
		{"a list of 2100 strings", repeatedList(`"a"`, 2100)},
		{"a list of 2100 empty lists", repeatedList("[]", 2100)},
		{"a list of empty objects that never ends, and ends in no JSON, which is never read", "[" + strings.Repeat("{},", 2049) + " this is no JSON"},
		{"129 levels of lists", strings.Repeat("[", 129) + strings.Repeat("]", 129)},
		{"129 levels of objects in a result", `{"meta":{"version":"0.18.0"},"x":` + strings.Repeat(`{"a":`, 129) + "1" + strings.Repeat("}", 129) + "}"},
		{"129 levels of lists that are never closed", strings.Repeat("[", 129)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.upload("alpha", []byte(tc.body))

			requireProblem(t, rec, 422, "upload.too-complex", titleTooComplex)
		})
	}
	if n := e.count("select count(*) from runs"); n != 0 {
		t.Errorf("the refused documents left %d runs, want none", n)
	}

	t.Run("a document at the bounds is read as the checks that follow read it", func(t *testing.T) {
		// 2048 values and 128 levels are the most there is: these are no result, which is said as that.
		for name, body := range map[string]string{
			"2048 values": repeatedList("{}", 2047),
			"128 levels":  strings.Repeat("[", 128) + strings.Repeat("]", 128),
		} {
			t.Run(name, func(t *testing.T) {
				requireProblem(t, e.upload("alpha", []byte(body)), 422, "upload.not-a-result", titleNotAResult)
			})
		}
	})

	t.Run("a refusal repeats nothing of the document", func(t *testing.T) {
		rec := e.upload("alpha", []byte(`["CANARY 5d2e",`+strings.TrimSuffix(strings.Repeat("{},", 2100), ",")+"]"))

		requireProblem(t, rec, 422, "upload.too-complex", titleTooComplex)
		if strings.Contains(rec.Body.String(), "CANARY") || strings.Contains(e.Logs.String(), "CANARY") {
			t.Error("a refusal or a log line holds what the document held")
		}
	})
}

func TestTheBudgetFollowsTheCap(t *testing.T) {
	// 401 values are over the 400 of a cap of 12800, and within the 800 of a cap of 25600: the cap is
	// what bounds them, so a deployment that raises it reads more.
	body := []byte(repeatedList("{}", 400))

	small := newEnv(t, platformtest.Options{MaxResultBytes: 12800})
	requireProblem(t, small.upload("alpha", body), 422, "upload.too-complex", titleTooComplex)
	larger := newEnv(t, platformtest.Options{MaxResultBytes: 25600})
	requireProblem(t, larger.upload("alpha", body), 422, "upload.not-a-result", titleNotAResult)
}

func TestALargeRealisticResultIsStillRead(t *testing.T) {
	// The smallest cap a deployment may set, 1 MiB: 32768 values.
	const limit = 1 << 20
	e := newEnv(t, platformtest.Options{MaxResultBytes: limit})

	t.Run("mostly long text", func(t *testing.T) {
		// A vote's reasoning has no bound but the cap: three of them, 280 KiB each, make most of the body.
		text := strings.Repeat("The call is made before the value is checked, so the branch is dead. ", 4200)
		body := variant(t, "minimal.json", func(d map[string]any) {
			for i := range 3 {
				put(d, text, "kept", 0, "votes", i, "vote", "reasoning")
			}
		})
		if len(body) < limit*3/4 || len(body) > limit {
			t.Fatalf("the body is %d bytes, want most of the %d the cap allows", len(body), limit)
		}

		rec := e.upload("alpha", body)

		if rec.Code != http.StatusCreated {
			t.Errorf("answered %d %q, want 201", rec.Code, rec.Body)
		}
	})

	t.Run("many verdicts", func(t *testing.T) {
		body := variant(t, "minimal.json", func(d map[string]any) {
			verdict := at(d, "kept", 0)
			kept := make([]any, 400)
			for i := range kept {
				kept[i] = clone(t, verdict)
			}
			put(d, kept, "kept")
		})
		if len(body) < limit/4 {
			t.Fatalf("the body is %d bytes, want a quarter of the cap at least", len(body))
		}

		rec := e.upload("alpha", body)

		if rec.Code != http.StatusCreated {
			t.Errorf("answered %d %q, want 201", rec.Code, rec.Body)
		}
		if got := at(decodeBody(t, rec), "profiles", 0, "kept"); got != 400.0 {
			t.Errorf("the run holds %v kept findings, want 400", got)
		}
	})
}

func TestARunViewListsEachProfileWithItsCountsAndTheVotesCastOnIt(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	if rec := e.upload("alpha", fixtureBytes(t, "all-profiles.json")); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}
	run := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	profiles, _ := run["profiles"].([]any)
	got := map[string][]any{}
	var order []string
	for _, p := range profiles {
		row := p.(map[string]any)
		id := row["profile"].(string)
		order = append(order, id)
		got[id] = []any{row["kept"], row["unreviewed"], row["discarded"], row["votes"]}
	}
	meta, _ := run["meta"].(map[string]any)
	var want []string
	for id := range at(meta, "profiles").(map[string]any) {
		want = append(want, id)
	}
	slices.Sort(want)
	if sorted := slices.Sorted(slices.Values(order)); fmt.Sprint(sorted) != fmt.Sprint(want) {
		t.Fatalf("the view lists the profiles %v, want those of the result: %v", order, want)
	}
	// The panel votes on the findings it kept and on those it discarded, and on those it left unreviewed.
	for id, votes := range map[string]float64{"security": 9, "code-review": 6, "best-practices": 3, "performance": 3, "team-style": 2, "security-strict": 3} {
		if len(got[id]) != 4 || got[id][3] != votes {
			t.Errorf("%s holds %v, want %v votes cast on its findings", id, got[id], votes)
		}
	}

	t.Run("a run that was not read lists no profile", func(t *testing.T) {
		rec := e.upload("alpha", fixtureBytes(t, "newer.json"))
		if rec.Code != http.StatusAccepted {
			t.Fatal(rec.Body)
		}
		stored := decodeBody(t, e.get("/v1/projects/alpha/runs/2"))
		if profiles, _ := stored["profiles"].([]any); stored["status"] != "stored-unread" || len(profiles) != 0 {
			t.Errorf("a stored run shows %v profiles, status %v, want none", stored["profiles"], stored["status"])
		}
	})
}

// The route's check holds a submit token to the project of its address, and Upload holds it again, to the project it reads
// and to the token's life where the run is written: a caller that skipped the check, or a token that ended while the body
// was read, writes no run.
func TestAUploadIsHeldToItsSubmitTokenWhereTheRunIsWritten(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	var alpha, beta, token uuid.UUID
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&alpha}, "select id from projects where slug = 'alpha'")
		o.Scan([]any{&beta}, "select id from projects where slug = 'beta'")
		// The row a token has, which is all the recheck reads of it: a person's, since no binding is needed to make it.
		hash := sha256.Sum256([]byte("a submit token"))
		o.Scan([]any{&token}, "insert into submit_tokens (org_id, project_id, token_hash, person_id, expires_at) "+
			"values ($1, $2, $3, $4, now() + interval '10 minutes') returning id", e.Store.Org(), alpha, hash[:], e.person.ID)
	})
	claims := json.RawMessage(`{"repository":"example/project"}`)
	job := func(project, token uuid.UUID) authn.Principal {
		return authn.Principal{
			Name:  "CI of example/project",
			Scope: &authn.Scope{Project: project, Permission: authn.SubmitTokenPermission, TokenID: token, Binding: uuid.New(), Claims: claims},
		}
	}
	body := fixtureBytes(t, "minimal.json")
	refusedWith := func(t *testing.T, err error, status int, code string) {
		t.Helper()
		var refused *problem.Problem
		if !errors.As(err, &refused) || refused.Status != status || refused.Code != code {
			t.Errorf("Upload failed with %v, want %d %s", err, status, code)
		}
		if n := e.count("select count(*) from runs"); n != 0 {
			t.Errorf("a refused upload left %d runs", n)
		}
	}

	t.Run("a token of another project", func(t *testing.T) {
		_, err := ingest.Upload(background, ingest.Deps{Store: e.Store, Contracts: e.Contracts, Limit: 1 << 20}, job(beta, token), "alpha", body)

		refusedWith(t, err, http.StatusForbidden, "auth.token-scope")
	})
	t.Run("a token that is no row", func(t *testing.T) {
		_, err := ingest.Upload(background, ingest.Deps{Store: e.Store, Contracts: e.Contracts, Limit: 1 << 20}, job(alpha, uuid.New()), "alpha", body)

		refusedWith(t, err, http.StatusUnauthorized, "auth.token-invalid")
	})
	t.Run("a token that ended", func(t *testing.T) {
		e.AsOwner(func(o platformtest.Owner) { o.Exec("update submit_tokens set expires_at = now() where id = $1", token) })

		_, err := ingest.Upload(background, ingest.Deps{Store: e.Store, Contracts: e.Contracts, Limit: 1 << 20}, job(alpha, token), "alpha", body)

		refusedWith(t, err, http.StatusUnauthorized, "auth.token-invalid")
	})
	t.Run("a token that lasts, of its own project", func(t *testing.T) {
		e.AsOwner(func(o platformtest.Owner) {
			o.Exec("update submit_tokens set expires_at = now() + interval '10 minutes' where id = $1", token)
		})

		outcome, err := ingest.Upload(background, ingest.Deps{Store: e.Store, Contracts: e.Contracts, Limit: 1 << 20}, job(alpha, token), "alpha", body)

		if err != nil || outcome.Status != ingest.StatusRead || outcome.Project.Slug != "alpha" {
			t.Fatalf("Upload = %+v, %v, want a run read in alpha", outcome, err)
		}
		if n := e.count("select count(*) from runs where provenance = 'ci' and uploaded_by is null"); n != 1 {
			t.Errorf("%d runs of a CI job, want 1", n)
		}
	})
}

// hookDeps are the dependencies of an upload that runs the hooks given after it reads a run.
func hookDeps(e *env, hooks ...ingest.AfterRead) ingest.Deps {
	return ingest.Deps{Store: e.Store, Contracts: e.Contracts, Limit: 1 << 20, AfterRead: hooks}
}

func TestTheAfterReadHooksRunInOrderOnceTheRunIsRead(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "minimal.json")
	digest := sha256.Sum256(body)
	var order []string
	var seen []ingest.ReadRun
	hook := func(name string) ingest.AfterRead {
		return func(ctx context.Context, q *db.Queries, run ingest.ReadRun) (ingest.Decided, error) {
			// The run is read and not committed: the hook sees it through the transaction it is given.
			if row, err := q.RunByDigest(ctx, db.RunByDigestParams{ProjectID: run.ProjectID, Digest: digest[:]}); err != nil || row.Status != ingest.StatusRead {
				t.Errorf("%s: the run is %q (%v) in the read's transaction, want it read", name, row.Status, err)
			}
			order, seen = append(order, name), append(seen, run)
			return ingest.Decided{}, nil
		}
	}

	outcome, err := ingest.Upload(background, hookDeps(e, hook("first"), hook("second")), e.person, "alpha", body)

	if err != nil || outcome.Status != ingest.StatusRead {
		t.Fatalf("Upload = %+v, %v, want a run read", outcome, err)
	}
	if !slices.Equal(order, []string{"first", "second"}) {
		t.Fatalf("the hooks ran %v, want each once, in the order they were given", order)
	}
	var id, project uuid.UUID
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&id, &project}, "select id, project_id from runs where number = 1")
	})
	want := ingest.ReadRun{
		ID: id, ProjectID: project, Number: 1, Provenance: "upload", Profiles: []string{"code-review"},
		Source: outcome.Run.Source,
	}
	if fmt.Sprint(seen[0]) != fmt.Sprint(want) || fmt.Sprint(seen[1]) != fmt.Sprint(want) {
		t.Errorf("the hooks were given %+v and %+v, want %+v", seen[0], seen[1], want)
	}
	if want.Source == nil {
		t.Fatal("the fixture names a source, which the hooks are given with the run")
	}
}

func TestAnAfterReadHookThatFailsRefusesTheUploadAndKeepsNothing(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "minimal.json")
	failure := errors.New("the hook failed")
	var ran int
	counting := func(context.Context, *db.Queries, ingest.ReadRun) (ingest.Decided, error) {
		ran++
		return ingest.Decided{}, nil
	}
	failing := func(context.Context, *db.Queries, ingest.ReadRun) (ingest.Decided, error) {
		return ingest.Decided{}, failure
	}

	_, err := ingest.Upload(background, hookDeps(e, counting, failing, counting), e.person, "alpha", body)

	if !errors.Is(err, failure) || ran != 1 {
		t.Errorf("Upload returned %v after %d hooks that ran, want the hook's error, and none after the one that failed", err, ran)
	}
	for _, table := range []string{"runs", "findings", "occurrences", "run_files"} {
		if n := e.count("select count(*) from " + table); n != 0 {
			t.Errorf("a refused upload left %d rows in %s, want none: the hooks run in the read's transaction", n, table)
		}
	}
	outcome, err := ingest.Upload(background, hookDeps(e), e.person, "alpha", body)
	if err != nil || outcome.Run.Number != 1 {
		t.Errorf("the next upload is %+v, %v, want run #1: the number was given back", outcome, err)
	}
}

func TestAnAfterReadHookIsGivenTheClaimsOfAJobsRun(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	var alpha, token uuid.UUID
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&alpha}, "select id from projects where slug = 'alpha'")
		hash := sha256.Sum256([]byte("a submit token"))
		o.Scan([]any{&token}, "insert into submit_tokens (org_id, project_id, token_hash, person_id, expires_at) "+
			"values ($1, $2, $3, $4, now() + interval '10 minutes') returning id", e.Store.Org(), alpha, hash[:], e.person.ID)
	})
	job := authn.Principal{
		Name: "CI of example/project",
		Scope: &authn.Scope{
			Project: alpha, Permission: authn.SubmitTokenPermission, TokenID: token, Binding: uuid.New(),
			Claims: json.RawMessage(`{"forge":"github","host":"github.com","repository":"example/project","repositoryId":74,"pullRequest":7}`),
		},
	}
	var seen ingest.ReadRun
	hook := func(_ context.Context, _ *db.Queries, run ingest.ReadRun) (ingest.Decided, error) {
		seen = run
		return ingest.Decided{}, nil
	}

	if _, err := ingest.Upload(background, hookDeps(e, hook), job, "alpha", fixtureBytes(t, "minimal.json")); err != nil {
		t.Fatal(err)
	}

	if seen.Provenance != "ci" || seen.Claims == nil || seen.Claims.Repository != "example/project" || seen.Claims.RepositoryID != 74 || seen.Claims.PullRequest != 7 {
		t.Errorf("the hook was given the provenance %q and the claims %+v, want a job's, of example/project", seen.Provenance, seen.Claims)
	}
}
