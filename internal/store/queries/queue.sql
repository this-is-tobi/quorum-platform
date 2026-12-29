-- name: QueueRows :many
-- The findings the queue is asked for, one row each, in the order of the sort. A finding is read as finding_state
-- says: its last occurrence, and the judgement and the lifecycle that no decision follows; a not exploitable
-- judgement whose time has come is read as undecided, at the time the caller says it is.
--
-- The scope is a project (its id), every active project (neither a project nor a slug), or the project a slug
-- names, archived or not: the queue across projects leaves archived projects out unless its filter names one. It is never more
-- than the projects the caller holds: every one, or those listed, and none for a caller that names neither.
-- The filter is the caller's: the status and the judgement, either of which may be all; a profile, empty for
-- all; part of the file's path; the folder the file sits in, as folder_of says it, empty for every one; the words
-- of free text, each of which the finding's file, category, rule, function or summary holds; the list, which is
-- empty for the kept and the unreviewed findings, all, or one of the three; the level, empty for any, high, medium
-- or low for a kept finding of that confidence, or unreviewed; the findings a run holds an occurrence of; the
-- findings a run found first; and the finding's age in whole days, from and to, either of which may be none.
-- QueueCounts reads the same filter, and says the same of each finding, which a test holds.
--
-- The suppression is none, which keeps the findings whose suppression does not hold now, suppressed, which keeps the findings
-- whose does, or all. A suppression holds until the time it expires at, which a finding reads as the time the caller says it is:
-- a finding whose suppression has expired is listed as one that was never suppressed.
--
-- The sort is level (rank, then the most recently seen), first-seen (the oldest first), last-seen (the most
-- recently seen first) or file (path, line, and across projects by project first); each ends in the number. Each
-- finding has one tuple of keys, all ascending: k1, the rank for level and else 0; k2, the negated microseconds
-- of the last time it was seen for level and last-seen, the microseconds of the first time for first-seen and
-- else 0; k_project, the project's slug for file and else empty, so that a list that heads each file with its
-- name names no file twice; k3, the path for file, in byte order, and else empty; k4, the line for file and else
-- 0; and k5, the number. In the other three sorts two projects may hold findings alike in all of these, since
-- each project numbers its own: the slug is the last key, which breaks that tie. A project's own queue holds
-- both of its slug's keys constant. A number picks one finding, whatever else is asked of it. The cursor is the
-- keys of the last row of the page before, and the page has at most the limit's rows.
--
-- An alias, a finding a confirmed proposal merged into another, is in no queue: the findings are those that are merged
-- into none, but for the one a number picks, which is how the page of an alias is read. A finding a run holds an
-- occurrence of is also one whose alias the run holds an occurrence of. The identity, empty or proposed, keeps the
-- findings with a pending proposal, on either side of it.
with base as (
    select
        fs.id, fs.number, fs.profile, fs.file, fs.category, fs.last_seen_at, fs.fingerprint, fs.function, fs.first_run, fs.last_run, fs.occurrences,
        fs.first_seen_at,
        fs.occurrence_id, fs.list, fs.line, fs.rule, fs.summary, fs.confidence, fs.kept_votes, fs.total_votes, fs.rank,
        fs.judgement_id, fs.judgement, fs.judgement_reason, fs.judgement_locations,
        fs.judgement_expires_at, fs.lifecycle_id,
        p.slug as project_slug, p.name as project_name,
        coalesce(fs.judgement = 'not-exploitable' and fs.judgement_expires_at <= sqlc.arg(now)::timestamptz, false)::boolean as judgement_expired,
        fs.lifecycle,
        fs.suppression_value, fs.suppression_expires_at,
        coalesce(fs.suppression_value = 'suppressed' and fs.suppression_expires_at <= sqlc.arg(now)::timestamptz, false)::boolean as suppression_expired,
        effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression,
        (sqlc.arg(status)::text = 'all' or fs.lifecycle = sqlc.arg(status)::text)
        and (sqlc.arg(judgement)::text = 'all'
             or effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) = sqlc.arg(judgement)::text)
        and (sqlc.arg(profile)::text = '' or fs.profile = sqlc.arg(profile)::text)
        and (sqlc.arg(file)::text = '' or strpos(lower(fs.file), lower(sqlc.arg(file)::text)) > 0)
        and (sqlc.arg(folder)::text = '' or folder_of(fs.file) = sqlc.arg(folder)::text)
        and not exists (select 1 from unnest(sqlc.arg(texts)::text[]) as t(word)
                        where strpos(lower(concat_ws(' ', fs.file, fs.category, fs.rule, fs.function, fs.summary)), lower(t.word)) = 0)
        and (case sqlc.arg(level)::text when '' then true when 'unreviewed' then fs.list = 'unreviewed'
             else fs.list = 'kept' and fs.confidence = sqlc.arg(level)::text end)
        and (sqlc.narg(run)::int is null or exists (
             select 1 from occurrences o2 join runs r2 on r2.id = o2.run_id
             where o2.finding_id = fs.id and r2.number = sqlc.narg(run)::int)
             or exists (
             select 1 from findings a2 join occurrences o2 on o2.finding_id = a2.id join runs r2 on r2.id = o2.run_id
             where a2.merged_into is not null and a2.merged_into = fs.id and r2.number = sqlc.narg(run)::int))
        and (sqlc.narg(new_in)::int is null or fs.first_run = sqlc.narg(new_in)::int)
        and (sqlc.narg(age_from)::int is null or age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) >= sqlc.narg(age_from)::int)
        and (sqlc.narg(age_to)::int is null or age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) <= sqlc.narg(age_to)::int)
        and (sqlc.arg(identity)::text = '' or fs.id in (
             select mp.finding_id from match_proposals mp where mp.state = 'pending'
             union select mp.candidate_id from match_proposals mp where mp.state = 'pending')) as matched_aside,
        (case sqlc.arg(list)::text when '' then fs.list <> 'discarded' when 'all' then true else fs.list = sqlc.arg(list)::text end) as listed,
        (case sqlc.arg(sort)::text when 'level' then fs.rank else 0 end)::int as k1,
        (case sqlc.arg(sort)::text
             when 'level' then -round(extract(epoch from fs.last_seen_at) * 1000000)
             when 'last-seen' then -round(extract(epoch from fs.last_seen_at) * 1000000)
             when 'first-seen' then round(extract(epoch from fs.first_seen_at) * 1000000)
             else 0 end)::bigint as k2,
        (case sqlc.arg(sort)::text when 'file' then p.slug else '' end)::text collate "C" as k_project,
        (case sqlc.arg(sort)::text when 'file' then fs.file else '' end)::text collate "C" as k3,
        (case sqlc.arg(sort)::text when 'file' then coalesce(fs.line, 0) else 0 end)::int as k4
    from finding_state fs
    join projects p on p.id = fs.project_id
    where (sqlc.arg(all_projects)::boolean or fs.project_id = any(sqlc.arg(projects)::uuid[]))
      and (sqlc.narg(project_id)::uuid is null or fs.project_id = sqlc.narg(project_id)::uuid)
      and (sqlc.narg(project_slug)::text is null or p.slug = sqlc.narg(project_slug)::text)
      and (sqlc.narg(project_id)::uuid is not null or sqlc.narg(project_slug)::text is not null or p.archived_at is null)
      and (fs.merged_into is null or fs.number = sqlc.narg(number)::int)
), m as (
    select base.*,
        base.matched_aside and (case sqlc.arg(suppression)::text when 'all' then true when 'suppressed' then base.suppression = 'suppressed'
                                else base.suppression = 'none' end) as matched
    from base
)
select
    m.id, m.number, m.profile, m.file, m.category, m.last_seen_at, m.fingerprint, m.function, m.first_run, m.last_run, m.occurrences,
    m.first_seen_at, m.project_slug, m.project_name,
    m.list, m.line, m.rule, m.summary, m.confidence,
    m.kept_votes, m.total_votes, m.rank,
    m.k1, m.k2, m.k3::text as k3, m.k4,
    coalesce(m.judgement, '')::text as judgement, m.judgement_reason, m.judgement_locations, m.judgement_expires_at,
    m.judgement_expired, m.lifecycle,
    m.suppression_value, m.suppression_expires_at, m.suppression_expired,
    coalesce(m.judgement_id, '00000000-0000-0000-0000-000000000000'::uuid) as judgement_decision,
    coalesce(m.lifecycle_id, '00000000-0000-0000-0000-000000000000'::uuid) as lifecycle_decision,
    (select coalesce(jsonb_agg(jsonb_build_object('lens', v.lens, 'keep', v.keep, 'error', v.error, 'failure', v.failure)
                              order by v.position), '[]'::jsonb)
     from votes v where v.occurrence_id = m.occurrence_id)::jsonb as votes
from m
where (sqlc.narg(number)::int is null or m.number = sqlc.narg(number)::int)
  and m.matched and m.listed
  and (sqlc.narg(after_k1)::int is null
       or (m.k1, m.k2, m.k_project, m.k3, m.k4, m.number, m.project_slug collate "C")
          > (sqlc.narg(after_k1)::int, sqlc.narg(after_k2)::bigint,
             (case sqlc.arg(sort)::text when 'file' then sqlc.narg(after_slug)::text else '' end) collate "C",
             sqlc.narg(after_k3)::text collate "C", sqlc.narg(after_k4)::int, sqlc.narg(after_k5)::int,
             sqlc.narg(after_slug)::text collate "C"))
order by m.k1, m.k2, m.k_project collate "C", m.k3 collate "C", m.k4, m.number, m.project_slug collate "C"
limit sqlc.arg(row_limit)::int;

-- name: QueueCounts :one
-- What the queue says under its table, for the same scope and filter as the rows: how many findings the scope
-- holds, how many the filter shows, how many discarded findings the list it asks for hides, which are
-- those the rest of the filter keeps, and how many suppressed findings the suppression it asks for hides: those the
-- rest of the filter keeps and the list shows, whose suppression holds now, none for a filter that asks for them. A
-- finding is read here as QueueRows reads it.
--
-- And, when the caller names a number, where that finding stands in the same order, as the sort keys read it
-- (without the project's, which is the same for every finding of the one project this is asked of):
-- the finding before it and the finding after it among those the filter shows, and its place from 1 when the
-- filter shows it. The finding may be one the filter does not show (one just judged out of the list it was
-- read in): its neighbours are those around the place it would hold. The number is the project's, so the
-- scope must be one. Each of the three is 0 when there is none, since no finding is numbered 0 and no place is. An alias is
-- in no count and in no place, as in no queue: the place of an alias is none.
with base as (
    select
        fs.number, fs.list,
        effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(now)::timestamptz) as suppression,
        (sqlc.arg(status)::text = 'all' or fs.lifecycle = sqlc.arg(status)::text)
        and (sqlc.arg(judgement)::text = 'all'
             or effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(now)::timestamptz) = sqlc.arg(judgement)::text)
        and (sqlc.arg(profile)::text = '' or fs.profile = sqlc.arg(profile)::text)
        and (sqlc.arg(file)::text = '' or strpos(lower(fs.file), lower(sqlc.arg(file)::text)) > 0)
        and (sqlc.arg(folder)::text = '' or folder_of(fs.file) = sqlc.arg(folder)::text)
        and not exists (select 1 from unnest(sqlc.arg(texts)::text[]) as t(word)
                        where strpos(lower(concat_ws(' ', fs.file, fs.category, fs.rule, fs.function, fs.summary)), lower(t.word)) = 0)
        and (case sqlc.arg(level)::text when '' then true when 'unreviewed' then fs.list = 'unreviewed'
             else fs.list = 'kept' and fs.confidence = sqlc.arg(level)::text end)
        and (sqlc.narg(run)::int is null or exists (
             select 1 from occurrences o2 join runs r2 on r2.id = o2.run_id
             where o2.finding_id = fs.id and r2.number = sqlc.narg(run)::int)
             or exists (
             select 1 from findings a2 join occurrences o2 on o2.finding_id = a2.id join runs r2 on r2.id = o2.run_id
             where a2.merged_into is not null and a2.merged_into = fs.id and r2.number = sqlc.narg(run)::int))
        and (sqlc.narg(new_in)::int is null or fs.first_run = sqlc.narg(new_in)::int)
        and (sqlc.narg(age_from)::int is null or age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) >= sqlc.narg(age_from)::int)
        and (sqlc.narg(age_to)::int is null or age_days(fs.first_seen_at, sqlc.arg(now)::timestamptz) <= sqlc.narg(age_to)::int)
        and (sqlc.arg(identity)::text = '' or fs.id in (
             select mp.finding_id from match_proposals mp where mp.state = 'pending'
             union select mp.candidate_id from match_proposals mp where mp.state = 'pending')) as matched_aside,
        (case sqlc.arg(list)::text when '' then fs.list <> 'discarded' when 'all' then true else fs.list = sqlc.arg(list)::text end) as listed,
        (case sqlc.arg(sort)::text when 'level' then fs.rank else 0 end)::int as k1,
        (case sqlc.arg(sort)::text
             when 'level' then -round(extract(epoch from fs.last_seen_at) * 1000000)
             when 'last-seen' then -round(extract(epoch from fs.last_seen_at) * 1000000)
             when 'first-seen' then round(extract(epoch from fs.first_seen_at) * 1000000)
             else 0 end)::bigint as k2,
        (case sqlc.arg(sort)::text when 'file' then fs.file else '' end)::text collate "C" as k3,
        (case sqlc.arg(sort)::text when 'file' then coalesce(fs.line, 0) else 0 end)::int as k4
    from finding_state fs
    join projects p on p.id = fs.project_id
    where (sqlc.arg(all_projects)::boolean or fs.project_id = any(sqlc.arg(projects)::uuid[]))
      and (sqlc.narg(project_id)::uuid is null or fs.project_id = sqlc.narg(project_id)::uuid)
      and (sqlc.narg(project_slug)::text is null or p.slug = sqlc.narg(project_slug)::text)
      and (sqlc.narg(project_id)::uuid is not null or sqlc.narg(project_slug)::text is not null or p.archived_at is null)
      and fs.merged_into is null
), m as (
    select base.*,
        base.matched_aside and (case sqlc.arg(suppression)::text when 'all' then true when 'suppressed' then base.suppression = 'suppressed'
                                else base.suppression = 'none' end) as matched
    from base
), shown as (
    select * from m where matched and listed
), me as (
    select * from m where m.number = sqlc.narg(number)::int
)
select
    (select count(*) from m)::int as total,
    (select count(*) from shown)::int as shown,
    (select count(*) from m where matched and not listed and list = 'discarded')::int as discarded_hidden,
    (select count(*) from m where matched_aside and listed and not matched and suppression = 'suppressed')::int as hidden_suppressed,
    coalesce((select s.number from shown s, me
     where (s.k1, s.k2, s.k3, s.k4, s.number) < (me.k1, me.k2, me.k3, me.k4, me.number)
     order by s.k1 desc, s.k2 desc, s.k3 collate "C" desc, s.k4 desc, s.number desc limit 1), 0)::int as previous,
    coalesce((select s.number from shown s, me
     where (s.k1, s.k2, s.k3, s.k4, s.number) > (me.k1, me.k2, me.k3, me.k4, me.number)
     order by s.k1, s.k2, s.k3 collate "C", s.k4, s.number limit 1), 0)::int as next,
    coalesce((select case when me.matched and me.listed
                          then (select count(*) from shown s where (s.k1, s.k2, s.k3, s.k4, s.number) <= (me.k1, me.k2, me.k3, me.k4, me.number))
                     end
              from me), 0)::int as position;

-- name: QueueReadRuns :one
-- How many runs were read in the queue's scope, as QueueRows reads the scope: a project's, or every active
-- project's, or the project a slug names, and never more than the projects the caller holds.
select count(*)::int as read_runs
from runs r
join projects p on p.id = r.project_id
where r.status = 'read'
  and (sqlc.arg(all_projects)::boolean or r.project_id = any(sqlc.arg(projects)::uuid[]))
  and (sqlc.narg(project_id)::uuid is null or r.project_id = sqlc.narg(project_id)::uuid)
  and (sqlc.narg(project_slug)::text is null or p.slug = sqlc.narg(project_slug)::text)
  and (sqlc.narg(project_id)::uuid is not null or sqlc.narg(project_slug)::text is not null or p.archived_at is null);

-- name: QueueLastRun :one
-- The latest run of a project that was read: its number, its view and the commit its review's diff ended
-- at, when its source names one.
select number, view, coalesce(source ->> 'head', '')::text as head
from runs where project_id = $1 and status = 'read' order by number desc limit 1;

-- name: FindingOccurrence :one
-- The occurrence of a finding in the run the caller names, or in the last run that found it when none is
-- named, as it was stored; no row when the named run holds none. With what the page needs of the run: its
-- number and digest, its view, the commit its diff ended at, the profile's failOn, the run's related-code
-- summary, and what a link to the file on the forge is built from: the run's provenance and claims, and the
-- kind of its source and the commit of one that lists paths. A finding's occurrence of a run is its own or, where the run
-- holds none, the one of its alias the run found (the lowest numbered, when it found several): no occurrence moves when a
-- finding is merged into another.
select
    o.id, o.list, o.verdict_id, o.line, o.cited_line, o.category, o.rule, o.summary, o.evidence, o.evidence_row,
    o.quote_matched, o.found_by, o.test_coverage, o.kept_votes, o.total_votes, o.confidence, o.related_code, o.function,
    r.number as run, r.digest, r.view, r.provenance, r.claims,
    coalesce(r.source ->> 'head', '')::text as head,
    coalesce(r.source ->> 'kind', '')::text as source_kind,
    coalesce(r.source ->> 'commit', '')::text as source_commit,
    coalesce(r.meta #>> array['profiles', f.profile, 'failOn'], '')::text as fail_on,
    (r.meta -> 'relatedCode')::jsonb as run_related_code
from findings f
join runs r on r.project_id = f.project_id and r.number = coalesce(sqlc.narg(run)::int, f.last_run)
join lateral (
    select ao.* from occurrences ao join findings a on a.id = ao.finding_id
    where ao.run_id = r.id and (a.id = f.id or a.merged_into = f.id)
    order by (a.id = f.id) desc, a.number
    limit 1
) o on true
where f.id = sqlc.arg(finding)::uuid;

-- name: OccurrenceVotes :many
-- The votes behind an occurrence, in the order the result gives them.
select lens, keep, reasoning, error, failure, related_code, quotes_related_code
from votes where occurrence_id = $1 order by position;
