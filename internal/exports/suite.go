package exports

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/this-is-tobi/quorum-platform/internal/labels"
)

// The bounds quorum reads a panel suite within, which a file stays in: what is past them is left out, the oldest labels first.
const (
	maxCases = 1_000
	maxSuite = 1 << 20
	// maxID is the most characters of a case's id and of a suite's name, and maxProjectInID how many of them the project takes.
	maxID          = 64
	maxProjectInID = 20
	// maxPath, maxCategory and maxCaseClaim are the most UTF-16 units of a case's file, its category and its claim, maxSpans the
	// most places that refute it and maxSpan the most lines of one.
	maxPath      = 4096
	maxCategory  = 80
	maxCaseClaim = 500
	maxSpans     = 16
	maxSpan      = 500
	// heldOutBelow is what the first byte of the SHA-256 of an id is below when its case is held out: 51 of 256, about one in five.
	heldOutBelow = 51
)

// heldOutWarning is what the file of the held-out cases begins with.
const heldOutWarning = "Never tune a prompt or a guideline with these cases: they test what the others tuned."

// benchSuite is a panel suite of quorum bench, as its suite.yaml holds it.
type benchSuite struct {
	Name  string      `json:"name"`
	Kind  string      `json:"kind"`
	Cases []benchCase `json:"cases"`
}

// benchCase is a finding with a known answer in the history of a repository.
type benchCase struct {
	ID          string      `json:"id"`
	Date        string      `json:"date"`
	Note        string      `json:"note"`
	Repo        string      `json:"repo"`
	Commit      string      `json:"commit"`
	Change      caseChange  `json:"change"`
	Finding     caseFinding `json:"finding"`
	Label       bool        `json:"label"`
	LabelSource string      `json:"labelSource"`
	RefutedBy   []caseSpan  `json:"refutedBy,omitempty"`
}

// caseChange is what the panel reads of the repository: the commits from Range to the case's, or the files Paths at it.
type caseChange struct {
	Range string   `json:"range,omitempty"`
	Paths []string `json:"paths,omitempty"`
}

type caseFinding struct {
	Profile  string `json:"profile"`
	File     string `json:"file"`
	Line     int32  `json:"line"`
	Category string `json:"category"`
	Claim    string `json:"claim"`
	Rule     string `json:"rule,omitempty"`
}

type caseSpan struct {
	File  string `json:"file"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// caseID is the id of the case of a finding on a line of a run: the project, the run, the file's name less its extension and the line,
// in the characters an id may have. A number, of a finding that shares the others with one of a lower number, ends it. The project is
// cut to a length whether the id is long or not and the name to what is left, so that two runs never come to one id.
func caseID(project string, run int32, file string, line, number int32) string {
	name := path.Base(file)
	if stem := strings.TrimSuffix(name, path.Ext(name)); stem != "" {
		name = stem
	}
	head := fmt.Sprintf("%.*s-%d-", maxProjectInID, project, run)
	tail := fmt.Sprintf("-%d", line)
	if number > 0 {
		tail += fmt.Sprintf("-f%d", number)
	}
	name = strings.Map(func(r rune) rune {
		switch {
		case 'A' <= r && r <= 'Z':
			return r - 'A' + 'a'
		case 'a' <= r && r <= 'z', '0' <= r && r <= '9', r == '.', r == '_', r == '-':
			return r
		}
		return '-'
	}, name)
	return head + name[:min(len(name), maxID-len(head)-len(tail))] + tail
}

// heldOut says whether the case of an id is one that tests what the others tune. It is of the id alone, so a case never changes side.
func heldOut(id string) bool { return sha256.Sum256([]byte(id))[0] < heldOutBelow }

// noteOf says to people how a case was labelled. No model reads it.
func noteOf(label labels.Label, run int32) string {
	note := fmt.Sprintf("%t by ", label.True)
	if label.Settled {
		note += "most of "
	}
	note += counted(label.People, "person", "people")
	if label.Blind {
		note += ", blind"
	}
	if label.People > 1 && !label.Settled {
		note += ", agreed"
	}
	return fmt.Sprintf("%s; from run %d", note, run)
}

// yaml is the suite as a file of quorum's, under a line of comment when there is one, and how many of its cases the file holds. Every
// text is in double quotes, as JSON writes it, which YAML reads alike: a commit of digits alone, or a claim of `yes`, stays a text.
func (s benchSuite) yaml(comment string) (file []byte, held int) {
	var out bytes.Buffer
	if comment != "" {
		fmt.Fprintf(&out, "# %s\n", comment)
	}
	fmt.Fprintf(&out, "name: %s\nkind: %s\ncases:", quoted(s.Name), quoted(s.Kind))
	for _, one := range s.Cases[:min(len(s.Cases), maxCases)] {
		block := one.yaml()
		// The last line's end is of the bound too.
		if out.Len()+len(block)+1 > maxSuite {
			break
		}
		out.WriteString(block)
		held++
	}
	out.WriteByte('\n')
	return out.Bytes(), held
}

func (c benchCase) yaml() string {
	var out strings.Builder
	line := func(indent, key string, value any) { fmt.Fprintf(&out, "\n%s%s: %s", indent, key, quoted(value)) }
	line("- ", "id", c.ID)
	line("  ", "date", c.Date)
	line("  ", "note", c.Note)
	line("  ", "repo", c.Repo)
	line("  ", "commit", c.Commit)
	out.WriteString("\n  change:")
	if c.Change.Range != "" {
		line("    ", "range", c.Change.Range)
	} else {
		line("    ", "paths", c.Change.Paths)
	}
	out.WriteString("\n  finding:")
	line("    ", "profile", c.Finding.Profile)
	line("    ", "file", c.Finding.File)
	line("    ", "line", c.Finding.Line)
	line("    ", "category", c.Finding.Category)
	line("    ", "claim", c.Finding.Claim)
	if c.Finding.Rule != "" {
		line("    ", "rule", c.Finding.Rule)
	}
	line("  ", "label", c.Label)
	line("  ", "labelSource", c.LabelSource)
	if len(c.RefutedBy) > 0 {
		out.WriteString("\n  refutedBy:")
		for _, span := range c.RefutedBy {
			line("  - ", "file", span.File)
			line("    ", "start", span.Start)
			line("    ", "end", span.End)
		}
	}
	return out.String()
}

// quoted is a value of a case as JSON, which is a value of YAML on one line.
func quoted(value any) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	// A text, a number, a flag and a list of texts have no way to fail.
	_ = encoder.Encode(value)
	return strings.TrimSuffix(out.String(), "\n")
}
