-- +goose Up

-- A sign-in that a terminal began for no project that takes results.
--
-- Anyone may begin a sign-in, so its answer says nothing of which projects the organization has: a slug that names
-- none, or an archived project, is given codes as any other is. The row is what makes the polls that follow answer
-- alike too: it waits, and it ends. It names no project, so no code typed on a project's page finds it, and the check
-- holds that no person ever decided it.
alter table device_logins alter column project_id drop not null;
alter table device_logins add constraint device_logins_decided_at_a_project
    check (project_id is not null or state = 'pending');

-- +goose Down

-- The sign-ins of no project go, since the column holds none again. Forced row-level security binds the owner, who has no
-- organization bound here, so it is lifted for this one statement, in the migration's own transaction.
alter table device_logins no force row level security;
delete from device_logins where project_id is null;
alter table device_logins force row level security;
alter table device_logins drop constraint device_logins_decided_at_a_project;
alter table device_logins alter column project_id set not null;
