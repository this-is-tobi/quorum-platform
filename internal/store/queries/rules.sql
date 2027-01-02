-- name: GetOrgSettings :one
-- The organization's expiries, in days. An organization that never saved them has no row, which the caller reads as the
-- defaults: the policy shows this organization's row alone.
select not_exploitable_days, suppression_days from org_settings;

-- name: HoldOrgSettings :one
-- The organization's expiries as a change finds them, their row held until the transaction ends, so that two changes made at once
-- are made one after the other and the second reads what the first saved. An organization that never saved them gets its row
-- here, with the defaults the caller gives.
insert into org_settings (org_id, not_exploitable_days, suppression_days, updated_by, updated_at)
values (app_org(), $1, $2, $3, now())
on conflict (org_id) do update set not_exploitable_days = org_settings.not_exploitable_days
returning not_exploitable_days, suppression_days;

-- name: UpsertOrgSettings :one
-- The organization's expiries saved: the first save makes the row, and each next replaces both days, with who saved them and
-- when. A decision keeps the time it expires at, so a save changes no decision made before it.
insert into org_settings (org_id, not_exploitable_days, suppression_days, updated_by, updated_at)
values (app_org(), $1, $2, $3, now())
on conflict (org_id) do update set
    not_exploitable_days = excluded.not_exploitable_days,
    suppression_days = excluded.suppression_days,
    updated_by = excluded.updated_by,
    updated_at = excluded.updated_at
returning not_exploitable_days, suppression_days;

-- name: RecheckByRow :many
-- The suppressions that a run's reading may lift because the row of code their finding cites changed: for each finding the run
-- found, the suppression that holds its axis now when that suppression is one of a re-check of the row, has not expired, and was
-- made of what an earlier run showed. With the digest of the row the person was shown, which the trigger keeps (none when the
-- trigger keeps none), and the evidence of the occurrence the run holds, for the caller to read the row of.
--
-- A finding is the canonical one, merged into none, and the run found it when it holds an occurrence of the finding or of one of its
-- aliases, as finding_state reads the finding's last occurrence: its own, and, where it holds none, the lowest numbered alias's. A finding
-- the run is not the last to have found is left out: a result read late is the history of the finding, not what it is. The
-- rule reads the decisions of the findings the run holds, by the index of a finding's decisions, and not those of the table.
--
-- The run's occurrences drive the read, and each finding, its canonical one and its decisions are reached by a key, whatever the
-- statistics say: they count none of the rows the run's own transaction wrote, and a planner left to choose may then take any
-- index of the organization for one that finds a row, and read every finding of the run once for each of them. Each `offset 0`
-- keeps a subquery a lookup of its own, which the planner would otherwise fold into a join of its choosing. The canonical
-- finding's id is made inside the first lookup: under row-level security a `coalesce` in a join's condition is never an index
-- condition. Whether another decision follows one is asked of one decision at a time: a join could read every decision for
-- each finding.
with seen as (
    select distinct on (canon.id)
        canon.id as finding_id, canon.number, o.evidence, o.evidence_row
    from occurrences o
    cross join lateral (
        select f.id, f.number, coalesce(f.merged_into, f.id) as canonical_id from findings f where f.id = o.finding_id offset 0
    ) a
    cross join lateral (
        select f.id, f.number, f.merged_into, f.last_run from findings f where f.id = a.canonical_id offset 0
    ) canon
    where o.run_id = sqlc.arg(run_id)::uuid and canon.merged_into is null and canon.last_run = sqlc.arg(number)::int
    order by canon.id, (a.id = canon.id) desc, a.number
)
select
    h.id as decision, s.finding_id, s.number as finding_number,
    coalesce(h.trigger ->> 'row', '')::text as kept_row, s.evidence, s.evidence_row
from seen s
join lateral (
    select d.id, d.value, d.expires_at, d.trigger, d.evidence
    from decisions d
    where d.finding_id = s.finding_id and d.axis = 'suppression'
      and not exists (select 1 from decisions n where n.supersedes = d.id offset 0)
    offset 0
) h on true
where h.value = 'suppressed' and h.trigger ->> 'recheck' = 'row'
  and (h.expires_at is null or h.expires_at > now())
  and coalesce((h.evidence ->> 'run')::int, 0) < sqlc.arg(number)::int
order by s.number;

-- name: RecheckByFile :many
-- The suppressions that a run's reading may lift because the file of their finding is one the run lists: for each file a profile
-- of the run lists as reviewed, in whatever status, the findings of the project of that profile and file whose suppression is one of a
-- re-check of the file, which has not expired and was made of what an earlier run showed. The caller asks it of a review of a range of
-- changes alone, whose listing of a file says the file changed. A finding is the canonical one, merged into none, and the run need not
-- have found it. A profile's file is matched by the texts as they are and not by their digests, for the reason ProposeMatches gives.
-- The run's files and the project's findings are matched by a full join, as RuleCoverage's are and for the reason it gives:
-- another join may loop the run's files for every finding. A finding's decisions are reached as RecheckByRow reaches them,
-- which says why.
select h.id as decision, listed.id::uuid as finding_id, listed.number::int as finding_number
from (
    select f.id, f.number, shown.path
    from (
        select f.id, f.number, f.profile, f.file from findings f
        where f.project_id = sqlc.arg(project_id)::uuid and f.merged_into is null
    ) f
    full join (
        select rf.profile, rf.path from run_files rf where rf.run_id = sqlc.arg(run_id)::uuid
    ) shown on f.profile = shown.profile and f.file = shown.path
    offset 0
) listed
join lateral (
    select d.id, d.value, d.expires_at, d.trigger, d.evidence
    from decisions d
    where d.finding_id = listed.id and d.axis = 'suppression'
      and not exists (select 1 from decisions n where n.supersedes = d.id offset 0)
    offset 0
) h on true
where listed.id is not null and listed.path is not null
  and h.value = 'suppressed' and h.trigger ->> 'recheck' = 'file'
  and (h.expires_at is null or h.expires_at > now())
  and coalesce((h.evidence ->> 'run')::int, 0) < sqlc.arg(number)::int
order by listed.number;

-- name: ProjectRule :one
-- A project's rule to resolve a finding that complete runs no longer see, with the project's default branch, which the rule counts
-- runs on. A project with no rule has no id and no count: the join keeps the project's row.
select p.default_branch, r.id as rule_id, r.resolve_after_runs
from projects p
left join lifecycle_rules r on r.project_id = p.id
where p.id = $1;

-- name: UpsertLifecycleRule :one
-- A project's rule saved: the first save makes it, and each next replaces its count, with who saved it and when. Its id stays,
-- which is the decider of the decisions it made.
insert into lifecycle_rules (org_id, project_id, resolve_after_runs, updated_by, updated_at)
values (app_org(), $1, $2, $3, now())
on conflict (project_id) do update set
    resolve_after_runs = excluded.resolve_after_runs,
    updated_by = excluded.updated_by,
    updated_at = excluded.updated_at
returning resolve_after_runs;

-- name: DeleteLifecycleRule :exec
-- A project's rule turned off: a project with none resolves nothing by itself. What the rule resolved stays resolved.
delete from lifecycle_rules where project_id = $1;

-- name: CountingRuns :many
-- The runs of a project that count for its rule, the newest first, between two numbers, both left out: the runs that were read,
-- whose provenance is ci, on the ref the caller gives (refs/heads/ and the default branch) and by one of the events it gives. A run
-- that holds no claims, as an upload holds none, is none of them. Which runs these are, and which of them is no evidence, is the
-- caller's: rules.Counts says it of the run that was just read, in Go, from the same ref and events.
select r.number
from runs r
where r.project_id = sqlc.arg(project_id)::uuid and r.status = 'read' and r.provenance = 'ci'
  and r.claims ->> 'ref' = sqlc.arg(ref)::text and r.claims ->> 'event' = any(sqlc.arg(events)::text[])
  and r.number > sqlc.arg(above)::int and r.number < sqlc.arg(below)::int
order by r.number desc
limit sqlc.arg(row_limit)::int;

-- name: LastCountingRun :one
-- The newest of the runs CountingRuns lists of a project, with the source that names the commit it read. No row when there is none.
select r.number,
    coalesce(r.source ->> 'kind', '')::text as source_kind,
    coalesce(r.source ->> 'head', '')::text as head,
    coalesce(r.source ->> 'commit', '')::text as source_commit
from runs r
where r.project_id = sqlc.arg(project_id)::uuid and r.status = 'read' and r.provenance = 'ci'
  and r.claims ->> 'ref' = sqlc.arg(ref)::text and r.claims ->> 'event' = any(sqlc.arg(events)::text[])
order by r.number desc
limit 1;

-- name: RuleOpenFindings :many
-- The findings of a project that the rule may resolve: the lifecycle is open and the last occurrence was kept or unreviewed, as
-- OpenFindings and the queue say it, and merged into none, since an alias is no finding and the rule writes no decision of one. With the
-- last run that found the finding, or one of its aliases, and the decision that holds its lifecycle, which the rule's follows: the nil id
-- for a finding whose lifecycle no one decided. And the newest run that a resolution of the rule's, anywhere in the lifecycle's chain,
-- says did not see the finding, or 0 when the chain holds none: the runs up to it were counted already, and a person who reopened the
-- finding since has not made them say again that it is gone.
select fs.id, fs.number, fs.last_run, coalesce(fs.lifecycle_id, '00000000-0000-0000-0000-000000000000'::uuid) as lifecycle_head,
       coalesce((
           select max((x ->> 'run')::int)
           from decisions d
           cross join lateral jsonb_array_elements(case when jsonb_typeof(d.evidence -> 'absences') = 'array' then d.evidence -> 'absences' else '[]'::jsonb end) x
           where d.finding_id = fs.id and d.axis = 'lifecycle' and d.decider_type = 'rule' and d.value = 'resolved'
       ), 0)::int as rule_floor
from finding_state fs
where fs.project_id = $1 and fs.lifecycle = 'open' and fs.list in ('kept', 'unreviewed') and fs.merged_into is null;

-- name: RuleAbsences :many
-- RunAbsences' rows for the findings named alone: one for each of them found before a run, of a profile the run ran, that the run
-- holds no occurrence of, for each of the runs named that was read, with the same columns. The rule reads the findings that still wait
-- for an absence, which a project's open findings are a few of, and RunAbsences reads every finding of the project: it is a query of
-- its own and no filter of that one, since a parameter that filtered RunAbsences' `shown` is what moved its graphs onto a slow plan
-- (see OpenFindings). The two must answer alike for the findings named, aliases included, which a test holds: a finding is one merged into
-- none, and a run that holds an occurrence of one of its aliases found it. The aliases of the findings named are read once, ahead
-- of the runs and of the findings that wait, and kept: on findings never analyzed, the planner reaches the aliases of a finding
-- through every finding of the organization, and would do so once for each finding and run that ask. Each alias's occurrence is then
-- looked up by the run and the alias, one at a time: a planner left to choose may read every occurrence of the run. The pairs that an
-- alias found are left out by a full join, which PostgreSQL makes by hashing or merging only, never by a loop, and above an
-- `offset 0`, as RuleCoverage says.
with shown as materialized (
    select
        f.id, f.file, f.profile, f.first_run, s.names
    from findings f
    left join lateral (
        select coalesce(array_agg(distinct coalesce(o.found_by ->> 'scanner', '') order by coalesce(o.found_by ->> 'scanner', '')), '{}')::text[] as names
        from occurrences o
        where o.finding_id = f.id and o.found_by ->> 'kind' = 'scanner'
    ) s on true
    where f.project_id = sqlc.arg(project_id)::uuid and f.merged_into is null and f.id = any(sqlc.arg(findings)::uuid[])
),
aliases as materialized (
    select i.id, i.merged_into
    from findings i
    where i.merged_into is not null and i.merged_into = any(sqlc.arg(findings)::uuid[])
),
aliased as (
    select a.merged_into as finding, r.id as run_id
    from aliases a
    join runs r on r.project_id = sqlc.arg(project_id)::uuid and r.number = any(sqlc.arg(runs)::int[])
    cross join lateral (select 1 from occurrences o where o.run_id = r.id and o.finding_id = a.id offset 0) seen
)
select
    pairs.run::int as run,
    pairs.finding::uuid as finding,
    pairs.file::text as file,
    pairs.profile::text as profile,
    pairs.withheld::boolean as withheld,
    pairs.asks_nothing::boolean as asks_nothing,
    pairs.profile_gap::text as profile_gap,
    pairs.no_report::boolean as no_report,
    pairs.scanner::text as scanner
from (
    select silent.*, aliased.finding as alias_of
    from (
        select
            r.id as run_id,
            r.number as run,
            f.id as finding,
            f.file,
            f.profile,
            coalesce((r.profile_facts -> f.profile ->> 'withheld')::boolean, false)::boolean as withheld,
            coalesce((r.profile_facts -> f.profile ->> 'asksNothing')::boolean, false)::boolean as asks_nothing,
            coalesce(r.profile_facts -> f.profile ->> (case when cardinality(f.names) > 0 then 'scannerGap' else 'gap' end), '')::text as profile_gap,
            (cardinality(f.names) > 0 and not coalesce(r.profile_facts -> f.profile -> 'scanners' ?| f.names, false))::boolean as no_report,
            coalesce(f.names[1], '')::text as scanner
        from shown f
        join runs r on r.project_id = sqlc.arg(project_id)::uuid and r.status = 'read' and f.profile = any(r.profiles) and r.number >= f.first_run
        where r.number = any(sqlc.arg(runs)::int[])
          and not exists (select 1 from occurrences o where o.run_id = r.id and o.finding_id = f.id)
    ) silent
    full join aliased on aliased.finding = silent.finding and aliased.run_id = silent.run_id
    offset 0
) pairs
where pairs.finding is not null and pairs.alias_of is null;

-- name: RuleCoverage :many
-- What the runs named reviewed of each file the findings named are in, which RuleAbsences' rows are read with: RunCoverage's columns,
-- for the profile and path of those findings alone and not of every finding of the project. PostgreSQL can make a full join by
-- hashing or by merging only, never by a loop, so that the runs' coverage and the findings' files are each read once, whatever the
-- statistics say and however large the two are. The rows of one side alone are left out above an `offset 0`: with those
-- conditions beside the join, the planner would make it an inner join, which it may loop.
select pairs.run::int as run, pairs.profile::text as profile, pairs.path::text as path, pairs.status::text as status, pairs.reason,
       pairs.has_left::boolean as has_left, pairs.has_gap::boolean as has_gap, coalesce(pairs.gap_reason, '')::text as gap_reason
from (
    select reviewed.*, shown.file
    from (
        select distinct f.profile, f.file from findings f
        where f.project_id = sqlc.arg(project_id)::uuid and f.id = any(sqlc.arg(findings)::uuid[])
    ) shown
    full join (
        select r.number as run, rf.profile, rf.path, rf.status, rf.reason, rf.has_left, rf.has_gap, rf.gap_reason
        from runs r
        join run_files rf on rf.run_id = r.id
        where r.project_id = sqlc.arg(project_id)::uuid and r.status = 'read' and r.number = any(sqlc.arg(runs)::int[])
    ) reviewed on reviewed.profile = shown.profile and reviewed.path = shown.file
    offset 0
) pairs
where pairs.run is not null and pairs.file is not null;

-- name: RuleResolvedFound :many
-- The findings that a run holds an occurrence of, of their own or of one of their aliases, whose lifecycle a rule resolved, and the
-- rule: the resolution is the decision that holds the lifecycle now, and a rule's. A run that is older than the last of the runs the
-- resolution says did not see the finding is one that was read late: it is the history of the finding and does not contradict it, and
-- finds nothing again. The findings and their decisions are reached as RecheckByRow reaches its own, which says why.
with found as (
    select distinct coalesce(a.merged_into, a.id) as id
    from occurrences o
    cross join lateral (select f.id, f.merged_into from findings f where f.id = o.finding_id offset 0) a
    where o.run_id = sqlc.arg(run_id)::uuid
)
select f.id as finding_id, f.number as finding_number, h.id as head, h.decider_id as rule
from found
cross join lateral (select c.id, c.number, c.merged_into from findings c where c.id = found.id offset 0) f
join lateral (
    select d.id, d.value, d.decider_type, d.decider_id, d.evidence
    from decisions d
    where d.finding_id = f.id and d.axis = 'lifecycle'
      and not exists (select 1 from decisions n where n.supersedes = d.id offset 0)
    offset 0
) h on true
where f.merged_into is null and h.value = 'resolved' and h.decider_type = 'rule' and h.decider_id is not null
  and sqlc.arg(number)::int > coalesce((
      select max((x ->> 'run')::int)
      from jsonb_array_elements(case when jsonb_typeof(h.evidence -> 'absences') = 'array' then h.evidence -> 'absences' else '[]'::jsonb end) x
  ), 0)
order by f.number;

-- name: InsertRuleLifecycleDecisions :many
-- The lifecycle decisions a rule makes, from a list of them as JSON, one object each: the finding, the decision of its lifecycle the rule
-- read and follows (none for a finding whose lifecycle holds none), the rule that decides, the value and the evidence. Each is of the
-- kind rule, dated at the time of the database and never before the decision it follows, and written as a person's decision is: it
-- follows the decision it read, or is the first of its axis, and a decision that meets the unique key of either, which a person's
-- decision made at the same time does, writes nothing and returns no row. That finding is skipped for this run, since a person's
-- decision is the later reading of what holds. A row that conflicts leaves the others be.
insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id, created_at, evidence, supersedes)
select app_org(), d.finding, 'lifecycle', d.value, 'rule', d.decider, greatest(now(), h.created_at + interval '1 microsecond'), d.evidence, d.head
from jsonb_to_recordset(sqlc.arg(decisions)::jsonb) as d(finding uuid, head uuid, decider uuid, value text, evidence jsonb)
left join decisions h on h.id = d.head
on conflict do nothing
returning finding_id;
