-- name: CreateLocalCode :exec
-- A code is printed on the console: only its hash is kept, for the minutes it may be used.
insert into local_codes (code_hash, org_id, created_at, expires_at)
values (sqlc.arg(code_hash), app_org(), sqlc.arg(created_at), sqlc.arg(expires_at));

-- name: LiveLocalCodes :many
-- The hashes of the codes a try may still match: not used, not past their end, and not
-- yet tried wrongly as often as a code may be.
select code_hash from local_codes
where used_at is null and expires_at > sqlc.arg(now) and tries < sqlc.arg(max_tries);

-- name: UseLocalCode :execrows
-- A code that matched is used, once: of two sign-ins with the same code, the first to
-- reach this finds one row to use and the second none, whatever else is true by then.
update local_codes set used_at = sqlc.arg(now)
where code_hash = sqlc.arg(code_hash) and used_at is null and expires_at > sqlc.arg(now) and tries < sqlc.arg(max_tries);

-- name: CountWrongLocalTry :execrows
-- A try that matched no code is counted against every code it could have matched, which
-- is every one still live: five of them kill them all.
update local_codes set tries = tries + 1
where used_at is null and expires_at > sqlc.arg(now) and tries < sqlc.arg(max_tries);

-- name: DeleteEndedLocalCodes :execrows
-- Codes past their end, used or not: a request never finds one alive.
delete from local_codes where expires_at <= $1;
