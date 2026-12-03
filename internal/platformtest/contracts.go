package platformtest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"testing"
	"testing/fstest"

	"github.com/this-is-tobi/quorum-platform/internal/contracts"
)

// ContractsHolding is the releases the platform holds, with each version named added as a platform
// updated to hold it would have it: a manifest the test writes, over the files of the first vendored
// release, which the schemas of a later release it stands in for are. It lets a test change what
// the platform reads without a second vendored release, and never fetches anything.
func ContractsHolding(t testing.TB, versions ...string) *contracts.Contracts {
	t.Helper()
	return contractsOf(t, versions, nil)
}

// ContractsWithSchema is ContractsHolding with version added, its result's schema as edit changes the
// first release's: a later release that writes what the first does not, as a reason of a gap the first
// does not know.
func ContractsWithSchema(t testing.TB, version string, edit func(schema map[string]any)) *contracts.Contracts {
	t.Helper()
	return contractsOf(t, []string{version}, func(v, name string, content []byte) []byte {
		if v != version || name != contracts.ResultSchema {
			return content
		}
		var schema map[string]any
		if err := json.Unmarshal(content, &schema); err != nil {
			t.Fatal(err)
		}
		edit(schema)
		edited, err := json.Marshal(schema)
		if err != nil {
			t.Fatal(err)
		}
		return edited
	})
}

// contractsOf is the first vendored release and the versions named, each file of a version as change
// makes it of the first release's, or as it is when change is nil.
func contractsOf(t testing.TB, versions []string, change func(version, name string, content []byte) []byte) *contracts.Contracts {
	t.Helper()
	_, here, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("platformtest cannot find where it is")
	}
	vendored := filepath.Join(filepath.Dir(here), "..", "contracts", "quorum")
	var first contracts.Manifest
	raw, err := os.ReadFile(filepath.Join(vendored, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &first); err != nil || len(first.Versions) == 0 {
		t.Fatalf("the vendored manifest: %v", err)
	}

	tree := fstest.MapFS{}
	var manifest contracts.Manifest
	for _, version := range append([]string{first.Versions[0].Version}, versions...) {
		entry := contracts.Entry{Version: version, Family: first.Versions[0].Family, Files: map[string]string{}}
		for _, name := range contracts.Files {
			content, err := os.ReadFile(filepath.Join(vendored, first.Versions[0].Version, name))
			if err != nil {
				t.Fatal(err)
			}
			if change != nil {
				content = change(version, name, content)
			}
			sum := sha256.Sum256(content)
			entry.Files[name] = hex.EncodeToString(sum[:])
			tree[path.Join(version, name)] = &fstest.MapFile{Data: content}
		}
		manifest.Versions = append(manifest.Versions, entry)
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	tree["manifest.json"] = &fstest.MapFile{Data: data}
	held, err := contracts.New(tree)
	if err != nil {
		t.Fatalf("contracts.New: %v", err)
	}
	return held
}
