-- name: DeploymentOrganization :one
-- The organization this deployment serves. The row is readable unbound: it names
-- the organization and holds no tenant data.
select org_id from deployment;

-- name: GetOrganization :one
-- The bound organization: the policy shows no other.
select id, name, created_at from organizations;

-- name: CreateOrganization :exec
-- The migrator's, with the organization's id bound as app.org first: the policy
-- admits a row only for the organization the transaction is bound to.
insert into organizations (id, name) values ($1, $2);

-- name: CreateDeployment :exec
insert into deployment (org_id) values ($1);

-- name: RenameOrganization :exec
update organizations set name = $1 where id = app_org();
