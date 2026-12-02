package ingest_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// env is a platform with two projects, and a person for each role that reads or uploads.
type env struct {
	*platformtest.Platform
	admin, triager, viewer *http.Cookie
	// person is the triager, as the platform knows them.
	person authn.Principal
}

func newEnv(t *testing.T, opts platformtest.Options) *env {
	t.Helper()
	p := platformtest.New(t, opts)
	p.AddProject("alpha")
	p.AddProject("beta")
	e := &env{Platform: p}
	e.admin, _ = p.SignIn("ada", authz.Admin)
	e.triager, e.person = p.SignIn("tia", authz.Triager)
	e.viewer, _ = p.SignIn("vic", authz.Viewer)
	return e
}

// upload sends the bytes to a project's runs as a triager does.
func (e *env) upload(project string, body []byte) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do("POST", "/v1/projects/"+project+"/runs", e.triager, string(body))
}

// get reads a route as a viewer does.
func (e *env) get(target string) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do("GET", target, e.viewer, "")
}

func fixtureBytes(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "results", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fixture(t *testing.T, name string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(fixtureBytes(t, name), &doc); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return doc
}

func encode(t *testing.T, doc any) []byte {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// variant is a fixture with the edit applied, as the bytes an upload sends.
func variant(t *testing.T, name string, edit func(doc map[string]any)) []byte {
	t.Helper()
	doc := fixture(t, name)
	edit(doc)
	return encode(t, doc)
}

// distinct is a fixture whose bytes differ from every other's by its duration: a result of
// its own to upload, which is not the same bytes as another.
func distinct(t *testing.T, name string, n int) []byte {
	t.Helper()
	return variant(t, name, func(doc map[string]any) { put(doc, float64(n), "meta", "durationMs") })
}

// at reads the node a path names, a key of an object or an index of a list: nil when it is not
// there.
func at(root any, steps ...any) any {
	for _, step := range steps {
		switch node := root.(type) {
		case map[string]any:
			root = node[step.(string)]
		case []any:
			index := step.(int)
			if index >= len(node) {
				return nil
			}
			root = node[index]
		default:
			return nil
		}
	}
	return root
}

// put sets the node a path names, whose parent is there.
func put(root any, value any, steps ...any) {
	parent := at(root, steps[:len(steps)-1]...)
	switch node := parent.(type) {
	case map[string]any:
		node[steps[len(steps)-1].(string)] = value
	case []any:
		node[steps[len(steps)-1].(int)] = value
	default:
		panic(fmt.Sprintf("no node at %v", steps[:len(steps)-1]))
	}
}

// remove deletes the key a path names.
func remove(root any, steps ...any) {
	delete(at(root, steps[:len(steps)-1]...).(map[string]any), steps[len(steps)-1].(string))
}

// clone is a deep copy of a JSON value.
func clone(t *testing.T, v any) any {
	t.Helper()
	var out any
	if err := json.Unmarshal(encode(t, v), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// requireProblem fails the test unless the answer is the problem of the status, code and title.
func requireProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, code, title string) {
	t.Helper()
	body := platformtest.ProblemOf(t, rec)
	if rec.Code != status || body["code"] != code || body["title"] != title {
		t.Fatalf("answered %d %v, want %d %s %q", rec.Code, body, status, code, title)
	}
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return body
}

func sha(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// holding is the platform's releases with the ones named added, as a platform updated to hold them
// would have them.
func holding(t *testing.T, versions ...string) *contracts.Contracts {
	t.Helper()
	return platformtest.ContractsHolding(t, versions...)
}

// withVersion is a result of the release named.
func withVersion(t *testing.T, name, version string) []byte {
	t.Helper()
	return variant(t, name, func(doc map[string]any) { put(doc, version, "meta", "version") })
}

// run is a run's status, version and view as the owner reads them, for what the API does not show.
func (e *env) run(project string, number int) (status, version string, view *string) {
	e.T.Helper()
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&status, &version, &view},
			"select r.status, r.quorum_version, r.view from runs r join projects p on p.id = r.project_id where p.slug = $1 and r.number = $2", project, number)
	})
	return status, version, view
}

func (e *env) count(sql string, args ...any) int {
	e.T.Helper()
	var n int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&n}, sql, args...) })
	return n
}

var background = context.Background()

func repeat(s string, n int) string { return strings.Repeat(s, n) }
