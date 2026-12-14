package ingest

import (
	"context"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// What a run says of a finding in its history.
const (
	// StateFound: the run holds a verdict of the finding, in the list HistoryItem.List.
	StateFound = "found"
	// StateNotSeen: the run reviewed the finding's file whole, in the finding's profile, and holds no verdict of it.
	StateNotSeen = "not-seen"
	// StateNoEvidence: the run holds no verdict of the finding and did not review the file whole: HistoryItem.Why says why.
	StateNoEvidence = "no-evidence"
)

// Why a run that holds no verdict of a finding is no evidence that the code no longer has it.
const (
	// WhyExcluded: the run left the file out of its review.
	WhyExcluded = "excluded"
	// WhyPartial: the run reviewed the file in part, or reviewed it and left a range of it.
	WhyPartial = "partial"
	// WhyAbsent: the file is not in the run's coverage of the profile.
	WhyAbsent = "absent"
	// WhyUnreviewed: the run left the file unreviewed, for the reason HistoryItem.Reason names when it names one.
	WhyUnreviewed = "unreviewed"
	// WhyGap: a gap of the profile names the file, for the reason HistoryItem.Reason names.
	WhyGap = "gap"
	// WhyWithheld: the run is a public view whose profile withheld discarded findings, so a finding not listed in it may be among them (PF14).
	WhyWithheld = "withheld"
	// WhyUnasked: the run's profile asked its finder nothing, so its files read reviewed though no model read them (PF62).
	WhyUnasked = "unasked"
	// WhyProfileGap: a gap of the profile names no file, of the reason HistoryItem.Reason names, which can drop a finding
	// without placing it in a file: a reason a later release adds is one too, and a gap of a scanner report is one for a
	// scanner's finding alone (PF62, PF66).
	WhyProfileGap = "profile-gap"
	// WhyNoReport: the finding is a scanner's, and the run read no report of the scanner HistoryItem.Reason names for the
	// profile, so it could not find it again (PF62).
	WhyNoReport = "no-report"
)

// HistoryItem is a run of a finding's history: what the run says of the finding, and why when it says
// nothing that counts. A run that does not see a finding is a fact about that run, and resolves nothing.
type HistoryItem struct {
	// Run is the run's number in the project.
	Run int `json:"run" doc:"The run's number in the project."`
	// State is found, not-seen or no-evidence.
	State string `json:"state" enum:"found,not-seen,no-evidence" doc:"found: the run holds a verdict of the finding. not-seen: the run reviewed the finding's file whole and holds none. no-evidence: the run holds none and could not have seen it or did not review the file whole, so its silence says nothing."`
	// List is the list the run holds the finding's verdict in, for a run that found it: kept, discarded or unreviewed.
	List string `json:"list,omitempty" enum:"kept,discarded,unreviewed" doc:"The list the run holds the verdict in, for a run that found the finding."`
	// Why is withheld, unasked, profile-gap, no-report, excluded, partial, absent, unreviewed or gap, for a run that
	// is no evidence.
	Why string `json:"why,omitempty" enum:"withheld,unasked,profile-gap,no-report,excluded,partial,absent,unreviewed,gap" doc:"Why a run that holds no verdict is no evidence: what it says of the finding's profile (withheld, unasked, profile-gap, no-report) comes before what it says of the file."`
	// Reason is quorum's reason code for a file left unreviewed or for a gap, as the result writes it, the scanner's
	// name for no-report, and empty otherwise. The words a person reads for a code are the web app's (Decision 34).
	Reason string `json:"reason,omitempty" doc:"quorum's reason code for a file left unreviewed or for a gap, as the result writes it, or the scanner's name for no-report."`
	// File is the finding's file as the run saw it. A fingerprint holds the file, so every run that found the
	// finding saw this one, and a renamed file is another finding.
	File string `json:"file" doc:"The finding's file."`
}

// History is a finding's history: one item for each run of its project that was read and ran its profile,
// from the finding's first run on, in the order of the runs' numbers (Decision 18). It is one query, and each
// row of it is read in one place, HistoryItemOf: a run counts as not seeing a finding only when its coverage of the
// finding's profile reviewed the finding's file whole, with no range left and no gap of the profile naming
// it, and never in a public view that withheld discarded findings, a run whose profile asked its finder
// nothing or had a gap that names no file, or, for a scanner's finding, a run that read no report of its
// scanner. Anything else is no evidence, with why.
func History(ctx context.Context, q *db.Queries, finding uuid.UUID) ([]HistoryItem, error) {
	rows, err := q.FindingHistory(ctx, finding)
	if err != nil {
		return nil, err
	}
	items := make([]HistoryItem, len(rows))
	for i, row := range rows {
		items[i] = HistoryItemOf(row)
	}
	return items, nil
}

// HistoryItemOf classifies a run's row for a finding: found, not seen, no evidence and the rest (Decision 18 of 0.1.0). It
// reads a row of the history, in the order of what is known: a run that holds the finding says so;
// a public view that withheld findings, a profile that asked its finder nothing, a gap of the profile that
// names no file, and a scanner's finding in a run that read no report of its scanner each say nothing that
// counts, whatever the run says of the file (PF14, PF62); then the file's own coverage. Only a file
// reviewed whole, with nothing left and no gap, is not seen, and a status this code does not know is no
// evidence, never a sight of the file.
func HistoryItemOf(row db.FindingHistoryRow) HistoryItem {
	item := HistoryItem{Run: int(row.Run), File: row.File}
	switch {
	case row.FoundIn != "":
		item.State, item.List = StateFound, row.FoundIn
		return item
	case row.Withheld:
		item.State, item.Why = StateNoEvidence, WhyWithheld
		return item
	case row.AsksNothing:
		item.State, item.Why = StateNoEvidence, WhyUnasked
		return item
	case row.ProfileGap != "":
		item.State, item.Why, item.Reason = StateNoEvidence, WhyProfileGap, row.ProfileGap
		return item
	case row.NoReport:
		item.State, item.Why, item.Reason = StateNoEvidence, WhyNoReport, row.Scanner
		return item
	case row.FileStatus == nil:
		item.State, item.Why = StateNoEvidence, WhyAbsent
		return item
	}
	switch status := *row.FileStatus; {
	case status == "excluded":
		item.State, item.Why = StateNoEvidence, WhyExcluded
	case status == "partial" || (status == "reviewed" && row.HasLeft):
		item.State, item.Why = StateNoEvidence, WhyPartial
	case status == "reviewed" && row.HasGap:
		item.State, item.Why, item.Reason = StateNoEvidence, WhyGap, row.GapReason
	case status == "reviewed":
		item.State = StateNotSeen
	default:
		item.State, item.Why = StateNoEvidence, WhyUnreviewed
		if row.FileReason != nil {
			item.Reason = *row.FileReason
		}
	}
	return item
}

// AbsenceOf classifies a run's silence for a finding, from the row RunAbsences gives for the run and the finding and what the run's
// coverage lists of the finding's file in the finding's profile, none when it lists nothing of it. It is HistoryItemOf's rule over
// the columns the history of a finding reads, so that a graph, a rule and a finding's own page read a run's silence in one place.
func AbsenceOf(row db.RunAbsencesRow, coverage *db.RunCoverageRow) HistoryItem {
	history := db.FindingHistoryRow{
		Run: row.Run, File: row.File, Withheld: row.Withheld, AsksNothing: row.AsksNothing,
		ProfileGap: row.ProfileGap, NoReport: row.NoReport, Scanner: row.Scanner,
	}
	if coverage != nil {
		history.FileStatus, history.FileReason = &coverage.Status, coverage.Reason
		history.HasLeft, history.HasGap, history.GapReason = coverage.HasLeft, coverage.HasGap, coverage.GapReason
	}
	return HistoryItemOf(history)
}
