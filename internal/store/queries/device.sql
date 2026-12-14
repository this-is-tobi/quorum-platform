-- name: InsertDeviceLogin :one
-- A sign-in that a terminal began, kept as the hash of each of its two codes. A user code that a sign-in of the
-- project that waits holds already is not stored and returns no row, so that the caller draws another: the unique
-- index of the waiting codes is the guard, and "do nothing" keeps the transaction usable for the next draw.
insert into device_logins (org_id, project_id, device_hash, user_hash, created_at, expires_at)
values (app_org(), sqlc.arg(project_id), sqlc.arg(device_hash), sqlc.arg(user_hash), sqlc.arg(created_at), sqlc.arg(expires_at))
on conflict (project_id, user_hash) where state = 'pending' do nothing
returning id;

-- name: DecideDeviceLogin :one
-- A person allows or denies the sign-in that waits under a code at a project, once: a code that was decided, used or
-- ended, or that no sign-in of this project holds, is not found. The end the code has is returned, so that the person
-- is told until when the terminal may take what was allowed. Its time is the platform's clock, the one that began it.
update device_logins
set state = sqlc.arg(state), person_id = sqlc.arg(person_id)::uuid, decided_at = sqlc.arg(now)::timestamptz
where project_id = sqlc.arg(project_id) and user_hash = sqlc.arg(user_hash) and state = 'pending' and expires_at > sqlc.arg(now)::timestamptz
returning expires_at;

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
-- makes the second read the first's result and find nothing. A sign-in that ended is not taken.
update device_logins set state = 'used'
where id = sqlc.arg(id) and state = 'allowed' and expires_at > sqlc.arg(now)::timestamptz
returning person_id, project_id;

-- name: DeleteEndedDeviceLogins :execrows
-- The sign-ins whose time ended before a time, how many there were.
delete from device_logins where expires_at < sqlc.arg(before)::timestamptz;
