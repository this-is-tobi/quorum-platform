-- +goose Up

-- A finding is what a fingerprint names, and a fingerprint is the hash of the code a finding cites. An edit
-- that touches that code makes a finding of another fingerprint where a person sees the same one, so when a
-- run's read makes a finding whose profile, file, category and function are those of a finding the run did
-- not find, the platform proposes that the new finding may be the old one's. A proposal is only a question:
-- nothing merges, and nothing is inherited, until a person answers it.
--
-- finding_id is the new finding and candidate_id the finding it may be the same as. A finding has one
-- proposal for as long as it exists (the first unique), and a pair of findings has one, which a person's
-- answer closes: confirmed, or split (they are two findings). When a confirm makes a finding an alias, the proposals that
-- wait with it as their candidate name the finding it was merged into from then on, since what the new finding may be is what
-- the alias was. superseded is a pending proposal that cannot be pointed there, whose candidate a confirm made an alias: its
-- new finding is the finding the alias was merged into, or a person answered that pair already. It is set in that confirm's
-- own transaction, and no person answers it: the candidate is no finding to be the same as.
-- run_id is the run whose read made the new finding.
--
-- decision_ms is how long the person took to answer, measured as a decision's is and kept with the answer. No measure reads it:
-- the dashboards' median is of the decisions' decision_ms alone, so that how long people take to match findings is no part of
-- how long they take to judge them.
create table match_proposals (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    project_id uuid not null references projects (id),
    finding_id uuid not null references findings (id),
    candidate_id uuid not null references findings (id),
    run_id uuid not null references runs (id),
    state text not null default 'pending' check (state in ('pending', 'confirmed', 'split', 'superseded')),
    decided_by uuid references principals (id),
    decided_at timestamptz,
    decision_ms int,
    created_at timestamptz not null default now(),
    unique (finding_id),
    unique (finding_id, candidate_id),
    check (finding_id <> candidate_id)
);

alter table match_proposals enable row level security;
alter table match_proposals force row level security;
create policy tenant on match_proposals for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update on match_proposals to quorum_platform_app;

-- A finding's page, the list of its proposals and the confirm that makes it an alias look for the proposals that name it as the
-- candidate, and the table's other indexes lead with id or finding_id: without this one each of them reads the whole table.
create index match_proposals_by_candidate on match_proposals (candidate_id);

-- A finding that a person confirmed as another's is merged into it: the two are one finding, which the
-- one it was merged into, the canonical finding, answers for. The merged finding, its alias, keeps every
-- row it has (no occurrence and no decision moves), and leaves every list and count. An alias is merged
-- into a canonical finding that is merged into none: a confirm moves the aliases of the finding it merges
-- to the finding it merges it into. The app's role already updates the table, so the columns need no grant.
alter table findings
    add column merged_into uuid references findings (id),
    add column merged_at timestamptz,
    add constraint findings_merged_into_another check (merged_into <> id);

-- finding_state reads a finding's last occurrence as the one of the run numbered last_run. A canonical finding
-- takes its alias's last_run, and the occurrence of that run is the alias's, since no occurrence moves: the
-- view probes the finding's own occurrence of the run, as it always did, and, where it holds none, the one of the
-- lowest numbered alias that the run found.
--
-- That alias is read from the relation via, which holds, for each canonical finding that has one, the lowest
-- numbered alias found in the canonical's last run where the canonical has no occurrence of its own in it: one
-- row for each such finding, and none for an organization that merged nothing. via is bounded to that one run
-- because it is the only one the view joins it on. After a confirm the alias's fingerprint is the one every later
-- run finds, and the canonical's no longer exists, so a relation of every run that found an alias would gain a row
-- for each alias and each run, for as long as the project runs, and every queue, count and dashboard query of the
-- organization would build, sort and hash it in full to read one row of each. Bounded, it grows with the aliases
-- alone. The alias's occurrence of that run is probed by its (run, finding) key in a lateral subquery with a limit,
-- which the planner does not flatten: joined plainly, it read every occurrence of every alias before it came to the
-- run, and spent most of its time there. The occurrence the view reads is probed by its (run, finding) key in a lateral
-- subquery, one probe for the finding and a second for its alias, which finds nothing for a finding with no alias
-- to stand in; its limit keeps the finding's own first. Other shapes were measured to cost the dashboards more:
-- a join on coalesce(alias, finding), which the planner reads by hash, one scan of every occurrence, or
-- probes by the run alone; a union of two selects, or of the findings, which the planner joins last and cannot
-- read in an index's order for the oldest finding; and a lateral subquery for each finding that looked for aliases.
-- Its columns are what they were, with merged_into after occurrences: an alias is a row of the view, for the
-- page that says what it was merged into, and every count and list leaves it out by asking for merged_into is
-- null. security_invoker, as the view always was.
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

-- +goose Down

drop view finding_state;

alter table findings
    drop constraint findings_merged_into_another,
    drop column merged_at,
    drop column merged_into;

drop table match_proposals;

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
