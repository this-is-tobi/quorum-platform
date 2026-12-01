-- +goose Up

-- Tenancy. Every table of the platform forces row-level security, and the role the
-- server connects as, quorum_platform_app, owns none of them: the migrator (the
-- role that runs this file) owns the schema and every table in it.
--
-- A transaction binds the organization it works for with
--   select set_config('app.org', '<uuid>', true)
-- and every policy below compares a row's org_id to app_org(). Unbound, app_org()
-- is null, a comparison with null is never true, and a query reads and writes
-- nothing: the policies fail closed.

-- +goose StatementBegin
create function app_org() returns uuid
language sql stable
as $$ select nullif(current_setting('app.org', true), '')::uuid $$;
-- +goose StatementEnd

-- The migrator reads goose's version table to say where the schema stands, and the
-- app's role does too, so that /readyz can refuse a schema it does not know. The
-- table holds no tenant data, which is why it is the one table without a policy.
grant usage on schema public to quorum_platform_app;
grant select on goose_db_version to quorum_platform_app;

create table organizations (
    id uuid primary key default gen_random_uuid(),
    name text not null check (char_length(name) between 1 and 100),
    created_at timestamptz not null default now()
);

alter table organizations enable row level security;
alter table organizations force row level security;
create policy tenant on organizations for all
    using (id = app_org()) with check (id = app_org());
grant select on organizations to quorum_platform_app;

-- The one row that names this deployment's organization. It holds no tenant data,
-- so anyone may read it, which is how the server finds the organization it binds.
-- Only the migrator writes it, with the organization bound, and the app has no
-- grant to write it at all.
create table deployment (
    singleton boolean primary key default true check (singleton),
    org_id uuid not null references organizations (id)
);

alter table deployment enable row level security;
alter table deployment force row level security;
create policy deployment_read on deployment for select using (true);
create policy deployment_insert on deployment for insert with check (org_id = app_org());
grant select on deployment to quorum_platform_app;

create table principals (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    issuer text not null,
    subject text not null,
    name text not null default '',
    email text not null default '',
    created_at timestamptz not null default now(),
    last_seen_at timestamptz not null default now(),
    unique (org_id, issuer, subject)
);

alter table principals enable row level security;
alter table principals force row level security;
create policy tenant on principals for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update on principals to quorum_platform_app;

-- A membership is relation-shaped: a subject holds one relation to one object.
-- For an organization the object is the organization itself.
create table memberships (
    org_id uuid not null references organizations (id),
    subject_id uuid not null references principals (id),
    relation text not null check (relation in ('admin', 'triager', 'viewer')),
    object_type text not null check (object_type in ('organization', 'team', 'project')),
    object_id uuid not null,
    created_at timestamptz not null default now(),
    created_by uuid references principals (id),
    primary key (org_id, subject_id, object_type, object_id)
);

alter table memberships enable row level security;
alter table memberships force row level security;
create policy tenant on memberships for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update, delete on memberships to quorum_platform_app;

-- next_run and next_finding are the numbers the project's next run and next finding
-- take: a person reads runs and findings by number, not by uuid.
create table projects (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    slug text not null,
    name text not null,
    repository text not null default '',
    default_branch text not null default '',
    created_at timestamptz not null default now(),
    created_by uuid references principals (id),
    next_run int not null default 1,
    next_finding int not null default 1,
    unique (org_id, slug)
);

alter table projects enable row level security;
alter table projects force row level security;
create policy tenant on projects for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update on projects to quorum_platform_app;

-- +goose Down

drop table projects;
drop table memberships;
drop table principals;
drop table deployment;
drop table organizations;
drop function app_org();
revoke select on goose_db_version from quorum_platform_app;
revoke usage on schema public from quorum_platform_app;
