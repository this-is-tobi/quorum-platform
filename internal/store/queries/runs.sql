-- name: RunByDigest :one
-- The run of a project that holds exactly these bytes, if there is one: the same bytes twice are
-- one run. With the gaps it lists, which the outcome of an upload names.
select number, quorum_version, view, source, status, counts, run_gaps(meta) as gaps
from runs where project_id = $1 and digest = $2;

-- name: TakeRunNumber :one
-- The number the project's next run takes, and the project's row held until the transaction ends:
-- two results of one project are numbered, and read, one after the other, in the order the
-- project received them. It also says when the project was archived, none while it is active: the row is
-- held exclusively, so an archive that committed first is seen here and one that comes later waits for
-- the transaction. A project archived is told by the caller, which ends the transaction and so gives
-- the number back. No share lock is taken before this update: two uploads that each took one would wait
-- for the other's to be released, and the database would end one of them as a deadlock.
update projects set next_run = next_run + 1 where id = $1 returning (next_run - 1)::int as number, archived_at;

-- name: InsertRun :one
-- A result received: its bytes gzipped with their digest and size, and the release it names. It
-- is stored unread, and read in the same transaction when its release is one the platform holds.
-- The time it was received is taken here, once the project's row is held, so that the numbers and the
-- times of a project's runs run in the same order. Its provenance says who submitted it, and a run
-- that CI submitted keeps the claims the issuer's token made of the job.
insert into runs (org_id, project_id, number, provenance, uploaded_by, quorum_version, digest, bytes_gz, size_bytes, status, claims, received_at)
values (app_org(), $1, $2, sqlc.arg(provenance), sqlc.narg(uploaded_by), $3, $4, $5, $6, 'stored-unread', sqlc.narg(claims), clock_timestamp())
returning id, received_at;

-- name: MarkRunRead :exec
-- What was read of a result: the run is read, with its view, its source, its profiles, its counts, its
-- meta and when it started, and how long reading it took, and what it says of each profile that makes
-- its silence about a finding no evidence.
update runs set
    status = 'read', view = $2, source = $3, profiles = $4, family = $5, meta = $6, counts = $7,
    started_at = $8, duration_ms = $9, read_at = clock_timestamp(), ingest_ms = $10, profile_facts = $11
where id = $1;

-- name: RefuseRun :exec
-- A run whose read failed when the platform came to it: refused, with the problem's code and title,
-- and never read again.
update runs set status = 'refused', refusal = $2 where id = $1;

-- name: InsertRunFiles :exec
-- What a run reviewed of each file, which is what makes "not seen" mean something. A file a
-- coverage lists twice is written once, and so is a second file whose profile and path share
-- the first's digests, which a key of digests cannot tell apart. A gap's reason is the first gap's
-- of the profile that names the file.
insert into run_files (org_id, run_id, profile, path, status, reason, has_left, has_gap, gap_reason)
select app_org(), sqlc.arg(run_id)::uuid, f.profile, f.path, f.status, nullif(f.reason, ''), f.has_left, f.has_gap,
       nullif(f.gap_reason, '')
from (
    select
        unnest(sqlc.arg(profiles)::text[]) as profile,
        unnest(sqlc.arg(paths)::text[]) as path,
        unnest(sqlc.arg(statuses)::text[]) as status,
        unnest(sqlc.arg(reasons)::text[]) as reason,
        unnest(sqlc.arg(has_left)::boolean[]) as has_left,
        unnest(sqlc.arg(has_gap)::boolean[]) as has_gap,
        unnest(sqlc.arg(gap_reasons)::text[]) as gap_reason
) as f
on conflict (run_id, text_sha256(profile), text_sha256(path)) do nothing;

-- name: LockProject :exec
-- A project's row, held until the transaction ends, for the transaction that reads a run of it.
select 1 from projects where id = $1 for update;

-- name: UnreadVersions :many
-- The releases of quorum that wrote the runs stored unread, each once: the platform says which of them it now reads.
select distinct quorum_version from runs where status = 'stored-unread' order by quorum_version;

-- name: NextPendingRun :one
-- The first run stored unread whose release is one the platform now reads, and which the pass has
-- not already failed to read, taken for the transaction and skipped by any other that has it:
-- several servers share the work, and no run is read twice. With how it reached the platform, which the hooks that
-- follow its read are told.
select id, project_id, number, provenance, claims, quorum_version, bytes_gz, size_bytes, digest
from runs
where status = 'stored-unread' and quorum_version = any(sqlc.arg(versions)::text[])
  and id <> all(sqlc.arg(failed)::uuid[])
order by project_id, number
for update skip locked
limit 1;

-- name: ListRuns :many
-- A page of the runs of a project, the newest first: those numbered below the cursor's when there is one, and at
-- most the limit's. With, for a run that was read, the gaps it lists, how long it took and its usage as the result
-- states it, and for every run how it reached the platform: its provenance, the name of the person who uploaded
-- it and the claims of the CI job that submitted it.
select r.number, r.source, r.quorum_version, r.view, r.status, r.received_at, r.counts, run_gaps(r.meta) as gaps, r.duration_ms,
       (r.meta -> 'usage')::jsonb as usage, r.provenance, r.claims, coalesce(p.name, '')::text as uploaded_by
from runs r left join principals p on p.id = r.uploaded_by
where r.project_id = sqlc.arg(project_id)::uuid and (sqlc.narg(after)::int is null or r.number < sqlc.narg(after)::int)
order by r.number desc
limit sqlc.arg(row_limit)::int;

-- name: RunFoundFirst :many
-- How many of the findings each of the runs named kept were found first in it: a finding is new in the run whose
-- number is its first, however late that run was read. One rule for the runs' list and for the graphs of the
-- stats, so that the two say the same of a run. A run that found none first has no row. An alias, a finding that was
-- merged into another, is found first by no run: the finding it was merged into is the one that was found.
select r.number, count(*)::int as found_first
from runs r
join occurrences o on o.run_id = r.id and o.list = 'kept'
join findings f on f.id = o.finding_id and f.first_run = r.number and f.merged_into is null
where r.project_id = sqlc.arg(project_id)::uuid and r.number = any(sqlc.arg(runs)::int[])
group by r.number;

-- name: RunCounts :one
-- How many runs a project holds, over every page of its list, and how many of them are stored unread and refused.
select count(*)::int as total,
       (count(*) filter (where status = 'stored-unread'))::int as stored_unread,
       (count(*) filter (where status = 'refused'))::int as refused
from runs where project_id = $1;

-- name: GetRun :one
-- A run of a project by its number, with the name of the person who uploaded it and the claims of the CI job that
-- submitted it.
select r.number, r.provenance, r.claims, r.quorum_version, r.view, r.source, r.status, r.refusal, r.meta, r.counts, r.profiles,
       r.started_at, r.duration_ms, r.received_at, r.ingest_ms, coalesce(p.name, '')::text as uploaded_by
from runs r left join principals p on p.id = r.uploaded_by
where r.project_id = $1 and r.number = $2;

-- name: RunVotes :many
-- The votes the panel cast on a run's findings, counted for each profile the findings are of: a vote that gave
-- no answer is one of them.
select f.profile, count(*)::int as votes
from runs r
join occurrences o on o.run_id = r.id
join votes v on v.occurrence_id = o.id
join findings f on f.id = o.finding_id
where r.project_id = $1 and r.number = $2
group by f.profile;

-- name: GetRunBytes :one
-- The bytes of a run as they were uploaded, gzipped, with their digest and size.
select bytes_gz, digest, size_bytes from runs where project_id = $1 and number = $2;
