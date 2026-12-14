-- name: UpsertPrincipal :one
-- A person signs in: they are found by their issuer and subject, and their name and
-- email are what the provider says today.
insert into principals (org_id, issuer, subject, name, email, last_seen_at)
values (app_org(), $1, $2, $3, $4, $5)
on conflict (org_id, issuer, subject) do update
    set name = excluded.name, email = excluded.email, last_seen_at = excluded.last_seen_at
returning id;

-- name: TouchPrincipal :exec
update principals set last_seen_at = $2 where id = $1;

-- name: GetPrincipal :one
-- A person by their id, as the provider last said who they are: the one a token they allowed a terminal to hold speaks for.
select id, issuer, subject, name, email from principals where id = $1;
