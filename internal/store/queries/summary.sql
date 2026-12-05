-- name: SummaryFindings :many
-- What a project's summary counts of its findings, one row for each profile that has any: a finding is read as
-- its last occurrence says, and counts when that occurrence was kept or unreviewed. open is those whose
-- lifecycle is open; of them, how many hold each judgement now, a not exploitable one whose time has come read
-- as undecided at the time the caller says it is; and, of those the project holds, how many were first seen
-- after the week began and how many were resolved after it did. Every row is read in one statement, so the
-- total a caller adds up is the sum of the rows it holds.
with live as (
    select
        f.profile, f.first_seen_at,
        coalesce(l.value, 'open')::text as lifecycle, l.created_at as lifecycle_at,
        (case when j.value = 'not-exploitable' and j.expires_at <= sqlc.arg(now)::timestamptz then 'undecided'
              else coalesce(j.value, 'undecided') end)::text as judgement
    from findings f
    join runs r on r.project_id = f.project_id and r.number = f.last_run
    join occurrences o on o.run_id = r.id and o.finding_id = f.id
    left join lateral (
        select d.value, d.expires_at from decisions d
        where d.finding_id = f.id and d.axis = 'judgement' and not exists (select 1 from decisions s where s.supersedes = d.id)
    ) j on true
    left join lateral (
        select d.value, d.created_at from decisions d
        where d.finding_id = f.id and d.axis = 'lifecycle' and not exists (select 1 from decisions s where s.supersedes = d.id)
    ) l on true
    where f.project_id = sqlc.arg(project_id)::uuid and o.list in ('kept', 'unreviewed')
)
select
    profile,
    (count(*) filter (where lifecycle = 'open'))::int as open,
    (count(*) filter (where lifecycle = 'open' and judgement = 'undecided'))::int as undecided,
    (count(*) filter (where lifecycle = 'open' and judgement = 'true'))::int as is_true,
    (count(*) filter (where lifecycle = 'open' and judgement = 'false'))::int as is_false,
    (count(*) filter (where lifecycle = 'open' and judgement = 'not-exploitable'))::int as not_exploitable,
    (count(*) filter (where first_seen_at > sqlc.arg(week_start)::timestamptz))::int as new_this_week,
    (count(*) filter (where lifecycle = 'resolved' and lifecycle_at > sqlc.arg(week_start)::timestamptz))::int as resolved_this_week
from live
group by profile
order by profile;

-- name: SummaryOldestOpen :one
-- The open finding that was first seen longest ago, the lowest number among those seen together: the same
-- findings as the summary counts as open, with the level its last occurrence kept it at, none for an
-- unreviewed one.
select f.profile, f.first_seen_at, o.confidence as level
from findings f
join runs r on r.project_id = f.project_id and r.number = f.last_run
join occurrences o on o.run_id = r.id and o.finding_id = f.id
where f.project_id = $1 and o.list in ('kept', 'unreviewed')
  and coalesce((
      select d.value from decisions d
      where d.finding_id = f.id and d.axis = 'lifecycle' and not exists (select 1 from decisions s where s.supersedes = d.id)
  ), 'open') = 'open'
order by f.first_seen_at, f.number
limit 1;

-- name: SummaryMedianDecision :one
-- The median time from a finding being shown to a person's judgement of it, in milliseconds, over the
-- judgements recorded after the week began and no later than now that a time was measured for. A judgement set
-- back to undecided undoes a decision and is not one; the lifecycle's resolving is no judgement. With none of them
-- there is no median, and decided says so.
select count(*)::int as decided, coalesce(percentile_cont(0.5) within group (order by d.decision_ms), 0)::float8 as median_ms
from decisions d
join findings f on f.id = d.finding_id
where f.project_id = sqlc.arg(project_id)::uuid
  and d.axis = 'judgement' and d.decider_type = 'person' and d.value <> 'undecided' and d.decision_ms is not null
  and d.created_at > sqlc.arg(week_start)::timestamptz and d.created_at <= sqlc.arg(now)::timestamptz;

-- name: SummaryLastRun :one
-- The latest run of a project that was read: its number, its view, the commit its review's diff ended at, when
-- its source names one, and when the platform received it.
select number, view, coalesce(source ->> 'head', '')::text as head, received_at
from runs where project_id = $1 and status = 'read' order by number desc limit 1;

-- name: SummaryKeptPerRun :many
-- The findings the panel kept in each of the project's last runs that were read, over every profile, the newest first.
select (select coalesce(sum((p.value ->> 'kept')::int), 0) from jsonb_each(coalesce(r.counts, '{}'::jsonb)) as p)::int as kept
from runs r where r.project_id = $1 and r.status = 'read'
order by r.number desc
limit $2;
