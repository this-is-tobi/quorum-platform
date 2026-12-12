-- name: InsertSubmitToken :one
-- A submit token, kept as the hash of the secret it is: a binding's, with the issuer's subject id
-- that no second token of the issuer repeats, or a person's.
insert into submit_tokens (org_id, project_id, token_hash, binding_id, person_id, issuer, subject_id, claims, expires_at)
values (app_org(), $1, $2, sqlc.narg(binding_id), sqlc.narg(person_id), sqlc.narg(issuer), sqlc.narg(subject_id), sqlc.narg(claims), $3)
returning id;

-- name: SubmitTokenByHash :one
-- The token a secret's hash names, while it lasts: a token whose time has passed is not found, so
-- that no caller has to remember to look.
select * from submit_tokens where token_hash = $1 and expires_at > now();

-- name: DeleteSubmitTokensOfBinding :exec
-- Every token a binding issued, which a binding that is taken away or changed takes with it.
delete from submit_tokens where binding_id = sqlc.arg(binding_id)::uuid;

-- name: DeleteExpiredSubmitTokens :execrows
-- The tokens that ended before a time, how many there were.
delete from submit_tokens where expires_at < sqlc.arg(before)::timestamptz;
