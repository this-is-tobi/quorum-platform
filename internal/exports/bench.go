package exports

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/inert"
	"github.com/this-is-tobi/quorum-platform/internal/labels"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// The two files of a project's cases: those to tune a prompt or a guideline with, and those that test what was tuned.
const (
	splitTune    = "tune"
	splitHeldOut = "held-out"
)

// Why a finding that people spoke of is no case, as the summary counts it.
const (
	leftNoLabel      = "no-label"
	leftDisagreement = "disagreement"
	leftNoCommit     = "no-commit"
	leftNoLine       = "no-line"
	leftNoText       = "no-text"
	leftNotBlind     = "not-blind"
)

func noRepository() *problem.Problem {
	return problem.New(http.StatusConflict, "export.no-repository",
		"Bench cases need the project's repository as https://<host>/<owner>/<name>: set it in Settings.")
}

func noCase() *problem.Problem {
	return problem.New(http.StatusConflict, "export.no-case", "No labelled finding makes a case of this file yet.")
}

// labelled are the cases that the labels of a project make, the newest first, by the file each is for, and how many findings that people
// spoke of make none, by why.
type labelled struct {
	project string
	cases   map[string][]benchCase
	leftOut map[string]int
}

// labelledClaim is a claim that makes a case, with what people say of it and, when that is that it is false, where the code is that
// refutes it.
type labelledClaim struct {
	claim     db.LabelledClaimsRow
	label     labels.Label
	refutedBy []caseSpan
}

// casesOf is the cases of what people said of a project's findings, each of the repository of an address.
//
// A case is of the first claim that somebody spoke of and that quorum can read again: its run names a commit, and it has a line, a
// place and words. That claim, its commit and its id stay what they are whatever comes after, so a case never changes its file, and
// only its label, its note and the places that refute it follow what people say.
func casesOf(ctx context.Context, q *db.Queries, project uuid.UUID, slug, repository string, said []labels.Said) (labelled, error) {
	out := labelled{project: slug, cases: map[string][]benchCase{}, leftOut: map[string]int{}}
	rows, err := q.LabelledClaims(ctx, project)
	if err != nil {
		return out, err
	}
	claims := map[uuid.UUID][]db.LabelledClaimsRow{}
	for _, row := range rows {
		claims[row.Finding] = append(claims[row.Finding], row)
	}

	var chosen []labelledClaim
	for _, finding := range said {
		label, ok := labels.Of(finding.Words)
		if !ok && label.People == 0 {
			out.leftOut[leftNoLabel]++
			continue
		} else if !ok {
			out.leftOut[leftDisagreement]++
			continue
		}
		claim, why := firstCase(claims[finding.Finding])
		if why != "" {
			out.leftOut[why]++
			continue
		}
		one := labelledClaim{claim: claim, label: label}
		if !label.True {
			if one.refutedBy, err = refutedBy(claims[finding.Finding], commitOf(claim)); err != nil {
				return out, fmt.Errorf("finding #%d: %w", claim.Number, err)
			}
		}
		chosen = append(chosen, one)
	}
	if err := dropChanged(ctx, q, chosen); err != nil {
		return out, err
	}
	slices.SortFunc(chosen, func(a, b labelledClaim) int {
		return cmp.Or(b.claim.At.Compare(a.claim.At), cmp.Compare(b.claim.Number, a.claim.Number))
	})

	places := db.ClaimsOfPlacesParams{}
	for _, one := range chosen {
		places.Runs, places.Lines = append(places.Runs, one.claim.RunID), append(places.Lines, one.claim.Line)
	}
	beside, err := q.ClaimsOfPlaces(ctx, places)
	if err != nil {
		return out, err
	}
	// The finding of the lowest number keeps the id that several come to. The others were in the run when it was read, labelled or not,
	// so that a label given later moves none.
	first := map[string]int32{}
	for _, row := range beside {
		id := caseID(slug, row.Run, row.File, row.Line, 0)
		if _, taken := first[id]; !taken {
			first[id] = row.Number
		}
	}
	for _, one := range chosen {
		id := caseID(slug, one.claim.Run, one.claim.File, one.claim.Line, 0)
		if first[id] != one.claim.Number {
			id = caseID(slug, one.claim.Run, one.claim.File, one.claim.Line, one.claim.Number)
		}
		split := splitTune
		if heldOut(id) {
			split = splitHeldOut
		}
		if split == splitHeldOut && !one.label.Blind {
			out.leftOut[leftNotBlind]++
			continue
		}
		out.cases[split] = append(out.cases[split], one.caseOf(id, repository))
	}
	return out, nil
}

// firstCase is the first of a finding's claims that makes a case, or why the first of them makes none.
func firstCase(claims []db.LabelledClaimsRow) (db.LabelledClaimsRow, string) {
	why := leftNoCommit
	for i, claim := range claims {
		no := whyNoCase(claim)
		if no == "" {
			return claim, ""
		}
		if i == 0 {
			why = no
		}
	}
	return db.LabelledClaimsRow{}, why
}

// whyNoCase is what quorum lacks to read a claim again, or nothing. A commit a run names is a full one, or its result was refused.
func whyNoCase(claim db.LabelledClaimsRow) string {
	commit := commitOf(claim)
	switch {
	case commit == "", claim.SourceKind == "range" && claim.Base == commit:
		return leftNoCommit
	case claim.Line < 1:
		return leftNoLine
	case !isPlace(claim.File):
		return leftNoPath
	case claim.Summary == "" || claim.Category == "":
		return leftNoText
	}
	return ""
}

func commitOf(claim db.LabelledClaimsRow) string {
	return findings.RunSource{Kind: claim.SourceKind, Head: claim.Head, PathsCommit: claim.SourceCommit}.Commit()
}

// isPlace says whether a path is one of a file in a repository, as quorum reads it: relative, with no empty, `.` or `..` segment, no
// longer than it takes, and with no character that a person cannot see, which no change of a repository would name it by.
func isPlace(file string) bool {
	for segment := range strings.SplitSeq(file, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return inert.Visible(file, maxPath) == file
}

func (l labelledClaim) caseOf(id, repository string) benchCase {
	claim := l.claim
	out := benchCase{
		ID: id, Date: claim.ReceivedAt.UTC().Format(time.DateOnly), Note: noteOf(l.label, claim.Run), Repo: repository, Commit: commitOf(claim),
		Finding: caseFinding{
			Profile: claim.Profile, File: claim.File, Line: claim.Line, Category: inert.Visible(claim.Category, maxCategory),
			Claim: inert.Visible(claim.Summary, maxCaseClaim), Rule: claim.Rule,
		},
		Label: l.label.True, LabelSource: "hand", RefutedBy: l.refutedBy,
	}
	if claim.SourceKind == "range" {
		out.Change.Range = claim.Base
	} else {
		out.Change.Paths = []string{claim.File}
	}
	return out
}

// refutedBy is where the code is that refutes a claim, as the last judgement that holds and names some says. A place is lines of the
// files as the person read them, so one of a judgement made upon another commit is none here: quorum would read other lines there, or
// refuse the suite.
func refutedBy(said []db.LabelledClaimsRow, commit string) ([]caseSpan, error) {
	for _, one := range slices.Backward(said) {
		var places []string
		if err := json.Unmarshal(one.RefutedBy, &places); err != nil {
			return nil, err
		}
		if len(places) == 0 || commitOf(one) != commit {
			continue
		}
		var spans []caseSpan
		for _, place := range places[:min(len(places), maxSpans)] {
			if file, start, end, ok := triage.Location(place); ok && isPlace(file) {
				spans = append(spans, caseSpan{File: file, Start: start, End: min(end, start+maxSpan-1)})
			}
		}
		return spans, nil
	}
	return nil, nil
}

// dropChanged leaves out, of the places that refute a claim about a range, those in a file its change touches: quorum reads the places
// of such a case at the commit the range began from, where the lines of that file are others or none.
func dropChanged(ctx context.Context, q *db.Queries, claims []labelledClaim) error {
	named := db.ChangedFilesParams{}
	for _, one := range claims {
		for _, place := range one.refutedBy {
			if one.claim.SourceKind == "range" {
				named.Runs, named.Files = append(named.Runs, one.claim.RunID), append(named.Files, place.File)
			}
		}
	}
	rows, err := q.ChangedFiles(ctx, named)
	if err != nil {
		return err
	}
	changed := map[db.ChangedFilesRow]bool{}
	for _, row := range rows {
		changed[row] = true
	}
	for i, one := range claims {
		claims[i].refutedBy = slices.DeleteFunc(one.refutedBy, func(place caseSpan) bool {
			return changed[db.ChangedFilesRow{RunID: one.claim.RunID, File: place.File}]
		})
	}
	return nil
}

// suite is one of the two files of the cases, as many of them as quorum reads, and its text.
func (l labelled) suite(split string) (benchSuite, []byte) {
	// The project takes what the longer of the two words leaves of a name's length.
	out := benchSuite{Name: fmt.Sprintf("%.*s-%s", maxID-len("-"+splitHeldOut), l.project, split), Kind: "panel", Cases: l.cases[split]}
	comment := ""
	if split == splitHeldOut {
		comment = heldOutWarning
	}
	content, fit := out.yaml(comment)
	out.Cases = out.Cases[:fit]
	return out, content
}

// file is one of the two files as it is sent, once quorum's schema, which check holds it to, takes it.
func (l labelled) file(split string, check func(suite []byte) error) (Document, error) {
	suite, content := l.suite(split)
	if len(suite.Cases) == 0 {
		return Document{}, noCase()
	}
	raw, err := json.Marshal(suite)
	if err != nil {
		return Document{}, err
	}
	if err := check(raw); err != nil {
		return Document{}, err
	}
	left := len(l.cases[split]) - len(suite.Cases)
	for _, n := range l.leftOut {
		left += n
	}
	return documentOf(content, len(suite.Cases), left), nil
}

var repositoryShape = regexp.MustCompile(`^https://([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*)/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)$`)

// maxRepository is the most characters of a repository's address in a suite.
const maxRepository = 200

// repositoryOf is a project's repository as a case names it, and whether it reads as quorum wants one: its host in lower case, and
// neither of its two segments a dot or two.
func repositoryOf(address string) (string, bool) {
	address = strings.TrimSuffix(address, ".git")
	m := repositoryShape.FindStringSubmatch(address)
	if m == nil || len(address) > maxRepository || slices.ContainsFunc(m[2:], func(s string) bool { return s == "." || s == ".." }) {
		return "", false
	}
	return "https://" + strings.ToLower(m[1]) + "/" + m[2] + "/" + m[3], true
}
