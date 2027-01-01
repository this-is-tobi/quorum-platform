package ingest_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	wordsNewer   = "Stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.22.x. It is read once the platform is updated."
	wordsUnknown = "Stored, not read: quorum 0.19.5 is a release this platform does not hold, which reads 0.18.0 to 0.22.x. It is read once the platform is updated."
	// wordsNoRelease follows "quorum <version>" for a pre-release and a build.
	wordsNoRelease = " is not a release, and this platform reads releases only."
)

func TestUploadOfANewerReleaseIsStoredUnreadThenReadAfterAnUpdate(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "newer.json")

	rec := e.upload("alpha", body)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("answered %d %q, want 202", rec.Code, rec.Body)
	}
	out := decodeBody(t, rec)
	if out["status"] != "stored-unread" || out["duplicate"] != false || out["note"] != wordsNewer ||
		at(out, "run", "number") != 1.0 || at(out, "run", "status") != "stored-unread" || at(out, "run", "quorumVersion") != "9.0.0" {
		t.Errorf("body %v, want run #1 stored unread, with the words %q", out, wordsNewer)
	}
	if profiles := out["profiles"].([]any); len(profiles) != 0 {
		t.Errorf("profiles = %v, want none: nothing was read", profiles)
	}
	if view := e.get("/v1/projects/alpha/runs/1/result"); view.Code != http.StatusOK || !bytes.Equal(view.Body.Bytes(), body) {
		t.Errorf("the bytes served back answered %d with %d bytes, want the %d that were uploaded", view.Code, view.Body.Len(), len(body))
	}
	run := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	if run["status"] != "stored-unread" || run["quorumVersion"] != "9.0.0" || run["meta"] != nil || run["view"] != nil || run["refusal"] != nil {
		t.Errorf("the run is %v, want stored unread with nothing read of it", run)
	}
	if n := e.count("select count(*) from run_files"); n != 0 {
		t.Errorf("%d coverage rows of a result nothing read, want none", n)
	}

	// The platform is updated to hold 9.0.0, and reads what it stored.
	updated := holding(t, "9.0.0")
	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: updated, Limit: 1 << 20}); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	run = decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	if run["status"] != "read" || run["view"] != "full" || run["refusal"] != nil || at(run, "meta", "version") != "9.0.0" {
		t.Errorf("after the update the run is %v, want read, a full result, with its meta", run)
	}
	rows := e.get("/v1/projects/alpha/runs")
	var listed struct{ Rows []map[string]any }
	if err := json.Unmarshal(rows.Body.Bytes(), &listed); err != nil || len(listed.Rows) != 1 || listed.Rows[0]["status"] != "read" || listed.Rows[0]["kept"] != 1.0 {
		t.Errorf("the list is %q (%v), want run #1 read with its 1 kept", rows.Body, err)
	}
	if n := e.count("select count(*) from run_files"); n != 1 {
		t.Errorf("%d coverage rows after the read, want the 1 of its file", n)
	}
	if view := e.get("/v1/projects/alpha/runs/1/result"); !bytes.Equal(view.Body.Bytes(), body) {
		t.Error("reading a run changed the bytes it serves")
	}
	if next := e.count("select next_run from projects where slug = 'alpha'"); next != 2 {
		t.Errorf("the project's next number is %d, want 2: reading takes none", next)
	}
}

func TestAnUnreadRunIsReadOnlyOnceItsVersionIsListed(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	if rec := e.upload("alpha", fixtureBytes(t, "newer.json")); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Body)
	}

	// A platform that holds 0.18.0 and a release that is not 9.0.0 leaves it as it is.
	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: holding(t, "9.1.0"), Limit: 1 << 20}); err != nil {
		t.Fatal(err)
	}

	if status, _, _ := e.run("alpha", 1); status != "stored-unread" {
		t.Errorf("the run is %q, want it left stored unread: no release of its version is held", status)
	}
}

func TestALaterPatchOfAReleaseHeldIsReadAsItIsUploaded(t *testing.T) {
	e := newEnv(t, platformtest.Options{})

	rec := e.upload("alpha", withVersion(t, "minimal.json", "0.21.9"))

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201: 0.21.9 is a later patch of 0.21.1, which the platform holds", rec.Code, rec.Body)
	}
	run := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	if run["status"] != "read" || run["quorumVersion"] != "0.21.9" || run["unread"] != nil {
		t.Errorf("the run is %v, want it read, of the release that wrote it", run)
	}

	t.Run("and refused when the files of that release refuse it", func(t *testing.T) {
		rec := e.upload("alpha", variant(t, "minimal.json", func(d map[string]any) {
			put(d, "0.21.9", "meta", "version")
			put(d, 7.0, "kept", 0, "votes", 0, "angle")
		}))
		if out := decodeBody(t, rec); rec.Code != http.StatusUnprocessableEntity || out["title"] != notValid("0.21.9", "kept.0.votes.0.angle", "") {
			t.Errorf("answered %d %v, want 422 at the vote's angle", rec.Code, out)
		}
	})
}

func TestARunOfALaterPatchIsReadOnceAReleaseOfItsMinorIsHeld(t *testing.T) {
	e := newEnv(t, platformtest.Options{Contracts: holding(t)})
	for _, version := range []string{"0.21.2", "0.21.0", "0.22.0"} {
		if rec := e.upload("alpha", withVersion(t, "minimal.json", version)); rec.Code != http.StatusAccepted {
			t.Fatalf("%s answered %d %q, want 202", version, rec.Code, rec.Body)
		}
	}

	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: holding(t, "0.21.1"), Limit: 1 << 20}); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	for number, want := range map[int]string{1: "read", 2: "stored-unread", 3: "stored-unread"} {
		if status, version, _ := e.run("alpha", number); status != want {
			t.Errorf("the run of %s is %q, want %q on a platform that holds 0.21.1", version, status, want)
		}
	}
}

func TestAnUnknownVersionBetweenTwoHeldIsStoredUnread(t *testing.T) {
	held := holding(t, "0.22.0")
	e := newEnv(t, platformtest.Options{Contracts: held})

	rec := e.upload("alpha", withVersion(t, "minimal.json", "0.19.5"))

	if rec.Code != http.StatusAccepted {
		t.Fatalf("answered %d %q, want 202", rec.Code, rec.Body)
	}
	if out := decodeBody(t, rec); out["status"] != "stored-unread" || out["note"] != wordsUnknown {
		t.Errorf("body %v, want stored unread with the words %q", out, wordsUnknown)
	}

	t.Run("a pre-release and a build are never a release held", func(t *testing.T) {
		for i, version := range []string{"0.19.5-rc.1", "0.18.0+build.1", "0.22.0-beta.2", "0.17.0-rc.1", "0.21.0-rc.1+b.2"} {
			rec := e.upload("alpha", variant(t, "minimal.json", func(d map[string]any) {
				put(d, version, "meta", "version")
				put(d, float64(i+1), "meta", "durationMs")
			}))
			out := decodeBody(t, rec)
			if rec.Code != http.StatusAccepted || out["status"] != "stored-unread" ||
				out["note"] != "Stored, not read: quorum "+version+wordsNoRelease {
				t.Errorf("%s answered %d %v, want 202 stored unread, as no release", version, rec.Code, out)
			}
		}
	})

	t.Run("a release the platform holds is read", func(t *testing.T) {
		rec := e.upload("alpha", withVersion(t, "minimal.json", "0.22.0"))
		if rec.Code != http.StatusCreated {
			t.Errorf("0.22.0 answered %d %q, want 201", rec.Code, rec.Body)
		}
	})

	t.Run("none of them is read when the platform is updated to hold neither", func(t *testing.T) {
		if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: held, Limit: 1 << 20}); err != nil {
			t.Fatal(err)
		}
		if n := e.count("select count(*) from runs where status = 'stored-unread'"); n != 6 {
			t.Errorf("%d runs stored unread, want the 6 of versions the platform does not list", n)
		}
	})
}

// No update reads a pre-release or a build, so nothing the platform says of one may promise it: not the upload's
// note, the run, nor the dashboard. A release it does not hold yet keeps the promise.
func TestAResultOfNoReleaseIsNeverPromisedToBeRead(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	cases := []struct {
		version            string
		newer, notReleased bool
		note               string
	}{
		{"9.0.0-rc.1", false, true, "Stored, not read: quorum 9.0.0-rc.1" + wordsNoRelease},
		{"0.19.0-rc.1", false, true, "Stored, not read: quorum 0.19.0-rc.1" + wordsNoRelease},
		{"0.18.0+build.1", false, true, "Stored, not read: quorum 0.18.0+build.1" + wordsNoRelease},
		{"9.0.0", true, false, wordsNewer},
	}
	for i, c := range cases {
		rec := e.upload("alpha", withVersion(t, "minimal.json", c.version))
		if out := decodeBody(t, rec); rec.Code != http.StatusAccepted || out["note"] != c.note {
			t.Errorf("%s answered %d %v, want 202 with the note %q", c.version, rec.Code, out, c.note)
		}
		run := decodeBody(t, e.get("/v1/projects/alpha/runs/"+strconv.Itoa(i+1)))
		if at(run, "unread", "newer") != c.newer || at(run, "unread", "notReleased") != c.notReleased {
			t.Errorf("the run of %s says %v, want newer %v and notReleased %v", c.version, run["unread"], c.newer, c.notReleased)
		}
	}

	page := e.runPage("/v1/projects/alpha/runs")
	if len(page.Rows) != len(cases) || page.Counts.StoredUnread != len(cases) {
		t.Fatalf("the list holds %d runs and counts %d stored unread, want %d of each", len(page.Rows), page.Counts.StoredUnread, len(cases))
	}
	for _, row := range page.Rows {
		if c := cases[row.Number-1]; row.Status != "stored-unread" || row.QuorumVersion != c.version {
			t.Errorf("run %d is listed as %+v, want %s stored unread", row.Number, row, c.version)
		}
	}

	items, _ := decodeBody(t, e.get("/v1/attention?project=alpha"))["items"].([]any)
	if len(items) != len(cases) {
		t.Fatalf("attention lists %v, want the %d runs stored unread", items, len(cases))
	}
	for _, item := range items {
		number, _ := at(item, "run").(float64)
		c := cases[int(number)-1]
		if at(item, "kind") != "run-stored-unread" || (at(item, "newer") == true) != c.newer || (at(item, "notReleased") == true) != c.notReleased {
			t.Errorf("the item of %s is %v, want newer %v and notReleased %v", c.version, item, c.newer, c.notReleased)
		}
	}
}

func TestAnUnreadRunIsNotJudgedOrCheckedBeforeItIsRead(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// A result of a release the platform does not hold may be anything its release writes: none of the
	// checks that follow the release's are made, so a judged one, or one the schema would refuse, is stored.
	judged := variant(t, "judged.json", func(d map[string]any) { put(d, "9.0.0", "meta", "version") })
	invalid := variant(t, "minimal.json", func(d map[string]any) {
		put(d, "9.0.0", "meta", "version")
		put(d, 7.0, "kept", 0, "votes", 0, "angle")
	})

	for name, body := range map[string][]byte{"a judged result": judged, "a result of another shape": invalid} {
		if rec := e.upload("alpha", body); rec.Code != http.StatusAccepted {
			t.Errorf("%s answered %d %q, want 202", name, rec.Code, rec.Body)
		}
	}
}

func TestAPendingRunThatFailsWhenReadIsRefusedAndNeverRetried(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	cases := []struct {
		name  string
		edit  func(d map[string]any)
		code  string
		title string
	}{
		{"a cross-check", func(d map[string]any) { remove(d, "kept", 0, "confidence") }, "upload.not-valid", notValid("9.0.0", "kept.0.confidence", wordsNoConfidence)},
		{"the schema", func(d map[string]any) { put(d, 7.0, "kept", 0, "votes", 0, "angle") }, "upload.not-valid", notValid("9.0.0", "kept.0.votes.0.angle", "")},
		{"a judgment", func(d map[string]any) { put(d, map[string]any{"findings": 1.0}, "meta", "judged") }, "upload.judged", titleJudged},
	}
	numbers := make([]int, len(cases))
	for i, tc := range cases {
		body := variant(t, "newer.json", func(d map[string]any) {
			tc.edit(d)
			put(d, float64(i+1), "meta", "durationMs")
		})
		rec := e.upload("alpha", body)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%s: answered %d %q, want 202", tc.name, rec.Code, rec.Body)
		}
		numbers[i] = int(at(decodeBody(t, rec), "run", "number").(float64))
	}
	updated := holding(t, "9.0.0")

	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: updated, Limit: 1 << 20}); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view := decodeBody(t, e.get("/v1/projects/alpha/runs/"+strconv.Itoa(numbers[i])))
			refusal, _ := view["refusal"].(map[string]any)
			if view["status"] != "refused" || refusal["code"] != tc.code || refusal["title"] != tc.title || len(refusal) != 2 {
				t.Errorf("the run is %v, want refused with the code %s and the title %q, and nothing else of the refusal", view, tc.code, tc.title)
			}
			if view["meta"] != nil || view["view"] != nil {
				t.Errorf("the run holds %v of a result that was refused, want nothing read", view["meta"])
			}
			if rec := e.get("/v1/projects/alpha/runs/" + strconv.Itoa(numbers[i]) + "/result"); rec.Code != http.StatusOK || rec.Body.Len() == 0 {
				t.Errorf("the bytes of a refused run answered %d, want them served", rec.Code)
			}
		})
	}
	listed := e.get("/v1/projects/alpha/runs")
	var page struct{ Rows []map[string]any }
	if err := json.Unmarshal(listed.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Rows) != len(cases) {
		t.Fatalf("the list holds %d runs, want %d", len(page.Rows), len(cases))
	}
	for _, row := range page.Rows {
		if row["status"] != "refused" || row["kept"] != 0.0 {
			t.Errorf("the list holds %v, want each run refused, with no kept finding", row)
		}
	}

	t.Run("a second read leaves them untouched", func(t *testing.T) {
		before := e.refused()
		if len(before) != len(cases) {
			t.Fatalf("%d runs refused, want %d", len(before), len(cases))
		}
		if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: updated, Limit: 1 << 20}); err != nil {
			t.Fatal(err)
		}
		after := e.refused()
		if len(after) != len(before) {
			t.Fatalf("%d runs refused after a second read, want %d", len(after), len(before))
		}
		for i := range before {
			if before[i] != after[i] {
				t.Errorf("a second read changed %+v into %+v", before[i], after[i])
			}
		}
	})
}

func TestAReadPendingWithNothingToReadReadsNothing(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: e.Contracts, Limit: 1 << 20}); err != nil {
		t.Errorf("ReadPending = %v, want nil", err)
	}
}

func TestReadPendingSharesTheWorkAcrossServers(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	const runs = 8
	for n := 1; n <= runs; n++ {
		if rec := e.upload("alpha", variant(t, "newer.json", func(d map[string]any) { put(d, float64(n), "meta", "durationMs") })); rec.Code != http.StatusAccepted {
			t.Fatalf("upload %d answered %d %q", n, rec.Code, rec.Body)
		}
	}
	updated := holding(t, "9.0.0")
	logs := &platformtest.LockedBuffer{}
	ctx := obs.WithRequest(background, "", slog.New(slog.NewJSONHandler(logs, nil)))
	// A second server is a second pool of connections on the same database.
	servers := []*store.Store{e.Store, e.DB.Store(t)}

	var wg sync.WaitGroup
	for _, server := range servers {
		wg.Go(func() {
			if err := ingest.ReadPending(ctx, ingest.Deps{Store: server, Contracts: updated, Limit: 1 << 20}); err != nil {
				t.Errorf("ReadPending: %v", err)
			}
		})
	}
	wg.Wait()

	if n := e.count("select count(*) from runs where status = 'read'"); n != runs {
		t.Errorf("%d runs read, want all %d", n, runs)
	}
	if n := e.count("select count(*) from run_files"); n != runs {
		t.Errorf("%d coverage rows, want one a run: each run was read once", n)
	}
	reads := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil || record["msg"] != "a stored result was read" {
			continue
		}
		reads[fmt.Sprint(record["run"])+"/"+fmt.Sprint(record["project"])]++
	}
	if len(reads) != runs {
		t.Errorf("the servers logged the reading of %d runs, want %d: %v", len(reads), runs, reads)
	}
	for run, n := range reads {
		if n != 1 {
			t.Errorf("run %s was read %d times, want once", run, n)
		}
	}
}

func TestU0000IsStoredAsItsLabelAndTheBytesStayExact(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	nul := string(rune(0))
	body := variant(t, "minimal.json", func(d map[string]any) {
		put(d, "reason "+nul+" ends", "kept", 0, "votes", 0, "vote", "reasoning")
		put(d, " function handle(request) {\n+  return;"+nul+"\n }", "kept", 0, "evidence")
		put(d, []any{map[string]any{"profile": "code-review", "reason": "vote-failed", "file": "src/handler.ts", "detail": "the detail " + nul + " of a gap"}}, "meta", "incomplete")
		put(d, map[string]any{"model": "m", "served": []any{}}, "meta", "calls", "a"+nul+"b")
		put(d, []any{map[string]any{"code": "hidden-characters", "detail": nul}}, "meta", "flags")
	})
	if !bytes.Contains(body, []byte{'\\', 'u', '0', '0', '0', '0'}) {
		t.Fatal("the upload does not hold the character: the test proves nothing")
	}

	rec := e.upload("alpha", body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201: a character a result may hold is no reason for a refusal", rec.Code, rec.Body)
	}
	run := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	if got := at(run, "meta", "incomplete", 0, "detail"); got != "the detail <U+0000> of a gap" {
		t.Errorf("the gap's detail is stored as %q, want the label <U+0000> in its place", got)
	}
	if got := at(run, "meta", "flags", 0, "detail"); got != "<U+0000>" {
		t.Errorf("the flag's detail is stored as %q, want <U+0000>", got)
	}
	calls := at(run, "meta", "calls").(map[string]any)
	if _, ok := calls["a<U+0000>b"]; !ok || len(calls) != 1 {
		t.Errorf("meta.calls has the keys %v, want the one key with the label in it", calls)
	}
	if served := e.get("/v1/projects/alpha/runs/1/result"); !bytes.Equal(served.Body.Bytes(), body) {
		t.Error("the bytes served back are not the upload's: the character is kept where it was written")
	}
	if strings.Contains(string(encode(t, run)), nul) {
		t.Error("a stored value still holds the character")
	}
	// The verdict is read as well: a vote's reasoning and an occurrence's evidence are text a table keeps.
	var reasoning, evidence string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&reasoning}, "select reasoning from votes where lens = 'real'")
		o.Scan([]any{&evidence}, "select evidence from occurrences")
	})
	if reasoning != "reason <U+0000> ends" {
		t.Errorf("the vote's reasoning is stored as %q, want the label <U+0000> in its place", reasoning)
	}
	if evidence != " function handle(request) {\n+  return;<U+0000>\n }" {
		t.Errorf("the occurrence's evidence is stored as %q, want the label <U+0000> in its place", evidence)
	}
	if n := e.count("select count(*) from runs where encode(digest, 'hex') = $1", sha(body)); n != 1 {
		t.Errorf("%d runs of the digest of the upload, want 1", n)
	}
}

func TestARefusalNamesItsCauseAndNothingOfTheDocument(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// A key of letters, digits, underscores, dollars and hyphens is written in a path as it is, as quorum
	// writes it, so the canary holds a space.
	const canary = "CANARY 8f3a"
	cases := map[string][]byte{
		"a value of the wrong type": variant(t, "minimal.json", func(d map[string]any) { put(d, canary, "kept", 0, "line") }),
		"a key the schema refuses":  variant(t, "minimal.json", func(d map[string]any) { put(d, canary, "meta", canary) }),
		"a key under a record":      variant(t, "minimal.json", func(d map[string]any) { put(d, "x", "meta", "calls", canary) }),
		"a profile that is not one": variant(t, "minimal.json", func(d map[string]any) { put(d, canary, "kept", 0, "profile") }),
		"a provider's key": variant(t, "minimal.json", func(d map[string]any) {
			record := provider()
			record["apiKey"] = canary
			put(d, settingsOf(map[string]any{canary: record}, map[string]any{}), "meta", "settings")
		}),
		"a text under the judged flag": variant(t, "judged.json", func(d map[string]any) { put(d, canary, "kept", 0, "summary") }),
		"a text in an older result":    variant(t, "older.json", func(d map[string]any) { put(d, canary, "kept", 0, "summary") }),
		"not json":                     []byte(canary + " is no json"),
		"a document with no version":   []byte(`{"` + canary + `": "` + canary + `"}`),
		"a version that is no version": variant(t, "minimal.json", func(d map[string]any) { put(d, canary, "meta", "version") }),
		"too large":                    nil,
	}
	small := newEnv(t, platformtest.Options{MaxResultBytes: 64})
	cases["too large"] = []byte(strings.Repeat(canary, 20))

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			target := e
			if name == "too large" {
				target = small
			}

			rec := target.upload("alpha", body)

			if rec.Code < 400 || rec.Code >= 500 {
				t.Fatalf("answered %d %q, want a refusal", rec.Code, rec.Body)
			}
			if strings.Contains(rec.Body.String(), canary) {
				t.Errorf("the refusal %q holds what the document held", rec.Body)
			}
			for header, values := range rec.Header() {
				if strings.Contains(strings.Join(values, " "), canary) {
					t.Errorf("the header %s holds what the document held", header)
				}
			}
			for _, logs := range []string{e.Logs.String(), small.Logs.String()} {
				if strings.Contains(logs, canary) {
					t.Errorf("a log line holds what the document held: %s", logs)
				}
			}
		})
	}
}

func TestAPendingRunsRefusalNamesNothingOfTheDocumentEither(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	const canary = "CANARY 77c1"
	body := variant(t, "newer.json", func(d map[string]any) {
		put(d, canary, "kept", 0, "line")
		put(d, canary, "meta", canary)
	})
	if rec := e.upload("alpha", body); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Body)
	}
	logs := &platformtest.LockedBuffer{}
	ctx := obs.WithRequest(background, "", slog.New(slog.NewJSONHandler(logs, nil)))

	if err := ingest.ReadPending(ctx, ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20}); err != nil {
		t.Fatal(err)
	}

	view := e.get("/v1/projects/alpha/runs/1")
	for what, text := range map[string]string{"the run": view.Body.String(), "the log": logs.String(), "the platform's log": e.Logs.String()} {
		if strings.Contains(text, canary) {
			t.Errorf("%s holds what the document held: %s", what, text)
		}
	}
	if decodeBody(t, view)["status"] != "refused" {
		t.Errorf("the run is %v, want refused", view.Body)
	}
}

// logRecords are the JSON records a log holds whose message is msg.
func logRecords(t *testing.T, logs string, msg string) []map[string]any {
	t.Helper()
	var records []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err == nil && record["msg"] == msg {
			records = append(records, record)
		}
	}
	return records
}

func TestAPendingRunThatCannotBeReadIsSkippedAndTheNextIsRead(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	for n := 1; n <= 2; n++ {
		if rec := e.upload("alpha", distinct(t, "newer.json", n)); rec.Code != http.StatusAccepted {
			t.Fatalf("upload %d answered %d %q", n, rec.Code, rec.Body)
		}
	}
	// The first run's bytes are no longer the ones it was stored with: the platform's storage failed, and
	// nothing of it is the uploader's doing, so it is never refused as theirs.
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update runs set digest = sha256('other bytes'::bytea) where number = 1")
	})
	logs := &platformtest.LockedBuffer{}
	ctx := obs.WithRequest(background, "", slog.New(slog.NewJSONHandler(logs, nil)))

	if err := ingest.ReadPending(ctx, ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20}); err != nil {
		t.Fatalf("ReadPending = %v, want nil: a run that cannot be read is no failure of the pass", err)
	}

	if status, _, _ := e.run("alpha", 1); status != "stored-unread" {
		t.Errorf("the run whose bytes fail their digest is %q, want it left stored unread, to be tried at the next pass", status)
	}
	if status, _, _ := e.run("alpha", 2); status != "read" {
		t.Errorf("the run after it is %q, want it read: one run that cannot be read blocks no other", status)
	}
	failed := logRecords(t, logs.String(), "a stored result could not be read")
	if len(failed) != 1 || failed[0]["level"] != "ERROR" || failed[0]["run"] != 1.0 || failed[0]["project"] == nil || failed[0]["error"] == nil {
		t.Errorf("the log holds %v, want one error that names the run, its project and the cause", failed)
	}
}

// A stored result is read again at each start: one whose read panicked, and took the process with it, would stop every replica for as
// long as it is stored.
func TestAPendingRunWhoseReadPanicsIsLeftUnreadAndTheNextIsRead(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	for n := 1; n <= 2; n++ {
		if rec := e.upload("alpha", distinct(t, "newer.json", n)); rec.Code != http.StatusAccepted {
			t.Fatalf("upload %d answered %d %q", n, rec.Code, rec.Body)
		}
	}
	panicking := func(_ context.Context, _ *db.Queries, run ingest.ReadRun) (ingest.Decided, error) {
		if run.Number == 1 {
			panic("no such verdict")
		}
		return ingest.Decided{}, nil
	}
	logs := &platformtest.LockedBuffer{}
	ctx := obs.WithRequest(background, "", slog.New(slog.NewJSONHandler(logs, nil)))

	deps := ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20, AfterRead: []ingest.AfterRead{panicking}}
	if err := ingest.ReadPending(ctx, deps); err != nil {
		t.Fatalf("ReadPending = %v, want nil: a run whose read panics is no failure of the pass", err)
	}

	if status, _, _ := e.run("alpha", 1); status != "stored-unread" {
		t.Errorf("the run whose read panicked is %q, want it left stored unread", status)
	}
	if status, _, _ := e.run("alpha", 2); status != "read" {
		t.Errorf("the run after it is %q, want it read", status)
	}
	failed := logRecords(t, logs.String(), "a stored result could not be read")
	if len(failed) != 1 || failed[0]["run"] != 1.0 || !strings.Contains(fmt.Sprint(failed[0]["error"]), "panic: no such verdict\n") {
		t.Errorf("the log holds %v, want one error that names the run and the panic", failed)
	}
}

func TestAPendingRunOverTheCapIsRefusedBeforeItIsUnpacked(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	if rec := e.upload("alpha", fixtureBytes(t, "newer.json")); rec.Code != http.StatusAccepted {
		t.Fatalf("the upload answered %d %q", rec.Code, rec.Body)
	}
	// What is stored is no gzip at all: unpacked, it would fail, so a refusal that names the cap says it never was.
	e.AsOwner(func(o platformtest.Owner) { o.Exec("update runs set bytes_gz = 'no gzip'::bytea where number = 1") })

	// The cap was lowered since the run was stored.
	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1000}); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	view := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	if view["status"] != "refused" || at(view, "refusal", "code") != "upload.too-large" ||
		at(view, "refusal", "title") != "The result is over the platform's cap of 1000 bytes." {
		t.Errorf("the run is %v, want refused as an upload over the cap would be", view)
	}
}

func TestAPendingRunIsReadUnderTheCurrentCapsBudget(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// 2000 values, within the 16 MiB it was uploaded under, and over the 512 a cap of 16 KiB allows.
	body := variant(t, "newer.json", func(d map[string]any) { put(d, listOf(2000), "values") })
	if rec := e.upload("alpha", body); rec.Code != http.StatusAccepted {
		t.Fatalf("the upload answered %d %q", rec.Code, rec.Body)
	}
	if len(body) > 16<<10 {
		t.Fatalf("the body is %d bytes, over the cap the test lowers to", len(body))
	}

	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 16 << 10}); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	view := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	if view["status"] != "refused" || at(view, "refusal", "code") != "upload.too-complex" {
		t.Errorf("the run is %v, want refused as too complex for the cap it is read under", view)
	}
}

type refusedRun struct {
	number              int
	status, code, title string
}

func (e *env) refused() []refusedRun {
	e.T.Helper()
	var raw string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&raw}, `select coalesce(json_agg(json_build_object('number', number, 'status', status, 'code', refusal->>'code', 'title', refusal->>'title') order by number)::text, '[]')
			from runs where status <> 'read' and status <> 'stored-unread'`)
	})
	var rows []struct {
		Number              int
		Status, Code, Title string
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		e.T.Fatal(err)
	}
	out := make([]refusedRun, len(rows))
	for i, r := range rows {
		out[i] = refusedRun{r.Number, r.Status, r.Code, r.Title}
	}
	return out
}

func TestTheAfterReadHooksRunForARunReadLaterWithItsProvenanceAndClaims(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	if rec := e.upload("alpha", fixtureBytes(t, "newer.json")); rec.Code != http.StatusAccepted {
		t.Fatalf("answered %d %q, want 202", rec.Code, rec.Body)
	}
	// The run was submitted by a job of CI, which the run keeps the claims of.
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update runs set provenance = 'ci', uploaded_by = null, claims = '{"forge":"github","repository":"example/project","repositoryId":74}'`)
	})
	var order []string
	var seen []ingest.ReadRun
	hook := func(name string) ingest.AfterRead {
		return func(ctx context.Context, q *db.Queries, run ingest.ReadRun) (ingest.Decided, error) {
			order, seen = append(order, name), append(seen, run)
			return ingest.Decided{}, nil
		}
	}
	deps := ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20, AfterRead: []ingest.AfterRead{hook("first"), hook("second")}}

	if err := ingest.ReadPending(background, deps); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	if len(order) != 2 || order[0] != "first" || order[1] != "second" {
		t.Fatalf("the hooks ran %v, want each once, in order", order)
	}
	run := seen[0]
	if run.Number != 1 || run.Provenance != "ci" || run.Claims == nil || run.Claims.Repository != "example/project" || run.Claims.RepositoryID != 74 {
		t.Errorf("the hooks were given the run %+v with the claims %+v, want run #1 of provenance ci, of example/project", run, run.Claims)
	}
	if len(run.Profiles) != 1 || run.Profiles[0] != "code-review" || run.Source == nil {
		t.Errorf("the hooks were given the profiles %v and the source %v, want those the result names", run.Profiles, run.Source)
	}
}

// A run is recorded when it is received, unread as it is, and what the rules decide of it when a later pass reads it is an entry of
// its own, which counts what every step decided.
func TestARunStoredUnreadIsRecordedAndSoIsWhatTheRulesDecideWhenItIsRead(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	result := fixtureBytes(t, "newer.json")
	if rec := e.upload("alpha", result); rec.Code != http.StatusAccepted {
		t.Fatalf("answered %d %q, want 202", rec.Code, rec.Body)
	}
	step := func(decided ingest.Decided) ingest.AfterRead {
		return func(context.Context, *db.Queries, ingest.ReadRun) (ingest.Decided, error) { return decided, nil }
	}
	deps := ingest.Deps{
		Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20,
		AfterRead: []ingest.AfterRead{step(ingest.Decided{}), step(ingest.Decided{Unsuppressed: 1}), step(ingest.Decided{Resolved: 2, Reopened: 3})},
	}

	if err := ingest.ReadPending(background, deps); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	var trail []audit.Recorded
	err := e.Store.WithOrgRead(background, func(q *db.Queries) (err error) {
		trail, err = audit.Read(background, q, 0, 100)
		return err
	})
	if err != nil || len(trail) < 2 {
		t.Fatalf("the trail holds %+v (%v), want the run and what the rules decided", trail, err)
	}
	received, applied := trail[len(trail)-2], trail[len(trail)-1]
	digest := sha256.Sum256(result)
	if want := map[string]any{"run": 1, "sha256": hex.EncodeToString(digest[:]), "provenance": "upload", "status": "stored-unread"}; received.Action != audit.RunReceived ||
		received.Actor != (audit.Actor{Type: audit.Person, ID: e.person.ID}) || fmt.Sprint(received.Detail) != fmt.Sprint(want) {
		t.Errorf("the run left %+v, want the person's run.received with %v", received.Entry, want)
	}
	if want := map[string]any{"run": 1, "resolved": 2, "reopened": 3, "unsuppressed": 1}; applied.Action != audit.RulesApplied ||
		applied.Actor != (audit.Actor{Type: audit.Rule}) || fmt.Sprint(applied.Detail) != fmt.Sprint(want) {
		t.Errorf("the rules left %+v, want one rules.applied with %v", applied.Entry, want)
	}
}

func TestAnAfterReadHookThatFailsLeavesTheStoredRunUnreadForTheNextPass(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	if rec := e.upload("alpha", fixtureBytes(t, "newer.json")); rec.Code != http.StatusAccepted {
		t.Fatalf("answered %d %q, want 202", rec.Code, rec.Body)
	}
	failing := func(context.Context, *db.Queries, ingest.ReadRun) (ingest.Decided, error) {
		return ingest.Decided{}, errors.New("the hook failed")
	}

	deps := ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20, AfterRead: []ingest.AfterRead{failing}}
	if err := ingest.ReadPending(background, deps); err != nil {
		t.Fatalf("ReadPending: %v, want a run that could not be read to be logged and left", err)
	}

	if status, _, _ := e.run("alpha", 1); status != "stored-unread" {
		t.Errorf("the run is %q, want it left stored unread", status)
	}
	if n := e.count("select count(*) from findings"); n != 0 {
		t.Errorf("%d findings were kept of a read that failed, want none", n)
	}
	deps.AfterRead = nil
	if err := ingest.ReadPending(background, deps); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}
	if status, _, _ := e.run("alpha", 1); status != "read" {
		t.Errorf("the run is %q at the next pass, want it read", status)
	}
}
