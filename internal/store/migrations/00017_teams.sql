-- +goose Up

-- Roles on one project. A person holds the highest of three: their role in the organization, which every project
-- inherits, their own on the project, which memberships has had the shape for since it was made, and the one a team
-- they are in holds there.
create table teams (
    id uuid primary key default gen_random_uuid(),
    org_id uuid not null references organizations (id),
    slug text not null check (slug ~ '^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$'),
    name text not null check (char_length(name) between 1 and 100),
    created_at timestamptz not null default now(),
    created_by uuid references principals (id),
    unique (org_id, slug)
);

alter table teams enable row level security;
alter table teams force row level security;
create policy tenant on teams for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update, delete on teams to quorum_platform_app;

-- The role a team gives its people on a project. It is a table of its own since the subject of a membership is a
-- person, and it goes with its team: a role of a team that is gone would be a role nobody could see or take away.
create table team_projects (
    org_id uuid not null references organizations (id),
    team_id uuid not null references teams (id) on delete cascade,
    project_id uuid not null references projects (id),
    relation text not null check (relation in ('admin', 'triager', 'viewer')),
    created_at timestamptz not null default now(),
    created_by uuid references principals (id),
    primary key (team_id, project_id)
);

create index team_projects_by_project on team_projects (project_id);

alter table team_projects enable row level security;
alter table team_projects force row level security;
create policy tenant on team_projects for all
    using (org_id = app_org()) with check (org_id = app_org());
grant select, insert, update, delete on team_projects to quorum_platform_app;

-- A person is a member of a team, and of nothing else: a role on a team would be a role nothing reads.
alter table memberships drop constraint memberships_relation_check;
alter table memberships add constraint memberships_relation_check
    check (relation in ('admin', 'triager', 'viewer', 'member'));
alter table memberships add constraint memberships_member_of_a_team
    check ((object_type = 'team') = (relation = 'member'));

-- Who holds a role on a project, and who is in a team: the primary key finds what a person holds, and not who holds it.
create index memberships_by_object on memberships (org_id, object_type, object_id);

-- +goose Down

-- The members of teams go, since the relation is none the older table takes. Forced row-level security binds the owner, who has
-- no organization bound here, so it is lifted for this one statement, in the migration's own transaction.
alter table memberships no force row level security;
delete from memberships where object_type = 'team';
alter table memberships force row level security;
drop index memberships_by_object;
alter table memberships drop constraint memberships_member_of_a_team;
alter table memberships drop constraint memberships_relation_check;
alter table memberships add constraint memberships_relation_check
    check (relation in ('admin', 'triager', 'viewer'));
drop table team_projects;
drop table teams;
