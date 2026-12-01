-- +goose Up

-- What a sign-in keeps while it lasts. Each is keyed by the hash of a secret the
-- browser holds, never by the secret itself, and every row has an end.
--
-- A session's tokens are sealed under a key the server holds and the database
-- never sees, so that a copy of the database gives nobody a person's tokens.
create table sessions (
    id_hash bytea primary key,
    org_id uuid not null references organizations (id),
    principal_id uuid not null references principals (id),
    mode text not null check (mode in ('oidc', 'local')),
    created_at timestamptz not null default now(),
    last_seen_at timestamptz not null default now(),
    expires_at timestamptz not null,
    tokens bytea,
    key_id text,
    access_expires_at timestamptz,
    acr text,
    amr text[]
);

create index sessions_by_expiry on sessions (expires_at);

alter table sessions enable row level security;
alter table sessions force row level security;
create policy tenant on sessions for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update, delete on sessions to quorum_platform_app;

-- A sign-in that was begun and not finished: the state the provider sends back,
-- the nonce and the PKCE verifier that bind the answer to this browser.
create table logins (
    state_hash bytea primary key,
    org_id uuid not null references organizations (id),
    nonce text not null,
    verifier text not null,
    return_to text not null default '/',
    created_at timestamptz not null default now(),
    expires_at timestamptz not null
);

alter table logins enable row level security;
alter table logins force row level security;
create policy tenant on logins for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, delete on logins to quorum_platform_app;

-- The one-time codes of the single-machine sign-in: kept as hashes, used once,
-- and counted when a try fails.
create table local_codes (
    code_hash bytea primary key,
    org_id uuid not null references organizations (id),
    created_at timestamptz not null default now(),
    expires_at timestamptz not null,
    used_at timestamptz,
    tries int not null default 0
);

alter table local_codes enable row level security;
alter table local_codes force row level security;
create policy tenant on local_codes for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update, delete on local_codes to quorum_platform_app;

-- +goose Down

drop table local_codes;
drop table logins;
drop table sessions;
