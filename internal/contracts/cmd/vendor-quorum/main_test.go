package main

import (
	"bytes"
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

	"github.com/this-is-tobi/quorum-platform/internal/contracts"
)

// release is a fake quorum release: the files a release attaches, served as GitHub serves
// them, under /v<version>/, with the SHA256SUMS that lists them.
type release struct {
	version string
	files   map[string][]byte
}

func newRelease(version string) release {
	return release{version: version, files: map[string][]byte{
		contracts.ResultSchema:     []byte(`{"title":"result of ` + version + `"}` + "\n"),
		contracts.PublicViewSchema: []byte(`{"title":"view of ` + version + `"}` + "\n"),
		contracts.VectorsFile:      []byte(`{"format":"quorum-inert-text/1"}` + "\n"),
		contracts.PanelSuiteSchema: []byte(`{"title":"suite of ` + version + `"}` + "\n"),
		// Files the platform does not read, which a release lists all the same.
		"progress.schema.json": []byte(`{"title":"progress"}` + "\n"),
		"quorum_linux_amd64":   []byte("a binary"),
	}}
}

func digest(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// serving is a release as the fake server answers for it: its sums leave out the file named
// by omit, and the file named by tamper is served with other bytes than its sum says.
type serving struct {
	release
	omit, tamper string
}

func serve(t *testing.T, servings ...serving) string {
	t.Helper()
	mux := http.NewServeMux()
	for _, s := range servings {
		var sums bytes.Buffer
		for name, content := range s.files {
			if name != s.omit {
				fmt.Fprintf(&sums, "%s  %s\n", digest(content), name)
			}
		}
		prefix := "/v" + s.version + "/"
		mux.HandleFunc(prefix+"SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sums.Bytes()) })
		for name, content := range s.files {
			if name == s.tamper {
				content = append([]byte("tampered "), content...)
			}
			mux.HandleFunc(prefix+name, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(content) })
		}
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL + "/"
}

func vendor(base, root string, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(append([]string{"--base", base, "--root", root}, args...), &out, &errOut)
	return code, out.String(), errOut.String()
}

func manifestOf(t *testing.T, root string) contracts.Manifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest contracts.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func TestVendorQuorumChecksTheSumsAndWritesTheManifest(t *testing.T) {
	first, second := newRelease("9.9.9"), newRelease("9.10.0")
	base := serve(t, serving{release: first}, serving{release: second})
	root := t.TempDir()

	code, stdout, stderr := vendor(base, root, "--version", "9.9.9")

	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q, want 0 and nothing", code, stderr)
	}
	for _, name := range contracts.Vendored {
		got, err := os.ReadFile(filepath.Join(root, "9.9.9", name))
		if err != nil || !bytes.Equal(got, first.files[name]) {
			t.Errorf("9.9.9/%s = %q, %v, want the release's bytes", name, got, err)
		}
		if !strings.Contains(stdout, name+" "+digest(first.files[name])) {
			t.Errorf("stdout %q does not say %s's digest", stdout, name)
		}
	}
	// Only the files the platform reads are written.
	entries, err := os.ReadDir(filepath.Join(root, "9.9.9"))
	if err != nil || len(entries) != len(contracts.Vendored) {
		t.Errorf("9.9.9 holds %d files (%v), want the %d the platform reads", len(entries), err, len(contracts.Vendored))
	}
	manifest := manifestOf(t, root)
	if len(manifest.Versions) != 1 || manifest.Versions[0].Version != "9.9.9" || manifest.Versions[0].Family != "v1" {
		t.Fatalf("manifest %+v, want 9.9.9 in family v1", manifest)
	}
	for _, name := range contracts.Vendored {
		if got := manifest.Versions[0].Files[name]; got != digest(first.files[name]) {
			t.Errorf("manifest holds %s for %s, want %s", got, name, digest(first.files[name]))
		}
	}

	// A second release is added by precedence, 9.10.0 after 9.9.9, which text order would reverse,
	// and a run again for the first changes nothing.
	for _, version := range []string{"9.10.0", "9.9.9"} {
		if code, _, stderr := vendor(base, root, "--version", version); code != 0 {
			t.Fatalf("vendoring %s: exit %d, %s", version, code, stderr)
		}
	}
	manifest = manifestOf(t, root)
	if len(manifest.Versions) != 2 || manifest.Versions[0].Version != "9.9.9" || manifest.Versions[1].Version != "9.10.0" {
		t.Errorf("manifest lists %+v, want 9.9.9 then 9.10.0, each once", manifest.Versions)
	}
}

func TestATamperedFileIsRefusedAndNothingWritten(t *testing.T) {
	base := serve(t, serving{release: newRelease("9.9.9"), tamper: contracts.PublicViewSchema})
	root := t.TempDir()

	code, stdout, stderr := vendor(base, root, "--version", "9.9.9")

	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if want := "public-view.schema.json does not match SHA256SUMS of quorum 9.9.9: nothing was written\n"; stderr != want {
		t.Errorf("stderr %q, want %q", stderr, want)
	}
	if stdout != "" {
		t.Errorf("stdout %q, want nothing", stdout)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Errorf("the root holds %d entries (%v), want none: nothing was written", len(entries), err)
	}
}

func TestAFileThatTheSumsDoNotListIsRefused(t *testing.T) {
	base := serve(t, serving{release: newRelease("9.9.9"), omit: contracts.PublicViewSchema})
	root := t.TempDir()

	code, _, stderr := vendor(base, root, "--version", "9.9.9")

	if code != 1 || !strings.Contains(stderr, "public-view.schema.json is not in SHA256SUMS of quorum 9.9.9: nothing was written") {
		t.Errorf("exit %d, stderr %q, want a refusal that names the file the sums lack", code, stderr)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("the root holds %d entries, want none", len(entries))
	}
}

func TestAReleaseThatCannotBeDownloadedWritesNothing(t *testing.T) {
	base := serve(t)
	root := t.TempDir()

	code, _, stderr := vendor(base, root, "--version", "9.9.9")

	if code != 1 || !strings.HasSuffix(stderr, ": nothing was written\n") || !strings.Contains(stderr, "SHA256SUMS") {
		t.Errorf("exit %d, stderr %q, want a refusal that names SHA256SUMS and says nothing was written", code, stderr)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("the root holds %d entries, want none", len(entries))
	}
}

func TestTheVersionIsRequiredAndIsOneThePlatformMayList(t *testing.T) {
	root := t.TempDir()
	for name, args := range map[string][]string{
		"none":              {},
		"no semantic":       {"--version", "latest"},
		"a pre-release":     {"--version", "0.19.0-rc.1"},
		"a build":           {"--version", "0.18.0+build.1"},
		"a v prefix":        {"--version", "v0.18.0"},
		"a path in it":      {"--version", "../0.18.0"},
		"an unknown flag":   {"--nope"},
		"an argument alone": {"0.18.0"},
	} {
		t.Run(name, func(t *testing.T) {
			code, _, stderr := vendor("http://127.0.0.1:1/", root, args...)
			if code != 2 || stderr == "" {
				t.Errorf("exit %d, stderr %q, want 2 and a word on what to give", code, stderr)
			}
		})
	}
}

func TestAnInsecureBaseThatIsNotTheLoopbackIsRefused(t *testing.T) {
	code, _, stderr := vendor("http://releases.example.com/", t.TempDir(), "--version", "9.9.9")

	if code != 2 || !strings.Contains(stderr, "https") {
		t.Errorf("exit %d, stderr %q, want a refusal that asks for https", code, stderr)
	}
}
