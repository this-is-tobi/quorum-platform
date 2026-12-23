-- +goose Up

-- The audit trail: one chain an organization, each entry holding the hash of its content and of the entry before it, so that a
-- change of one shows in every one after. It names people, trust bindings and projects by their id and refers to none by a
-- foreign key: the trail outlives what it names, and a later deletion must neither be stopped by it nor rewrite it.
create table audit_entries (
    org_id uuid not null references organizations (id),
    seq bigint not null check (seq > 0),
    at timestamptz not null,
    actor_type text not null check (actor_type in ('person', 'ci', 'rule', 'platform')),
    actor_id uuid,
    action text not null,
    object_type text not null,
    object_id text not null,
    project_id uuid,
    detail jsonb not null default '{}',
    prev_hash bytea not null check (octet_length(prev_hash) = 32),
    hash bytea not null check (octet_length(hash) = 32),
    primary key (org_id, seq),
    constraint audit_entries_actor check ((actor_id is not null) = (actor_type in ('person', 'ci')))
);

alter table audit_entries enable row level security;
alter table audit_entries force row level security;
create policy tenant on audit_entries for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert on audit_entries to quorum_platform_app;

-- What each check of the chain found: the last entry that held, and the first that did not with why. The later checks compare
-- the chain with where the last whole one ended, since a chain cut short holds as one that was never longer.
create table audit_checks (
    org_id uuid not null references organizations (id),
    at timestamptz not null,
    last_seq bigint not null check (last_seq >= 0),
    last_hash bytea not null check (octet_length(last_hash) = 32),
    broken_seq bigint,
    why text check (why in ('changed', 'unlinked', 'missing')),
    took_ms int not null check (took_ms >= 0),
    primary key (org_id, at),
    constraint audit_checks_broken check ((broken_seq is null) = (why is null))
);

alter table audit_checks enable row level security;
alter table audit_checks force row level security;
create policy tenant on audit_checks for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert on audit_checks to quorum_platform_app;

-- +goose Down

drop table audit_checks;
drop table audit_entries;
