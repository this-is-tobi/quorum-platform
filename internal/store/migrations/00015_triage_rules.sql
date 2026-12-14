-- +goose Up

-- The organization's expiries: how many days a not exploitable judgement holds and how many a suppression holds, each
-- from the time it is recorded. An organization that never saved them has no row and the defaults, which the column's own
-- are as well: 180 days, the figure a not exploitable judgement always held for. The row is one for the organization,
-- written by the first save and changed by each next, and names who saved last and when. A decision keeps the time it
-- expires at, taken from these days when it was recorded, so a change of the days reaches no decision made before it.
create table org_settings (
    org_id uuid primary key references organizations (id),
    not_exploitable_days int not null default 180 check (not_exploitable_days between 1 and 3650),
    suppression_days int not null default 180 check (suppression_days between 1 and 3650),
    updated_by uuid references principals (id),
    updated_at timestamptz
);

alter table org_settings enable row level security;
alter table org_settings force row level security;
create policy tenant on org_settings for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update on org_settings to quorum_platform_app;

-- A project's rule to resolve a finding that its runs no longer find: after resolve_after_runs runs in a row that do not see
-- it, a finding resolves. A project has at most one, which a person sets, changes and removes; a project with none resolves
-- nothing by itself. The bounds are the rule's: one run in a row would resolve a finding that a single run missed, and more
-- than twenty is no rule a person waits for.
create table lifecycle_rules (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    project_id uuid not null unique references projects (id),
    resolve_after_runs int not null check (resolve_after_runs between 2 and 20),
    updated_by uuid not null references principals (id),
    updated_at timestamptz not null default now()
);

alter table lifecycle_rules enable row level security;
alter table lifecycle_rules force row level security;
create policy tenant on lifecycle_rules for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update, delete on lifecycle_rules to quorum_platform_app;

-- A finding's suppression is the third axis of its decisions, which the table's axis check has held since 00003. Like the
-- judgement and the lifecycle, it is the decision no other follows, and the view reads it the same way: the decision's id,
-- its value, which is none for a finding no one suppressed, the time it expires at and the trigger that lifts it earlier. As
-- a judgement does, a suppression whose time has come reads as it expired only to the query that knows the caller's now:
-- effective_suppression says what the suppression is at a time, as effective_judgement does for a judgement.
--
-- The rest of the view is 00013's as it stands, which this migration drops and makes again with the four columns after the
-- lifecycle's, since a view's columns cannot be inserted in the middle: the alias a confirm leaves, the relation via bounded to
-- the canonical finding's last run, the probe of the occurrence by its (run, finding) key, and security_invoker, which a test
-- finds missing on any view. The suppression is read by a lateral subquery as the judgement and the lifecycle are, on the
-- index of a finding's decisions by axis and on the key of the decision that follows another.
drop view finding_state;
create view finding_state with (security_invoker = true) as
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

grant select on finding_state to quorum_platform_app;

-- What a finding's suppression says at a time: a finding no one suppressed is none, and so is one whose suppression has
-- expired. A suppression with no time never expires. It reads no table, so it holds no row of anyone's.
-- +goose StatementBegin
create function effective_suppression(value text, expires_at timestamptz, at timestamptz) returns text
language sql immutable parallel safe
as $$ select case when value = 'suppressed' and expires_at <= at then 'none' else coalesce(value, 'none') end $$;
-- +goose StatementEnd

-- +goose Down

drop function effective_suppression(text, timestamptz, timestamptz);

drop view finding_state;
create view finding_state with (security_invoker = true) as
select
    f.id, f.org_id, f.project_id, f.number, f.fingerprint, f.profile, f.file, f.category, f.function,
    f.first_run, f.last_run, f.first_seen_at, f.last_seen_at, f.occurrences, f.merged_into,
    o.id as occurrence_id, o.list, o.line, o.rule, o.summary, o.confidence, o.kept_votes, o.total_votes,
    (case o.list when 'kept' then (case o.confidence when 'high' then 0 when 'medium' then 1 else 2 end)
                 when 'unreviewed' then 3 else 4 end)::int as rank,
    j.id as judgement_id, j.value as judgement, j.reason as judgement_reason, j.locations as judgement_locations,
    j.expires_at as judgement_expires_at, j.decider_type as judgement_decider, j.created_at as judgement_at,
    l.id as lifecycle_id, coalesce(l.value, 'open')::text as lifecycle, l.created_at as lifecycle_at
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
) l on true;

grant select on finding_state to quorum_platform_app;

drop table lifecycle_rules;
drop table org_settings;
