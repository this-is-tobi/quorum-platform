-- +goose NO TRANSACTION
-- +goose Up

-- Two indexes of findings, the largest table the platform holds: the one a proposal reads, and the one a merge
-- reads. Both are built concurrently, since a plain build holds off every write to the table, an upload's among
-- them, until it ends. A concurrent build cannot run in a transaction, so this migration is the one that has
-- none, and goose runs each statement as it comes.
--
-- The first is the index a proposal reads: the findings of a project that share a coarse key, which is a
-- finding's profile, file, category and function. A finding with no function has no coarse key and is left out
-- of the index, since profile, file and category alone match any two findings of a file.
--
-- A key of a btree holds at most 2704 bytes and a path may be 4 KiB, a profile's id has no bound and a
-- later release may not bound a function: the key holds the SHA-256 of each text, 32 bytes whatever it
-- digests, as run_files' does (00006_digest_keys.sql). The query that reads it compares the raw columns
-- too, so two texts of one digest are never read as each other.
--
-- The second is the index of a finding's aliases, which are the rows that name it in merged_into: a few
-- findings of a project that has thousands. With the index, what reads a finding's aliases (its page, its
-- history, the last occurrence the view finding_state reads) is a lookup that finds none at once for a finding
-- that has none, and not a scan of the table. A query that joins on merged_into asks for merged_into is not
-- null as well: the planner proves a partial index's condition from the clauses of one table alone, and not
-- from a join's.
--
-- A build that fails, or that is ended, leaves its index behind, invalid, and `create index if not exists`
-- finds it by its name and builds nothing, so that the migration would end well and no query would use it.
-- An index that does not hold is dropped first, and one that does is left as it is. The drop is plain, since
-- a concurrent one cannot run inside a block of statements: no query reads an invalid index, so what it
-- waits for and holds is the table's lock for the instant the catalog changes.
-- +goose StatementBegin
do $$
begin
    if exists (select 1 from pg_index where indexrelid = to_regclass('public.findings_by_coarse_key') and not indisvalid) then
        drop index public.findings_by_coarse_key;
    end if;
    if exists (select 1 from pg_index where indexrelid = to_regclass('public.findings_by_merged_into') and not indisvalid) then
        drop index public.findings_by_merged_into;
    end if;
end
$$;
-- +goose StatementEnd

create index concurrently if not exists findings_by_coarse_key on findings (
    org_id, project_id, text_sha256(profile), text_sha256(file), text_sha256(category), text_sha256(function)
) where function is not null and function <> '';

create index concurrently if not exists findings_by_merged_into on findings (merged_into) where merged_into is not null;

-- +goose Down

drop index if exists findings_by_merged_into;

drop index if exists findings_by_coarse_key;
