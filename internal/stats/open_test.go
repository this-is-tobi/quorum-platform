package stats_test

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
)

// keysOf are the groups' keys in the order the answer gives them.
func keysOf(groups []stats.OpenGroup) []string {
	keys := make([]string, len(groups))
	for i, g := range groups {
		keys[i] = g.Key
	}
	return keys
}

func TestOpenStatsGroupsByProjectAndByProfile(t *testing.T) {
	e := newEnv(t, "alpha", "beta", "delta", "gamma", "theta", "nothing")
	e.read("alpha", "all-profiles.json")
	e.read("theta", "all-profiles.json")
	for _, project := range []string{"beta", "delta", "gamma"} {
		e.read(project, "minimal.json")
	}
	alpha, theta := e.numbers("alpha"), e.numbers("theta")
	// Alpha: one true, one false, one not exploitable of its 7 open findings; the unreviewed one is open and undecided.
	e.decide("alpha", alpha[query], judge("true", 0))
	e.decide("alpha", alpha[handler], judge("false", 0))
	e.decide("alpha", alpha[save], judge("not-exploitable", 0))
	// Theta: 6 of its 7 judged, so that it ties beta and delta on undecided and wins on open.
	for _, key := range []string{query, handler, save, build, names, token} {
		e.decide("theta", theta[key], judge("true", 0))
	}
	// Gamma's one finding is judged: nothing undecided there.
	e.decide("gamma", e.numbers("gamma")["code-review|kept|src/handler.ts"], judge("true", 0))

	got := get[stats.OpenStats](e, "/v1/stats/open?by=project")

	if got.By != "project" || got.AsOf.IsZero() {
		t.Errorf("the answer is by %q as of %v, want by project", got.By, got.AsOf)
	}
	if want := []string{"alpha", "theta", "beta", "delta", "gamma"}; !slices.Equal(keysOf(got.Groups), want) {
		t.Fatalf("the groups are %v, want %v: by undecided, then open, then key, and the project with nothing open left out", keysOf(got.Groups), want)
	}
	if got.Total != nil || got.Folders != 0 {
		t.Errorf("the answer by project holds the total %+v and %d folders, want neither: they are one project's", got.Total, got.Folders)
	}
	first := got.Groups[0]
	if first.Label != "alpha" || first.Open.Count != 7 || first.Undecided.Count != 4 || first.True.Count != 1 || first.NotExploitable.Count != 1 ||
		first.False.Count != 1 || first.Unreviewed.Count != 1 {
		t.Errorf("alpha is %+v, want 7 open of which 4 undecided, 1 true, 1 not exploitable, 1 false and 1 unreviewed", first)
	}
	for _, g := range got.Groups {
		if sum := g.Undecided.Count + g.True.Count + g.NotExploitable.Count + g.False.Count; sum != g.Open.Count {
			t.Errorf("%s: the four judgements add up to %d of %d open", g.Key, sum, g.Open.Count)
		}
	}
	if want := (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:not-exploitable"}); *first.NotExploitable.Filter != want {
		t.Errorf("alpha's not exploitable carries %+v, want %+v", *first.NotExploitable.Filter, want)
	}
	if want := (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:all list:unreviewed"}); *first.Unreviewed.Filter != want {
		t.Errorf("alpha's unreviewed carries %+v, want %+v", *first.Unreviewed.Filter, want)
	}

	t.Run("by profile, in the project asked for", func(t *testing.T) {
		byProfile := get[stats.OpenStats](e, "/v1/stats/open?by=profile&project=alpha")
		if want := []string{"security", "performance", "security-strict", "team-style", "best-practices", "code-review"}; !slices.Equal(keysOf(byProfile.Groups), want) {
			t.Fatalf("the profiles are %v, want %v", keysOf(byProfile.Groups), want)
		}
		total := byProfile.Total
		if total == nil || total.Key != "alpha" || total.Open.Count != 7 || total.Undecided.Count != 4 || total.True.Count != 1 ||
			total.NotExploitable.Count != 1 || total.False.Count != 1 || total.Unreviewed.Count != 1 || total.Suppressed.Count != 0 {
			t.Fatalf("the total is %+v, want alpha's own: 7 open of which 4 undecided", total)
		}
		if want := (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:undecided"}); *total.Undecided.Filter != want {
			t.Errorf("the total's undecided carries %+v, want %+v", *total.Undecided.Filter, want)
		}
		if byProfile.Folders != 0 {
			t.Errorf("the answer by profile counts %d folders, want none", byProfile.Folders)
		}
		security := byProfile.Groups[0]
		if security.Label != "security" || security.Open.Count != 2 || security.Undecided.Count != 1 || security.True.Count != 1 || security.Unreviewed.Count != 1 {
			t.Errorf("security is %+v, want 2 open: the kept one judged true and the unreviewed one undecided", security)
		}
		if want := (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:undecided profile:security"}); *security.Undecided.Filter != want {
			t.Errorf("security's undecided carries %+v, want %+v", *security.Undecided.Filter, want)
		}
	})

	t.Run("an expired not exploitable judgement is undecided", func(t *testing.T) {
		e.clock.Advance(181 * 24 * time.Hour)
		after := get[stats.OpenStats](e, "/v1/stats/open?by=project").Groups[0]
		if after.Key != "alpha" || after.NotExploitable.Count != 0 || after.Undecided.Count != 5 {
			t.Errorf("alpha 181 days on is %+v, want the not exploitable one read as undecided: 5 undecided and none not exploitable", after)
		}
	})

	t.Run("a request that does not go together is refused in the words of a rule", func(t *testing.T) {
		for path, want := range map[string]struct {
			status int
			code   string
			title  string
		}{
			"/v1/stats/open?by=profile":                 {http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: project: by=profile needs a project."},
			"/v1/stats/open?by=project&project=alpha":   {http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: project: by=project reads every project."},
			"/v1/stats/open?by=profile&project=nowhere": {http.StatusNotFound, "project.not-found", "No such project."},
		} {
			status, problem := e.problemOf(path)
			if status != want.status || problem["code"] != want.code || problem["title"] != want.title {
				t.Errorf("GET %s answered %d %v, want %d %s %q", path, status, problem, want.status, want.code, want.title)
			}
		}
		for _, path := range []string{"/v1/stats/open", "/v1/stats/open?by=owner"} {
			if status, problem := e.problemOf(path); status != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" {
				t.Errorf("GET %s answered %d %v, want 422 request.invalid", path, status, problem)
			}
		}
	})
}

func TestAnOrganizationWithNoOpenFindingHasNoGroups(t *testing.T) {
	e := newEnv(t, "alpha")
	for _, path := range []string{"/v1/stats/open?by=project", "/v1/stats/open?by=profile&project=alpha", "/v1/stats/open?by=folder&project=alpha"} {
		got := get[stats.OpenStats](e, path)
		if got.Groups == nil || len(got.Groups) != 0 || got.Folders != 0 {
			t.Errorf("%s: the groups are %#v of %d folders, want an empty list and not none", path, got.Groups, got.Folders)
		}
		if got.By != "project" && (got.Total == nil || got.Total.Open.Count != 0) {
			t.Errorf("%s: the total is %+v, want the project's, of nothing", path, got.Total)
		}
	}
}

// atFiles is a result's kept findings made from the fixture's verdict, one in each file named and each in a function of
// its own. The generation is in the fingerprints alone: a finding of generation 2 in the file and function of one of
// generation 1 is proposed as that one.
func atFiles(generation int, files ...string) func(doc map[string]any) {
	return func(doc map[string]any) {
		base := doc["kept"].([]any)[0].(map[string]any)
		kept := make([]any, len(files))
		for i, file := range files {
			verdict := maps.Clone(base)
			verdict["file"] = file
			verdict["function"] = fmt.Sprintf("fn%d", i)
			verdict["fingerprint"] = fmt.Sprintf("%016x:1", generation*1000+i+1)
			kept[i] = verdict
		}
		doc["kept"] = kept
	}
}

// at is the key numbers gives a finding atFiles made.
func at(file string) string { return "code-review|kept|" + file }

// foldersOf are the folders of a project, as alpha's viewer reads them.
func (e *env) foldersOf() stats.OpenStats {
	e.T.Helper()
	return get[stats.OpenStats](e, "/v1/stats/open?by=folder&project=alpha")
}

func TestOpenByFolderCountsTheFolderAFileSitsIn(t *testing.T) {
	e := newEnv(t, "alpha")
	e.upload("alpha", variant(t, "minimal.json", 1, atFiles(1, "src/a/x.ts", "src/a/y.ts", "src/a/b/z.ts", "main.ts")), http.StatusCreated)
	n := e.numbers("alpha")
	for _, file := range []string{"src/a/y.ts", "src/a/b/z.ts", "main.ts"} {
		e.decide("alpha", n[at(file)], judge("true", 0))
	}

	got := e.foldersOf()

	if got.By != "folder" || got.Folders != 3 {
		t.Errorf("the answer is by %q of %d folders, want by folder of 3", got.By, got.Folders)
	}
	if want := []string{"src/a", ".", "src/a/b"}; !slices.Equal(keysOf(got.Groups), want) {
		t.Fatalf("the folders are %v, want %v: by undecided, then open, then path", keysOf(got.Groups), want)
	}
	for i, open := range []int{2, 1, 1} {
		if g := got.Groups[i]; g.Open.Count != open || g.Label != g.Key {
			t.Errorf("%s is %+v, want %d open, and its path as its label", g.Key, g, open)
		}
	}
	if want := (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:undecided folder:src/a"}); *got.Groups[0].Undecided.Filter != want {
		t.Errorf("src/a's undecided carries %+v, want %+v", *got.Groups[0].Undecided.Filter, want)
	}
	if got.Total == nil || got.Total.Key != "alpha" || got.Total.Open.Count != 4 || got.Total.Undecided.Count != 1 || got.Total.True.Count != 3 {
		t.Fatalf("the total is %+v, want alpha's own: 4 open of which 1 undecided and 3 true", got.Total)
	}
	if want := (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:all suppression:all"}); *got.Total.Open.Filter != want {
		t.Errorf("the total's open carries %+v, want %+v", *got.Total.Open.Filter, want)
	}
}

func TestOpenByFolderHoldsTheEightWithMostToJudge(t *testing.T) {
	e := newEnv(t, "alpha")
	e.upload("alpha", variant(t, "minimal.json", 1, atFiles(1,
		"b/1.ts", "b/2.ts", "h/1.ts", "h/2.ts", "Z/1.ts", "a/1.ts", "c/1.ts", "d/1.ts", "e/1.ts", "f/1.ts", "g/1.ts", "i/1.ts",
	)), http.StatusCreated)
	e.decide("alpha", e.numbers("alpha")[at("h/2.ts")], judge("true", 0))

	got := e.foldersOf()

	// b has the most to judge, h as few as the rest and more open, and the rest are told apart by their bytes: Z is before a.
	if want := []string{"b", "h", "Z", "a", "c", "d", "e", "f"}; !slices.Equal(keysOf(got.Groups), want) {
		t.Errorf("the folders are %v, want %v", keysOf(got.Groups), want)
	}
	if got.Folders != 10 || got.Total == nil || got.Total.Open.Count != 12 || got.Total.Undecided.Count != 11 {
		t.Errorf("the answer counts %d folders and the total %+v, want 10 folders, and the 12 open findings of them all", got.Folders, got.Total)
	}
}

func TestAFoldersCountsAreWhatItsFilterLists(t *testing.T) {
	e := newEnv(t, "alpha")
	// A percent sign, an underscore and a character nobody sees are a folder's own characters; lib/src/a ends as src/a
	// does, and src/a/b is under it.
	const hidden = "h\u202ei"
	e.upload("alpha", variant(t, "minimal.json", 1, atFiles(1,
		"src/a/x.ts", "src/a/y.ts", "src/a/z.ts", "src/a/b/z.ts", "lib/src/a/w.ts", "main.ts", "a_%/a.ts", "abc/a.ts", hidden+"/a.ts",
	)), http.StatusCreated)
	n := e.numbers("alpha")
	// An edit moved x: the second run's finding is confirmed as the first's, and is an alias that no count holds.
	e.upload("alpha", variant(t, "minimal.json", 2, atFiles(2, "src/a/x.ts")), http.StatusCreated)
	e.answer("alpha", 10, "confirm")
	e.decide("alpha", n[at("src/a/y.ts")], judge("true", 0))
	e.decide("alpha", n[at("lib/src/a/w.ts")], judge("false", 0))
	e.decide("alpha", n[at("main.ts")], judge("not-exploitable", 0))
	e.decide("alpha", n[at("src/a/z.ts")], map[string]any{"axis": "suppression", "value": "suppressed", "recheck": "file"})

	got := e.foldersOf()

	if got.Folders != 7 || len(got.Groups) != 7 {
		t.Fatalf("the folders are %v of %d, want 7", keysOf(got.Groups), got.Folders)
	}
	// Each of the 7 counts of the 7 folders and of the total, against the queue at its filter.
	e.requireAgreement(t, []string{"/v1/stats/open?by=folder&project=alpha"}, 56, 20)
	listed := func(line string) []int {
		queue := get[findings.Queue](e, "/v1/projects/alpha/findings?q="+url.QueryEscape(line))
		numbers := make([]int, len(queue.Rows))
		for i, row := range queue.Rows {
			numbers[i] = row.Number
		}
		slices.Sort(numbers)
		return numbers
	}
	group := map[string]stats.OpenGroup{}
	for _, g := range got.Groups {
		group[g.Key] = g
		if sum := g.Undecided.Count + g.True.Count + g.NotExploitable.Count + g.False.Count + g.Suppressed.Count; sum != g.Open.Count {
			t.Errorf("%s: the four judgements and the suppressed add up to %d of %d open", g.Key, sum, g.Open.Count)
		}
	}
	for key, files := range map[string][]string{
		"src/a": {"src/a/x.ts", "src/a/y.ts", "src/a/z.ts"},
		"a_%":   {"a_%/a.ts"},
		".":     {"main.ts"},
		hidden:  {hidden + "/a.ts"},
	} {
		want := make([]int, len(files))
		for i, file := range files {
			want[i] = n[at(file)]
		}
		slices.Sort(want)
		g := group[key]
		if g.Open.Count != len(files) || g.Open.Filter == nil {
			t.Errorf("%q is %+v, want %d open with a filter", key, g, len(files))
		} else if got := listed(g.Open.Filter.Q); !slices.Equal(got, want) {
			t.Errorf("%q lists the findings %v, want %v: those of the files in it", g.Open.Filter.Q, got, want)
		}
	}
}

func TestAFolderNoWordCanNameHasNoFilter(t *testing.T) {
	e := newEnv(t, "alpha")
	// The longest line a folder's counts write is the suppressed's, and the API takes a line of so many characters.
	const longestLine = "status:open judgement:all suppression:suppressed folder:"
	fits := strings.Repeat("é", findings.MaxLine-len(longestLine))
	over := fits + "é"
	never := strings.Repeat("é", findings.MaxLine)
	e.upload("alpha", variant(t, "minimal.json", 1, atFiles(1,
		"my docs/a.md", "a:b/c.ts", never+"/a.ts", fits+"/a.ts", over+"/a.ts",
	)), http.StatusCreated)

	got := e.foldersOf()

	group := map[string]stats.OpenGroup{}
	for _, g := range got.Groups {
		group[g.Key] = g
	}
	filtersOf := func(g stats.OpenGroup) int {
		held := 0
		for _, counted := range []stats.Counted{g.Open, g.Undecided, g.True, g.NotExploitable, g.False, g.Unreviewed, g.Suppressed} {
			if counted.Filter != nil {
				held++
			}
		}
		return held
	}
	for _, key := range []string{"my docs", "a:b", never} {
		if g := group[key]; g.Open.Count != 1 || g.Undecided.Count != 1 || filtersOf(g) != 0 {
			t.Errorf("the folder of %.20q is %+v with %d filters, want its counts and no filter", key, g, filtersOf(g))
		}
	}
	// A line that the queue takes is a filter, and one it would refuse is none.
	if g := group[fits]; filtersOf(g) != 7 {
		t.Errorf("the folder whose longest line has %d characters has %d filters, want 7", findings.MaxLine, filtersOf(g))
	} else if got := get[findings.Queue](e, "/v1/projects/alpha/findings?q="+url.QueryEscape(g.Suppressed.Filter.Q)); got.Total != 5 {
		t.Errorf("the queue at the longest line holds %d findings, want 5", got.Total)
	}
	if g := group[over]; g.Suppressed.Filter != nil || g.Open.Filter == nil || filtersOf(g) != 6 {
		t.Errorf("the folder one character longer has the suppressed filter %+v and %d filters, want 6 and none for the suppressed", g.Suppressed.Filter, filtersOf(g))
	}
	if status, problem := e.problemOf("/v1/projects/alpha/findings?q=" + url.QueryEscape(longestLine+over)); status != http.StatusUnprocessableEntity {
		t.Errorf("the queue at a line of %d characters answered %d %v, want 422: no filter is written that it refuses", findings.MaxLine+1, status, problem)
	}
}

func TestOpenByFolderNeedsAProject(t *testing.T) {
	e := newEnv(t, "alpha", "beta")
	status, problem := e.problemOf("/v1/stats/open?by=folder")
	if want := "The request is not valid: project: by=folder needs a project."; status != http.StatusUnprocessableEntity || problem["title"] != want {
		t.Errorf("by=folder with no project answered %d %v, want 422 %q", status, problem, want)
	}
	if status, problem := e.problemOf("/v1/stats/open?by=folder&project=nowhere"); status != http.StatusNotFound || problem["code"] != "project.not-found" {
		t.Errorf("an unknown project answered %d %v, want 404 project.not-found", status, problem)
	}

	one, _ := e.SignInOn("one", authz.Viewer, "alpha")
	if rec := e.Do(http.MethodGet, "/v1/stats/open?by=folder&project=alpha", one, ""); rec.Code != http.StatusOK {
		t.Errorf("their own project's folders answered %d %q, want 200", rec.Code, rec.Body)
	}
	rec := e.Do(http.MethodGet, "/v1/stats/open?by=folder&project=beta", one, "")
	if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusNotFound || body["code"] != "project.not-found" {
		t.Errorf("a project they hold nothing on answered %d %v, want 404 project.not-found", rec.Code, body)
	}
}
