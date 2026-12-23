package repo

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// checklist is the page that answers OWASP ASVS 5.0.0, a requirement at a time.
const checklist = "docs/30-security/50-asvs-checklist.md"

// The page's four answers.
const (
	answerMet          = "met"
	answerByDeployment = "met by the deployment"
	answerNotMet       = "not met"
	answerNoPart       = "does not apply"
)

// deepChapters are the chapters answered at level 3 too, for what an admin does: authentication, sessions, authorization, OAuth and
// OIDC, and logging.
var deepChapters = []string{"6", "7", "8", "10", "16"}

// requirement is one of the standard's: its number and its level. Its text is not in the repository, whose licence is not the
// standard's.
type requirement struct {
	id    string
	level int
}

func (r requirement) chapter() string { return strings.SplitN(r.id, ".", 2)[0] }

// asked is whether the page answers the requirement.
func (r requirement) asked() bool { return r.level < 3 || slices.Contains(deepChapters, r.chapter()) }

// standard reads the numbers and the levels of the standard's requirements, in its order.
func standard(t *testing.T, root string) []requirement {
	t.Helper()
	file, err := os.Open(filepath.Join(root, "internal/repo/testdata/asvs-5.0.0-ids.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var all []requirement
	for _, row := range rows[1:] {
		level, err := strconv.Atoi(row[1])
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, requirement{id: row[0], level: level})
	}
	if len(all) != 345 {
		t.Fatalf("read %d requirements, want the standard's 345", len(all))
	}
	return all
}

// checklistRow is a row of the page: the requirements it answers, as it writes them, and what it says of them.
type checklistRow struct {
	requirements, level, answer, holds, tests string
}

var (
	checklistCell  = regexp.MustCompile(`^\|\s*(V?\d+(?:\.\d+\.\d+)?\b[^|]*)\|`)
	requirementRun = regexp.MustCompile(`^(\d+\.\d+)\.(\d+) to (\d+\.\d+)\.(\d+)$`)
	wholeChapter   = regexp.MustCompile(`^V(\d+)$`)
)

// checklistRows are the rows of the page's tables.
func checklistRows(page string) []checklistRow {
	var rows []checklistRow
	for _, line := range strings.Split(page, "\n") {
		if !checklistCell.MatchString(line) {
			continue
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		for len(cells) < 5 {
			cells = append(cells, "")
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		rows = append(rows, checklistRow{cells[0], cells[1], cells[2], cells[3], strings.Join(cells[4:], "|")})
	}
	return rows
}

// ids are the requirements a row answers: numbers with commas between them, `1.2.3 to 1.2.5` for the ones from one to another, and a
// chapter's own number, `V17`, for every one of it that is asked.
func (r checklistRow) ids(asked []requirement) []string {
	var ids []string
	for _, part := range strings.Split(r.requirements, ",") {
		part = strings.TrimSpace(part)
		if m := wholeChapter.FindStringSubmatch(part); m != nil {
			for _, one := range asked {
				if one.chapter() == m[1] {
					ids = append(ids, one.id)
				}
			}
			continue
		}
		m := requirementRun.FindStringSubmatch(part)
		if m == nil || m[1] != m[3] {
			ids = append(ids, part)
			continue
		}
		first, _ := strconv.Atoi(m[2])
		last, _ := strconv.Atoi(m[4])
		for n := first; n <= last; n++ {
			ids = append(ids, fmt.Sprintf("%s.%d", m[1], n))
		}
	}
	return ids
}

// checklistProblems are what is wrong with the answers: a requirement with none or with two, a number the standard does not hold or the
// page does not ask, a level that is not the standard's, and an answer that is none of the four.
func checklistProblems(page string, all []requirement) []string {
	levels, times := map[string]int{}, map[string]int{}
	var asked []requirement
	for _, one := range all {
		if one.asked() {
			asked = append(asked, one)
			levels[one.id] = one.level
		}
	}
	var problems []string
	for _, row := range checklistRows(page) {
		if !slices.Contains([]string{answerMet, answerByDeployment, answerNotMet, answerNoPart}, row.answer) {
			problems = append(problems, fmt.Sprintf("%s is answered %q, which is none of the four answers", row.requirements, row.answer))
		}
		for _, id := range row.ids(asked) {
			level, known := levels[id]
			if !known {
				problems = append(problems, fmt.Sprintf("%q is no requirement the page answers", id))
				continue
			}
			times[id]++
			if row.level != strconv.Itoa(level) {
				problems = append(problems, fmt.Sprintf("%s is said to be of level %s, and is of level %d", id, row.level, level))
			}
		}
	}
	for _, one := range asked {
		if times[one.id] != 1 {
			problems = append(problems, fmt.Sprintf("%s is answered %d times", one.id, times[one.id]))
		}
	}
	return problems
}

var answerCount = regexp.MustCompile(`(?m)^\| ([a-z ]+) \| (\d+) \|$`)

// miscounted are the answers whose number, in the page's first table, is not how many requirements its rows answer so.
func miscounted(page string, all []requirement) []string {
	var asked []requirement
	for _, one := range all {
		if one.asked() {
			asked = append(asked, one)
		}
	}
	counts := map[string]int{}
	for _, row := range checklistRows(page) {
		counts[row.answer] += len(row.ids(asked))
	}
	said := map[string]string{}
	for _, m := range answerCount.FindAllStringSubmatch(page, -1) {
		said[m[1]] = m[2]
	}
	var problems []string
	for _, answer := range []string{answerMet, answerByDeployment, answerNotMet, answerNoPart} {
		if said[answer] != strconv.Itoa(counts[answer]) {
			problems = append(problems, fmt.Sprintf("the page says %q of %q requirements, and its rows of %d", answer, said[answer], counts[answer]))
		}
	}
	return problems
}

func TestTheChecklistCountsItsAnswers(t *testing.T) {
	few := []requirement{{"1.1.1", 2}, {"1.1.2", 2}, {"17.1.1", 2}, {"17.2.1", 2}}
	page := "| met | 2 |\n| met by the deployment | 0 |\n| not met | 0 |\n| does not apply | 1 |\n\n| 1.1.1, 1.1.2 | 2 | met | It holds. | |\n| V17 | 2 | does not apply | There is none. | |\n"
	if got, want := miscounted(page, few), []string{`the page says "does not apply" of "1" requirements, and its rows of 2`}; !slices.Equal(got, want) {
		t.Errorf("miscounted = %q, want %q", got, want)
	}

	root := repoRoot(t)
	for _, problem := range miscounted(readFile(t, root, checklist), standard(t, root)) {
		t.Error(problem)
	}
}

func TestTheChecklistAnswersEveryRequirementOnce(t *testing.T) {
	few := []requirement{{"1.1.1", 2}, {"1.1.2", 2}, {"1.1.3", 1}, {"1.1.4", 3}, {"6.1.1", 3}, {"17.1.1", 2}, {"17.2.1", 2}}
	rest := []string{"| 1.1.1 to 1.1.2 | 2 | met | It holds. | |", "| 1.1.3 | 1 | not met | It does not. | |", "| 6.1.1 | 3 | met | It holds. | |", "| V17 | 2 | does not apply | There is none. | |"}
	for _, tc := range []struct {
		name string
		rows []string
		want []string
	}{
		{"every one once", rest, nil},
		{"one with no answer", append([]string{"| 1.1.1 | 2 | met | It holds. | |"}, rest[1:]...), []string{"1.1.2 is answered 0 times"}},
		{"one answered twice", append([]string{"| 1.1.1, 1.1.2, 1.1.1 | 2 | met | It holds. | |"}, rest[1:]...), []string{"1.1.1 is answered 2 times"}},
		{"another level", append([]string{"| 1.1.1, 1.1.2 | 1 | met | It holds. | |"}, rest[1:]...), []string{"1.1.1 is said to be of level 1, and is of level 2", "1.1.2 is said to be of level 1, and is of level 2"}},
		{"another answer", append([]string{"| 1.1.1, 1.1.2 | 2 | mostly met | It holds. | |"}, rest[1:]...), []string{`1.1.1, 1.1.2 is answered "mostly met", which is none of the four answers`}},
		{"a number the standard does not hold", append([]string{"| 1.1.9 | 2 | met | It holds. | |"}, rest...), []string{`"1.1.9" is no requirement the page answers`}},
		{"one of level 3 that is not asked", append([]string{"| 1.1.4 | 3 | met | It holds. | |"}, rest...), []string{`"1.1.4" is no requirement the page answers`}},
	} {
		if got := checklistProblems(strings.Join(tc.rows, "\n"), few); !slices.Equal(got, tc.want) {
			t.Errorf("%s: checklistProblems = %q, want %q", tc.name, got, tc.want)
		}
	}

	root := repoRoot(t)
	for _, problem := range checklistProblems(readFile(t, root, checklist), standard(t, root)) {
		t.Error(problem)
	}
}

// uncited are the tests a row cites that the tree does not hold: each name in backticks in its last column.
func uncited(page string, index testIndex) []string {
	var problems []string
	for _, row := range checklistRows(page) {
		for _, name := range citation.FindAllStringSubmatch(row.tests, -1) {
			if !index.has(name[1]) {
				problems = append(problems, fmt.Sprintf("%s cites `%s`, which is no Go test and no spec's title in the tree", row.requirements, name[1]))
			}
		}
	}
	return problems
}

func TestTheChecklistCitesTestsThatExist(t *testing.T) {
	index := testIndex{goTests: map[string]bool{"TestOne": true}, titles: map[string]bool{"does the thing": true}}
	page := "| 1.1.1 | 2 | met | `Header: a` is sent. | `TestOne`, `does the thing` |\n| 1.1.2 | 2 | met | It holds. | `TestTwo` |\n"
	if got, want := uncited(page, index), []string{"1.1.2 cites `TestTwo`, which is no Go test and no spec's title in the tree"}; !slices.Equal(got, want) {
		t.Errorf("uncited = %q, want %q", got, want)
	}

	root := repoRoot(t)
	page = readFile(t, root, checklist)
	for _, problem := range uncited(page, indexTests(t, root)) {
		t.Error(problem)
	}
	if !strings.Contains(page, "`Test") {
		t.Error("the page cites no test")
	}
}

// unsaid are the rows with no sentence of what holds, and so the ones not met that leave the reader with a bare no. A code word or a link
// alone is no sentence.
func unsaid(page string) []string {
	var problems []string
	for _, row := range checklistRows(page) {
		words := strings.Fields(citation.ReplaceAllString(row.holds, ""))
		if len(words) < 3 || !strings.HasSuffix(row.holds, ".") {
			problems = append(problems, fmt.Sprintf("%s is answered %q and does not say what holds", row.requirements, row.answer))
		}
	}
	return problems
}

func TestARequirementNotMetSaysWhatHolds(t *testing.T) {
	page := "| 1.1.1 | 2 | not met | A cap of `16 MiB` holds it. | |\n| 1.1.2 | 2 | not met | | |\n| 1.1.3 | 2 | not met | `a code word alone.` | |\n| 1.1.4 | 2 | not met |\n"
	want := []string{`1.1.2 is answered "not met" and does not say what holds`, `1.1.3 is answered "not met" and does not say what holds`, `1.1.4 is answered "not met" and does not say what holds`}
	if got := unsaid(page); !slices.Equal(got, want) {
		t.Errorf("unsaid = %q, want %q", got, want)
	}

	for _, problem := range unsaid(readFile(t, repoRoot(t), checklist)) {
		t.Error(problem)
	}
}
