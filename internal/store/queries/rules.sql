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

-- name: RecheckByRow :many
-- The suppressions that a run's reading may lift because the row of code their finding cites changed: for each finding the run
-- found, the suppression that holds its axis now when that suppression is one of a re-check of the row, has not expired, and was
-- made of what an earlier run showed. With the digest of the row the person was shown, which the trigger keeps (none when the
-- trigger keeps none), and the evidence of the occurrence the run holds, for the caller to read the row of.
--
-- A finding is the canonical one, merged into none, and the run found it when it holds an occurrence of the finding or of one of its
-- aliases, as finding_state reads the finding's last occurrence: its own, and, where it holds none, the lowest numbered alias's. A finding
-- the run is not the last to have found is left out: a result read late is the history of the finding, not what it is. The
-- rule reads the decisions of the findings the run holds, by the index of a finding's decisions, and not those of the table.
with seen as (
    select distinct on (canon.id)
        canon.id as finding_id, canon.number, o.evidence, o.evidence_row
    from occurrences o
    join findings a on a.id = o.finding_id
    join findings canon on canon.id = coalesce(a.merged_into, a.id) and canon.merged_into is null
    where o.run_id = sqlc.arg(run_id)::uuid and canon.last_run = sqlc.arg(number)::int
    order by canon.id, (a.id = canon.id) desc, a.number
)
select
    h.id as decision, s.finding_id, s.number as finding_number,
    coalesce(h.trigger ->> 'row', '')::text as kept_row, s.evidence, s.evidence_row
from seen s
join lateral (
    select d.id, d.value, d.expires_at, d.trigger, d.evidence
    from decisions d
    where d.finding_id = s.finding_id and d.axis = 'suppression' and not exists (select 1 from decisions n where n.supersedes = d.id)
) h on true
where h.value = 'suppressed' and h.trigger ->> 'recheck' = 'row'
  and (h.expires_at is null or h.expires_at > now())
  and coalesce((h.evidence ->> 'run')::int, 0) < sqlc.arg(number)::int
order by s.number;

-- name: RecheckByFile :many
-- The suppressions that a run's reading may lift because the file of their finding is one the run lists: for each file a profile
-- of the run lists as reviewed, in whatever status, the findings of the project of that profile and file whose suppression is one of a
-- re-check of the file, which has not expired and was made of what an earlier run showed. The caller asks it of a review of a range of
-- changes alone, whose listing of a file says the file changed. A finding is the canonical one, merged into none, and the run need not
-- have found it. A profile's file is matched as the findings' own index reads it, by the digests of both texts and by the texts.
select h.id as decision, f.id as finding_id, f.number as finding_number
from run_files rf
join findings f on f.project_id = sqlc.arg(project_id)::uuid and f.merged_into is null
    and text_sha256(f.profile) = text_sha256(rf.profile) and f.profile = rf.profile
    and text_sha256(f.file) = text_sha256(rf.path) and f.file = rf.path
join lateral (
    select d.id, d.value, d.expires_at, d.trigger, d.evidence
    from decisions d
    where d.finding_id = f.id and d.axis = 'suppression' and not exists (select 1 from decisions n where n.supersedes = d.id)
) h on true
where rf.run_id = sqlc.arg(run_id)::uuid
  and h.value = 'suppressed' and h.trigger ->> 'recheck' = 'file'
  and (h.expires_at is null or h.expires_at > now())
  and coalesce((h.evidence ->> 'run')::int, 0) < sqlc.arg(number)::int
order by f.number;
