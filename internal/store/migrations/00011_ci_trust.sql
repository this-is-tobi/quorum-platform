-- +goose Up

-- What a project trusts of a CI system, and the short-lived tokens that trust is traded for.
--
-- A trust binding says that one workflow of one repository, running on one of four events, may
-- submit a result to one project. The repository is named by its numeric ids as well as by its name:
-- a name can be renamed, or released and taken by someone else, and an id cannot, so a binding is
-- matched on the ids and `repository` is what the person typed. `pull_request_target` is not one of
-- the four and the check refuses it: it runs with the base repository's secrets on a pull request
-- from a fork, so a job that a stranger's change can reach must never be one a project trusts.
--
-- An issuer is at most 512 bytes: it is copied into the key of submit_tokens below, and a key of a
-- btree holds at most 2704 bytes of a row (00006). The bound is on bytes, which is what the key
-- counts, and not on characters.
create table trust_bindings (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    project_id uuid not null references projects (id),
    name text not null check (name ~ '^[a-z0-9][a-z0-9-]{0,39}$'),
    issuer text not null check (octet_length(issuer) between 1 and 512),
    repository text not null check (repository ~ '^[A-Za-z0-9._-]{1,100}/[A-Za-z0-9._-]{1,100}$'),
    repository_id bigint not null check (repository_id > 0),
    owner_id bigint not null check (owner_id > 0),
    workflow text not null check (workflow ~ '^[.]github/workflows/[A-Za-z0-9._-]{1,100}[.]ya?ml$'),
    events text[] not null check (
        cardinality(events) between 1 and 4
        and events <@ array['push', 'pull_request', 'workflow_dispatch', 'schedule']
    ),
    created_by uuid not null references principals (id),
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    unique (org_id, project_id, name),
    unique (id, project_id)
);

alter table trust_bindings enable row level security;
alter table trust_bindings force row level security;
create policy tenant on trust_bindings for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update, delete on trust_bindings to quorum_platform_app;

-- A submit token is what a CI job holds for ten minutes after it proved who it is: opaque, kept as
-- its SHA-256 as a session is kept as the hash of its id, and good for one project. It belongs to a
-- binding (the job proved itself against the issuer's token) or to a person (who allowed a terminal
-- to submit), never to both and never to neither.
--
-- The issuer's own token is named by its jti, kept as subject_id, which no two tokens of one issuer
-- share: a token that was exchanged once cannot be exchanged again, and the second try is this key's
-- violation. A person's token names none, and a null is never equal to another, so any number of
-- people's tokens are kept. For that reason a binding's token must carry both: a null in the key
-- would put it outside the guard, so the check below refuses it. The key's two texts are bounded by
-- bytes, 512 for the issuer and 256 for the subject id, so that no value can overflow a btree entry.
--
-- The key and the two checks that span columns are named, since the code and the tests know them by name
-- and PostgreSQL's own names for them change with what is added beside them: a second unnamed check
-- would take submit_tokens_check from the first.
--
-- A token is held to its binding's project by a key over both columns, which a foreign key to the
-- binding's id alone would not do: a foreign key reads its table past row-level security, so only
-- the schema can say that a token of one project never names the binding of another. A person's
-- token has no binding, the key reads a null as a match (the default, MATCH SIMPLE), and it is
-- unaffected. There is no cascade: a binding that still has tokens is not deleted until they are.
create table submit_tokens (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    project_id uuid not null references projects (id),
    token_hash bytea not null unique check (octet_length(token_hash) = 32),
    binding_id uuid,
    person_id uuid references principals (id),
    issuer text check (octet_length(issuer) between 1 and 512),
    subject_id text check (octet_length(subject_id) between 1 and 256),
    claims jsonb,
    created_at timestamptz not null default now(),
    expires_at timestamptz not null,
    constraint submit_tokens_binding_xor_person check ((binding_id is null) <> (person_id is null)),
    constraint submit_tokens_binding_carries_replay_key
        check (binding_id is null or (issuer is not null and subject_id is not null)),
    foreign key (binding_id, project_id) references trust_bindings (id, project_id),
    constraint submit_tokens_replay_key unique (org_id, issuer, subject_id)
);

create index submit_tokens_by_expiry on submit_tokens (expires_at);

alter table submit_tokens enable row level security;
alter table submit_tokens force row level security;
create policy tenant on submit_tokens for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, delete on submit_tokens to quorum_platform_app;
-- A binding that is changed ends its tokens by moving their expiry to the present, which keeps the
-- subject id each one recorded: the issuer's token it was exchanged for cannot be exchanged again.
-- The grant is that column alone, so that no token's hash, binding or subject can be rewritten.
grant update (expires_at) on submit_tokens to quorum_platform_app;

-- What the issuer's token said of the job that submitted a run, as the API shows it, kept for the run
-- as it was received. A run that nobody's CI submitted has none. Nullable with no default, so that
-- adding it rewrites no row.
alter table runs add column claims jsonb;

-- +goose Down

alter table runs drop column claims;
drop table submit_tokens;
drop table trust_bindings;
