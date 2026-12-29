package findings_test

import (
	"reflect"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/findings"
)

func number(n int32) *int32 { return &n }

func TestParseFilterReadsTheWordsOfTheDashboards(t *testing.T) {
	base := findings.Filter{Status: "open", Judgement: "undecided"}
	with := func(edit func(f *findings.Filter)) findings.Filter {
		f := base
		edit(&f)
		return f
	}
	rows := []struct {
		line string
		want findings.Filter
	}{
		{"level:high", with(func(f *findings.Filter) { f.Level = "high" })},
		{"level:medium", with(func(f *findings.Filter) { f.Level = "medium" })},
		{"level:low", with(func(f *findings.Filter) { f.Level = "low" })},
		{"level:unreviewed", with(func(f *findings.Filter) { f.Level = "unreviewed" })},
		{"run:16", with(func(f *findings.Filter) { f.Run = number(16) })},
		{"new:16", with(func(f *findings.Filter) { f.New = number(16) })},
		{"age:8-30", with(func(f *findings.Filter) { f.AgeFrom, f.AgeTo = number(8), number(30) })},
		{"age:91-", with(func(f *findings.Filter) { f.AgeFrom = number(91) })},
		{"age:0-0", with(func(f *findings.Filter) { f.AgeFrom, f.AgeTo = number(0), number(0) })},
		{"age:0-36500", with(func(f *findings.Filter) { f.AgeFrom, f.AgeTo = number(0), number(36500) })},
		{"identity:proposed", with(func(f *findings.Filter) { f.Identity = "proposed" })},
		{"folder:src/a", with(func(f *findings.Filter) { f.Folder = "src/a" })},
		{"folder:.", with(func(f *findings.Filter) { f.Folder = "." })},
		{"folder:src folder:src/a", with(func(f *findings.Filter) { f.Folder = "src/a" })},
		{"level:high level:low run:1 run:2 age:1-2 age:3-", with(func(f *findings.Filter) { f.Level, f.Run, f.AgeFrom = "low", number(2), number(3) })},
	}
	for _, row := range rows {
		t.Run(row.line, func(t *testing.T) {
			got, err := findings.ParseFilter(row.line)
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Errorf("ParseFilter(%q) = %+v, %v, want %+v", row.line, got, err, row.want)
			}
		})
	}
}

func TestParseFilterRefusesTheDashboardsWordsInTheirOwnWords(t *testing.T) {
	const (
		level       = "Filter level takes high, medium, low or unreviewed."
		run         = "Filter run takes a run's number."
		newIn       = "Filter new takes a run's number."
		age         = "Filter age takes <from>-<to> in days, or <from>- for no end."
		identity    = "Filter identity takes proposed."
		suppression = "Filter suppression takes none, suppressed or all."
		folder      = "Filter folder takes a folder's path, or . for the root."
	)
	rows := []struct{ line, code, title string }{
		{"folder:", "filter.invalid", folder},
		{"level:critical", "filter.invalid", level},
		{"level:", "filter.invalid", level},
		{"level:all", "filter.invalid", level},
		{"run:x", "filter.invalid", run},
		{"run:0", "filter.invalid", run},
		{"run:-1", "filter.invalid", run},
		{"run:", "filter.invalid", run},
		{"run:1.5", "filter.invalid", run},
		{"run:99999999999", "filter.invalid", run},
		{"new:x", "filter.invalid", newIn},
		{"new:0", "filter.invalid", newIn},
		{"new:-1", "filter.invalid", newIn},
		{"age:30-8", "filter.invalid", age},
		{"age:-5", "filter.invalid", age},
		{"age:1-36501", "filter.invalid", age},
		{"age:36501-", "filter.invalid", age},
		{"age:x", "filter.invalid", age},
		{"age:", "filter.invalid", age},
		{"age:5", "filter.invalid", age},
		{"age:1-2-3", "filter.invalid", age},
		{"identity:", "filter.invalid", identity},
		{"identity:merged", "filter.invalid", identity},
		{"identity:all", "filter.invalid", identity},
		{"suppression:", "filter.invalid", suppression},
		{"suppression:lifted", "filter.invalid", suppression},
		{"suppression:Suppressed", "filter.invalid", suppression},
		{"owner:me", "filter.unknown", "Unknown filter owner: use status, judgement, profile, list, file, folder, level, run, new, age, identity or suppression."},
		{"project:alpha", "filter.unknown", "Unknown filter project: use status, judgement, profile, list, file, folder, level, run, new, age, identity or suppression."},
	}
	for _, row := range rows {
		t.Run(row.line, func(t *testing.T) {
			_, err := findings.ParseFilter(row.line)
			if err == nil || err.Error() != row.code+": "+row.title {
				t.Errorf("ParseFilter(%q) refused with %v, want %s %q", row.line, err, row.code, row.title)
			}
		})
	}
}

func TestParseOrgFilterReadsTheWordProjectAndTheWordsOfAProjectsQueue(t *testing.T) {
	rows := []struct {
		line string
		want findings.Filter
	}{
		{"", findings.Filter{Status: "open", Judgement: "undecided"}},
		{"project:acme-payments", findings.Filter{Status: "open", Judgement: "undecided", Project: "acme-payments"}},
		{"project:a project:b level:high", findings.Filter{Status: "open", Judgement: "undecided", Project: "b", Level: "high"}},
		{"folder:src/a project:a", findings.Filter{Status: "open", Judgement: "undecided", Project: "a", Folder: "src/a"}},
	}
	for _, row := range rows {
		t.Run(row.line, func(t *testing.T) {
			got, err := findings.ParseOrgFilter(row.line)
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Errorf("ParseOrgFilter(%q) = %+v, %v, want %+v", row.line, got, err, row.want)
			}
		})
	}
	for line, want := range map[string]string{
		"project:":     "filter.invalid: Filter project takes a project's slug.",
		"owner:me":     "filter.unknown: Unknown filter owner: use status, judgement, profile, list, file, folder, level, run, new, age, identity, suppression or project.",
		"level:severe": "filter.invalid: Filter level takes high, medium, low or unreviewed.",
	} {
		if _, err := findings.ParseOrgFilter(line); err == nil || err.Error() != want {
			t.Errorf("ParseOrgFilter(%q) refused with %v, want %q", line, err, want)
		}
	}
}
