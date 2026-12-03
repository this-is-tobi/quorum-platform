-- name: QueueRows :many
-- The findings of a project that the filter keeps, one row each, in the order of the queue: by level,
-- the high ones first, then the unreviewed ones, then the discarded; then the most recently seen first.
-- A finding is read as its last occurrence says: the one of the run that numbers its last run. The
-- judgement and the lifecycle are the decisions no other follows, each with its id, the nil one when an axis
-- has none; a not exploitable judgement whose time has come is read as undecided, at the time the caller
-- says it is. The filter is the caller's:
-- the status and the judgement, either of which may be all; a profile, empty for all; part of the file's
-- path; the words of free text, each of which the finding's file, category, rule, function or summary
-- holds; and the list, which is empty for the kept and the unreviewed findings, all, or one of the three.
-- A number picks one finding, whatever else is asked of it. The cursor is the last row of the page
-- before, and the page has at most the limit's rows.
with q as (
    select
        f.id, f.number, f.profile, f.file, f.category, f.last_seen_at, f.fingerprint, f.function, f.first_run, f.last_run, f.occurrences,
        o.id as occurrence_id, o.list, o.line, o.rule, o.summary, o.confidence, o.kept_votes, o.total_votes,
        (case o.list
            when 'kept' then (case o.confidence when 'high' then 0 when 'medium' then 1 else 2 end)
            when 'unreviewed' then 3
            else 4 end)::int as rank,
        lower(concat_ws(' ', f.file, f.category, o.rule, f.function, o.summary))::text as haystack,
        j.id as judgement_id, j.value as judgement, j.reason as judgement_reason, j.locations as judgement_locations,
        j.expires_at as judgement_expires_at, l.id as lifecycle_id,
        coalesce(j.value = 'not-exploitable' and j.expires_at <= sqlc.arg(now)::timestamptz, false)::boolean as judgement_expired,
        coalesce(l.value, 'open')::text as lifecycle
    from findings f
    join runs r on r.project_id = f.project_id and r.number = f.last_run
    join occurrences o on o.run_id = r.id and o.finding_id = f.id
    left join lateral (
        select d.id, d.value, d.reason, d.locations, d.expires_at from decisions d
        where d.finding_id = f.id and d.axis = 'judgement' and not exists (select 1 from decisions s where s.supersedes = d.id)
    ) j on true
    left join lateral (
        select d.id, d.value from decisions d
        where d.finding_id = f.id and d.axis = 'lifecycle' and not exists (select 1 from decisions s where s.supersedes = d.id)
    ) l on true
    where f.project_id = sqlc.arg(project_id)::uuid
), m as (
    select q.*, (case when q.judgement_expired then 'undecided' else coalesce(q.judgement, 'undecided') end)::text as effective
    from q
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
with q as (
    select
        f.number, f.profile, f.file, o.list,
        lower(concat_ws(' ', f.file, f.category, o.rule, f.function, o.summary))::text as haystack,
        j.value as judgement,
        coalesce(j.value = 'not-exploitable' and j.expires_at <= sqlc.arg(now)::timestamptz, false)::boolean as judgement_expired,
        coalesce(l.value, 'open')::text as lifecycle
    from findings f
    join runs r on r.project_id = f.project_id and r.number = f.last_run
    join occurrences o on o.run_id = r.id and o.finding_id = f.id
    left join lateral (
        select d.value, d.expires_at from decisions d
        where d.finding_id = f.id and d.axis = 'judgement' and not exists (select 1 from decisions s where s.supersedes = d.id)
    ) j on true
    left join lateral (
        select d.value from decisions d
        where d.finding_id = f.id and d.axis = 'lifecycle' and not exists (select 1 from decisions s where s.supersedes = d.id)
    ) l on true
    where f.project_id = sqlc.arg(project_id)::uuid
), m as (
    select
        q.list,
        (sqlc.arg(status)::text = 'all' or q.lifecycle = sqlc.arg(status)::text)
        and (sqlc.arg(judgement)::text = 'all'
             or (case when q.judgement_expired then 'undecided' else coalesce(q.judgement, 'undecided') end) = sqlc.arg(judgement)::text)
        and (sqlc.arg(profile)::text = '' or q.profile = sqlc.arg(profile)::text)
        and (sqlc.arg(file)::text = '' or strpos(lower(q.file), lower(sqlc.arg(file)::text)) > 0)
        and not exists (select 1 from unnest(sqlc.arg(texts)::text[]) as t(word) where strpos(q.haystack, lower(t.word)) = 0) as matched,
        (case sqlc.arg(list)::text when '' then q.list <> 'discarded' when 'all' then true else q.list = sqlc.arg(list)::text end) as listed
    from q
)
select
    count(*)::int as total,
    (count(*) filter (where matched and listed))::int as shown,
    (count(*) filter (where matched and not listed and list = 'discarded'))::int as discarded_hidden
from m;

-- name: QueueLastRun :one
-- The latest run of a project that was read: its number, its view and the commit its review's diff ended
-- at, which a diff that is no range of commits does not have.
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
