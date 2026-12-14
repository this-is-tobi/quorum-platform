-- name: TouchFinding :one
-- A finding of the project that a run holds a verdict of, found by its fingerprint: the run's number
-- and the time the platform received it widen the finding's first and last run and first and last
-- seen, and the runs that found it count one more. The function is the run's when it names one, and
-- only while the run is the latest to have seen the finding: a run read later never replaces what a
-- later run knows, and a verdict that names none leaves the known one (PF30). Every right-hand side
-- reads the row as it was. No row comes back when no finding of the project has the fingerprint. With
-- the finding the one it was merged into, if it is an alias, which TouchCanonical counts the run for.
update findings f set
    first_run = least(f.first_run, r.number),
    last_run = greatest(f.last_run, r.number),
    first_seen_at = least(f.first_seen_at, r.received_at),
    last_seen_at = greatest(f.last_seen_at, r.received_at),
    function = case when r.number >= f.last_run then coalesce(sqlc.narg(function)::text, f.function) else f.function end,
    occurrences = f.occurrences + 1
from runs r
where r.id = sqlc.arg(run_id)::uuid and f.project_id = r.project_id and f.fingerprint = sqlc.arg(fingerprint)::text
returning f.id, f.merged_into;

-- name: TouchCanonical :exec
-- The finding an alias was merged into, when a run holds an occurrence of the alias's fingerprint: the run counts
-- for it as it does for the alias, so its last run and last seen are the later of what they were and the run's, and the
-- runs that found it count one more. The occurrence stays the alias's, since the fingerprint is the alias's and no row
-- moves: the canonical finding reads it as its own where its last run holds no other.
update findings f set
    last_run = greatest(f.last_run, r.number),
    last_seen_at = greatest(f.last_seen_at, r.received_at),
    occurrences = f.occurrences + 1
from runs r
where r.id = sqlc.arg(run_id)::uuid and f.id = sqlc.arg(canonical)::uuid;

-- name: TakeFindingNumber :one
-- The number the project's next finding takes. The project's row is held already, by the transaction
-- that reads a run of it, so two findings are never given one number.
update projects set next_finding = next_finding + 1 where id = $1 returning (next_finding - 1)::int as number;

-- name: InsertFinding :one
-- A finding a run is the first to see: the profile, file, category and function as that verdict
-- wrote them, seen first and last in the run, at the time the platform received it.
insert into findings (org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run, first_seen_at, last_seen_at)
select app_org(), r.project_id, sqlc.arg(number)::int, sqlc.arg(fingerprint)::text, sqlc.arg(profile)::text, sqlc.arg(file)::text,
       sqlc.arg(category)::text, sqlc.narg(function)::text, r.number, r.number, r.received_at, r.received_at
from runs r where r.id = sqlc.arg(run_id)::uuid
returning id;

-- name: InsertOccurrence :one
-- A verdict as one run holds it, in the list and at the position the result puts it.
insert into occurrences (org_id, run_id, finding_id, list, position, verdict_id, line, cited_line, category, rule, summary, evidence,
                         evidence_row, quote_matched, found_by, test_coverage, kept_votes, total_votes, confidence, related_code, function)
values (app_org(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
returning id;

-- name: InsertVotes :exec
-- The votes behind an occurrence, from a list of them as JSON, one object each, in the order the result
-- gives them: a field a vote does not have is left out, and is none.
insert into votes (org_id, occurrence_id, position, lens, keep, reasoning, error, failure, related_code, quotes_related_code)
select app_org(), sqlc.arg(occurrence_id)::uuid, v.position, v.lens, v.keep, v.reasoning, v.error, v.failure, v.related_code, v.quotes_related_code
from jsonb_to_recordset(sqlc.arg(votes)::jsonb)
    as v(position int, lens text, keep boolean, reasoning text, error text, failure jsonb, related_code int, quotes_related_code boolean);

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
