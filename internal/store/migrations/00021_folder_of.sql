-- +goose Up

-- The folder a file sits in: what the open findings of a project are counted by, and what the queue's folder word
-- compares a finding with, so that a count and the list that opens from it cannot disagree. It is that folder alone and
-- never what is under it, and `.` is the repository's root. It never gives an empty text, which a filter reads as every
-- folder: a file whose one slash begins its path sits in `/`. It reads no table, so it holds no row of anyone's.
-- +goose StatementBegin
create function folder_of(file text) returns text
language sql immutable parallel safe
as $$ select case when strpos(file, '/') = 0 then '.' else coalesce(nullif(left(file, -strpos(reverse(file), '/')), ''), '/') end $$;
-- +goose StatementEnd

-- +goose Down

drop function folder_of(text);
