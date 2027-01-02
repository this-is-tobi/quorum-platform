-- +goose NO TRANSACTION
-- +goose Up

-- finding_state reads, for each axis of a finding, the decision no other follows. Left to choose how, the planner may read
-- every decision once for each finding, and does when it believes the decisions are few: just after a batch or a rule wrote
-- thousands of them and before they are analyzed, a page or a rule that reads the view then takes the square of what it
-- reads, and a rule's read of 7,500 findings and 22,500 decisions was still unanswered after a minute. So each of the three
-- is a lookup of the finding's decisions by the index of a finding's decisions by axis, and each question of whether another
-- follows one a lookup by the key of the decision that follows another: `offset 0` keeps each a subquery of its own, which
-- the planner would otherwise fold into a join of its choosing. With either of the two left unfenced, the read is still the
-- square. A read of a whole project then looks each finding's decisions up where it could hash them all once: measured at
-- 50,000 findings and 50,000 decisions it takes no longer, and with chains of three decisions less.

-- No transaction, and goose runs each statement as it comes, as in 00014: a cluster migrates while the pods it replaces still
-- serve, and the two statements must not hold their locks together. In one transaction, what the drop of an index holds on the
-- findings would keep every read of them waiting until the commit, while the replacement asks for the view, which a read of the
-- view locks before it asks for the findings: the two deadlock. A run that stops between the statements leaves the first done,
-- and each may be run again.

-- findings_by_coarse_key (00014) serves no search: the app's role reads under row-level security, where a condition that
-- calls a function not marked leakproof is never an index condition, and text_sha256 is not, so its digests lead nowhere.
-- What is left is an index of a project's findings, which four other indexes are, and each finding written pays for it.
-- It is dropped concurrently, which keeps no read and no write of the findings waiting, and waits for those in hand. A drop
-- that was ended leaves the index invalid under its name, which this drops all the same.
drop index concurrently if exists findings_by_coarse_key;

-- The view is replaced with the columns it had, in their order, which keeps its grant; security_invoker is said again,
-- since a view replaced without it loses it. The rest of it is 00015's as it stands.
create or replace view finding_state with (security_invoker = true) as
select
    f.id, f.org_id, f.project_id, f.number, f.fingerprint, f.profile, f.file, f.category, f.function,
    f.first_run, f.last_run, f.first_seen_at, f.last_seen_at, f.occurrences, f.merged_into,
    o.id as occurrence_id, o.list, o.line, o.rule, o.summary, o.confidence, o.kept_votes, o.total_votes,
    (case o.list when 'kept' then (case o.confidence when 'high' then 0 when 'medium' then 1 else 2 end)
                 when 'unreviewed' then 3 else 4 end)::int as rank,
    j.id as judgement_id, j.value as judgement, j.reason as judgement_reason, j.locations as judgement_locations,
    j.expires_at as judgement_expires_at, j.decider_type as judgement_decider, j.created_at as judgement_at,
    l.id as lifecycle_id, coalesce(l.value, 'open')::text as lifecycle, l.created_at as lifecycle_at,
    s.id as suppression_id, coalesce(s.value, 'none')::text as suppression_value,
    s.expires_at as suppression_expires_at, s.trigger as suppression_trigger
from findings f
join runs r on r.project_id = f.project_id and r.number = f.last_run
left join (
    select distinct on (a.merged_into) a.merged_into as finding_id, cr.id as run_id, a.id as alias_id
    from findings a
    join findings c on c.id = a.merged_into
    join runs cr on cr.project_id = c.project_id and cr.number = c.last_run
    join lateral (select ao.id from occurrences ao where ao.run_id = cr.id and ao.finding_id = a.id limit 1) ao on true
    where a.merged_into is not null
      and not exists (select 1 from occurrences own where own.run_id = cr.id and own.finding_id = c.id)
    order by a.merged_into, a.number
) via on via.finding_id = f.id and via.run_id = r.id
join lateral (
    select * from (
        select oo.id, oo.list, oo.line, oo.rule, oo.summary, oo.confidence, oo.kept_votes, oo.total_votes from occurrences oo
        where oo.run_id = r.id and oo.finding_id = f.id
        union all
        select oo.id, oo.list, oo.line, oo.rule, oo.summary, oo.confidence, oo.kept_votes, oo.total_votes from occurrences oo
        where oo.run_id = r.id and oo.finding_id = via.alias_id
    ) found
    limit 1
) o on true
left join lateral (
    select d.id, d.value, d.reason, d.locations, d.expires_at, d.decider_type, d.created_at from decisions d
    where d.finding_id = f.id and d.axis = 'judgement' and not exists (select 1 from decisions s where s.supersedes = d.id offset 0)
    offset 0
) j on true
left join lateral (
    select d.id, d.value, d.created_at from decisions d
    where d.finding_id = f.id and d.axis = 'lifecycle' and not exists (select 1 from decisions s where s.supersedes = d.id offset 0)
    offset 0
) l on true
left join lateral (
    select d.id, d.value, d.expires_at, d.trigger from decisions d
    where d.finding_id = f.id and d.axis = 'suppression' and not exists (select 1 from decisions n where n.supersedes = d.id offset 0)
    offset 0
) s on true;

-- +goose Down

-- Each statement runs by itself, as up's do. The index first, being the step that can fail, so that a rollback that stops at it
-- leaves 22's view. Whatever holds the name is dropped before it is built: a build that was ended leaves its index invalid,
-- which `create index ... if not exists` would keep and no query would use. Neither keeps a read or a write waiting. The version
-- stays 22 until the last statement is done, so a rollback that stopped is mended by running it again, never by a plain migrate.
drop index concurrently if exists findings_by_coarse_key;

create index concurrently findings_by_coarse_key on findings (
    org_id, project_id, text_sha256(profile), text_sha256(file), text_sha256(category), text_sha256(function)
) where function is not null and function <> '';

create or replace view finding_state with (security_invoker = true) as
select
    f.id, f.org_id, f.project_id, f.number, f.fingerprint, f.profile, f.file, f.category, f.function,
    f.first_run, f.last_run, f.first_seen_at, f.last_seen_at, f.occurrences, f.merged_into,
    o.id as occurrence_id, o.list, o.line, o.rule, o.summary, o.confidence, o.kept_votes, o.total_votes,
    (case o.list when 'kept' then (case o.confidence when 'high' then 0 when 'medium' then 1 else 2 end)
                 when 'unreviewed' then 3 else 4 end)::int as rank,
    j.id as judgement_id, j.value as judgement, j.reason as judgement_reason, j.locations as judgement_locations,
    j.expires_at as judgement_expires_at, j.decider_type as judgement_decider, j.created_at as judgement_at,
    l.id as lifecycle_id, coalesce(l.value, 'open')::text as lifecycle, l.created_at as lifecycle_at,
    s.id as suppression_id, coalesce(s.value, 'none')::text as suppression_value,
    s.expires_at as suppression_expires_at, s.trigger as suppression_trigger
from findings f
join runs r on r.project_id = f.project_id and r.number = f.last_run
left join (
    select distinct on (a.merged_into) a.merged_into as finding_id, cr.id as run_id, a.id as alias_id
    from findings a
    join findings c on c.id = a.merged_into
    join runs cr on cr.project_id = c.project_id and cr.number = c.last_run
    join lateral (select ao.id from occurrences ao where ao.run_id = cr.id and ao.finding_id = a.id limit 1) ao on true
    where a.merged_into is not null
      and not exists (select 1 from occurrences own where own.run_id = cr.id and own.finding_id = c.id)
    order by a.merged_into, a.number
) via on via.finding_id = f.id and via.run_id = r.id
join lateral (
    select * from (
        select oo.id, oo.list, oo.line, oo.rule, oo.summary, oo.confidence, oo.kept_votes, oo.total_votes from occurrences oo
        where oo.run_id = r.id and oo.finding_id = f.id
        union all
        select oo.id, oo.list, oo.line, oo.rule, oo.summary, oo.confidence, oo.kept_votes, oo.total_votes from occurrences oo
        where oo.run_id = r.id and oo.finding_id = via.alias_id
    ) found
    limit 1
) o on true
left join lateral (
    select d.id, d.value, d.reason, d.locations, d.expires_at, d.decider_type, d.created_at from decisions d
    where d.finding_id = f.id and d.axis = 'judgement' and not exists (select 1 from decisions s where s.supersedes = d.id)
) j on true
left join lateral (
    select d.id, d.value, d.created_at from decisions d
    where d.finding_id = f.id and d.axis = 'lifecycle' and not exists (select 1 from decisions s where s.supersedes = d.id)
) l on true
left join lateral (
    select d.id, d.value, d.expires_at, d.trigger from decisions d
    where d.finding_id = f.id and d.axis = 'suppression' and not exists (select 1 from decisions n where n.supersedes = d.id)
) s on true;
