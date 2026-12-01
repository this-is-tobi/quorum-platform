package main

import (
	"bytes"
	"strings"
	"testing"
)

// version and commit are the linker's to set, so the test sets them as the
// linker would and puts them back, rather than reading whatever the test binary
// was built with.
func withBuild(t *testing.T, v, c string) {
	t.Helper()
	oldVersion, oldCommit := version, commit
	version, commit = v, c
	t.Cleanup(func() { version, commit = oldVersion, oldCommit })
}

func TestVersionPrintsTheBuildsVersionAndCommit(t *testing.T) {
	cases := []struct {
		name, version, commit, want string
	}{
		{"with a commit", "0.1.0", "abc1234", "quorum-platform 0.1.0 (abc1234)\n"},
		{"with no commit", "0.1.0", "", "quorum-platform 0.1.0\n"},
		{"an unstamped build", "dev", "", "quorum-platform dev\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withBuild(t, tc.version, tc.commit)
			var stdout, stderr bytes.Buffer

			code := run([]string{"version"}, &stdout, &stderr)

			if code != 0 {
				t.Fatalf("exit code %d, want 0", code)
			}
			if stdout.String() != tc.want {
				t.Errorf("stdout %q, want %q", stdout.String(), tc.want)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr %q, want nothing", stderr.String())
			}
		})
	}
}

func TestAnUnknownCommandPrintsTheUsageAndExits2(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"an unknown command", []string{"frobnicate"}},
		{"no command", nil},
		{"version with an argument", []string{"version", "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := run(tc.args, &stdout, &stderr)

			if code != 2 {
				t.Fatalf("exit code %d, want 2", code)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout %q, want nothing: the usage goes to stderr", stdout.String())
			}
			if !strings.HasPrefix(stderr.String(), "usage: quorum-platform ") {
				t.Errorf("stderr %q, want the usage", stderr.String())
			}
		})
	}
}
