-- name: GetOrganizationRole :one
-- The role a principal holds in the organization, which a project inherits: the
-- checked function reads it at every request, so a role that was lowered ends the
-- next request and not the session.
select relation from memberships
where subject_id = $1 and object_type = 'organization' and object_id = app_org();

-- name: RolesOnProject :many
-- Every role that reaches a principal on a project, each with where it comes from: the
-- organization's, which every project inherits, their own on the project, and the one each of
-- their teams holds there. The highest is theirs, which the checked function says: the order of
-- the roles is written there and nowhere in the SQL.
select 'organization'::text as source, m.relation
from memberships m
where m.subject_id = sqlc.arg(subject_id) and m.object_type = 'organization' and m.object_id = app_org()
union all
select 'project'::text, m.relation
from memberships m
where m.subject_id = sqlc.arg(subject_id) and m.object_type = 'project' and m.object_id = sqlc.arg(project_id)
union all
select 'team'::text, tp.relation
from memberships m
join team_projects tp on tp.team_id = m.object_id and tp.project_id = sqlc.arg(project_id)
where m.subject_id = sqlc.arg(subject_id) and m.object_type = 'team';

-- name: RolesHeld :many
-- Every role a principal holds anywhere: in the organization, with no project, and on each
-- project, their own and their teams'. A project may come more than once.
select null::uuid as project_id, m.relation
from memberships m
where m.subject_id = sqlc.arg(subject_id) and m.object_type = 'organization' and m.object_id = app_org()
union all
select m.object_id, m.relation
from memberships m
where m.subject_id = sqlc.arg(subject_id) and m.object_type = 'project'
union all
select tp.project_id, tp.relation
from memberships m
join team_projects tp on tp.team_id = m.object_id
where m.subject_id = sqlc.arg(subject_id) and m.object_type = 'team';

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
-- The admins of the organization that the issuer signs in, their rows locked until the
-- transaction ends, in the order every transaction locks them in: two admins lowered at
-- once, each by the other, wait for one another here, and the second finds the first's
-- change when the lock is given, so the last admin is never lowered by both. An admin of
-- another issuer, as the local admin is under an issuer, whom no one can sign in as, is
-- not counted: it stands in for no one.
select m.subject_id from memberships m
join principals p on p.id = m.subject_id
where m.object_type = 'organization' and m.object_id = app_org() and m.relation = 'admin'
  and p.issuer = sqlc.arg(issuer)
order by m.subject_id
for update of m;

-- name: WriteFirstAdmin :execrows
-- The bootstrap admin is written when the issuer has no admin among the organization's, over
-- whatever lower role the principal holds, and does nothing once one exists, itself
-- included: how many rows it wrote says whether it wrote one. An admin of another issuer,
-- whom no one can sign in as, does not stop it.
insert into memberships (org_id, subject_id, relation, object_type, object_id)
select app_org(), sqlc.arg(subject_id)::uuid, 'admin', 'organization', app_org()
where not exists (
    select 1 from memberships m
    join principals p on p.id = m.subject_id
    where m.object_type = 'organization' and m.object_id = app_org() and m.relation = 'admin'
      and p.issuer = sqlc.arg(issuer)
)
on conflict (org_id, subject_id, object_type, object_id) do update set relation = 'admin'
where memberships.relation <> 'admin';

-- name: GrantLocalAdmin :execrows
-- The local admin holds the admin role, given at every local sign-in whatever admins the
-- organization has, since the one person who can sign in in the local mode is this one. It
-- is written for the principal of issuer local and subject admin alone, and over any lower
-- role it holds: how many rows it wrote says whether it changed the role.
insert into memberships (org_id, subject_id, relation, object_type, object_id)
select app_org(), p.id, 'admin', 'organization', app_org()
from principals p
where p.id = sqlc.arg(subject_id) and p.issuer = 'local' and p.subject = 'admin'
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

-- name: OrganizationHasAdmin :one
-- Whether the organization has an admin the issuer signs in, which the bootstrap admin's
-- variable is for: a person with no role is told whether naming the first admin is still
-- what they wait for. An admin of another issuer, whom no one can sign in as, is not counted.
select exists (
    select 1 from memberships m
    join principals p on p.id = m.subject_id
    where m.object_type = 'organization' and m.object_id = app_org() and m.relation = 'admin'
      and p.issuer = sqlc.arg(issuer)
) as has_admin;

-- name: CountOrganizationAdmins :one
-- How many admins of the issuer the organization has, which the platform page says beside the bootstrap
-- admin's variable: once there is one, the variable does nothing. Counted as OrganizationHasAdmin does.
select count(*)::int as admins
from memberships m
join principals p on p.id = m.subject_id
where m.object_type = 'organization' and m.object_id = app_org() and m.relation = 'admin'
  and p.issuer = sqlc.arg(issuer);
