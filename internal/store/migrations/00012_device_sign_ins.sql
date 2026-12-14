-- +goose Up

-- A sign-in that a terminal began and a person has yet to allow (RFC 8628, the device grant).
--
-- The terminal holds the device code and the person types the user code on the project's page; the
-- platform keeps the hash of each and never the code: both are secrets for ten minutes, and a row
-- that a backup or a reader of the table sees must not be a code that can be used. The device code
-- is 32 random bytes and the user code is 8 letters of 20, so a SHA-256 of either is kept as it is
-- for a session id or a submit token.
--
-- A user code is unique among the sign-ins of one project that wait (the partial index): two
-- terminals that began at once cannot be told apart by the person who types it, and the start of the
-- second draws another code when the first is taken. A code that was decided, or used, or ended is
-- not held to it, so a code may be drawn again once the sign-in it named is over.
--
-- The state moves one way: pending, then allowed or denied by a person (who is then named), then
-- used by the terminal that holds the device code, once. The checks say what a state holds, so that
-- no row can wait with a person named or be decided with none.
create table device_logins (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    project_id uuid not null references projects (id),
    device_hash bytea not null unique check (octet_length(device_hash) = 32),
    user_hash bytea not null check (octet_length(user_hash) = 32),
    state text not null default 'pending' check (state in ('pending', 'allowed', 'denied', 'used')),
    person_id uuid references principals (id),
    interval_s int not null default 5 check (interval_s > 0),
    last_poll_at timestamptz,
    created_at timestamptz not null default now(),
    expires_at timestamptz not null,
    decided_at timestamptz,
    constraint device_logins_decided_by_a_person
        check ((state = 'pending') = (person_id is null) and (state = 'pending') = (decided_at is null))
);

create unique index device_logins_pending_user_code on device_logins (project_id, user_hash) where state = 'pending';
create index device_logins_by_expiry on device_logins (expires_at);

alter table device_logins enable row level security;
alter table device_logins force row level security;
create policy tenant on device_logins for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update, delete on device_logins to quorum_platform_app;

-- +goose Down

drop table device_logins;
