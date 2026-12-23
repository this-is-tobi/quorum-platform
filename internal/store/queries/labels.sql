-- name: LabelQueue :one
-- The findings of a project that a person has still to answer: which comes next, how many are left, how many they answered, and
-- how many a public view's run saw last, which is in no queue since it withholds what was discarded.
--
-- A finding is in the queue when its last run is a full result, it was merged into none, and the person neither answered it nor
-- decided anything on it, or on a finding merged into it: a person decides from the finding's page or the queue, which show the
-- verdict. The order is that of the findings' ids, which are random and tell nothing: the same for everyone, so that two people
-- meet on the same findings. The next is the first after the one named, and past the last the first again. It is the nil id when
-- none is left.
with pool as (
    select f.id, r.view = 'full' as whole
    from findings f
    join projects p on p.id = f.project_id
    join runs r on r.project_id = f.project_id and r.number = f.last_run
    where f.project_id = sqlc.arg(project)::uuid and f.merged_into is null and p.archived_at is null
), seen as (
    select coalesce(f.merged_into, f.id) as id
    from label_answers a join findings f on f.id = a.finding_id
    where f.project_id = sqlc.arg(project)::uuid and a.person_id = sqlc.arg(person)::uuid
    union
    select coalesce(f.merged_into, f.id)
    from decisions d join findings f on f.id = d.finding_id
    where f.project_id = sqlc.arg(project)::uuid and d.decider_type = 'person' and d.decider_id = sqlc.arg(person)::uuid
), waiting as (
    select pool.id from pool where pool.whole and not exists (select 1 from seen where seen.id = pool.id)
)
select
    coalesce((select w.id from waiting w
              order by (sqlc.narg(after)::uuid is not null and w.id <= sqlc.narg(after)::uuid), w.id limit 1),
             '00000000-0000-0000-0000-000000000000'::uuid)::uuid as next,
    (select count(*) from waiting)::int as remaining,
    (select count(*) from label_answers a join findings f on f.id = a.finding_id
     where f.project_id = sqlc.arg(project)::uuid and a.person_id = sqlc.arg(person)::uuid and a.stage = 'blind')::int as answered,
    (select count(*) from pool where not pool.whole)::int as public_views;

-- name: LabelItem :one
-- What a person is sent of a finding before they answer: the claim of its last occurrence and the code it cites, and nothing of
-- what the panel or a person said of it. What is not read here cannot be sent by mistake, which a test holds: it reads this
-- query's own text. The occurrence is the finding's own of its last run or, where the run holds none, its alias's, as
-- finding_state reads it.
select
    f.id as finding, o.id as occurrence, f.profile, f.category, o.rule, o.summary, f.file, o.line, o.evidence, o.evidence_row,
    coalesce(o.related_code -> 'excerpts', '[]'::jsonb)::jsonb as related_code,
    r.provenance, r.claims,
    coalesce(r.source ->> 'kind', '')::text as source_kind,
    coalesce(r.source ->> 'head', '')::text as head,
    coalesce(r.source ->> 'commit', '')::text as source_commit
from findings f
join runs r on r.project_id = f.project_id and r.number = f.last_run
join lateral (
    select ao.id, ao.rule, ao.summary, ao.line, ao.evidence, ao.evidence_row, ao.related_code
    from occurrences ao join findings a on a.id = ao.finding_id
    where ao.run_id = r.id and (a.id = f.id or a.merged_into = f.id)
    order by (a.id = f.id) desc, a.number
    limit 1
) o on true
where f.id = sqlc.arg(finding)::uuid;

-- name: LabelledOccurrence :one
-- The occurrence an answer names, of a run of the project that was a full result, and the finding it is of: the one it was merged
-- into, when it was. With what the panel said of it, which the answer to the person's answer holds. No row for any other.
select o.id, c.id as finding, c.number, r.number as run, o.list, o.confidence
from occurrences o
join runs r on r.id = o.run_id
join findings f on f.id = o.finding_id
join findings c on c.id = coalesce(f.merged_into, f.id)
where o.id = sqlc.arg(occurrence)::uuid and r.project_id = sqlc.arg(project)::uuid and r.view = 'full';

-- name: BlindAnswer :one
-- The first answer a person gave of a finding or of one merged into it. No row when they gave none.
select a.finding_id, a.occurrence_id
from label_answers a join findings f on f.id = a.finding_id
where a.person_id = sqlc.arg(person)::uuid and a.stage = 'blind' and (f.id = sqlc.arg(finding)::uuid or f.merged_into = sqlc.arg(finding)::uuid)
order by a.created_at, a.id
limit 1;

-- name: PersonDecided :one
-- Whether a person decided anything on a finding or on one merged into it, which they did where the verdict is shown.
select exists (
    select 1 from decisions d join findings f on f.id = d.finding_id
    where d.decider_type = 'person' and d.decider_id = sqlc.arg(person)::uuid
      and (f.id = sqlc.arg(finding)::uuid or f.merged_into = sqlc.arg(finding)::uuid)
);

-- name: InsertLabelAnswer :one
-- A person's answer. It is never changed: a second one of the same stage meets the unique key and writes nothing, so that no row
-- comes back.
insert into label_answers (org_id, finding_id, occurrence_id, person_id, stage, answer, answer_ms, created_at)
values (app_org(), $1, $2, $3, $4, $5, sqlc.narg(answer_ms), $6)
on conflict do nothing
returning id;

-- name: LabelWords :many
-- What people said of whether the claims of a project are true, finding by finding: every answer they gave, and the judgement that
-- holds when a person made it. What was said of a finding merged into another counts for that one, and said_of keeps which it was.
-- Only true and false are read of the judgements: one of not exploitable is no word, so that one that expired is none either.
with said as (
    select coalesce(f.merged_into, f.id) as finding, f.id as said_of, a.id, a.person_id as person, a.stage, a.answer, a.created_at as at
    from label_answers a join findings f on f.id = a.finding_id
    where f.project_id = sqlc.arg(project)::uuid
    union all
    select coalesce(f.merged_into, f.id), f.id, d.id, d.decider_id, 'judged', d.value, d.created_at
    from decisions d join findings f on f.id = d.finding_id
    where f.project_id = sqlc.arg(project)::uuid and d.axis = 'judgement' and d.decider_type = 'person' and d.value in ('true', 'false')
      and not exists (select 1 from decisions s where s.supersedes = d.id)
)
select finding::uuid as finding, said_of::uuid as said_of, id::uuid as id, person::uuid as person, stage::text as stage, answer::text as answer, at::timestamptz as at
from said
order by finding, at, id;
