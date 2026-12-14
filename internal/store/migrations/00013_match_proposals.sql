-- +goose Up

-- A finding is what a fingerprint names, and a fingerprint is the hash of the code a finding cites. An edit
-- that touches that code makes a finding of another fingerprint where a person sees the same one, so when a
-- run's read makes a finding whose profile, file, category and function are those of a finding the run did
-- not find, the platform proposes that the new finding may be the old one's. A proposal is only a question:
-- nothing merges, and nothing is inherited, until a person answers it.
--
-- finding_id is the new finding and candidate_id the finding it may be the same as. A finding has one
-- proposal for as long as it exists (the first unique), and a pair of findings has one, which a person's
-- answer closes: confirmed, or split (they are two findings). superseded is a proposal a later one replaced.
-- run_id is the run whose read made the new finding.
--
-- decision_ms is how long the person took to answer, measured as a decision's is and kept with the answer. No measure reads it:
-- the dashboards' median is of the decisions' decision_ms alone, so that how long people take to match findings is no part of
-- how long they take to judge them.
create table match_proposals (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    project_id uuid not null references projects (id),
    finding_id uuid not null references findings (id),
    candidate_id uuid not null references findings (id),
    run_id uuid not null references runs (id),
    state text not null default 'pending' check (state in ('pending', 'confirmed', 'split', 'superseded')),
    decided_by uuid references principals (id),
    decided_at timestamptz,
    decision_ms int,
    created_at timestamptz not null default now(),
    unique (finding_id),
    unique (finding_id, candidate_id),
    check (finding_id <> candidate_id)
);

alter table match_proposals enable row level security;
alter table match_proposals force row level security;
create policy tenant on match_proposals for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update on match_proposals to quorum_platform_app;

-- A finding's page, the list of its proposals and the confirm that makes it an alias look for the proposals that name it as the
-- candidate, and the table's other indexes lead with id or finding_id: without this one each of them reads the whole table.
create index match_proposals_by_candidate on match_proposals (candidate_id);

-- A finding that a person confirmed as another's is merged into it: the two are one finding, which the
-- one it was merged into answers for. Nothing reads these yet, and the app's role already updates the
-- table whole, so the columns need no grant.
alter table findings
    add column merged_into uuid references findings (id),
    add column merged_at timestamptz,
    add constraint findings_merged_into_another check (merged_into <> id);

-- +goose Down

alter table findings
    drop constraint findings_merged_into_another,
    drop column merged_at,
    drop column merged_into;

drop table match_proposals;
