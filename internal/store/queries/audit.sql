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
