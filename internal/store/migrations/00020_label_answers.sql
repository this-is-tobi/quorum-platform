-- +goose Up

-- What a person said of a finding before the platform showed them the panel's verdict (blind), and what they said once after, if
-- they changed their mind (revised). A row is added and never changed, so the first answer stays as it was given: only it is
-- blind. An answer is no decision: it moves nothing of the finding, and nobody is shown another's.
--
-- occurrence_id is the occurrence whose claim the person read, which a later run of the finding does not change.
create table label_answers (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    finding_id uuid not null references findings (id),
    occurrence_id uuid not null references occurrences (id),
    person_id uuid not null references principals (id),
    stage text not null check (stage in ('blind', 'revised')),
    answer text not null check (answer in ('true', 'false', 'not-exploitable', 'unsure')),
    answer_ms int check (answer_ms >= 0),
    created_at timestamptz not null default now(),
    unique (finding_id, person_id, stage)
);

alter table label_answers enable row level security;
alter table label_answers force row level security;
create policy tenant on label_answers for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert on label_answers to quorum_platform_app;

-- +goose Down

drop table label_answers;
