-- name: FindingIDByNumber :one
-- The finding of a project that a route's path names by its number.
select id from findings where project_id = $1 and number = $2;

-- name: CurrentDecision :one
-- The decision that holds one axis of a finding now: the one no other decision follows. Each axis is
-- one chain, since a decision is followed by at most one and a chain has one first decision, so
-- there is at most one. The decider is the name the person signed in under, or their subject when the
-- provider gave no name.
select d.id, d.axis, d.value, d.reason, d.locations, d.note, d.created_at, d.expires_at, d.supersedes,
       coalesce(nullif(p.name, ''), p.subject, '')::text as decider
from decisions d
left join principals p on p.id = d.decider_id
where d.finding_id = $1 and d.axis = $2 and not exists (select 1 from decisions s where s.supersedes = d.id);

-- name: InsertDecision :one
-- A person's decision, with what they were shown and how long they took. It is the only write a
-- decision ever has: a decision is never updated, and the one it follows is not touched. A decision
-- that follows one that another decision follows already, or that is the first of an axis which has
-- one, meets a unique key and writes nothing, so that no row comes back: that is the person who
-- decided second.
insert into decisions (org_id, finding_id, axis, value, reason, locations, note, decider_type, decider_id,
                       evidence, created_at, expires_at, supersedes, decision_ms)
values (app_org(), $1, $2, $3, sqlc.narg(reason), sqlc.narg(locations), sqlc.narg(note), 'person', $4,
        $5, $6, sqlc.narg(expires_at), sqlc.narg(supersedes), sqlc.narg(decision_ms))
on conflict do nothing
returning id;

-- name: FindingDecisions :many
-- Every decision of a finding on both axes, the newest first, with the name of the person who made it.
select d.id, d.axis, d.value, d.reason, d.locations, d.note, d.created_at, d.expires_at, d.supersedes,
       coalesce(nullif(p.name, ''), p.subject, '')::text as decider
from decisions d
left join principals p on p.id = d.decider_id
where d.finding_id = $1
order by d.created_at desc, d.id;
