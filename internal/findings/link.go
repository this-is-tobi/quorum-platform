package findings

import (
	"encoding/json"
	"regexp"

	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/trust"
)

// SourceLink is what the app builds the address of a finding's file on a forge from: the forge's host, the repository
// the CI job ran in, and the commit the review's diff ended at. The app adds the rest (the file and its line), so
// that the address is built where the file is drawn; and it checks the three again (web/src/lib/forge.ts holds the same
// rules), so that neither side takes the other's word for what a link may be.
type SourceLink struct {
	Host       string `json:"host" doc:"The forge's host, as the CI job's claims name it, which is how an operator's issuer names it: a host name or an address, dots and letters, digits and hyphens, with no port."`
	Repository string `json:"repository" doc:"The repository, owner/name."`
	Commit     string `json:"commit" doc:"The commit the run's review ended at: 40 or 64 lowercase hexadecimal characters."`
}

// The shapes a link is built from. A claim is a CI's own word, so each part is held to what a forge names before an
// address is made of it: a host is dotted labels of letters, digits and hyphens and nothing a URL could read as more (a
// port, a slash, a credential, a scheme), which takes a host name and an address alike, as an operator's issuer names
// it; a repository is what a binding's is (trust.ValidRepository); and a commit is a full hash.
var (
	hostShape   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)
	commitShape = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
)

const (
	maxHostLength = 253
	forgeGitHub   = "github"
)

// RunSource is where a run says its code is: how its result came, the claims of the CI job that sent it, and what its review read.
type RunSource struct {
	Provenance string
	Claims     []byte
	// Kind is the kind of the source, and Head and PathsCommit the commit a range ended at and the one of a list of paths.
	Kind, Head, PathsCommit string
}

// Commit is the commit whose files the review read: the head of a range and the commit of a list of paths. The changes of a
// working tree, staged or not, are in no commit, and a diff names none.
func (s RunSource) Commit() string {
	switch s.Kind {
	case "range":
		return s.Head
	case "paths":
		return s.PathsCommit
	}
	return ""
}

// Link is the link to the files of the run: none unless a CI job submitted it and a commit of it is known, and none when
// the claims or the commit are not what an address may be made of. The addresses a forge's own pages have are GitHub's, the one
// forge the platform reads claims of.
func (s RunSource) Link() (*SourceLink, error) {
	if s.Provenance != "ci" || len(s.Claims) == 0 {
		return nil, nil
	}
	var claims ingest.CIClaims
	if err := json.Unmarshal(s.Claims, &claims); err != nil {
		return nil, err
	}
	link := SourceLink{Host: claims.Host, Repository: claims.Repository, Commit: s.Commit()}
	if claims.Forge != forgeGitHub || !link.valid() {
		return nil, nil
	}
	return &link, nil
}

func (l SourceLink) valid() bool {
	return len(l.Host) <= maxHostLength && hostShape.MatchString(l.Host) &&
		trust.ValidRepository(l.Repository) && commitShape.MatchString(l.Commit)
}
