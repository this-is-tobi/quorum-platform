-- name: ExportedProject :one
-- What a file of a project's findings says of the project: its default branch, how many of its runs were read, how many of those
-- are public views, which withhold what their panel discarded, and the release of quorum that wrote the newest.
select
    p.default_branch,
    count(r.id)::int as runs,
    (count(r.id) filter (where r.view = 'public'))::int as public_views,
    coalesce((array_agg(r.quorum_version order by r.number desc) filter (where r.id is not null))[1], '')::text as quorum_version
from projects p
left join runs r on r.project_id = p.id and r.status = 'read'
where p.id = $1
group by p.id;

-- name: ExportedFindings :one
-- Which findings of a project a file of them holds, the highest level first and then the last seen, as many as the caller has room
-- for, with the level of each and their profiles; and how many it leaves out: those that people set aside, unless they are asked
-- for, then those whose file is no place in a repository. in_all counts those with room or without.
--
-- A finding is one merged into none, whose lifecycle is open and whose last occurrence was kept or unreviewed, or discarded and
-- judged true by a person since. One is set aside when its judgement is false or not exploitable at the time given, or when it is
-- suppressed then. Its file is a place when no segment of the path is empty, a dot or two.
--
-- The level is quorum's: 0, an error, for a kept finding that fails its profile in the run it was last seen in, 2, a note, for
-- another of low confidence, and else 1, a warning. A profile whose level the run does not hold fails at high, unless it is advisory.
with gates as materialized (
    select r.number as run, g.key as profile,
        case when g.value ->> 'failOn' in ('high', 'medium', 'low', 'none') then g.value ->> 'failOn'
             when g.value ->> 'gating' = 'false' then 'none'
             else 'high' end as fail_on
    from runs r
    cross join lateral jsonb_each(r.meta -> 'profiles') as g(key, value)
    where r.project_id = sqlc.arg(project)::uuid
      and r.number in (select f.last_run from findings f where f.project_id = sqlc.arg(project)::uuid and f.merged_into is null)
), listed as (
    select fs.id, fs.number, fs.profile, fs.last_seen_at,
        (effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(at)::timestamptz) in ('false', 'not-exploitable')
            or effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(at)::timestamptz) = 'suppressed') as set_aside,
        fs.file !~ '(^|/)\.{0,2}(/|$)' as placed,
        case when fs.list = 'kept' and fs.rank <= (case coalesce(g.fail_on, 'high') when 'high' then 0 when 'medium' then 1 when 'low' then 2 else -1 end) then 0
             when fs.list = 'kept' and fs.rank = 2 then 2
             else 1 end as level
    from finding_state fs
    left join gates g on g.run = fs.last_run and g.profile = fs.profile
    where fs.project_id = sqlc.arg(project)::uuid and fs.merged_into is null and fs.lifecycle = 'open'
      and (fs.list <> 'discarded' or effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(at)::timestamptz) = 'true')
), held as (
    select l.id, l.profile, l.level, row_number() over (order by l.level, l.last_seen_at desc, l.number desc) as place
    from listed l
    where l.placed and (sqlc.arg(suppressed)::boolean or not l.set_aside)
)
select
    (select count(*) from listed l where l.set_aside and not sqlc.arg(suppressed)::boolean)::int as set_aside,
    (select count(*) from listed l where not l.placed and (sqlc.arg(suppressed)::boolean or not l.set_aside))::int as no_place,
    count(h.id)::int as in_all,
    coalesce(array_agg(h.id order by h.place) filter (where h.place <= sqlc.arg(room)::int), '{}')::uuid[] as findings,
    coalesce(array_agg(h.level order by h.place) filter (where h.place <= sqlc.arg(room)::int), '{}')::int[] as levels,
    coalesce(array_agg(distinct h.profile) filter (where h.place <= sqlc.arg(room)::int), '{}')::text[] as profiles
from held h;

-- name: ExportedGates :many
-- The level each of the profiles named fails a run at, as the newest run that found something of it says, read as ExportedFindings
-- reads each finding's own.
select f.profile,
    (case when r.meta -> 'profiles' -> f.profile ->> 'failOn' in ('high', 'medium', 'low', 'none') then r.meta -> 'profiles' -> f.profile ->> 'failOn'
          when r.meta -> 'profiles' -> f.profile ->> 'gating' = 'false' then 'none'
          else 'high' end)::text as fail_on
from (
    select profile, max(last_run) as run from findings
    where project_id = sqlc.arg(project)::uuid and profile = any(sqlc.arg(profiles)::text[])
    group by profile
) f
join runs r on r.project_id = sqlc.arg(project)::uuid and r.number = f.run;

-- name: ExportedResults :many
-- What a file says of each of the findings named, in the order they are named in: the claim of the last occurrence, the row of code
-- it cites, how the lenses voted, and what people decided that holds at the time given, with the notes they left. The voters'
-- reasoning and who decided are not read: a file that leaves the platform holds neither. The findings are filtered by and not joined
-- to a list of rows, which a plan made before the tables were analyzed compares with every finding of the project.
select
    fs.number, fs.fingerprint, fs.profile, fs.file, fs.first_run, fs.list,
    coalesce(fs.confidence, '')::text as confidence,
    coalesce(o.category, fs.category)::text as category,
    coalesce(o.rule, '')::text as rule,
    o.summary,
    coalesce(o.line, 0)::int as line,
    (case when o.evidence_row >= 0 then split_part(o.evidence, E'\n', o.evidence_row + 1) else '' end)::text as cited,
    coalesce(o.kept_votes, 0)::int as kept_votes,
    coalesce(o.total_votes, 0)::int as total_votes,
    (case when o.found_by ->> 'kind' = 'scanner' then o.found_by ->> 'scanner' else '' end)::text as scanner,
    (case when o.found_by ->> 'kind' = 'scanner' then o.found_by ->> 'ruleId' else '' end)::text as scanner_rule,
    coalesce(vs.votes, '[]'::jsonb)::jsonb as votes,
    effective_judgement(fs.judgement, fs.judgement_expires_at, sqlc.arg(at)::timestamptz) as judgement,
    coalesce(j.reason, '')::text as judgement_reason,
    coalesce(j.note, '')::text as judgement_note,
    effective_suppression(fs.suppression_value, fs.suppression_expires_at, sqlc.arg(at)::timestamptz) as suppression,
    coalesce(s.note, '')::text as suppression_note
from finding_state fs
join occurrences o on o.id = fs.occurrence_id
left join decisions j on j.id = fs.judgement_id
left join decisions s on s.id = fs.suppression_id
left join lateral (
    select jsonb_agg(jsonb_strip_nulls(jsonb_build_object('lens', v.lens, 'keep', v.keep, 'failure',
        case when v.failure is not null and v.failure <> 'null'::jsonb then coalesce(v.failure ->> 'kind', 'unknown')
             when v.error is not null then 'unknown' end)) order by v.position) as votes
    from votes v
    where v.occurrence_id = o.id
) vs on true
where fs.id = any(sqlc.arg(findings)::uuid[])
order by array_position(sqlc.arg(findings)::uuid[], fs.id);
