-- name: ListTrustBindings :many
-- What a project trusts of CI, by name.
select * from trust_bindings where project_id = $1 order by name;

-- name: GetTrustBinding :one
-- A project's binding by its name.
select * from trust_bindings where project_id = $1 and name = $2;

-- name: UpsertTrustBinding :one
-- A binding written under its name: a new name makes one, and a name the project holds already is
-- replaced, which keeps its id, its author and its creation time. Whether it was made is told by
-- the row's xmax, which an insert leaves at none and an update sets to the updating transaction.
insert into trust_bindings (org_id, project_id, name, issuer, repository, repository_id, owner_id, workflow, events, created_by)
values (app_org(), $1, $2, $3, $4, $5, $6, $7, $8, $9)
on conflict (org_id, project_id, name) do update set
    issuer = excluded.issuer,
    repository = excluded.repository,
    repository_id = excluded.repository_id,
    owner_id = excluded.owner_id,
    workflow = excluded.workflow,
    events = excluded.events,
    updated_at = now()
returning *, (xmax = 0) as created;

-- name: DeleteTrustBinding :one
-- A binding taken away, by its name: its id when there was one and none when there was not, so that
-- the caller can end the tokens it issued.
delete from trust_bindings where project_id = $1 and name = $2 returning id;

-- name: CountTrustBindings :one
-- How many bindings a project holds.
select count(*) from trust_bindings where project_id = $1;

-- name: TrustBindingsOfIssuer :many
-- The bindings of a project that trust one issuer's tokens, which a token is matched against.
select * from trust_bindings where project_id = $1 and issuer = $2 order by name;

-- name: LastCIRun :one
-- The newest run of a project that CI submitted, which says when its CI last did.
select number, received_at from runs where project_id = $1 and provenance = 'ci' order by number desc limit 1;
