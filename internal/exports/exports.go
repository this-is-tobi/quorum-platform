// Package exports writes the findings of a project as one file, for a tool that is not the platform: SARIF, for GitHub code
// scanning and whatever else reads it. A file leaves the platform with an entry in the audit trail or not at all, and names nobody.
package exports

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/rules"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// Concurrent is how many files are made and sent at once: the third request is told to wait.
	Concurrent = 2
	// sendWithin is how long a file may take to be made and sent, after which its connection is ended.
	sendWithin = 2 * time.Minute

	formatSARIF = "sarif"
	sarifType   = "application/sarif+json"
)

type sarifInput struct {
	Project    string `path:"project" doc:"The project's slug."`
	Suppressed bool   `query:"suppressed" doc:"Whether to include the findings people set aside, judged false or not exploitable or suppressed, each with why."`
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

// Register adds the routes of the files, which findings.export reads. clock is the time that says which decisions hold, and version
// the platform's own, which a file says it was written by.
func Register(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time, version string) {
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
		Middlewares: huma.Middlewares{api.AtMost(Concurrent, busy), api.SentWithin(sendWithin)},
		Responses: map[string]*huma.Response{
			"200": {
				Description: "The file, as an attachment named after the project.",
				Content:     map[string]*huma.MediaType{sarifType: {Schema: &huma.Schema{Type: "string", Format: "binary"}}},
			},
		},
	}, authz.FindingsExport, func(ctx context.Context, in *sarifInput) (*fileOutput, error) {
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		now := clock()
		var project uuid.UUID
		var file Document
		err = s.WithOrgSnapshot(ctx, func(q *db.Queries) error {
			var err error
			if project, err = q.ProjectIDBySlug(ctx, in.Project); errors.Is(err, store.ErrNoRows) {
				return authz.ProjectNotFound()
			} else if err != nil {
				return err
			}
			held, err := read(ctx, q, project, in.Suppressed, now)
			if err != nil {
				return err
			}
			held.project, held.exporter = in.Project, strings.TrimSpace("quorum-platform "+version)
			file, err = sarif(held)
			return err
		})
		if err != nil {
			return nil, err
		}
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			return audit.Append(ctx, q, now, audit.Entry{
				Actor: person.Actor(), Action: audit.ExportMade, ObjectType: audit.ObjectProject, ObjectID: project.String(), Project: project,
				Detail: map[string]any{
					"format": formatSARIF, "suppressed": in.Suppressed, "results": file.Results, "leftOut": file.LeftOut, "sha256": file.SHA256,
				},
			})
		})
		if err != nil {
			return nil, err
		}
		return &fileOutput{
			ContentType: sarifType, ContentDisposition: fmt.Sprintf(`attachment; filename="%s.sarif"`, in.Project), Body: file.Bytes,
		}, nil
	})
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
