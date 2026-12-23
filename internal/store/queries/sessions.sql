-- name: CreateSession :exec
-- A session begins: its key is the hash of the cookie's value, which the
-- browser alone holds, and its times come from the platform's clock.
insert into sessions (id_hash, org_id, principal_id, mode, created_at, last_seen_at, expires_at, tokens, key_id, access_expires_at, acr, amr, auth_at)
values ($1, app_org(), $2, $3, $4, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: GetSession :one
-- A session and the person it belongs to, as a request finds them.
select s.id_hash, s.principal_id, s.mode, s.created_at, s.last_seen_at, s.expires_at, s.tokens, s.key_id,
       s.access_expires_at, s.acr, s.auth_at, p.issuer, p.subject, p.name, p.email
from sessions s
join principals p on p.id = s.principal_id
where s.id_hash = $1;

-- name: LockSessionTokens :one
-- The tokens of a session, its row locked until the transaction ends, so that two
-- requests that find the access token expired refresh it once.
select tokens, key_id, access_expires_at from sessions where id_hash = $1 for update;

-- name: UpdateSessionTokens :exec
update sessions set tokens = $2, key_id = $3, access_expires_at = $4 where id_hash = $1;

-- name: TouchSession :exec
update sessions set last_seen_at = $2 where id_hash = $1;

-- name: DeleteSession :one
-- A session ends, and what it kept is handed back once, with its person and their
-- issuer: the ID token in it is the hint the end-session endpoint of that issuer,
-- and of no other, asks for.
with ended as (
    delete from sessions where id_hash = $1 returning tokens, key_id, principal_id
)
select ended.tokens, ended.key_id, ended.principal_id, p.issuer
from ended
join principals p on p.id = ended.principal_id;

-- name: DeleteEndedSessions :execrows
-- Sessions past their absolute end, or idle since before the idle limit.
delete from sessions where expires_at <= $1 or last_seen_at <= $2;

-- name: CreateLogin :exec
-- A sign-in begun: what binds the provider's answer to this browser, for ten minutes, and the
-- person and the session a step-up is of.
insert into logins (state_hash, org_id, nonce, verifier, return_to, created_at, expires_at, step_up_person, step_up_session)
values ($1, app_org(), $2, $3, $4, $5, $6, $7, $8);

-- name: CountWaitingLogins :one
-- The sign-ins begun and still waiting for their callback, which a cap bounds: anyone
-- may begin one before signing in.
select count(*) from logins where expires_at > $1;

-- name: TakeLogin :one
-- A sign-in's answer arrived: the login is read and deleted at once, so a state is
-- used once whatever happens next. A step-up's comes with who the person it is of is at
-- their issuer, which is how the provider's answer names them, and any other with no one.
with taken as (
    delete from logins where state_hash = $1
    returning nonce, verifier, return_to, created_at, expires_at, step_up_person, step_up_session
)
select taken.nonce, taken.verifier, taken.return_to, taken.created_at, taken.expires_at, taken.step_up_session,
       coalesce(p.issuer, '')::text as step_up_issuer, coalesce(p.subject, '')::text as step_up_subject
from taken
left join principals p on p.id = taken.step_up_person;

-- name: DeleteEndedLogins :execrows
delete from logins where expires_at <= $1;
