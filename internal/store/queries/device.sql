-- name: InsertDeviceLogin :one
-- A sign-in that a terminal began, kept as the hash of each of its two codes. A user code that a sign-in of the
-- project that waits holds already is not stored and returns no row, so that the caller draws another: the unique
-- index of the waiting codes is the guard, and "do nothing" keeps the transaction usable for the next draw. A sign-in
-- with no project is one that was begun for a slug that takes no results: it waits and ends, and is never decided.
insert into device_logins (org_id, project_id, device_hash, user_hash, created_at, expires_at)
values (app_org(), sqlc.narg(project_id), sqlc.arg(device_hash), sqlc.arg(user_hash), sqlc.arg(created_at), sqlc.arg(expires_at))
on conflict (project_id, user_hash) where state = 'pending' do nothing
returning id;

-- name: DecideDeviceLogin :one
-- A person allows or denies the sign-in that waits under a code at a project, once: a code that was decided, used or
-- ended, or that no sign-in of this project holds, is not found. The time of the decision is returned, so that the person
-- is told until when the token that an allowed sign-in gives will last: its ten minutes begin there. It is the platform's
-- clock, the one that began the sign-in.
update device_logins
set state = sqlc.arg(state), person_id = sqlc.arg(person_id)::uuid, decided_at = sqlc.arg(now)::timestamptz
where project_id = sqlc.arg(project_id)::uuid and user_hash = sqlc.arg(user_hash) and state = 'pending' and expires_at > sqlc.arg(now)::timestamptz
returning id, decided_at::timestamptz as decided_at;

-- name: DeviceLoginStartedAt :one
-- When the terminal began the sign-in that waits under a code at a project, for the first step of the page, which asks
-- what a code is before it shows what it would allow and changes nothing. What it finds is what DecideDeviceLogin
-- would decide: a code that was decided, used or ended, or that no sign-in of this project holds, is not found.
select created_at from device_logins
where project_id = sqlc.arg(project_id)::uuid and user_hash = sqlc.arg(user_hash) and state = 'pending' and expires_at > sqlc.arg(now)::timestamptz;

-- name: DeviceLoginByHash :one
-- The sign-in a device code's hash names, as it stands. It is read without a lock: what is decided from it is written
-- by a statement that holds the row's state in its own condition.
select id, project_id, state, person_id, interval_s, last_poll_at, expires_at
from device_logins
where device_hash = $1;

-- name: TouchDeviceLogin :exec
-- A poll of a sign-in that still waits: when it asked, and the interval it must keep from now on, which grows when it
-- asked too soon.
update device_logins set last_poll_at = sqlc.arg(polled_at)::timestamptz, interval_s = sqlc.arg(interval_s)
where id = sqlc.arg(id) and state = 'pending';

-- name: UseDeviceLogin :one
-- The terminal takes what a person allowed, once: the state moves from allowed to used in this one statement, and only
-- the poll that it returns a row to may mint a token. Two polls at once for one code are two of these, and the row's lock
-- makes the second read the first's result and find nothing. A sign-in that ended is not taken. The time the person allowed
-- it is returned, which is where the token's ten minutes begin.
update device_logins set state = 'used'
where id = sqlc.arg(id) and state = 'allowed' and expires_at > sqlc.arg(now)::timestamptz
returning person_id, project_id::uuid as project_id, decided_at::timestamptz as decided_at;

-- name: DeleteEndedDeviceLogins :execrows
-- The sign-ins whose time ended before a time, how many there were.
delete from device_logins where expires_at < sqlc.arg(before)::timestamptz;
