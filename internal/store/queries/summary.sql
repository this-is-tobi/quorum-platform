-- name: SummaryFindings :many
-- What a project's summary counts of its findings, one row for each profile that has any: a finding is read as
-- finding_state says, and counts when its last occurrence was kept or unreviewed. An alias, a finding that was merged
-- into another, is counted by none of these: the finding it was merged into is. open is those whose
-- lifecycle is open; of them, how many hold each judgement now, a not exploitable one whose time has come read
-- as undecided at the time the caller says it is, and how many are suppressed now, which no judgement counts: a
-- suppressed finding is work no one has to do; and, of those the project holds, how many were first seen
-- after the week began and how many were resolved after it did. Every row is read in one statement, so the
-- total a caller adds up is the sum of the rows it holds.
with live as (
    select
        fs.profile, fs.first_seen_at, fs.lifecycle, fs.lifecycle_at,
        effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement,
        effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression
    from finding_state fs
    where fs.project_id = sqlc.arg(project_id)::uuid and fs.list in ('kept', 'unreviewed') and fs.merged_into is null
)
select
    profile,
    (count(*) filter (where lifecycle = 'open'))::int as open,
    (count(*) filter (where lifecycle = 'open' and suppression = 'none' and judgement = 'undecided'))::int as undecided,
    (count(*) filter (where lifecycle = 'open' and suppression = 'none' and judgement = 'true'))::int as is_true,
    (count(*) filter (where lifecycle = 'open' and suppression = 'none' and judgement = 'false'))::int as is_false,
    (count(*) filter (where lifecycle = 'open' and suppression = 'none' and judgement = 'not-exploitable'))::int as not_exploitable,
    (count(*) filter (where lifecycle = 'open' and suppression = 'suppressed'))::int as suppressed,
    (count(*) filter (where first_seen_at > sqlc.arg(week_start)::timestamptz))::int as new_this_week,
    (count(*) filter (where lifecycle = 'resolved' and lifecycle_at > sqlc.arg(week_start)::timestamptz))::int as resolved_this_week
from live
group by profile
order by profile;

-- name: SummaryOldestOpen :one
-- The open finding that was first seen longest ago, the lowest number among those seen together: the same
-- findings as the summary counts as open, but those whose suppression holds at the time the caller says it is, which
-- wait for no one, with the level its last occurrence kept it at, none for an unreviewed one.
select fs.profile, fs.first_seen_at, fs.confidence as level
from finding_state fs
where fs.project_id = sqlc.arg(project_id)::uuid and fs.list in ('kept', 'unreviewed') and fs.lifecycle = 'open' and fs.merged_into is null
  and effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) = 'none'
order by fs.first_seen_at, fs.number
limit 1;

-- name: SummaryOldestUndecided :one
-- The open finding no judgement holds, or whose not exploitable one has expired at the time the caller
-- says it is, that was first seen longest ago, the lowest number among those seen together: with the
-- level its last occurrence kept it at, none for an unreviewed one. A finding whose suppression holds is none of them.
select fs.profile, fs.first_seen_at, fs.confidence as level
from finding_state fs
where fs.project_id = sqlc.arg(project_id)::uuid and fs.list in ('kept', 'unreviewed') and fs.lifecycle = 'open' and fs.merged_into is null
  and effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) = 'undecided'
  and effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) = 'none'
order by fs.first_seen_at, fs.number
limit 1;

-- name: SummaryMedianDecision :one
-- The median time from a finding being shown to a person's judgement of it, in milliseconds, over the
-- judgements recorded after the week began and no later than now that a time was measured for, which no decision
-- of a batch has. A judgement set back to undecided undoes a decision and is not one; the lifecycle's resolving
-- is no judgement. With none of them there is no median, and decided says so.
select count(*)::int as decided, coalesce(percentile_cont(0.5) within group (order by d.decision_ms), 0)::float8 as median_ms
from decisions d
join findings f on f.id = d.finding_id
where f.project_id = sqlc.arg(project_id)::uuid and f.merged_into is null
  and d.axis = 'judgement' and d.decider_type = 'person' and d.value <> 'undecided' and d.batch is null and d.decision_ms is not null
  and d.created_at > sqlc.arg(week_start)::timestamptz and d.created_at <= sqlc.arg(now)::timestamptz;

-- name: SummaryLastRun :one
-- The latest run of a project that was read: its number, its view, the commit its review's diff ended at, when
-- its source names one, when the platform received it, how many findings it kept and how many gaps it lists.
select r.number, r.view, coalesce(r.source ->> 'head', '')::text as head, r.received_at,
       (select count(*) from occurrences o where o.run_id = r.id and o.list = 'kept')::int as kept,
       run_gaps(r.meta) as gaps
from runs r where r.project_id = $1 and r.status = 'read' order by r.number desc limit 1;

-- name: SummaryChangeRun :one
-- The newest run that was read, of the project's last runs that were, that a CI job submitted and whose claims name a
-- pull request: its number, the pull request's, and the gaps its result lists. The claims are those the token service
-- kept (ingest.CIClaims), whose pullRequest is a number, as far as an int goes, and is absent for any ref that is no pull
-- request's: it is read as a bigint, since a number past an int32 would fail the project's whole summary. An
-- upload holds no claims, and a run stored unread was not read: neither is it.
select r.number, (r.claims ->> 'pullRequest')::bigint as pull_request, run_gaps(r.meta) as gaps
from (
    select * from runs
    where project_id = sqlc.arg(project_id)::uuid and status = 'read'
    order by number desc
    limit sqlc.arg(last)::int
) r
where r.provenance = 'ci' and jsonb_typeof(r.claims -> 'pullRequest') = 'number'
order by r.number desc
limit 1;

-- name: SummaryKeptPerRun :many
-- The findings the panel kept in each of the project's last runs that were read, over every profile, the newest first.
select (select coalesce(sum((p.value ->> 'kept')::int), 0) from jsonb_each(coalesce(r.counts, '{}'::jsonb)) as p)::int as kept
from runs r where r.project_id = $1 and r.status = 'read'
order by r.number desc
limit $2;
