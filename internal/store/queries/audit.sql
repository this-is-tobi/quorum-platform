-- name: LockAuditChain :exec
-- Holds the end of the organization's chain until the transaction ends, so that the entries of two acts are written one after the
-- other. Every act takes it last, after the rows it locks, so that no two acts wait for each other.
select pg_advisory_xact_lock(hashtextextended('quorum-platform audit chain ' || app_org()::text, 0));

-- name: LastAuditEntry :one
-- The entry the next one follows.
select seq, hash from audit_entries order by seq desc limit 1;

-- name: AppendAuditEntry :exec
insert into audit_entries (org_id, seq, at, actor_type, actor_id, action, object_type, object_id, project_id, detail, prev_hash, hash)
values (app_org(), $1, $2, $3, sqlc.narg(actor_id), $4, $5, $6, sqlc.narg(project_id), $7, $8, $9);

-- name: ReadAuditChain :many
-- The chain in its order, from the entry after the one named.
select seq, at, actor_type, actor_id, action, object_type, object_id, project_id, detail, prev_hash, hash
from audit_entries
where seq > sqlc.arg(after)
order by seq
limit sqlc.arg(page);

-- name: TryAuditCheck :one
-- Whether this transaction is the one that checks the chain now: another replica's holds the lock until its check is kept. No
-- act takes it, so that none waits for a check.
select pg_try_advisory_xact_lock(hashtextextended('quorum-platform audit check ' || app_org()::text, 0));

-- name: LastAuditCheck :one
select at, last_seq, broken_seq, why from audit_checks order by at desc limit 1;

-- name: LastWholeAuditCheck :one
-- Where the last check that found the chain whole ended.
select last_seq, last_hash from audit_checks where why is null order by last_seq desc limit 1;

-- name: RecordAuditCheck :exec
insert into audit_checks (org_id, at, last_seq, last_hash, broken_seq, why, took_ms)
values (app_org(), $1, $2, $3, sqlc.narg(broken_seq), sqlc.narg(why), $4);

-- name: ListAuditEntries :many
-- The trail from its end, before the entry named, with the names that what each entry holds the ids of have now. An entry refers
-- to no table, so an id whose row is gone, or that is none, has no name. A person is asked for as who acted, as what was acted
-- on and as whom the detail names.
select e.seq, e.at, e.actor_type, e.actor_id, e.action, e.object_type, e.object_id, e.project_id, e.detail, e.hash,
       coalesce(nullif(actor.name, ''), actor.subject, '')::text as actor_name, coalesce(actor.issuer, '')::text as actor_issuer,
       coalesce(nullif(object.name, ''), object.subject, team.name, '')::text as object_name, coalesce(object.issuer, '')::text as object_issuer,
       named.id as person_id, coalesce(nullif(named.name, ''), named.subject, '')::text as person_name, coalesce(named.issuer, '')::text as person_issuer,
       coalesce(project.slug, '')::text as project_slug, coalesce(project.name, '')::text as project_name
from audit_entries e
left join principals actor on e.actor_type = 'person' and actor.id = e.actor_id
left join principals object on e.object_type = 'person' and object.id::text = e.object_id
left join principals named on named.id::text = e.detail ->> 'person'
left join teams team on e.object_type = 'team' and team.id::text = e.object_id
left join projects project on project.id = e.project_id
where (sqlc.narg(before)::bigint is null or e.seq < sqlc.narg(before))
  and (sqlc.narg(actions)::text[] is null or e.action = any (sqlc.narg(actions)::text[]))
  and (sqlc.narg(project)::text is null or project.slug = sqlc.narg(project))
  and (sqlc.narg(person)::uuid is null or e.actor_id = sqlc.narg(person)
       or (e.object_type = 'person' and e.object_id = sqlc.narg(person)::uuid::text) or e.detail ->> 'person' = sqlc.narg(person)::uuid::text)
order by e.seq desc
limit sqlc.arg(page);
