-- +goose Up

-- A key of a btree holds at most 2704 bytes of a row, and a result names a file by
-- the path its diff gives, which git allows up to 4 KiB, and a profile by an id
-- with no bound. A row of run_files keyed by both whole is refused as the index's,
-- and the upload of a result PostgreSQL could otherwise keep answers 500. So the
-- coverage of a file is keyed by the SHA-256 of its profile and of its path, 32
-- bytes whatever they digest: SHA-256 and not MD5, which a server whose OpenSSL
-- runs in FIPS mode refuses.
--
-- text_sha256 is the SHA-256 of a text's UTF-8 bytes. An index's expression must be
-- immutable, and convert_to is only stable, since a conversion could in principle be
-- redefined; the database's encoding is fixed when it is made, and the conversion
-- to UTF-8 is the server's own, so the digest of a text never changes, which is what
-- this function declares. A function declared immutable over a stable one is never
-- inlined, so the index holds the function, which every query that reads it names.
--
-- Two paths of one digest are kept as the first: a query that reads the coverage
-- of a file compares the profile and the path themselves too, so the second
-- reads as a file the run did not cover, which is no evidence, and never as the
-- first file's coverage.
--
-- The other keys on what a result writes are bounded: a fingerprint's rank is a
-- safe integer, which the cross-checks hold it to, so a fingerprint is at most
-- 33 characters, and no other key holds a result's text.
-- +goose StatementBegin
create function text_sha256(value text) returns bytea
language sql immutable strict parallel safe
as $$ select sha256(convert_to(value, 'UTF8')) $$;
-- +goose StatementEnd

alter table run_files drop constraint run_files_pkey;
create unique index run_files_by_digests on run_files (run_id, text_sha256(profile), text_sha256(path));

-- +goose Down

drop index run_files_by_digests;
alter table run_files add primary key (run_id, profile, path);
drop function text_sha256(text);
