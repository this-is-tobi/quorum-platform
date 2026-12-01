-- +goose Up

-- What an upload becomes. A run keeps the result's exact bytes, gzipped, beside
-- what was read from them, so that a result a later release of the platform can
-- read is read again from what was uploaded and never from what it was parsed into.

-- A run that a release the platform holds can read is 'read'. One from a release it
-- does not hold yet is 'stored-unread': its bytes are kept and nothing more. One
-- whose pending read failed is 'refused', with the problem's code and title.
create table runs (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    project_id uuid not null references projects (id),
    number int not null,
    provenance text not null check (provenance in ('upload', 'ci', 'runner')),
    uploaded_by uuid references principals (id),
    quorum_version text not null,
    view text check (view in ('full', 'public')),
    source jsonb,
    profiles text[] not null default '{}',
    digest bytea not null,
    bytes_gz bytea not null,
    size_bytes int not null,
    status text not null check (status in ('read', 'stored-unread', 'refused')),
    refusal jsonb,
    family text,
    meta jsonb,
    counts jsonb,
    started_at timestamptz,
    duration_ms bigint,
    received_at timestamptz not null default now(),
    read_at timestamptz,
    ingest_ms int,
    unique (org_id, project_id, digest),
    unique (org_id, project_id, number)
);

create index runs_by_received on runs (org_id, project_id, received_at desc);

alter table runs enable row level security;
alter table runs force row level security;
create policy tenant on runs for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update on runs to quorum_platform_app;

-- What a run reviewed of each file, which is what makes "not seen" mean something.
create table run_files (
    org_id uuid not null references organizations (id),
    run_id uuid not null references runs (id),
    profile text not null,
    path text not null,
    status text not null,
    reason text,
    has_left boolean not null default false,
    has_gap boolean not null default false,
    primary key (run_id, profile, path)
);

alter table run_files enable row level security;
alter table run_files force row level security;
create policy tenant on run_files for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert on run_files to quorum_platform_app;

-- A finding is what a fingerprint names across runs and branches of one project.
create table findings (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    project_id uuid not null references projects (id),
    number int not null,
    fingerprint text not null,
    profile text not null,
    file text not null,
    category text not null,
    function text,
    first_run int not null,
    last_run int not null,
    first_seen_at timestamptz not null,
    last_seen_at timestamptz not null,
    occurrences int not null default 1,
    unique (org_id, project_id, fingerprint),
    unique (org_id, project_id, number)
);

create index findings_by_last_run on findings (org_id, project_id, last_run desc);

alter table findings enable row level security;
alter table findings force row level security;
create policy tenant on findings for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update on findings to quorum_platform_app;

-- A verdict as one run holds it: the finding it belongs to, the list it sits in,
-- and what the result said of it.
create table occurrences (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    run_id uuid not null references runs (id),
    finding_id uuid not null references findings (id),
    list text not null check (list in ('kept', 'discarded', 'unreviewed')),
    position int not null,
    verdict_id char(12),
    line int,
    cited_line int,
    category text,
    rule text,
    summary text not null default '',
    evidence text,
    evidence_row int,
    quote_matched boolean,
    found_by jsonb,
    test_coverage text,
    kept_votes int,
    total_votes int,
    confidence text,
    related_code jsonb,
    function text,
    unique (run_id, finding_id)
);

create index occurrences_by_finding on occurrences (finding_id);

alter table occurrences enable row level security;
alter table occurrences force row level security;
create policy tenant on occurrences for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert on occurrences to quorum_platform_app;

create table votes (
    org_id uuid not null references organizations (id),
    occurrence_id uuid not null references occurrences (id),
    position int not null,
    lens text not null,
    keep boolean not null default false,
    reasoning text,
    error text,
    failure jsonb,
    related_code int,
    quotes_related_code boolean,
    primary key (occurrence_id, position)
);

alter table votes enable row level security;
alter table votes force row level security;
create policy tenant on votes for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert on votes to quorum_platform_app;

-- +goose Down

drop table votes;
drop table occurrences;
drop table findings;
drop table run_files;
drop table runs;
