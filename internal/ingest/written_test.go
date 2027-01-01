package ingest_test

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

var update = flag.Bool("update", false, "write testdata/written.golden from the rows the reading leaves")

// fillerFile is the file of the verdicts that are there for their number alone, whose rows the golden file sums up.
const fillerFile = "filler.ts"

// bare is a discarded verdict with no vote and as little else as the schema asks for.
func bare(i int) map[string]any {
	return map[string]any{
		"id": fmt.Sprintf("%012x", i), "fingerprint": fmt.Sprintf("f%015x:1", i), "profile": "code-review", "file": fillerFile,
		"line": 1.0, "category": "c", "summary": "s", "evidence": "e", "quoteMatched": false, "foundBy": map[string]any{"kind": "model"},
		"keptVotes": 0.0, "totalVotes": 0.0, "votes": []any{},
	}
}

// named is a kept verdict of the fingerprint the four characters name, on the line given, with the function given, none
// when it is empty, and the edits applied.
func named(t *testing.T, fingerprint string, line int, function string, edits ...func(v map[string]any)) map[string]any {
	t.Helper()
	return keptVerdict(t, "000000000000"+fingerprint+":1", append([]func(v map[string]any){func(v map[string]any) {
		put(v, float64(line), "line")
		delete(v, "function")
		if function != "" {
			put(v, function, "function")
		}
	}}, edits...)...)
}

// voteless takes a kept verdict's votes away.
func voteless(v map[string]any) {
	put(v, []any{}, "votes")
	put(v, 0.0, "keptVotes")
	put(v, 0.0, "totalVotes")
	put(v, "low", "confidence")
}

// everyField gives a verdict what minimal.json's leaves out, and three votes in an order of their own: one that gave no
// answer, one that rejects with an empty reasoning, and one that keeps.
func everyField(v map[string]any) {
	put(v, 7.0, "citedLine")
	put(v, "naming", "rule")
	put(v, "zero", "testCoverage")
	put(v, map[string]any{
		"excerpts": []any{map[string]any{"file": "src/respond.ts", "start": 3.0, "end": 9.0, "kind": "caller", "name": "respond", "bytes": 120.0}},
		"dropped": map[string]any{"leftToDiff": 0.0, "tooCommon": 1.0, "member": 0.0, "moreNames": 0.0, "pastCap": 0.0, "notSource": 0.0,
			"held": 0.0, "overRoom": 0.0, "unreadable": 0.0},
	}, "relatedCode")
	put(v, []any{
		map[string]any{"angle": "zeta", "vote": nil, "error": "no answer", "failure": map[string]any{"kind": "http", "status": 503.0}, "relatedCode": 0.0},
		map[string]any{"angle": "alpha", "vote": map[string]any{"keep": false, "reasoning": ""}, "error": nil, "failure": nil, "quotesRelatedCode": true},
		map[string]any{"angle": "mid", "vote": map[string]any{"keep": true, "reasoning": "<b>&amp;</b> \"quoted\"\n  é"}, "error": nil, "failure": nil},
	}, "votes")
}

// TestARunIsWrittenTheSameByAnyReader reads runs that hold each shape in which writing a run's verdicts by sets could answer
// otherwise than writing them one by one, and compares every column of every row the readings leave, the generated ids aside,
// with testdata/written.golden, which was written from a reading of one verdict at a time:
//
//   - a fingerprint twice in one result, side by side and with more verdicts between them than one statement writes;
//   - two aliases of one finding in one run, in one statement's verdicts and in two, with and without that finding itself;
//   - a finding of another project with the same fingerprint;
//   - new findings numbered in the order of their verdicts, and a function that is kept, replaced or left;
//   - votes in the order the result gives them, and a verdict with none;
//   - a run read late, after a later one.
func TestARunIsWrittenTheSameByAnyReader(t *testing.T) {
	// More than the verdicts one statement writes, so that what follows them in a result is written by another.
	const filler = 505
	if filler <= ingest.Chunk {
		t.Fatalf("one statement writes %d verdicts: %d no longer reach a second", ingest.Chunk, filler)
	}
	e := newEnv(t, platformtest.Options{})
	fill := func() []any {
		list := make([]any, filler)
		for i := range list {
			list[i] = bare(i)
		}
		return list
	}
	var got strings.Builder

	send := func(project string, n int, want int, kept, discarded, unreviewed []any, version string) {
		t.Helper()
		body := resultOf(t, n, kept, func(d map[string]any) {
			put(d, discarded, "discarded")
			put(d, unreviewed, "unreviewed")
			put(d, version, "meta", "version")
		})
		if rec := e.upload(project, body); rec.Code != want {
			t.Fatalf("%s's result %d answered %d %q, want %d", project, n, rec.Code, rec.Body, want)
		}
	}

	send("beta", 1, http.StatusCreated, []any{named(t, "00a4", 1, "handle")}, []any{}, []any{}, "0.18.0")

	send("alpha", 1, http.StatusCreated,
		[]any{
			named(t, "00a1", 1, "handle"),
			named(t, "00a2", 2, "other", everyField),
			named(t, "00c0", 3, "canonical"),
			named(t, "00c1", 4, "aliasOne"),
			named(t, "00c2", 5, ""),
			named(t, "00d1", 10, "first"),
			named(t, "00d1", 20, "second"),
			named(t, "00a3", 6, "", voteless),
			named(t, "00a4", 7, "handle"),
		},
		append(fill(), named(t, "00a1", 99, "later", rejected), named(t, "00d1", 30, "third", rejected)),
		[]any{named(t, "00e1", 8, "", rejected, everyField)}, "0.18.0")
	written(e, &got, "after run 1")

	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings a set merged_into = c.id, merged_at = now() from findings c
			where c.fingerprint = '00000000000000c0:1' and a.project_id = c.project_id
				and a.fingerprint in ('00000000000000c1:1', '00000000000000c2:1')`)
	})

	// Run 2 is of a release the platform does not hold yet, and is read after run 3.
	send("alpha", 2, http.StatusAccepted,
		[]any{
			named(t, "00a1", 11, "late"),
			named(t, "00c1", 12, "lateAlias"),
			named(t, "00c2", 13, "lateAlias"),
			named(t, "00b9", 14, "lateNew"),
			named(t, "00a2", 15, ""),
		}, []any{}, []any{}, "9.0.0")

	send("alpha", 3, http.StatusCreated,
		[]any{
			named(t, "00a1", 50, "handleMoved"),
			named(t, "00a2", 51, ""),
			named(t, "00c1", 52, "aliasMoved"),
			named(t, "00b1", 53, "newOne"),
			named(t, "00b1", 54, "newOneAgain"),
			named(t, "00b2", 55, ""),
			named(t, "00a4", 56, ""),
		},
		append(fill(),
			named(t, "00c2", 57, "aliasNamed", rejected),
			named(t, "00c0", 58, "canonicalMoved", rejected),
			named(t, "00b3", 59, "newAfter", rejected, everyField),
			named(t, "00b1", 60, "newOneFar", rejected)),
		[]any{named(t, "00a3", 61, "now", rejected, voteless, func(v map[string]any) { delete(v, "confidence") })}, "0.18.0")
	written(e, &got, "after run 3")

	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20}); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}
	written(e, &got, "after run 2, read late")

	section(e, &got, "occurrences", `select p.slug as a, r.number as b, f.number as c, 0 as d, f.file,
		(to_jsonb(o) - '{id,org_id,run_id,finding_id}'::text[]
			|| jsonb_build_object('project', p.slug, 'run', r.number, 'finding', f.number, 'own_org', o.org_id = app_org()))::text as line
		from occurrences o join runs r on r.id = o.run_id join projects p on p.id = r.project_id join findings f on f.id = o.finding_id`)
	section(e, &got, "votes", `select p.slug as a, r.number as b, f.number as c, v.position as d, f.file,
		(to_jsonb(v) - '{org_id,occurrence_id}'::text[]
			|| jsonb_build_object('project', p.slug, 'run', r.number, 'finding', f.number, 'own_org', v.org_id = app_org()))::text as line
		from votes v join occurrences o on o.id = v.occurrence_id join runs r on r.id = o.run_id
			join projects p on p.id = r.project_id join findings f on f.id = o.finding_id`)

	golden := filepath.Join("testdata", "written.golden")
	if *update {
		if err := os.WriteFile(golden, []byte(got.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	gotLines, wantLines := strings.Split(got.String(), "\n"), strings.Split(string(want), "\n")
	for i := range max(len(gotLines), len(wantLines)) {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			t.Fatalf("line %d of %s is\n%s\nand the reading wrote\n%s", i+1, golden, w, g)
		}
	}
}

// A result may hold many times more votes than verdicts, and no statement writes more of either than a chunk: the votes of
// a chunk of verdicts take several statements, which write every one of them, in the order the result gives.
func TestTheVotesOfAReadingAreWrittenAChunkAStatement(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(fmt.Sprintf(`create function refuse_many() returns trigger language plpgsql as $$ begin
			if (select count(*) from written) > %d then raise exception 'one statement wrote more than a chunk of votes'; end if;
			return null;
		end $$`, ingest.Chunk))
		o.Exec(`create trigger refuse_many after insert on votes referencing new table as written for each statement
			execute function refuse_many()`)
	})
	// Fewer verdicts than a chunk, whose votes are more than one.
	verdicts := ingest.Chunk/3 + 2
	kept := make([]any, verdicts)
	lenses := make([]string, 0, 3*verdicts)
	for i := range kept {
		kept[i] = keptVerdict(t, fmt.Sprintf("f%015x:1", i), func(v map[string]any) {
			for j := range 3 {
				lens := fmt.Sprintf("lens-%d-%d", i, j)
				put(v, lens, "votes", j, "angle")
				lenses = append(lenses, lens)
			}
		})
	}

	if rec := e.upload("alpha", resultOf(t, 1, kept)); rec.Code != http.StatusCreated {
		t.Fatalf("the upload answered %d %q, want %d", rec.Code, rec.Body, http.StatusCreated)
	}

	var written string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&written}, `select coalesce(string_agg(v.lens, ',' order by f.number, v.position), '')
			from votes v join occurrences o on o.id = v.occurrence_id join findings f on f.id = o.finding_id`)
	})
	if got, want := strings.Split(written, ","), lenses; !slices.Equal(got, want) {
		t.Errorf("%d votes were written, want the %d of the result, in its order", len(got), len(want))
	}
}

// written adds what the readings so far left of findings, of each project's next numbers and of each run's counts. A time a
// finding was seen at is written as the number of the run received then, so that no line depends on the clock.
func written(e *env, out *strings.Builder, when string) {
	e.T.Helper()
	section(e, out, "findings "+when, `select p.slug as a, f.number as b, 0 as c, 0 as d, f.file,
		(to_jsonb(f) - '{id,org_id,project_id,first_seen_at,last_seen_at,merged_into,merged_at}'::text[] || jsonb_build_object(
			'project', p.slug, 'own_org', f.org_id = app_org(),
			'first_seen_in', (select r.number from runs r where r.project_id = f.project_id and r.received_at = f.first_seen_at),
			'last_seen_in', (select r.number from runs r where r.project_id = f.project_id and r.received_at = f.last_seen_at),
			'merged_into', (select c.number from findings c where c.id = f.merged_into), 'merged', f.merged_at is not null))::text as line
		from findings f join projects p on p.id = f.project_id`)
	section(e, out, "projects "+when, `select slug as a, 0 as b, 0 as c, 0 as d, '' as file,
		jsonb_build_object('project', slug, 'next_run', next_run, 'next_finding', next_finding)::text as line from projects`)
	section(e, out, "runs "+when, `select p.slug as a, r.number as b, 0 as c, 0 as d, '' as file,
		jsonb_build_object('project', p.slug, 'run', r.number, 'status', r.status, 'profiles', r.profiles, 'counts', r.counts)::text as line
		from runs r join projects p on p.id = r.project_id`)
}

// section adds a title and the rows a query answers, each a line, in the order of its columns a to d: the rows whose file
// is the filler's as one line that counts them and holds the digest of theirs.
func section(e *env, out *strings.Builder, title, query string) {
	e.T.Helper()
	var lines, digest string
	var summed int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&lines, &summed, &digest}, `with answered as (`+query+`)
			select coalesce(string_agg(line, E'\n' order by a, b, c, d) filter (where file <> $1), ''),
				count(*) filter (where file = $1),
				coalesce(encode(sha256(convert_to(string_agg(line, E'\n' order by a, b, c, d) filter (where file = $1), 'UTF8')), 'hex'), '')
			from answered`, fillerFile)
	})
	fmt.Fprintf(out, "## %s\n%s\n", title, lines)
	if summed > 0 {
		fmt.Fprintf(out, "filler: %d rows, sha256 %s\n", summed, digest)
	}
}
