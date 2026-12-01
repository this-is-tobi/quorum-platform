-- name: GetOrganizationRole :one
-- The role a principal holds in the organization, which a project inherits: the
-- checked function reads it at every request, so a role that was lowered ends the
-- next request and not the session.
select relation from memberships
where subject_id = $1 and object_type = 'organization' and object_id = app_org();

-- name: ProjectIDBySlug :one
-- The project a route's path names, which the checked function takes as its object.
select id from projects where slug = $1;

-- name: SetOrganizationRole :exec
-- A principal is given a role in the organization, or has theirs changed: the one
-- relation they hold to it. created_by is the principal who gave it, and is left as
-- it was when the role changes.
insert into memberships (org_id, subject_id, relation, object_type, object_id, created_by)
values (app_org(), $1, $2, 'organization', app_org(), sqlc.narg(created_by))
on conflict (org_id, subject_id, object_type, object_id) do update set relation = excluded.relation;

-- name: DeleteOrganizationRole :exec
-- A principal's role is taken away.
delete from memberships
where subject_id = $1 and object_type = 'organization' and object_id = app_org();

-- name: LockOrganizationAdmins :many
-- The admins of the organization, their rows locked until the transaction ends, in
-- the order every transaction locks them in: two admins lowered at once, each by the
-- other, wait for one another here, and the second finds the first's change when the
-- lock is given, so the last admin is never lowered by both.
select subject_id from memberships
where object_type = 'organization' and object_id = app_org() and relation = 'admin'
order by subject_id
for update;

-- name: WriteFirstAdmin :execrows
-- The bootstrap admin is written when the organization has no admin, over whatever
-- lower role the principal holds, and does nothing once an admin exists, itself
-- included: how many rows it wrote says whether it wrote one.
insert into memberships (org_id, subject_id, relation, object_type, object_id)
select app_org(), sqlc.arg(subject_id)::uuid, 'admin', 'organization', app_org()
where not exists (
    select 1 from memberships
    where object_type = 'organization' and object_id = app_org() and relation = 'admin'
)
on conflict (org_id, subject_id, object_type, object_id) do update set relation = 'admin'
where memberships.relation <> 'admin';

-- name: ListMembers :many
-- Every principal of the organization with their role, none when they hold no
-- membership: those who signed in and have been given nothing yet.
select p.id, p.issuer, p.subject, p.name, p.last_seen_at, coalesce(m.relation, '')::text as role
from principals p
left join memberships m
    on m.subject_id = p.id and m.object_type = 'organization' and m.object_id = app_org()
order by lower(p.name), p.subject, p.id;

-- name: GetMember :one
-- A principal of the organization with their role: the policy shows no other.
select p.id, p.issuer, p.subject, p.name, p.last_seen_at, coalesce(m.relation, '')::text as role
from principals p
left join memberships m
    on m.subject_id = p.id and m.object_type = 'organization' and m.object_id = app_org()
where p.id = $1;
