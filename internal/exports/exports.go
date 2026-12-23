// Package exports writes the findings of a project as a file, for a tool that is not the platform: SARIF, for GitHub code scanning
// and whatever else reads it, and those that people labelled as cases for quorum bench. A file leaves the platform with an entry in the
// audit trail or not at all, and names nobody.
package exports

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/labels"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/rules"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// Concurrent is how many files are made and sent at once, of either format: the third request is told to wait.
	Concurrent = 2
	// sendWithin is how long a file may take to be made and sent, after which its connection is ended.
	sendWithin = 2 * time.Minute

	formatSARIF = "sarif"
	sarifType   = "application/sarif+json"
	formatCases = "bench-cases"
	casesType   = "application/yaml"
)

// Document is a file as it is sent, with what the audit trail keeps of it.
type Document struct {
	Bytes   []byte
	SHA256  string
	Results int
	LeftOut int
}

func documentOf(content []byte, results, leftOut int) Document {
	sum := sha256.Sum256(content)
	return Document{Bytes: content, SHA256: hex.EncodeToString(sum[:]), Results: results, LeftOut: leftOut}
}

type sarifInput struct {
	Project    string `path:"project" doc:"The project's slug."`
	Suppressed bool   `query:"suppressed" doc:"Whether to include the findings people set aside, judged false or not exploitable or suppressed, each with why."`
}

type casesInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Split   string `query:"split" required:"true" enum:"tune,held-out" doc:"Which file: tune holds the cases to tune a prompt or a guideline with, and held-out those that test what was tuned, about one in five."`
}

type fileOutput struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

func busy() *problem.Problem {
	return problem.New(http.StatusServiceUnavailable, "export.busy", "Two exports are being made: try again in a few seconds.").
		WithHeader("Retry-After", "5")
}

// Register adds the routes of the files, which findings.export reads. clock is the time that says which decisions hold, held the
// releases of quorum whose schema a suite of cases is held to, and version the platform's own, which a file says it was written by.
func Register(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time, held *contracts.Contracts, version string) {
	files := maker{store: s, clock: clock}
	atMost := huma.Middlewares{api.AtMost(Concurrent, busy), api.SentWithin(sendWithin)}

	api.Register(a, reg, huma.Operation{
		OperationID: "export-sarif",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/exports/sarif",
		Summary:     "The open findings of a project as SARIF 2.1.0",
		Description: "One run with a result for each open finding whose last run kept it or left it unreviewed, or that a person judged " +
			"true, in quorum's own rules, levels and messages. A finding people set aside is left out unless `suppressed` asks for it, and " +
			"then carries a suppression that says why and names nobody. The file holds at most 25,000 results and stays under the 10 MB " +
			"GitHub takes, gzipped: the lowest levels are left out first, and `properties.leftOut` counts everything that is. The audit " +
			"trail keeps who exported what, with the file's SHA-256. Two files are made at once, and a third request is answered 503 " +
			"export.busy. The file of an archived project is of the project as it was archived.",
		Tags:        []string{"exports"},
		Middlewares: atMost,
		Responses:   attachment(sarifType, "The file, as an attachment named after the project."),
	}, authz.FindingsExport, func(ctx context.Context, in *sarifInput) (*fileOutput, error) {
		return files.make(ctx, in.Project, request{
			format: formatSARIF, kind: sarifType, name: in.Project + ".sarif", asked: map[string]any{"suppressed": in.Suppressed},
			write: func(q *db.Queries, project uuid.UUID, now time.Time) (Document, error) {
				held, err := read(ctx, q, project, in.Suppressed, now)
				if err != nil {
					return Document{}, err
				}
				held.project, held.exporter = in.Project, strings.TrimSpace("quorum-platform "+version)
				return sarif(held)
			},
		})
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "export-bench-cases",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/exports/bench-cases",
		Summary:     "The labelled findings of a project as cases for quorum bench",
		Description: "A panel suite of quorum's, `suite.yaml`, with a case for each finding people labelled true or false: the repository, the " +
			"commit its run read, the claim as the panel read it, and the label. A case is of the first claim somebody spoke of, so its id " +
			"and what it asks never change, and it is held out or not by a hash of its id: a held-out case is always of a blind label, and " +
			"one that is not is in neither file. At most 1,000 cases and 1 MiB, the newest labels first. The project needs a repository (409 " +
			"export.no-repository), and a file with no case is refused (409 export.no-case). It is recorded, and waits, as the other file does.",
		Tags:        []string{"exports"},
		Middlewares: atMost,
		Responses:   attachment(casesType, "The file, as an attachment named after the project and the split."),
	}, authz.FindingsExport, func(ctx context.Context, in *casesInput) (*fileOutput, error) {
		return files.make(ctx, in.Project, request{
			format: formatCases, kind: casesType, name: in.Project + "-" + in.Split + ".yaml", asked: map[string]any{"split": in.Split},
			write: func(q *db.Queries, project uuid.UUID, _ time.Time) (Document, error) {
				about, err := q.ExportedProject(ctx, project)
				if err != nil {
					return Document{}, err
				}
				repository, ok := repositoryOf(about.Repository)
				if !ok {
					return Document{}, noRepository()
				}
				said, err := labels.SaidIn(ctx, q, project)
				if err != nil {
					return Document{}, err
				}
				cases, err := casesOf(ctx, q, project, in.Project, repository, said)
				if err != nil {
					return Document{}, err
				}
				return cases.file(in.Split, held.CheckSuite)
			},
		})
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "get-exports",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/exports",
		Summary:     "What the files of a project would hold",
		Description: "How many findings and cases each file would hold now and leave out, so that a person knows before they take one. It makes " +
			"no file, records nothing and names no finding.",
		Tags: []string{"exports"},
	}, authz.FindingsExport, func(ctx context.Context, in *summaryInput) (*summaryOutput, error) {
		now := clock()
		var out summaryOutput
		err := s.WithOrgSnapshot(ctx, func(q *db.Queries) error {
			project, err := projectOf(ctx, q, in.Project)
			if err != nil {
				return err
			}
			out.Body, err = summaryOf(ctx, q, project, in.Project, now)
			return err
		})
		if err != nil {
			return nil, err
		}
		return &out, nil
	})
}

func attachment(kind, description string) map[string]*huma.Response {
	return map[string]*huma.Response{"200": {
		Description: description,
		Content:     map[string]*huma.MediaType{kind: {Schema: &huma.Schema{Type: "string", Format: "binary"}}},
	}}
}

func projectOf(ctx context.Context, q *db.Queries, slug string) (uuid.UUID, error) {
	id, err := q.ProjectIDBySlug(ctx, slug)
	if errors.Is(err, store.ErrNoRows) {
		return uuid.Nil, authz.ProjectNotFound()
	}
	return id, err
}

// maker makes the files, whichever their format.
type maker struct {
	store *store.Store
	clock func() time.Time
}

// request is a file somebody asks for: its format and what it was asked with, as the audit trail keeps them, how it is sent, and what
// writes it from one snapshot of the project.
type request struct {
	format, kind, name string
	asked              map[string]any
	write              func(q *db.Queries, project uuid.UUID, now time.Time) (Document, error)
}

// make writes a file, then its entry in the audit trail, and only then answers with it: a file whose entry fails is never sent.
func (m maker) make(ctx context.Context, slug string, of request) (*fileOutput, error) {
	person, err := authn.Require(ctx)
	if err != nil {
		return nil, err
	}
	now := m.clock()
	var project uuid.UUID
	var file Document
	err = m.store.WithOrgSnapshot(ctx, func(q *db.Queries) error {
		var err error
		if project, err = projectOf(ctx, q, slug); err != nil {
			return err
		}
		file, err = of.write(q, project, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	detail := map[string]any{"format": of.format, "results": file.Results, "leftOut": file.LeftOut, "sha256": file.SHA256}
	maps.Copy(detail, of.asked)
	err = m.store.WithOrg(ctx, func(q *db.Queries) error {
		return audit.Append(ctx, q, now, audit.Entry{
			Actor: person.Actor(), Action: audit.ExportMade, ObjectType: audit.ObjectProject, ObjectID: project.String(), Project: project,
			Detail: detail,
		})
	})
	if err != nil {
		return nil, err
	}
	return &fileOutput{ContentType: of.kind, ContentDisposition: fmt.Sprintf(`attachment; filename="%s"`, of.name), Body: file.Bytes}, nil
}

// read is what a file of the project holds at a time. The findings themselves are read as the file is written, from the same
// snapshot, which q belongs to.
func read(ctx context.Context, q *db.Queries, project uuid.UUID, suppressed bool, now time.Time) (contents, error) {
	held := contents{at: now, failOn: map[string]string{}, read: func(ids []uuid.UUID) ([]db.ExportedResultsRow, error) {
		return q.ExportedResults(ctx, db.ExportedResultsParams{Findings: ids, At: now})
	}}
	var err error
	if held.about, err = q.ExportedProject(ctx, project); err != nil {
		return contents{}, err
	}
	last, err := rules.LastCounting(ctx, q, project, held.about.DefaultBranch)
	if err != nil {
		return contents{}, err
	}
	if last != nil {
		held.last = last.Number
		held.commit = findings.RunSource{Kind: last.SourceKind, Head: last.Head, PathsCommit: last.SourceCommit}.Commit()
	}
	held.chosen, err = q.ExportedFindings(ctx, db.ExportedFindingsParams{Project: project, Suppressed: suppressed, Room: maxResults, At: now})
	if err != nil {
		return contents{}, err
	}
	gates, err := q.ExportedGates(ctx, db.ExportedGatesParams{Project: project, Profiles: held.chosen.Profiles})
	if err != nil {
		return contents{}, err
	}
	for _, gate := range gates {
		held.failOn[gate.Profile] = gate.FailOn
	}
	return held, nil
}
