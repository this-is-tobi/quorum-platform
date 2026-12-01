-- +goose Up

-- A decision is one triage record on one of three axes. Decisions are append-only:
-- the app's role may insert one and read it, and can neither update nor delete
-- one, so a decision that changes is a new row that supersedes the old.
--
-- decider_id is a principal's id for a person, and the id of a rule or a model
-- when those arrive, so it names no table.
create table decisions (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    finding_id uuid not null references findings (id),
    axis text not null check (axis in ('lifecycle', 'judgement', 'suppression')),
    value text not null,
    reason text,
    locations jsonb,
    note text,
    decider_type text not null check (decider_type in ('person', 'rule', 'model')),
    decider_id uuid,
    blind boolean not null default false,
    evidence jsonb,
    created_at timestamptz not null default now(),
    expires_at timestamptz,
    trigger jsonb,
    supersedes uuid references decisions (id),
    decision_ms int,
    -- A decision is superseded by one decision at most, so two people deciding
    -- the same finding at once cannot both follow the same one.
    unique (supersedes)
);

-- A finding's first decision on an axis, the one that supersedes nothing: there
-- is one per axis, and every later decision follows another.
create unique index decisions_first on decisions (finding_id, axis) where supersedes is null;
create index decisions_by_finding on decisions (finding_id, axis, created_at desc);

alter table decisions enable row level security;
alter table decisions force row level security;
create policy tenant on decisions for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert on decisions to quorum_platform_app;

-- +goose Down

drop table decisions;
