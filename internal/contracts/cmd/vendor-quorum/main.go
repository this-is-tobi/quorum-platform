// Command vendor-quorum vendors a quorum release's contracts: it downloads the three files the
// platform reads and the release's SHA256SUMS, checks each file against the sums, and only then
// writes the files under internal/contracts/quorum/<version>/ and the release's entry in the
// manifest. A file that does not match its sum stops it before anything is written.
//
// The sums come from the same release as the files, so they catch a damaged download and not a
// swapped one: the attestation of each file does, and a maintainer runs `gh attestation verify
// <file> --repo this-is-tobi/quorum` on the files before they are committed.
//
// It is a tool a maintainer runs (make vendor-quorum VERSION=0.18.0), never part of the binary
// the platform ships, and the one place the platform's sources reach the network.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/contracts"
)

const (
	// defaultBase is where quorum's releases are attached, the version after `v`.
	defaultBase = "https://github.com/this-is-tobi/quorum/releases/download/"
	// defaultRoot is where the vendored releases are, from the root of the repository.
	defaultRoot = "internal/contracts/quorum"
	// defaultFamily is the family of the release being vendored: a release that changes the shape
	// of a result in a way the family cannot read is vendored with a new one, by a change of the code.
	defaultFamily = "v1"
	// maxFile is the most a downloaded file may hold: the schemas are about 100 KiB.
	maxFile = 8 << 20
	// timeout bounds each download.
	timeout = 60 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command: 0 when the release is vendored, 1 when it could not be and nothing was
// written, 2 for a usage the command refuses.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("vendor-quorum", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	version := flags.String("version", "", "the quorum release to vendor, such as 0.18.0")
	base := flags.String("base", defaultBase, "where the releases are attached")
	root := flags.String("root", defaultRoot, "where the vendored releases are")
	family := flags.String("family", defaultFamily, "the family of adapters that read the release")
	if err := flags.Parse(args); err != nil {
		fmt.Fprintf(stderr, "vendor-quorum: %v\nusage: vendor-quorum --version <version> [--base <url>] [--root <dir>] [--family <family>]\n", err)
		return 2
	}
	switch {
	case flags.NArg() > 0:
		fmt.Fprintf(stderr, "vendor-quorum: takes no argument but flags, got %q\n", flags.Arg(0))
		return 2
	case *version == "" || !contracts.IsVersion(*version) || strings.ContainsAny(*version, "-+"):
		fmt.Fprintf(stderr, "vendor-quorum: --version names a release, such as 0.18.0: a semantic version with no pre-release or build part, and no v\n")
		return 2
	case *family == "":
		fmt.Fprintf(stderr, "vendor-quorum: --family is empty\n")
		return 2
	}
	releases, err := releaseBase(*base, *version)
	if err != nil {
		fmt.Fprintf(stderr, "vendor-quorum: %v\n", err)
		return 2
	}

	vendored, err := fetch(context.Background(), &http.Client{Timeout: timeout}, releases, *version)
	if err != nil {
		fmt.Fprintf(stderr, "%v: nothing was written\n", err)
		return 1
	}
	if err := write(*root, *version, *family, vendored); err != nil {
		fmt.Fprintf(stderr, "vendor-quorum: %v\n", err)
		return 1
	}
	for _, name := range contracts.Files {
		fmt.Fprintf(stdout, "%s %s\n", name, vendored[name].digest)
	}
	fmt.Fprintf(stdout, "vendored quorum %s into %s: run gh attestation verify on each file before committing\n", *version, filepath.Join(*root, *version))
	return 0
}

// releaseBase is the address the release's files are under: the base, then v<version>/. An
// address that is not https is refused unless it is the loopback, where a test serves a release.
func releaseBase(base, version string) (string, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("--base %q is no address of releases", base)
	}
	host, _, splitErr := net.SplitHostPort(u.Host)
	if splitErr != nil {
		host = u.Hostname()
	}
	ip := net.ParseIP(host)
	loopback := host == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && (u.Scheme != "http" || !loopback) {
		return "", fmt.Errorf("--base must be https: a release read over http could be swapped on the way (http is for the loopback alone)")
	}
	return strings.TrimRight(base, "/") + "/v" + version + "/", nil
}

type file struct {
	content []byte
	digest  string
}

// fetch downloads SHA256SUMS and the three files, and checks each file against the sums: one
// that does not match, or that the sums do not list, is an error, and the files already fetched
// are dropped with it.
func fetch(ctx context.Context, client *http.Client, base, version string) (map[string]file, error) {
	raw, err := download(ctx, client, base+"SHA256SUMS")
	if err != nil {
		return nil, err
	}
	sums, err := parseSums(raw)
	if err != nil {
		return nil, fmt.Errorf("SHA256SUMS of quorum %s is unreadable (%w)", version, err)
	}
	vendored := map[string]file{}
	for _, name := range contracts.Files {
		content, err := download(ctx, client, base+name)
		if err != nil {
			return nil, err
		}
		want, listed := sums[name]
		if !listed {
			return nil, fmt.Errorf("%s is not in SHA256SUMS of quorum %s", name, version)
		}
		sum := sha256.Sum256(content)
		got := hex.EncodeToString(sum[:])
		if got != want {
			return nil, fmt.Errorf("%s does not match SHA256SUMS of quorum %s", name, version)
		}
		vendored[name] = file{content: content, digest: got}
	}
	return vendored, nil
}

func download(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not download %s (%w)", address, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("could not download %s (%s)", address, resp.Status)
	}
	content, err := io.ReadAll(io.LimitReader(resp.Body, maxFile+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("could not download %s (%w)", address, err)
	case len(content) > maxFile:
		return nil, fmt.Errorf("could not download %s (it holds more than %d bytes)", address, maxFile)
	}
	return content, nil
}

// parseSums reads the file as sha256sum writes it: a digest of 64 hexadecimal digits, white space,
// an asterisk for a binary file if there is one, and the name.
func parseSums(raw []byte) (map[string]string, error) {
	sums := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		digest, name, ok := strings.Cut(line, " ")
		name = strings.TrimPrefix(strings.TrimSpace(name), "*")
		if !ok || len(digest) != 64 || name == "" {
			return nil, errors.New("a line is no digest and a name")
		}
		if _, err := hex.DecodeString(digest); err != nil {
			return nil, errors.New("a digest is no hexadecimal")
		}
		sums[name] = strings.ToLower(digest)
	}
	return sums, scanner.Err()
}

// write puts the files in place and the release's entry in the manifest, the entry last: the
// files are written beside their place and moved in, so that a failure never leaves one half
// written, and a manifest that lists a release always has its files.
func write(root, version, family string, vendored map[string]file) error {
	manifest, err := readManifest(root)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	entry := contracts.Entry{Version: version, Family: family, Files: map[string]string{}}
	for _, name := range contracts.Files {
		if err := replace(filepath.Join(dir, name), vendored[name].content); err != nil {
			return err
		}
		entry.Files[name] = vendored[name].digest
	}

	manifest.Versions = slices.DeleteFunc(manifest.Versions, func(e contracts.Entry) bool { return e.Version == version })
	manifest.Versions = append(manifest.Versions, entry)
	slices.SortFunc(manifest.Versions, func(a, b contracts.Entry) int { return contracts.Compare(a.Version, b.Version) })
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return replace(filepath.Join(root, "manifest.json"), append(data, '\n'))
}

func readManifest(root string) (contracts.Manifest, error) {
	var manifest contracts.Manifest
	data, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return manifest, nil
	case err != nil:
		return manifest, err
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, fmt.Errorf("the manifest is no manifest: %w", err)
	}
	return manifest, nil
}

// replace writes a file beside its place and moves it in.
func replace(path string, content []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vendor-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
