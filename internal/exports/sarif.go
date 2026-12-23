package exports

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/inert"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

const (
	sarifSchema  = "https://json.schemastore.org/sarif-2.1.0.json"
	sarifVersion = "2.1.0"
	// quorumDocs is where a file says its tool is documented: with the schema's, the one address in it that the platform writes.
	quorumDocs = "https://this-is-tobi.com/quorum/introduction"
	// fingerprintKey is quorum's key of its fingerprint among a result's, which GitHub ignores.
	fingerprintKey = "quorumFingerprint/v1"
)

// The bounds of a file. What is past them is left out, the lowest levels first, and counted.
const (
	// maxResults is the most results GitHub takes of a run.
	maxResults = 25_000
	// maxZipped is the most a file may be once it is gzipped, in bytes. GitHub takes 10 MB, and its action adds a hash of the
	// cited line to each result before it zips the file, 17 bytes each once zipped: the rest is room for 25,000 of them.
	maxZipped = 9_500_000
	// maxRaw is the most a file may be as it is sent, in bytes, which is what the platform holds in memory: a path is as long as
	// a result makes it, and text that repeats zips to nothing.
	maxRaw = 64 << 20
	// step is how many results are read and written at once, and so how many are left out together at a bound.
	step = 250
	// maxClaim and maxNote are how many characters of a claim and of a person's note are kept, before an ellipsis.
	maxClaim = 1000
	maxNote  = 2000
)

// Why a finding that is open is no result, as the file counts it.
const (
	leftSetAside = "set-aside"
	leftNoPath   = "no-path"
	leftBounds   = "over-bounds"
)

// Document is a file as it is sent, with what the audit trail keeps of it.
type Document struct {
	Bytes   []byte
	SHA256  string
	Results int
	LeftOut int
}

// contents is what a file is made of: the project and what is known of it, and which findings it holds.
type contents struct {
	project, exporter string
	at                time.Time
	about             db.ExportedProjectRow
	// last is the number of the last run on the default branch, 0 with none, and commit the one it read, when it names one.
	last   int32
	commit string
	chosen db.ExportedFindingsRow
	// failOn is the level each profile fails a run at.
	failOn map[string]string
	// read is what the database holds of the findings named, in their order.
	read func([]uuid.UUID) ([]db.ExportedResultsRow, error)
}

type text struct {
	Text string `json:"text"`
}

type rule struct {
	ID            string        `json:"id"`
	Short         text          `json:"shortDescription"`
	Full          text          `json:"fullDescription"`
	Help          text          `json:"help"`
	Configuration configuration `json:"defaultConfiguration"`
}

type configuration struct {
	Level string `json:"level"`
}

type driver struct {
	Name            string `json:"name"`
	SemanticVersion string `json:"semanticVersion,omitempty"`
	InformationURI  string `json:"informationUri"`
	Rules           []rule `json:"rules"`
}

type result struct {
	RuleID       string            `json:"ruleId"`
	RuleIndex    int               `json:"ruleIndex"`
	Level        string            `json:"level"`
	Message      text              `json:"message"`
	Locations    []location        `json:"locations"`
	Fingerprints map[string]string `json:"partialFingerprints"`
	Baseline     string            `json:"baselineState"`
	// Suppressions is empty and not absent for a finding nobody set aside: absent says that nobody knows.
	Suppressions []suppression    `json:"suppressions"`
	Properties   resultProperties `json:"properties"`
}

type location struct {
	Physical physicalLocation `json:"physicalLocation"`
}

type physicalLocation struct {
	Artifact artifactLocation `json:"artifactLocation"`
	Region   region           `json:"region"`
}

type artifactLocation struct {
	URI string `json:"uri"`
}

type region struct {
	StartLine   int32 `json:"startLine"`
	StartColumn int   `json:"startColumn"`
	EndLine     int32 `json:"endLine"`
	EndColumn   int   `json:"endColumn"`
}

type suppression struct {
	Kind          string `json:"kind"`
	Status        string `json:"status"`
	Justification string `json:"justification"`
}

type resultProperties struct {
	Finding   int32  `json:"finding"`
	List      string `json:"list"`
	Votes     []vote `json:"votes"`
	Judgement string `json:"judgement"`
}

// vote is a lens's: whether it kept the finding, and the kind of failure of one that gave no answer.
type vote struct {
	Lens    string `json:"lens"`
	Keep    bool   `json:"keep"`
	Failure string `json:"failure,omitempty"`
}

type runProperties struct {
	Project     string         `json:"project"`
	ExportedBy  string         `json:"exportedBy"`
	ExportedAt  string         `json:"exportedAt"`
	Commit      string         `json:"commit,omitempty"`
	LeftOut     map[string]int `json:"leftOut"`
	PublicViews string         `json:"publicViews,omitempty"`
}

// sarif is the findings as one run of SARIF 2.1.0, a result each, in the shape and the words quorum writes for a review: the same
// rules, levels and messages, so that a finding reads alike whichever of the two sent it. As quorum's, the run has no
// automationDetails: GitHub's action takes the category its job names only for a run without, and the category is what keeps the
// files of two projects of one repository from taking each other's place.
func sarif(in contents) (Document, error) {
	profiles := slices.Sorted(slices.Values(in.chosen.Profiles))
	head, err := headOf(in, profiles)
	if err != nil {
		return Document{}, err
	}

	var out bytes.Buffer
	var zipped counter
	zip := gzip.NewWriter(&zipped)
	out.Write(head)
	_, _ = zip.Write(head)
	written := 0
	for start := 0; start < len(in.chosen.Findings); start += step {
		end := min(start+step, len(in.chosen.Findings))
		rows, err := in.read(in.chosen.Findings[start:end])
		if err != nil {
			return Document{}, err
		}
		if len(rows) != end-start {
			return Document{}, fmt.Errorf("%d findings were read of the %d the file holds next", len(rows), end-start)
		}
		before := out.Len()
		for i, row := range rows {
			one, err := in.resultOf(row, in.chosen.Levels[start+i], slices.Index(profiles, row.Profile))
			if err != nil {
				return Document{}, fmt.Errorf("finding #%d: %w", row.Number, err)
			}
			if start+i > 0 {
				out.WriteByte(',')
			}
			out.Write(one)
		}
		_, _ = zip.Write(out.Bytes()[before:])
		_ = zip.Flush()
		if out.Len() > maxRaw || zipped > maxZipped {
			out.Truncate(before)
			break
		}
		written = end
	}

	left := map[string]int{}
	total := 0
	for why, count := range map[string]int{
		leftSetAside: int(in.chosen.SetAside), leftNoPath: int(in.chosen.NoPlace), leftBounds: int(in.chosen.InAll) - written,
	} {
		if count > 0 {
			left[why] = count
			total += count
		}
	}
	tail, err := in.tailOf(left)
	if err != nil {
		return Document{}, err
	}
	out.Write(tail)
	sum := sha256.Sum256(out.Bytes())
	return Document{Bytes: out.Bytes(), SHA256: hex.EncodeToString(sum[:]), Results: written, LeftOut: total}, nil
}

// counter is how many bytes were written to it.
type counter int

func (c *counter) Write(p []byte) (int, error) {
	*c += counter(len(p))
	return len(p), nil
}

// headOf is the file up to its first result, and tailOf the file from the end of its last.
func headOf(in contents, profiles []string) ([]byte, error) {
	rules := make([]rule, len(profiles))
	for i, profile := range profiles {
		rules[i] = ruleOf(profile, in.failOn[profile])
	}
	tool, err := inertJSON(map[string]driver{"driver": {
		Name: "quorum", SemanticVersion: in.about.QuorumVersion, InformationURI: quorumDocs, Rules: rules,
	}})
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, `{"$schema":%q,"version":%q,"runs":[{"tool":%s,"results":[`, sarifSchema, sarifVersion, tool), nil
}

func (in contents) tailOf(left map[string]int) ([]byte, error) {
	about := runProperties{Project: in.project, ExportedBy: in.exporter, ExportedAt: in.at.UTC().Format(time.RFC3339), Commit: in.commit, LeftOut: left}
	if in.about.PublicViews > 0 {
		about.PublicViews = fmt.Sprintf("%d of %d runs are public views, which withhold their discarded findings.", in.about.PublicViews, in.about.Runs)
	}
	properties, err := inertJSON(about)
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, `],"properties":%s}]}`, properties), nil
}

// ruleOf is the rule of a profile, in quorum's words.
func ruleOf(profile, failOn string) rule {
	gate := "error at or above the profile's fail-on level, " + failOn
	if failOn == "none" {
		gate = "the profile is advisory, so no finding is an error"
	}
	return rule{
		ID:    ruleID(profile),
		Short: text{"A finding of quorum's " + profile + " profile"},
		Full: text{"A finding the " + profile + " profile's research reported, which its panel of blind voters kept or left unreviewed: " +
			"a claim about the code that a person checks."},
		Help: text{"Its level says what the finding does to the review: " + gate + "; warning for another kept high or medium finding and " +
			"an unreviewed one; note for low. The review's summary holds its evidence."},
		Configuration: configuration{Level: "warning"},
	}
}

func ruleID(profile string) string { return "quorum/" + profile }

// levels are SARIF's of the levels ExportedFindings orders by.
var levels = [...]string{"error", "warning", "note"}

func (in contents) resultOf(row db.ExportedResultsRow, level int32, rule int) ([]byte, error) {
	votes := []vote{}
	if err := json.Unmarshal(row.Votes, &votes); err != nil {
		return nil, err
	}
	failed := 0
	for i, v := range votes {
		votes[i].Lens = inert.Plain(v.Lens, maxClaim)
		if v.Failure != "" {
			failed++
		}
	}
	baseline := "unchanged"
	if in.last != 0 && row.FirstRun == in.last {
		baseline = "new"
	}
	return inertJSON(result{
		RuleID: ruleID(row.Profile), RuleIndex: rule, Level: levels[level], Message: text{messageOf(row, failed)},
		Locations: []location{{physicalLocation{
			Artifact: artifactLocation{uriOf(row.File)}, Region: regionOf(row.Line, row.Cited),
		}}},
		Fingerprints: map[string]string{fingerprintKey: row.Fingerprint}, Baseline: baseline, Suppressions: suppressionsOf(row),
		Properties: resultProperties{Finding: row.Number, List: row.List, Votes: votes, Judgement: row.Judgement},
	})
}

// messageOf is quorum's message of a finding: its level, how the lenses voted, and the claim, which says what reported it when a
// scanner did. JUDGED TRUE is the platform's own word, for a finding the panel discarded and a person judged true.
func messageOf(row db.ExportedResultsRow, failed int) string {
	word := cmp.Or(strings.ToUpper(row.Confidence), "UNREVIEWED")
	if row.List == "discarded" {
		word = "JUDGED TRUE"
	}
	head := fmt.Sprintf("%s, kept by %d of %s", word, row.KeptVotes, counted(int(row.TotalVotes), "lens", "lenses"))
	if failed > 0 {
		head += ", " + counted(failed, "vote", "votes") + " failed"
	}
	if row.Scanner != "" {
		return head + ", " + inert.Plain("reported by "+row.Scanner+" rule "+row.ScannerRule+": "+row.Summary, maxClaim)
	}
	claim := row.Category
	if row.Rule != "" {
		claim += ", rule " + row.Rule
	}
	return head + ". " + inert.Plain(claim+": "+row.Summary, maxClaim)
}

func counted(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, more)
}

// suppressionsOf is what people set the finding aside by: the judgement when there is one, which says why it is no work, and else
// the suppression. It names nobody.
func suppressionsOf(row db.ExportedResultsRow) []suppression {
	said, note := "", ""
	switch {
	case row.Judgement == triage.False:
		said, note = "Judged false"+because(row.JudgementReason), row.JudgementNote
	case row.Judgement == triage.NotExploitable:
		said, note = "Judged not exploitable"+because(row.JudgementReason), row.JudgementNote
	case row.Suppression == triage.Suppressed:
		said, note = "Suppressed", row.SuppressionNote
	default:
		return []suppression{}
	}
	said += "."
	if note = strings.TrimSpace(note); note != "" {
		said += " " + inert.Plain(note, maxNote)
	}
	return []suppression{{Kind: "external", Status: "accepted", Justification: said}}
}

func because(reason string) string {
	if reason == "" {
		return ""
	}
	return ": " + reason
}

// regionOf is a line and the columns of the code cited there, from 1 to one past its last, in UTF-16 units as SARIF counts them. One
// invalid result makes GitHub refuse the whole file, so a line is at least 1, though quorum writes 0 for a file as a whole, and the
// columns are 1 to 1 when the finding cites no row or one the change removed. The row begins with its mark in the diff.
func regionOf(line int32, cited string) region {
	at := region{StartLine: max(line, 1), StartColumn: 1, EndLine: max(line, 1), EndColumn: 1}
	if mark, width := utf8.DecodeRuneInString(cited); mark != '-' {
		for _, r := range cited[width:] {
			at.EndColumn += utf16.RuneLen(r)
		}
	}
	return at
}

// uriOf is a path of the repository as a relative address, which nothing in a file's name can make another: every byte but a slash
// and the characters that encodeURIComponent leaves is escaped.
func uriOf(file string) string {
	var uri strings.Builder
	uri.Grow(len(file))
	for i := range len(file) {
		switch b := file[i]; {
		case '0' <= b && b <= '9', 'a' <= b && b <= 'z', 'A' <= b && b <= 'Z', strings.IndexByte("/-_.!~*'()", b) >= 0:
			uri.WriteByte(b)
		default:
			fmt.Fprintf(&uri, "%%%02X", b)
		}
	}
	return uri.String()
}

// brokenCommand is what the start of a workflow command becomes, `##[` with its bracket escaped: the same text to whoever reads the
// JSON, and no command to a runner that prints it. The other form begins a line, and the file is one.
const brokenCommand = "##" + `\` + "u005b"

// inertJSON is a value as JSON on one line, for a file that a job may print.
func inertJSON(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.ReplaceAll(bytes.TrimRight(out.Bytes(), "\n"), []byte("##["), []byte(brokenCommand)), nil
}
