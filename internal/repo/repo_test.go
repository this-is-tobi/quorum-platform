// Package repo holds the tests that read the repository itself: the pins that
// must agree, the workflows' shape, the docs' prose and the files a licence
// asks for. They hold the conventions the rest of the tree is built on, so a
// pull request that breaks one fails in its own checks.
package repo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoRoot is the directory holding go.mod, found from the test's working
// directory, which `go test` sets to the package's.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod found above the test's working directory")
		}
		dir = parent
	}
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The working folders are how this gets built and not how it gets used: the
// notes, and the files an execution keeps beside the code. Neither may be
// committed by an `add .`, and neither may reach an image or a release.
func TestGitignoreHoldsTheWorkingFolders(t *testing.T) {
	lines := map[string]bool{}
	for _, line := range strings.Split(readFile(t, repoRoot(t), ".gitignore"), "\n") {
		lines[strings.TrimSpace(line)] = true
	}
	for _, folder := range []string{".local/", ".superpowers/"} {
		if !lines[folder] {
			t.Errorf(".gitignore has no line %q; the working folders are never committed", folder)
		}
	}
}

func TestTheLicenceIsApache2(t *testing.T) {
	root := repoRoot(t)

	var head []string
	for _, line := range strings.Split(readFile(t, root, "LICENSE"), "\n") {
		if strings.TrimSpace(line) != "" {
			head = append(head, strings.TrimSpace(line))
		}
		if len(head) == 2 {
			break
		}
	}
	if len(head) < 2 || head[0] != "Apache License" || head[1] != "Version 2.0, January 2004" {
		t.Errorf("LICENSE opens with %q, want the Apache License, Version 2.0", head)
	}

	notice := readFile(t, root, "NOTICE")
	if !strings.HasPrefix(notice, "Quorum platform\n") {
		t.Errorf("NOTICE opens with %q, want the project's name", strings.SplitN(notice, "\n", 2)[0])
	}
	if !strings.Contains(notice, "Apache License, Version 2.0") {
		t.Error("NOTICE does not say the product is licensed under the Apache License, Version 2.0")
	}
}
