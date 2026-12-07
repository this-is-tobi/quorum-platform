-- name: QueueRows :many
-- The findings of a project that the filter keeps, one row each, in the order of the queue: by level,
-- the high ones first, then the unreviewed ones, then the discarded; then the most recently seen first.
-- A finding is read as finding_state says: its last occurrence, and the judgement and the lifecycle that
-- no decision follows; a not exploitable judgement whose time has come is read as undecided, at the time
-- the caller says it is. The filter is the caller's:
-- the status and the judgement, either of which may be all; a profile, empty for all; part of the file's
-- path; the words of free text, each of which the finding's file, category, rule, function or summary
-- holds; the list, which is empty for the kept and the unreviewed findings, all, or one of the three;
-- the level, empty for any, high, medium or low for a kept finding of that confidence, or unreviewed;
-- the findings a run holds an occurrence of; the findings a run found first; and the finding's age in
-- whole days, from and to, either of which may be none.
-- A number picks one finding, whatever else is asked of it. The cursor is the last row of the page
-- before, and the page has at most the limit's rows.
with m as (
    select
        fs.id, fs.number, fs.profile, fs.file, fs.category, fs.last_seen_at, fs.fingerprint, fs.function, fs.first_run, fs.last_run, fs.occurrences,
        fs.first_seen_at,
        fs.occurrence_id, fs.list, fs.line, fs.rule, fs.summary, fs.confidence, fs.kept_votes, fs.total_votes, fs.rank,
        lower(concat_ws(' ', fs.file, fs.category, fs.rule, fs.function, fs.summary))::text as haystack,
        fs.judgement_id, fs.judgement, fs.judgement_reason, fs.judgement_locations,
        fs.judgement_expires_at, fs.lifecycle_id,
        coalesce(fs.judgement = 'not-exploitable' and fs.judgement_expires_at <= sqlc.arg(now)::timestamptz, false)::boolean as judgement_expired,
        effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as effective,
        fs.lifecycle
    from finding_state fs
    where fs.project_id = sqlc.arg(project_id)::uuid
)
select
    m.id, m.number, m.profile, m.file, m.category, m.last_seen_at, m.fingerprint, m.function, m.first_run, m.last_run, m.occurrences,
    m.list, m.line, m.rule, m.summary, m.confidence,
    m.kept_votes, m.total_votes, m.rank,
    coalesce(m.judgement, '')::text as judgement, m.judgement_reason, m.judgement_locations, m.judgement_expires_at,
    m.judgement_expired, m.lifecycle,
    coalesce(m.judgement_id, '00000000-0000-0000-0000-000000000000'::uuid) as judgement_decision,
    coalesce(m.lifecycle_id, '00000000-0000-0000-0000-000000000000'::uuid) as lifecycle_decision,
    (select coalesce(jsonb_agg(jsonb_build_object('lens', v.lens, 'keep', v.keep, 'error', v.error, 'failure', v.failure)
                              order by v.position), '[]'::jsonb)
     from votes v where v.occurrence_id = m.occurrence_id)::jsonb as votes
from m
where (sqlc.narg(number)::int is null or m.number = sqlc.narg(number)::int)
  and (sqlc.arg(status)::text = 'all' or m.lifecycle = sqlc.arg(status)::text)
  and (sqlc.arg(judgement)::text = 'all' or m.effective = sqlc.arg(judgement)::text)
  and (sqlc.arg(profile)::text = '' or m.profile = sqlc.arg(profile)::text)
  and (sqlc.arg(file)::text = '' or strpos(lower(m.file), lower(sqlc.arg(file)::text)) > 0)
  and not exists (select 1 from unnest(sqlc.arg(texts)::text[]) as t(word) where strpos(m.haystack, lower(t.word)) = 0)
  and (case sqlc.arg(list)::text when '' then m.list <> 'discarded' when 'all' then true else m.list = sqlc.arg(list)::text end)
  and (case sqlc.arg(level)::text when '' then true when 'unreviewed' then m.list = 'unreviewed'
       else m.list = 'kept' and m.confidence = sqlc.arg(level)::text end)
  and (sqlc.narg(run)::int is null or exists (
       select 1 from occurrences o2 join runs r2 on r2.id = o2.run_id
       where o2.finding_id = m.id and r2.number = sqlc.narg(run)::int))
  and (sqlc.narg(new_in)::int is null or m.first_run = sqlc.narg(new_in)::int)
  and (sqlc.narg(age_from)::int is null or age_days(m.first_seen_at, sqlc.arg(now)::timestamptz) >= sqlc.narg(age_from)::int)
  and (sqlc.narg(age_to)::int is null or age_days(m.first_seen_at, sqlc.arg(now)::timestamptz) <= sqlc.narg(age_to)::int)
  and (sqlc.narg(after_rank)::int is null
       or m.rank > sqlc.narg(after_rank)::int
       or (m.rank = sqlc.narg(after_rank)::int
           and (m.last_seen_at < sqlc.narg(after_seen)::timestamptz
                or (m.last_seen_at = sqlc.narg(after_seen)::timestamptz and m.number > sqlc.narg(after_number)::int))))
order by m.rank, m.last_seen_at desc, m.number
limit sqlc.arg(row_limit)::int;

-- name: QueueCounts :one
-- What the queue says under its table, for the same filter as the rows: how many findings the project
-- holds, how many the filter shows, and how many discarded findings the list it asks for hides, which
-- are those the rest of the filter keeps. A project's rows are read here as QueueRows reads them.
with m as (
    select
        fs.list,
        (sqlc.arg(status)::text = 'all' or fs.lifecycle = sqlc.arg(status)::text)
        and (sqlc.arg(judgement)::text = 'all'
             or effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) = sqlc.arg(judgement)::text)
        and (sqlc.arg(profile)::text = '' or fs.profile = sqlc.arg(profile)::text)
        and (sqlc.arg(file)::text = '' or strpos(lower(fs.file), lower(sqlc.arg(file)::text)) > 0)
        and not exists (select 1 from unnest(sqlc.arg(texts)::text[]) as t(word)
                        where strpos(lower(concat_ws(' ', fs.file, fs.category, fs.rule, fs.function, fs.summary)), lower(t.word)) = 0)
        and (case sqlc.arg(level)::text when '' then true when 'unreviewed' then fs.list = 'unreviewed'
             else fs.list = 'kept' and fs.confidence = sqlc.arg(level)::text end)
        and (sqlc.narg(run)::int is null or exists (
             select 1 from occurrences o2 join runs r2 on r2.id = o2.run_id
             where o2.finding_id = fs.id and r2.number = sqlc.narg(run)::int))
        and (sqlc.narg(new_in)::int is null or fs.first_run = sqlc.narg(new_in)::int)
        and (sqlc.narg(age_from)::int is null or age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) >= sqlc.narg(age_from)::int)
        and (sqlc.narg(age_to)::int is null or age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) <= sqlc.narg(age_to)::int) as matched,
        (case sqlc.arg(list)::text when '' then fs.list <> 'discarded' when 'all' then true else fs.list = sqlc.arg(list)::text end) as listed
    from finding_state fs
    where fs.project_id = sqlc.arg(project_id)::uuid
)
select
    count(*)::int as total,
    (count(*) filter (where matched and listed))::int as shown,
    (count(*) filter (where matched and not listed and list = 'discarded'))::int as discarded_hidden
from m;

-- name: QueueLastRun :one
-- The latest run of a project that was read: its number, its view and the commit its review's diff ended
-- at, when its source names one.
select number, view, coalesce(source ->> 'head', '')::text as head
from runs where project_id = $1 and status = 'read' order by number desc limit 1;

-- name: FindingOccurrence :one
-- The occurrence of a finding in the run the caller names, or in the last run that found it when none is
-- named, as it was stored; no row when the named run holds none. With what the page needs of the run: its
-- number and digest, its view, the commit its diff ended at, the profile's failOn and the run's
-- related-code summary.
select
    o.id, o.list, o.verdict_id, o.line, o.cited_line, o.category, o.rule, o.summary, o.evidence, o.evidence_row,
    o.quote_matched, o.found_by, o.test_coverage, o.kept_votes, o.total_votes, o.confidence, o.related_code, o.function,
    r.number as run, r.digest, r.view,
    coalesce(r.source ->> 'head', '')::text as head,
    coalesce(r.meta #>> array['profiles', f.profile, 'failOn'], '')::text as fail_on,
    (r.meta -> 'relatedCode')::jsonb as run_related_code
from findings f
join runs r on r.project_id = f.project_id and r.number = coalesce(sqlc.narg(run)::int, f.last_run)
join occurrences o on o.run_id = r.id and o.finding_id = f.id
where f.id = sqlc.arg(finding)::uuid;

-- name: OccurrenceVotes :many
-- The votes behind an occurrence, in the order the result gives them.
select lens, keep, reasoning, error, failure, related_code, quotes_related_code
from votes where occurrence_id = $1 order by position;
