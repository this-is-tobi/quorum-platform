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
returning id, slug, name, repository, default_branch, created_at;

-- name: ListProjects :many
-- The projects of the organization, by slug: the active ones, or every one, or the archived ones, as the
-- caller's archived says (exclude, include or only), of those the caller holds: every one, or those listed.
-- An archived project names who archived it as a decision names its decider.
select
    p.id, p.slug, p.name, p.repository, p.default_branch, p.created_at, p.archived_at,
    coalesce(nullif(a.name, ''), a.subject, '')::text as archived_by
from projects p
left join principals a on a.id = p.archived_by
where (sqlc.arg(all_projects)::boolean or p.id = any(sqlc.arg(projects)::uuid[]))
  and case sqlc.arg(archived)::text
    when 'include' then true
    when 'only' then p.archived_at is not null
    else p.archived_at is null
end
order by p.slug;

-- name: GetProject :one
-- A project by its slug.
select
    p.slug, p.name, p.repository, p.default_branch, p.created_at, p.archived_at,
    coalesce(nullif(a.name, ''), a.subject, '')::text as archived_by
from projects p
left join principals a on a.id = p.archived_by
where p.slug = $1;

-- name: LockProjectForChange :one
-- The project a change names, its row held until the transaction ends so that an archive, which updates
-- the row, waits for the change and a change waits for an archive: the change that reads the project
-- active is made on a project that is active. A lock for no key update, not for share, since the
-- transaction updates the row next: two that took a share lock each would wait for the other's.
select id, name, repository, default_branch, (archived_at is not null)::boolean as archived from projects where slug = $1 for no key update;

-- name: UpdateProject :one
-- What a change gives: a field it leaves out is kept. The slug is never changed.
update projects set
    name = coalesce(sqlc.narg(name), name),
    repository = coalesce(sqlc.narg(repository), repository),
    default_branch = coalesce(sqlc.narg(default_branch), default_branch)
where id = $1
returning slug, name, repository, default_branch, created_at;

-- name: ArchiveProject :exec
-- The project archived by the person, at the time the caller says it is. A project archived already keeps
-- the time and the person of the first archive, so that archiving is idempotent.
update projects set
    archived_at = coalesce(archived_at, sqlc.arg(at)::timestamptz),
    archived_by = coalesce(archived_by, sqlc.arg(by)::uuid)
where id = $1;

-- name: RestoreProject :exec
-- The project active again: neither who archived it nor when is kept. A project that is active already is
-- left as it is.
update projects set archived_at = null, archived_by = null where id = $1;

-- name: ProjectToUpload :one
-- The project an upload names: its id, the name its outcome calls it by, and whether it is archived, read as the
-- statement runs and held by nothing: an early refusal for the upload, whose own check is the one made once the
-- project's row is held.
select id, name, (archived_at is not null)::boolean as archived from projects where slug = $1;

-- name: ProjectArchivedForShare :one
-- Whether a project is archived, its row held for share until the transaction ends: an archive that
-- committed first is seen, and one that comes later waits for the transaction that writes. For a writer
-- that does not update the row itself, which two sharing it would deadlock on.
select (archived_at is not null)::boolean as archived from projects where id = $1 for share;
