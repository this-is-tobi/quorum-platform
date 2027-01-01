-- name: TouchFindings :many
-- The findings of the project that a run holds a verdict of, found by their fingerprints: the run's number
-- and the time the platform received it widen each finding's first and last run and first and last
-- seen, and the runs that found it count one more. The function is the run's when it names one, and
-- only while the run is the latest to have seen the finding: a run read later never replaces what a
-- later run knows, and a verdict that names none leaves the known one (PF30). The functions are a JSON
-- object by fingerprint, of the verdicts that name one. Every right-hand side reads the row as it was.
-- No row comes back for a fingerprint that no finding of the project has. With each finding the one it
-- was merged into, if it is an alias, which TouchCanonicals counts the run for. A fingerprint listed
-- twice is counted once.
--
-- The fingerprints are one condition on the finding and never a join, which the planner may loop: with no
-- statistics it then reads the project's findings once for the statement, and with them it reads the ones
-- named by their key. The run is read once, on its own, for the same reason.
with run as materialized (
    select project_id, number, received_at from runs where runs.id = sqlc.arg(run_id)::uuid
)
update findings f set
    first_run = least(f.first_run, run.number),
    last_run = greatest(f.last_run, run.number),
    first_seen_at = least(f.first_seen_at, run.received_at),
    last_seen_at = greatest(f.last_seen_at, run.received_at),
    function = case when run.number >= f.last_run then coalesce(sqlc.arg(functions)::jsonb ->> f.fingerprint, f.function) else f.function end,
    occurrences = f.occurrences + 1
from run
where f.project_id = run.project_id and f.fingerprint = any(sqlc.arg(fingerprints)::text[])
returning f.id, f.fingerprint, f.merged_into;

-- name: TouchCanonicals :exec
-- The findings that aliases were merged into, when a run holds occurrences of the aliases' fingerprints: the
-- run counts for each as it does for an alias, so its last run and last seen are the later of what they were
-- and the run's, and the runs that found it count one more for each of its aliases the run found, which a JSON
-- object by id says. The occurrences stay the aliases', since the fingerprint is the alias's and no row moves:
-- the canonical finding reads it as its own where its last run holds no other.
with run as materialized (
    select number, received_at from runs where runs.id = sqlc.arg(run_id)::uuid
)
update findings f set
    last_run = greatest(f.last_run, run.number),
    last_seen_at = greatest(f.last_seen_at, run.received_at),
    occurrences = f.occurrences + (sqlc.arg(aliases)::jsonb ->> f.id::text)::int
from run
where f.id = any(sqlc.arg(canonicals)::uuid[]);

-- name: TakeFindingNumbers :one
-- The first of the numbers the project's next new findings take, as many as asked. The project's row is held
-- already, by the transaction that reads a run of it, so two findings are never given one number.
update projects set next_finding = next_finding + sqlc.arg(count)::int where id = sqlc.arg(id)
returning (next_finding - sqlc.arg(count)::int)::int as first;

-- name: InsertFindings :exec
-- The findings a run is the first to see, from a list of them as JSON, one object each: the profile, file,
-- category and function as the verdict wrote them, seen first and last in the run, at the time the platform
-- received it. The run is read once, whatever the length of the list.
with run as materialized (
    select project_id, number, received_at from runs where runs.id = sqlc.arg(run_id)::uuid
)
insert into findings (id, org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run, first_seen_at,
                      last_seen_at)
select n.id, app_org(), run.project_id, n.number, n.fingerprint, n.profile, n.file, n.category, n.function, run.number, run.number,
       run.received_at, run.received_at
from run, jsonb_to_recordset(sqlc.arg(findings)::jsonb)
    as n(id uuid, number int, fingerprint text, profile text, file text, category text, function text);

-- name: InsertOccurrences :exec
-- Verdicts as one run holds them, from a list of them as JSON, one object each: in the list and at the position
-- the result puts each. A field a verdict does not have is null or left out, and is none.
insert into occurrences (id, org_id, run_id, finding_id, list, position, verdict_id, line, cited_line, category, rule, summary, evidence,
                         evidence_row, quote_matched, found_by, test_coverage, kept_votes, total_votes, confidence, related_code, function)
select o.id, app_org(), sqlc.arg(run_id)::uuid, o.finding_id, o.list, o.position, o.verdict_id, o.line, o.cited_line, o.category, o.rule,
       o.summary, o.evidence, o.evidence_row, o.quote_matched, o.found_by, o.test_coverage, o.kept_votes, o.total_votes, o.confidence,
       o.related_code, o.function
from jsonb_to_recordset(sqlc.arg(occurrences)::jsonb)
    as o(id uuid, finding_id uuid, list text, position int, verdict_id text, line int, cited_line int, category text, rule text,
         summary text, evidence text, evidence_row int, quote_matched boolean, found_by jsonb, test_coverage text, kept_votes int,
         total_votes int, confidence text, related_code jsonb, function text);

-- name: InsertVotes :exec
-- The votes behind occurrences, from a list of them as JSON, one object each, with the occurrence and the
-- position the result gives each: a field a vote does not have is left out, and is none.
insert into votes (org_id, occurrence_id, position, lens, keep, reasoning, error, failure, related_code, quotes_related_code)
select app_org(), v.occurrence_id, v.position, v.lens, v.keep, v.reasoning, v.error, v.failure, v.related_code, v.quotes_related_code
from jsonb_to_recordset(sqlc.arg(votes)::jsonb)
    as v(occurrence_id uuid, position int, lens text, keep boolean, reasoning text, error text, failure jsonb, related_code int,
         quotes_related_code boolean);

-- name: FindingHistory :many
-- One row for each run that a finding's history lists, in the order of the runs' numbers: the runs of
-- the project that were read, whose profiles hold the finding's, from the finding's first run on. With
-- the list the run found it in, or empty for none; what the run's coverage says of the finding's file in the
-- finding's profile, and whether a gap of that profile names it, with the first such gap's reason; and
-- what the run says of the profile that makes its silence no evidence whatever it says of the file, as
-- its reading kept it (PF14, PF62, PF66): a public view that withheld a discarded finding, a finder
-- asked nothing, the reason of the first gap of the profile that names no file and can drop the
-- finding without placing it, a gap of a scanner report counting for a finding a scanner's report gave
-- alone, and, for such a finding, whether the run read a report of one of its scanners for the
-- profile, with the first of their names. Decision 18's one query, which reads no run's meta: what each
-- row means is read in Go. A file's coverage is found by the digests its key holds and by the profile
-- and the path themselves, so that two of one digest are never read as each other.
--
-- A run found a finding when it holds an occurrence of it or of one of its aliases, the finding's own when it
-- holds both and the lowest numbered alias's when it holds several: the finding's history is the runs of the
-- fingerprints that were merged into it. The scanners that found it are those of its own occurrences, as
-- RunAbsences reads them.
with scanners as (
    select coalesce(array_agg(distinct coalesce(o.found_by ->> 'scanner', '') order by coalesce(o.found_by ->> 'scanner', ''))
                        filter (where o.found_by ->> 'kind' = 'scanner'), '{}')::text[] as names
    from occurrences o
    where o.finding_id = sqlc.arg(finding)::uuid
), family as (
    select sqlc.arg(finding)::uuid as id, 0 as rank, 0 as number
    union all
    select a.id, 1, a.number from findings a where a.merged_into = sqlc.arg(finding)::uuid
)
select
    r.number as run,
    f.file,
    coalesce((select ao.list from occurrences ao join family on family.id = ao.finding_id
              where ao.run_id = r.id order by family.rank, family.number limit 1), '')::text as found_in,
    rf.status as file_status,
    rf.reason as file_reason,
    coalesce(rf.has_left, false)::boolean as has_left,
    coalesce(rf.has_gap, false)::boolean as has_gap,
    coalesce(rf.gap_reason, '')::text as gap_reason,
    coalesce((r.profile_facts -> f.profile ->> 'withheld')::boolean, false)::boolean as withheld,
    coalesce((r.profile_facts -> f.profile ->> 'asksNothing')::boolean, false)::boolean as asks_nothing,
    coalesce(r.profile_facts -> f.profile ->> (case when cardinality(s.names) > 0 then 'scannerGap' else 'gap' end), '')::text as profile_gap,
    (cardinality(s.names) > 0 and not coalesce(r.profile_facts -> f.profile -> 'scanners' ?| s.names, false))::boolean as no_report,
    coalesce(s.names[1], '')::text as scanner
from findings f
cross join scanners s
join runs r on r.project_id = f.project_id and r.status = 'read' and f.profile = any(r.profiles) and r.number >= f.first_run
left join run_files rf on rf.run_id = r.id and text_sha256(rf.profile) = text_sha256(f.profile)
    and text_sha256(rf.path) = text_sha256(f.file) and rf.profile = f.profile and rf.path = f.file
where f.id = sqlc.arg(finding)::uuid
order by r.number;
