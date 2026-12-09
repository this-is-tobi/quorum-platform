-- +goose Up

-- A project that is archived takes no new result: its uploads and its decisions are refused, and the
-- organization's aggregates leave it out. It is read as it was, and restored by clearing both columns.
-- Who archived it is kept with when, and the check says one is never kept without the other.
--
-- No grant: the app's role already updates projects, and these two columns are part of the row.
alter table projects
    add column archived_at timestamptz,
    add column archived_by uuid references principals (id),
    add constraint projects_archived_together check ((archived_at is null) = (archived_by is null));

-- +goose Down

alter table projects
    drop constraint projects_archived_together,
    drop column archived_by,
    drop column archived_at;
