-- +goose Up

-- What a finding is now, defined once. A finding is read as its last occurrence says: the one of the
-- run that numbers its last run. Its judgement and its lifecycle are the decisions no other follows,
-- each with its id, null when an axis has none. Every count of the dashboards and the queue read this
-- view, so that a count and the list that shows it cannot disagree about what "open" or "undecided"
-- means: the definition is here and nowhere else.
--
-- security_invoker makes the view read its tables with the rights of whoever queries it, not of the
-- role that owns it, so the tables' forced row-level security applies to every row it returns. Without
-- it the view would read as its owner and the policies would not bind it. A test walks every view of
-- the schema and fails on one that lacks the option.
--
-- A not exploitable judgement whose time has come reads as undecided, and the view does not say so:
-- it cannot know the caller's now, which a test's clock moves. Each query asks effective_judgement.
create view finding_state with (security_invoker = true) as
select
    f.id, f.org_id, f.project_id, f.number, f.fingerprint, f.profile, f.file, f.category, f.function,
    f.first_run, f.last_run, f.first_seen_at, f.last_seen_at, f.occurrences,
    o.id as occurrence_id, o.list, o.line, o.rule, o.summary, o.confidence, o.kept_votes, o.total_votes,
    (case o.list when 'kept' then (case o.confidence when 'high' then 0 when 'medium' then 1 else 2 end)
                 when 'unreviewed' then 3 else 4 end)::int as rank,
    j.id as judgement_id, j.value as judgement, j.reason as judgement_reason, j.locations as judgement_locations,
    j.expires_at as judgement_expires_at, j.decider_type as judgement_decider, j.created_at as judgement_at,
    l.id as lifecycle_id, coalesce(l.value, 'open')::text as lifecycle, l.created_at as lifecycle_at
from findings f
join runs r on r.project_id = f.project_id and r.number = f.last_run
join occurrences o on o.run_id = r.id and o.finding_id = f.id
left join lateral (
    select d.id, d.value, d.reason, d.locations, d.expires_at, d.decider_type, d.created_at from decisions d
    where d.finding_id = f.id and d.axis = 'judgement' and not exists (select 1 from decisions s where s.supersedes = d.id)
) j on true
left join lateral (
    select d.id, d.value, d.created_at from decisions d
    where d.finding_id = f.id and d.axis = 'lifecycle' and not exists (select 1 from decisions s where s.supersedes = d.id)
) l on true;

grant select on finding_state to quorum_platform_app;

-- What a finding's judgement says at a time: a finding no judgement was made of is undecided, and so is
-- one judged not exploitable whose time has passed. It reads no table, so it holds no row of anyone's.
-- +goose StatementBegin
create function effective_judgement(value text, expires_at timestamptz, at timestamptz) returns text
language sql immutable parallel safe
as $$ select case when value = 'not-exploitable' and expires_at <= at then 'undecided' else coalesce(value, 'undecided') end $$;
-- +goose StatementEnd

-- How old a finding is at a time: the whole days since it was first seen, never below none, which a
-- result received a moment after the caller's clock reads as. A count and the queue's age filter read
-- it alike, so a finding sits in one bin and in the list that opens it.
-- +goose StatementBegin
create function age_days(first_seen timestamptz, at timestamptz) returns int
language sql immutable parallel safe
as $$ select greatest(0, floor(extract(epoch from (at - first_seen)) / 86400))::int $$;
-- +goose StatementEnd

-- How many gaps a run's result lists: the length of meta.incomplete, none for a run that was not read
-- and for a meta that holds no list.
-- +goose StatementBegin
create function run_gaps(meta jsonb) returns int
language sql immutable parallel safe
as $$ select case when jsonb_typeof(meta -> 'incomplete') = 'array' then jsonb_array_length(meta -> 'incomplete') else 0 end $$;
-- +goose StatementEnd

-- The indexes the dashboards' queries were measured to need, on a seeded organization of 1,150 findings,
-- 130 runs and 38,000 occurrences (internal/stats/testdata/seed.sql), by EXPLAIN (ANALYZE) of each query's
-- time before and after. Three more were measured and left out, since none cut a query: findings by profile
-- and first run, runs by number where read, and decisions by time where a person judged each moved no
-- query by more than the noise of 1 ms.

-- The oldest open finding, and the oldest undecided one, are the first by when they were first seen: with
-- the index a scan that stops at the first row that qualifies, and not a sort of the project's findings.
-- SummaryOldestOpen 10.8 ms to 0.4 ms, SummaryOldestUndecided 9.4 ms to 0.3 ms.
create index findings_by_first_seen on findings (org_id, project_id, first_seen_at);

-- What a run says of the silence about a finding of a scanner reads the scanners that found it, which are
-- a few of the occurrences of a finding that has dozens. RunAbsences 42.9 ms to 23.1 ms.
create index occurrences_of_scanners on occurrences (finding_id) where found_by ->> 'kind' = 'scanner';

-- +goose Down

drop index occurrences_of_scanners;
drop index findings_by_first_seen;

drop function run_gaps(jsonb);
drop function age_days(timestamptz, timestamptz);
drop function effective_judgement(text, timestamptz, timestamptz);
drop view finding_state;
