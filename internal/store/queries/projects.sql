-- name: ProjectIDBySlug :one
-- The project a route's path names, which the checked function takes as its object.
select id from projects where slug = $1;

-- name: CreateProject :one
-- A project of the organization. A slug another project holds writes nothing and returns no row,
-- so that the two people who add the same slug at once are told apart without an error of the
-- database: the second gets none.
insert into projects (org_id, slug, name, repository, default_branch, created_by)
values (app_org(), $1, $2, $3, $4, sqlc.narg(created_by))
on conflict (org_id, slug) do nothing
returning slug, name, repository, default_branch, created_at;

-- name: ListProjects :many
-- The projects of the organization, by slug.
select slug, name, repository, default_branch, created_at from projects order by slug;

-- name: GetProject :one
-- A project by its slug.
select slug, name, repository, default_branch, created_at from projects where slug = $1;
