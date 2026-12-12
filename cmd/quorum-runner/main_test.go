package main

import (
	"bytes"
	"strings"
	"testing"
)

func lookupNothing(string) (string, bool) { return "", false }

// stamped makes the build say what the linker would have told it.
func stamped(t *testing.T, v, c string) {
	t.Helper()
	was, wasCommit := version, commit
	version, commit = v, c
	t.Cleanup(func() { version, commit = was, wasCommit })
}

func TestVersionSaysWhatTheBuildWasStampedWith(t *testing.T) {
	for _, tc := range []struct{ version, commit, want string }{
		{"1.2.3", "abc1234", "quorum-runner 1.2.3 (abc1234)\n"},
		{"1.2.3", "", "quorum-runner 1.2.3\n"},
		{"", "", "quorum-runner dev\n"},
	} {
		stamped(t, tc.version, tc.commit)
		var stdout, stderr bytes.Buffer

		code := run(t.Context(), []string{"version"}, lookupNothing, &stdout, &stderr)

		if code != 0 || stdout.String() != tc.want || stderr.Len() != 0 {
			t.Errorf("exit %d, stdout %q, stderr %q, want 0, %q and nothing", code, stdout.String(), stderr.String(), tc.want)
		}
	}
}

func TestNothingToDoIsTheUsageAndExitTwo(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := run(t.Context(), nil, lookupNothing, &stdout, &stderr)

	if code != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "usage: quorum-runner submit") {
		t.Errorf("exit %d, stdout %q, stderr %q, want 2, nothing and the usage", code, stdout.String(), stderr.String())
	}
}
