-- The aggregates the dashboards draw. Every one reads finding_state, which says what a finding is now, or
-- tables under app_org(); a finding counts as open when its lifecycle is open and its last occurrence was
-- kept or unreviewed, which is what the queue's default list shows. A not exploitable judgement whose time
-- has come reads as undecided at the time the caller says it is (effective_judgement), and a finding's age is
-- the whole days since it was first seen (age_days). A query across projects counts the projects the caller holds, every
-- one or those listed, and none for a caller that names neither. An archived project is left out of what they count
-- together, and read as it was when a request names it, which is a list of that one project with archived said. An alias, a finding a confirmed proposal merged into another, is counted by none of them, and no
-- decision of it is: the finding it was merged into is the one they count, and a count says so as `merged_into is null`.
--
-- A finding whose suppression holds at that time (effective_suppression) is work no one has to do. The counts of what is open
-- hold it, and count how many of them are suppressed; every other count of work to do, the findings a judgement holds, those the
-- panel could not review, those that are old, leaves it out, as the queue does by default: a count and the queue at its filter
-- list the same findings.

-- name: OrgOpenByProject :many
-- The projects the caller holds that hold an open finding, with how many each holds and what its judgement says: undecided
-- first, then open, then slug. The four judgements, and the findings whose suppression holds, add up to open.
with open_findings as (
    select
        fs.project_id, fs.list,
        effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement,
        effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression
    from finding_state fs
    where fs.lifecycle = 'open' and fs.list in ('kept', 'unreviewed') and fs.merged_into is null
)
select
    p.slug as key, p.name as label,
    (count(*))::int as open,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'undecided'))::int as undecided,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'true'))::int as is_true,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'not-exploitable'))::int as not_exploitable,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'false'))::int as is_false,
    (count(*) filter (where o.suppression = 'none' and o.list = 'unreviewed'))::int as unreviewed,
    (count(*) filter (where o.suppression = 'suppressed'))::int as suppressed
from open_findings o
join projects p on p.id = o.project_id and p.archived_at is null
    and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[]))
group by p.id, p.slug, p.name
order by undecided desc, open desc, p.slug;

-- name: ProjectOpenByProfile :many
-- The profiles of a project that hold an open finding, counted as OrgOpenByProject counts projects.
with open_findings as (
    select
        fs.profile, fs.list,
        effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement,
        effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression
    from finding_state fs
    where fs.project_id = sqlc.arg(project_id)::uuid and fs.lifecycle = 'open' and fs.list in ('kept', 'unreviewed') and fs.merged_into is null
)
select
    o.profile as key, o.profile as label,
    (count(*))::int as open,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'undecided'))::int as undecided,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'true'))::int as is_true,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'not-exploitable'))::int as not_exploitable,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'false'))::int as is_false,
    (count(*) filter (where o.suppression = 'none' and o.list = 'unreviewed'))::int as unreviewed,
    (count(*) filter (where o.suppression = 'suppressed'))::int as suppressed
from open_findings o
group by o.profile
order by undecided desc, open desc, o.profile;

-- name: ProjectOpenByFolder :many
-- The folders of a project that hold an open finding, counted as OrgOpenByProject counts projects: a finding counts in the
-- folder its file sits in, and in none above it. The eight with the most undecided, then the most open, then the first by
-- the path's bytes, each with how many folders there are in all, which eight rows do not say.
with open_findings as (
    select
        folder_of(fs.file) as folder, fs.list,
        effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement,
        effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression
    from finding_state fs
    where fs.project_id = sqlc.arg(project_id)::uuid and fs.lifecycle = 'open' and fs.list in ('kept', 'unreviewed') and fs.merged_into is null
)
select
    o.folder as key, o.folder as label,
    (count(*))::int as open,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'undecided'))::int as undecided,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'true'))::int as is_true,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'not-exploitable'))::int as not_exploitable,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'false'))::int as is_false,
    (count(*) filter (where o.suppression = 'none' and o.list = 'unreviewed'))::int as unreviewed,
    (count(*) filter (where o.suppression = 'suppressed'))::int as suppressed,
    (count(*) over ())::int as folders
from open_findings o
group by o.folder
order by undecided desc, open desc, o.folder collate "C"
limit 8;

-- name: ProjectOpenTotal :one
-- A project's open findings counted as one group, for the folders, of which only eight are read.
with open_findings as (
    select
        fs.list,
        effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement,
        effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression
    from finding_state fs
    where fs.project_id = sqlc.arg(project_id)::uuid and fs.lifecycle = 'open' and fs.list in ('kept', 'unreviewed') and fs.merged_into is null
)
select
    (count(*))::int as open,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'undecided'))::int as undecided,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'true'))::int as is_true,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'not-exploitable'))::int as not_exploitable,
    (count(*) filter (where o.suppression = 'none' and o.judgement = 'false'))::int as is_false,
    (count(*) filter (where o.suppression = 'none' and o.list = 'unreviewed'))::int as unreviewed,
    (count(*) filter (where o.suppression = 'suppressed'))::int as suppressed
from open_findings o;

-- name: OrgSummaryCounts :one
-- The overview's tiles over every project the caller holds: how many projects, how many findings are open and how many of
-- them undecided, how many are suppressed, and how many findings that were first seen 14 days ago or more are
-- shown, and of them how many are open and undecided. A suppressed finding is open and none of the others.
with shown as (
    select
        fs.lifecycle,
        effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement,
        effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression,
        age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) as age
    from finding_state fs
    join projects p on p.id = fs.project_id and p.archived_at is null
        and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[]))
    where fs.list in ('kept', 'unreviewed') and fs.merged_into is null
)
select
    (select count(*) from projects p where p.archived_at is null
        and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])))::int as projects,
    (count(*) filter (where lifecycle = 'open'))::int as open,
    (count(*) filter (where lifecycle = 'open' and suppression = 'none' and judgement = 'undecided'))::int as undecided,
    (count(*) filter (where lifecycle = 'open' and suppression = 'suppressed'))::int as suppressed,
    (count(*) filter (where lifecycle = 'open' and suppression = 'none' and judgement = 'undecided' and age >= 14))::int as stale,
    (count(*) filter (where suppression = 'none' and age >= 14))::int as stale_of
from shown;

-- name: ProjectSummaryCounts :one
-- The same tiles for one project, with how many of its open findings the panel could not review.
with shown as (
    select
        fs.lifecycle, fs.list,
        effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement,
        effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression,
        age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) as age
    from finding_state fs
    where fs.project_id = sqlc.arg(project_id)::uuid and fs.list in ('kept', 'unreviewed') and fs.merged_into is null
)
select
    (count(*) filter (where lifecycle = 'open'))::int as open,
    (count(*) filter (where lifecycle = 'open' and suppression = 'none' and judgement = 'undecided'))::int as undecided,
    (count(*) filter (where lifecycle = 'open' and suppression = 'none' and list = 'unreviewed'))::int as unreviewed,
    (count(*) filter (where lifecycle = 'open' and suppression = 'none' and judgement = 'undecided' and age >= 14))::int as stale,
    (count(*) filter (where suppression = 'none' and age >= 14))::int as stale_of
from shown;

-- name: JudgedSince :one
-- How many findings a person judged after the time the caller names and no later than now, batches
-- included: a finding judged twice counts once, and a judgement set back to undecided is no judgement.
select count(distinct d.finding_id)::int as judged
from decisions d
join findings f on f.id = d.finding_id
join projects p on p.id = f.project_id
where d.axis = 'judgement' and d.decider_type = 'person' and d.value <> 'undecided' and f.merged_into is null
  and d.created_at > sqlc.arg(since)::timestamptz and d.created_at <= sqlc.arg(now)::timestamptz
  and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])) and (sqlc.arg(archived)::boolean or p.archived_at is null);

-- name: MedianDecisionSince :one
-- The median time from a finding being shown to a person's judgement of it, in milliseconds, over the
-- single judgements recorded in the same window that a time was measured for: a decision of a batch keeps none,
-- and is told by its batch, not by its missing time, which a single decision with no time has as well.
-- With none of them there is no median, and decided says so.
select count(*)::int as decided, coalesce(percentile_cont(0.5) within group (order by d.decision_ms), 0)::float8 as median_ms
from decisions d
join findings f on f.id = d.finding_id
join projects p on p.id = f.project_id
where d.axis = 'judgement' and d.decider_type = 'person' and d.value <> 'undecided' and d.batch is null and d.decision_ms is not null
  and f.merged_into is null and d.created_at > sqlc.arg(since)::timestamptz and d.created_at <= sqlc.arg(now)::timestamptz
  and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])) and (sqlc.arg(archived)::boolean or p.archived_at is null);

-- name: RunsSince :one
-- The runs the platform received after the time the caller names, whatever became of them: how many, how
-- many of those read list a gap, and how many are stored unread.
select
    count(*)::int as received,
    (count(*) filter (where r.status = 'read' and run_gaps(r.meta) > 0))::int as with_gap,
    (count(*) filter (where r.status = 'stored-unread'))::int as stored_unread
from runs r
join projects p on p.id = r.project_id and p.archived_at is null
    and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[]))
where r.received_at > sqlc.arg(since)::timestamptz;

-- name: RunStatsRows :many
-- The last runs of a project that were read, the oldest first: what each kept, the gaps it lists with the
-- reason of the first, how long it took and its usage as the result states it. How many of the kept
-- findings it found first is RunFoundFirst's, which the runs' list reads as well.
select
    r.number, r.received_at, coalesce(r.view, 'full')::text as view,
    coalesce(k.kept, 0)::int as kept,
    run_gaps(r.meta) as gaps,
    coalesce(r.meta #>> '{incomplete,0,reason}', '')::text as first_gap,
    r.duration_ms,
    (r.meta -> 'usage')::jsonb as usage
from (
    select * from runs
    where project_id = sqlc.arg(project_id)::uuid and status = 'read'
    order by number desc
    limit sqlc.arg(last)::int
) r
left join lateral (
    select count(*) as kept
    from occurrences o
    where o.run_id = r.id and o.list = 'kept'
) k on true
order by r.number;

-- name: RunFileCounts :many
-- What the runs named reviewed of their files, one row for each run that has coverage: a file is excluded;
-- partly reviewed (partial, or reviewed with a range left); reviewed whole but for a gap that names it;
-- reviewed whole; or, any other status, not reviewed. One row of coverage is one profile's of one path,
-- and what HistoryItemOf of the history reads of it is read here alike.
select
    r.number as run,
    (count(*) filter (where rf.status = 'excluded'))::int as excluded,
    (count(*) filter (where rf.status = 'partial' or (rf.status = 'reviewed' and rf.has_left)))::int as part,
    (count(*) filter (where rf.status = 'reviewed' and not rf.has_left and rf.has_gap))::int as gap,
    (count(*) filter (where rf.status = 'reviewed' and not rf.has_left and not rf.has_gap))::int as whole,
    (count(*) filter (where rf.status not in ('excluded', 'partial', 'reviewed')))::int as unreviewed
from runs r
join run_files rf on rf.run_id = r.id
where r.project_id = sqlc.arg(project_id)::uuid and r.number = any(sqlc.arg(runs)::int[])
group by r.number;

-- name: RunAbsences :many
-- One row for each finding found before a run, of a profile the run ran, that the run holds no occurrence
-- of, for each of the runs named that was read: the columns FindingHistory gives for a run that does not hold
-- the finding but what the run reviewed of its file, which RunCoverage gives, so that what a run says of its
-- silence is read in one place, ingest.HistoryItemOf. The coverage is read apart because the planner, which
-- cannot tell how many findings a run lacks, joins it row by row. Each row names its finding, for a reader that
-- counts only some: OpenFindings says which are open. The rule of a project's lifecycle reads RuleAbsences, which is this query for
-- the findings it names: a test holds the two to the same answer.
--
-- A finding is one that is merged into none, and a run that holds an occurrence of one of its aliases found it: no
-- occurrence moves when a finding is merged into another, so the run that found the edited code is the one that found the
-- finding, and an alias is no finding to be absent from the runs that found the canonical's own fingerprint. The aliases
-- are read by a second anti-join and not by an `or` in the first, which keeps the plan the graphs' timing test measures.
with shown as materialized (
    select
        f.id, f.file, f.profile, f.first_run, s.names
    from findings f
    left join lateral (
        select coalesce(array_agg(distinct coalesce(o.found_by ->> 'scanner', '') order by coalesce(o.found_by ->> 'scanner', '')), '{}')::text[] as names
        from occurrences o
        where o.finding_id = f.id and o.found_by ->> 'kind' = 'scanner'
    ) s on true
    where f.project_id = sqlc.arg(project_id)::uuid and f.merged_into is null
)
select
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
  and not exists (select 1 from findings a join occurrences o on o.finding_id = a.id where a.merged_into is not null and a.merged_into = f.id and o.run_id = r.id);

-- name: OpenFindings :many
-- The findings of a project that are open: the lifecycle is open and the last occurrence was kept or unreviewed, as
-- finding_state says, as the summary counts them. It is a query of its own and no filter of RunAbsences: a
-- parameter that filtered its `shown` made the plan the connection settles on after a few calls much slower for the
-- graphs, which filter nothing, and the timing test of the graphs is what shows it.
select fs.id from finding_state fs
where fs.project_id = sqlc.arg(project_id)::uuid and fs.lifecycle = 'open' and fs.list in ('kept', 'unreviewed') and fs.merged_into is null;

-- name: RunCoverage :many
-- What the runs named reviewed of each file some finding of the project is in: one row for each profile and path
-- of a run, for RunAbsences' rows to be read with.
select r.number as run, rf.profile, rf.path, rf.status, rf.reason, rf.has_left, rf.has_gap, coalesce(rf.gap_reason, '')::text as gap_reason
from runs r
join run_files rf on rf.run_id = r.id
join (select distinct f.profile, f.file from findings f where f.project_id = sqlc.arg(project_id)::uuid) shown
    on shown.profile = rf.profile and shown.file = rf.path
where r.project_id = sqlc.arg(project_id)::uuid and r.status = 'read' and r.number = any(sqlc.arg(runs)::int[]);

-- name: AgeBins :one
-- The open undecided findings that are shown, in four bins of whole days since they were first seen.
with undecided as (
    select age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) as age
    from finding_state fs
    join projects p on p.id = fs.project_id
    where fs.lifecycle = 'open' and fs.list in ('kept', 'unreviewed') and fs.merged_into is null
      and effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) = 'undecided'
      and effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) = 'none'
      and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])) and (sqlc.arg(archived)::boolean or p.archived_at is null)
)
select
    (count(*) filter (where age <= 7))::int as days_0_7,
    (count(*) filter (where age between 8 and 30))::int as days_8_30,
    (count(*) filter (where age between 31 and 90))::int as days_31_90,
    (count(*) filter (where age >= 91))::int as days_91
from undecided;

-- name: FirstJudgements :many
-- For each week, Monday in UTC, from the time the caller names: the findings whose first judgement by a person
-- was made in it, and the median and the 90th percentile of the milliseconds from the finding being first
-- seen to that judgement. A first judgement is the earliest of a finding that is not set back to undecided; a
-- batch decision counts. A judgement dated before the finding was first seen counts as made at once: its time
-- is 0 ms.
with first_judgements as (
    select distinct on (d.finding_id)
        d.created_at, f.first_seen_at
    from decisions d
    join findings f on f.id = d.finding_id
    join projects p on p.id = f.project_id
    where d.axis = 'judgement' and d.decider_type = 'person' and d.value <> 'undecided' and f.merged_into is null
      and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])) and (sqlc.arg(archived)::boolean or p.archived_at is null)
    order by d.finding_id, d.created_at, d.id
)
select
    (date_trunc('week', fj.created_at at time zone 'UTC'))::date as week_start,
    count(*)::int as judged,
    percentile_cont(0.5) within group (order by greatest(0, extract(epoch from (fj.created_at - fj.first_seen_at)) * 1000))::float8 as median_ms,
    percentile_cont(0.9) within group (order by greatest(0, extract(epoch from (fj.created_at - fj.first_seen_at)) * 1000))::float8 as p90_ms
from first_judgements fj
where fj.created_at >= sqlc.arg(window_start)::timestamptz
group by 1
order by 1;

-- name: HeldByAgreement :many
-- The kept findings a person judged true, not exploitable or false, by how the panel's votes on the last
-- occurrence agreed: a vote that gave no answer, else all kept, one dissent, two or more.
with judged as (
    select
        fs.occurrence_id, fs.kept_votes, fs.total_votes,
        effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement
    from finding_state fs
    where fs.project_id = sqlc.arg(project_id)::uuid and fs.list = 'kept' and fs.judgement_decider = 'person' and fs.merged_into is null
), grouped as (
    select
        j.judgement,
        (case
            when exists (select 1 from votes v where v.occurrence_id = j.occurrence_id
                         and (v.error is not null or (v.failure is not null and v.failure <> 'null'::jsonb))) then 'a-vote-failed'
            when coalesce(j.total_votes, 0) - coalesce(j.kept_votes, 0) <= 0 then 'all-kept'
            when coalesce(j.total_votes, 0) - coalesce(j.kept_votes, 0) = 1 then 'one-dissent'
            else 'two-or-more-dissent' end)::text as key
    from judged j
    where j.judgement in ('true', 'not-exploitable', 'false')
)
select
    g.key,
    (count(*))::int as judged,
    (count(*) filter (where g.judgement in ('true', 'not-exploitable')))::int as held,
    (count(*) filter (where g.judgement = 'false'))::int as did_not_hold
from grouped g
group by g.key;

-- name: HeldByLevel :many
-- The same findings by the confidence their last occurrence was kept at.
select
    coalesce(fs.confidence, '')::text as key,
    (count(*))::int as judged,
    (count(*) filter (where j.judgement in ('true', 'not-exploitable')))::int as held,
    (count(*) filter (where j.judgement = 'false'))::int as did_not_hold
from finding_state fs
cross join lateral (select effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement) j
where fs.project_id = sqlc.arg(project_id)::uuid and fs.list = 'kept' and fs.judgement_decider = 'person' and fs.merged_into is null
  and j.judgement in ('true', 'not-exploitable', 'false')
group by fs.confidence;

-- name: HeldByProfile :many
-- The same findings by the profile that found them.
select
    fs.profile as key,
    (count(*))::int as judged,
    (count(*) filter (where j.judgement in ('true', 'not-exploitable')))::int as held,
    (count(*) filter (where j.judgement = 'false'))::int as did_not_hold
from finding_state fs
cross join lateral (select effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement) j
where fs.project_id = sqlc.arg(project_id)::uuid and fs.list = 'kept' and fs.judgement_decider = 'person' and fs.merged_into is null
  and j.judgement in ('true', 'not-exploitable', 'false')
group by fs.profile;

-- name: NotCountedHeld :one
-- The kept findings the held graph leaves out: those whose judgement is undecided, which a suppressed one is not counted of since
-- no one has to judge it, and those a rule or a model judged.
with kept as (
    select
        fs.judgement_decider,
        effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement,
        effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression
    from finding_state fs
    where fs.project_id = sqlc.arg(project_id)::uuid and fs.list = 'kept' and fs.merged_into is null
)
select
    (count(*) filter (where judgement = 'undecided' and suppression = 'none'))::int as undecided,
    (count(*) filter (where judgement <> 'undecided' and judgement_decider is distinct from 'person'))::int as not_by_a_person
from kept;

-- name: AttentionRuns :many
-- The runs that want a person's eyes, of the projects the caller holds or the one a request names: those that were
-- refused, with the problem's title; those stored unread, with the release they name; and each project's last
-- run that was read when its result lists a gap, with the reason of the first. At most 8 of each kind, which
-- is as many as the list shows of any, by project name and then the newest run first.
(
    select 'run-refused'::text as kind, p.slug, p.name, r.number, r.quorum_version as version,
           coalesce(r.refusal ->> 'title', '')::text as reason, 0::int as gaps
    from runs r join projects p on p.id = r.project_id
    where r.status = 'refused'
      and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])) and (sqlc.arg(archived)::boolean or p.archived_at is null)
    order by p.name, p.slug, r.number desc
    limit 8
)
union all
(
    select 'run-stored-unread'::text, p.slug, p.name, r.number, r.quorum_version, ''::text, 0::int
    from runs r join projects p on p.id = r.project_id
    where r.status = 'stored-unread'
      and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])) and (sqlc.arg(archived)::boolean or p.archived_at is null)
    order by p.name, p.slug, r.number desc
    limit 8
)
union all
(
    select 'run-gaps'::text, p.slug, p.name, r.number, r.quorum_version,
           coalesce(r.meta #>> '{incomplete,0,reason}', '')::text, run_gaps(r.meta)
    from projects p
    join lateral (
        select * from runs where project_id = p.id and status = 'read' order by number desc limit 1
    ) r on true
    where run_gaps(r.meta) > 0
      and (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])) and (sqlc.arg(archived)::boolean or p.archived_at is null)
    order by p.name, p.slug
    limit 8
);

-- name: AttentionCounts :many
-- For each project the caller holds, or the one a request names: the number of its last run that was read, how many open
-- undecided findings that run found first, how many open undecided findings were first seen more than 30
-- days ago, and how many proposals wait for a person's answer. The two counts of findings are of the shown
-- findings that are not suppressed; the proposals are read once, for every project, and not once for each, and a proposal
-- whose new finding is suppressed waits for no one: the suppressed finding is work no one has to do.
select
    p.slug, p.name, lr.number as last_read_run,
    (count(fs.id) filter (where fs.first_run = lr.number))::int as new_undecided,
    (count(fs.id) filter (where age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) >= 31))::int as old_undecided,
    coalesce(max(waiting.proposals), 0)::int as proposals
from projects p
left join lateral (
    select coalesce(max(number), 0)::int as number from runs where project_id = p.id and status = 'read'
) lr on true
left join finding_state fs on fs.project_id = p.id and fs.lifecycle = 'open' and fs.list in ('kept', 'unreviewed') and fs.merged_into is null
    and effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) = 'undecided'
    and effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) = 'none'
left join (
    select mp.project_id, count(*) as proposals
    from match_proposals mp
    join finding_state made on made.id = mp.finding_id
    where mp.state = 'pending'
      and effective_suppression(made.suppression_value, made.suppression_expires_at, sqlc.arg(now)::timestamptz) = 'none'
    group by mp.project_id
) waiting on waiting.project_id = p.id
where (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])) and (sqlc.arg(archived)::boolean or p.archived_at is null)
group by p.id, p.slug, p.name, lr.number
order by p.name, p.slug;

-- name: ProposalCounts :one
-- How the proposals of a project, or of every project the caller holds that is not archived, stand: those a person confirmed, those they
-- split, and those that wait. A superseded proposal is none of them: no person answered it, and it waits for no one, and neither
-- does a proposal whose new finding is suppressed at the time the caller says it is.
select
    (count(*) filter (where mp.state = 'confirmed'))::int as confirmed,
    (count(*) filter (where mp.state = 'split'))::int as split,
    (count(*) filter (where mp.state = 'pending'
        and effective_suppression(made.suppression_value, made.suppression_expires_at, sqlc.arg(now)::timestamptz) = 'none'))::int as pending
from match_proposals mp
join finding_state made on made.id = mp.finding_id
join projects p on p.id = mp.project_id
where (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])) and (sqlc.arg(archived)::boolean or p.archived_at is null);

-- name: ProjectCountsAll :many
-- What the project list says of every project the caller holds, in one statement: how many findings are open and how many of
-- those undecided and not suppressed, the days the oldest of them has been seen, and the last run received, of any status.
-- A project with no run reads run 0, and one with no undecided finding reads no days: the columns are
-- never null, so the caller reads the counts to know.
select
    p.slug,
    coalesce(c.open, 0)::int as open,
    coalesce(c.undecided, 0)::int as undecided,
    coalesce(c.oldest_undecided_days, 0)::int as oldest_undecided_days,
    coalesce(lr.number, 0)::int as last_run, coalesce(lr.received_at, 'epoch'::timestamptz)::timestamptz as last_received_at,
    coalesce(lr.status, '')::text as last_status, run_gaps(lr.meta) as last_gaps
from projects p
left join (
    select
        s.project_id,
        count(*) as open,
        count(*) filter (where s.judgement = 'undecided' and s.suppression = 'none') as undecided,
        max(s.age) filter (where s.judgement = 'undecided' and s.suppression = 'none') as oldest_undecided_days
    from (
        select
            fs.project_id,
            effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) as judgement,
            effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression,
            age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) as age
        from finding_state fs
        where fs.lifecycle = 'open' and fs.list in ('kept', 'unreviewed') and fs.merged_into is null
          and (sqlc.arg(all_projects)::boolean or fs.project_id = any(sqlc.arg(projects)::uuid[]))
    ) s
    group by s.project_id
) c on c.project_id = p.id
left join lateral (
    select number, received_at, status, meta from runs where project_id = p.id order by number desc limit 1
) lr on true
where sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[])
order by p.slug;
