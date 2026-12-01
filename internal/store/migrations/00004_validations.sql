-- +goose Up

-- Reserved. A validation is what a later release writes when it runs a proof of a
-- finding in a sandbox; this release writes none and reads none, and the finding
-- page says "not validated" from its first version. The table exists so that a
-- validation, when one arrives, lands without migrating what people already use:
-- it is keyed by the result's digest and the finding's fingerprint, and the app's
-- role may only read it until the release that writes it grants more.
create table validations (
    org_id uuid not null references organizations (id),
    result_digest bytea not null,
    fingerprint text not null,
    verdict text not null check (verdict in ('confirmed', 'unconfirmed', 'proof-invalid', 'refused', 'skipped')),
    stage text check (stage in ('build', 'compile', 'run', 'reach', 'trigger', 'counterfactual')),
    reason text,
    oracle_class text,
    counterfactual_kind text,
    counterfactual_commit text,
    runs_fired_with int,
    runs_with int,
    runs_fired_without int,
    runs_without int,
    cited_line_hit boolean,
    validity_verdict text,
    attempts int,
    budget jsonb,
    spent jsonb,
    refusal_provider text,
    refusal_role text,
    sandbox_tier text,
    sandbox_runtime text,
    proof_digest bytea,
    validator_version text,
    created_at timestamptz not null default now(),
    primary key (org_id, result_digest, fingerprint)
);

alter table validations enable row level security;
alter table validations force row level security;
create policy tenant on validations for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select on validations to quorum_platform_app;

-- +goose Down

drop table validations;
