-- name: GetOrgSettings :one
-- The organization's expiries, in days. An organization that never saved them has no row, which the caller reads as the
-- defaults: the policy shows this organization's row alone.
select not_exploitable_days, suppression_days from org_settings;

-- name: UpsertOrgSettings :one
-- The organization's expiries saved: the first save makes the row, and each next replaces both days, with who saved them and
-- when. A decision keeps the time it expires at, so a save changes no decision made before it.
insert into org_settings (org_id, not_exploitable_days, suppression_days, updated_by, updated_at)
values (app_org(), $1, $2, $3, now())
on conflict (org_id) do update set
    not_exploitable_days = excluded.not_exploitable_days,
    suppression_days = excluded.suppression_days,
    updated_by = excluded.updated_by,
    updated_at = excluded.updated_at
returning not_exploitable_days, suppression_days;
