-- name: ListTeams :many
-- The teams of the organization by name, with how many people are in each and on how many projects it gives them a role.
select
    t.slug, t.name,
    (select count(*) from memberships m where m.object_type = 'team' and m.object_id = t.id)::int as people,
    (select count(*) from team_projects tp where tp.team_id = t.id)::int as projects
from teams t
order by lower(t.name), t.slug;

-- name: CreateTeam :one
-- A team of the organization. A slug another team has writes nothing and returns no row, so that the two people who make the
-- same team at once are told apart without an error of the database.
insert into teams (org_id, slug, name, created_by)
values (app_org(), $1, $2, sqlc.narg(created_by))
on conflict (org_id, slug) do nothing
returning id;

-- name: TeamBySlug :one
-- A team, with how many people are in it and on how many projects it gives them a role.
select
    t.id, t.slug, t.name,
    (select count(*) from memberships m where m.object_type = 'team' and m.object_id = t.id)::int as people,
    (select count(*) from team_projects tp where tp.team_id = t.id)::int as projects
from teams t
where t.slug = $1;

-- name: LockTeam :one
-- The team a change names, its row held until the transaction ends: a membership names its team by no key the database
-- checks, so a team that is deleted while someone is put in it is waited for, and is then no team.
select id from teams where slug = $1 for update;

-- name: RenameTeam :exec
update teams set name = $2 where id = $1;

-- name: DeleteTeam :exec
-- The team, with the roles it gives, which go with its row, and with who was in it, who is taken out first.
with emptied as (
    delete from memberships where object_type = 'team' and object_id = $1
)
delete from teams where id = $1;

-- name: TeamMembers :many
-- The people in a team, by name.
select p.id, p.issuer, p.subject, p.name
from memberships m
join principals p on p.id = m.subject_id
where m.object_type = 'team' and m.object_id = $1
order by lower(p.name), p.subject, p.id;

-- name: TeamProjects :many
-- The projects a team gives its people a role on, by name, archived or not.
select p.slug, p.name, tp.relation as role, (p.archived_at is not null)::boolean as archived
from team_projects tp
join projects p on p.id = tp.project_id
where tp.team_id = $1
order by lower(p.name), p.slug;

-- name: AddTeamMember :execrows
-- A person put in a team, once however often they are: how many rows it wrote says whether they were in it already.
insert into memberships (org_id, subject_id, relation, object_type, object_id, created_by)
values (app_org(), $1, 'member', 'team', $2, sqlc.narg(created_by))
on conflict (org_id, subject_id, object_type, object_id) do nothing;

-- name: RemoveTeamMember :execrows
delete from memberships where subject_id = $1 and object_type = 'team' and object_id = $2;

-- name: IsInTeam :one
select exists (select 1 from memberships where subject_id = $1 and object_type = 'team' and object_id = $2)::boolean as is_in;

-- name: PrincipalExists :one
select exists (select 1 from principals where id = $1)::boolean as is_there;

-- name: ProjectTeams :many
-- Every team of the organization by name, with how many people are in it and the role it gives them on a project, none
-- when it gives none there.
select
    t.id, t.slug, t.name,
    (select count(*) from memberships m where m.object_type = 'team' and m.object_id = t.id)::int as people,
    coalesce(tp.relation, '')::text as role
from teams t
left join team_projects tp on tp.team_id = t.id and tp.project_id = $1
order by lower(t.name), t.slug;

-- name: ProjectRoleSources :many
-- Every role anyone holds on a project: the organization's, which it inherits, their own there, and the one each of their
-- teams gives, which names the team. No role held elsewhere is among them.
select m.subject_id, 'organization'::text as source, ''::text as team_slug, ''::text as team_name, m.relation as role
from memberships m
where m.object_type = 'organization' and m.object_id = app_org()
union all
select m.subject_id, 'project'::text, ''::text, ''::text, m.relation
from memberships m
where m.object_type = 'project' and m.object_id = sqlc.arg(project_id)
union all
select m.subject_id, 'team'::text, t.slug, t.name, tp.relation
from team_projects tp
join teams t on t.id = tp.team_id
join memberships m on m.object_type = 'team' and m.object_id = tp.team_id
where tp.project_id = sqlc.arg(project_id)
order by source, team_name, team_slug;

-- name: OwnProjectRole :one
-- The role of their own a person holds on a project, none when they hold none there.
select coalesce((
    select relation from memberships where subject_id = $1 and object_type = 'project' and object_id = $2
), '')::text as role;

-- name: SetProjectRole :exec
-- A person is given a role of their own on a project, or has theirs changed. created_by is who gave it first.
insert into memberships (org_id, subject_id, relation, object_type, object_id, created_by)
values (app_org(), $1, $2, 'project', $3, sqlc.narg(created_by))
on conflict (org_id, subject_id, object_type, object_id) do update set relation = excluded.relation;

-- name: DeleteProjectRole :exec
delete from memberships where subject_id = $1 and object_type = 'project' and object_id = $2;

-- name: TeamRole :one
-- The role a team gives its people on a project, none when it gives none there.
select coalesce((select relation from team_projects where team_id = $1 and project_id = $2), '')::text as role;

-- name: SetTeamRole :exec
-- A team is given a role on a project, or has it changed. created_by is who gave it first.
insert into team_projects (org_id, team_id, project_id, relation, created_by)
values (app_org(), $1, $2, $3, sqlc.narg(created_by))
on conflict (team_id, project_id) do update set relation = excluded.relation;

-- name: DeleteTeamRole :exec
delete from team_projects where team_id = $1 and project_id = $2;
