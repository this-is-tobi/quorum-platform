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

-- name: HoldLiveSubmitToken :one
-- A submit token by its id, held for the transaction while it lasts: a token whose time has passed, which a binding that
-- was replaced or taken away ended, is not found. The row is held so that nothing that ends it commits between this read
-- and the write that relies on it. It is read after the project's row is held, the order a binding's writes take them in.
-- Its time is the statement's, not the transaction's: a replace that held the project's row after this transaction began
-- ended the token at its own start, which is later than this transaction's, and a read at the transaction's start would
-- still find the token it ended. With the name of the binding that issued it, none for a person's token.
select coalesce(b.name, '')::text as binding
from submit_tokens t
left join trust_bindings b on b.id = t.binding_id
where t.id = $1 and t.expires_at > statement_timestamp()
for share of t;

-- name: ExpireSubmitTokensOfBinding :exec
-- Every live token a binding issued, ended now and kept: a binding that is changed takes its tokens'
-- life, and the subject id each recorded stays until housekeeping, so that no token of the issuer
-- that was exchanged can be exchanged again. A token that ended already is left as it was.
update submit_tokens set expires_at = now() where binding_id = sqlc.arg(binding_id)::uuid and expires_at > now();

-- name: DeleteSubmitTokensOfBinding :exec
-- Every token a binding issued, live or ended, which a binding that is taken away takes with it: the
-- table has no cascade, so the binding's delete is refused while a row of it remains.
delete from submit_tokens where binding_id = sqlc.arg(binding_id)::uuid;

-- name: DeleteExpiredSubmitTokens :execrows
-- The tokens that ended before a time, how many there were.
delete from submit_tokens where expires_at < sqlc.arg(before)::timestamptz;
