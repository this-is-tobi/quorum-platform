-- +goose Up

-- What a run says of each of its profiles that makes its silence about a finding no
-- evidence, whatever it says of the finding's file, read once when the run is read so
-- that a finding's history reads no run's meta (PF14, PF62, PF66). By profile id, an
-- object of: asksNothing, the profile's finder was asked nothing, so its files read
-- reviewed; gap, the reason of the first gap of the profile that names no file and can
-- drop a finding without placing it in a file; scannerGap, the same for a scanner's
-- finding, which a gap of a scanner report can drop too; scanners, the names of the
-- scanners whose reports the run read for the profile; and withheld, a public view
-- whose profile withheld discarded findings. No key of the database holds any of it.
alter table runs add column profile_facts jsonb;

-- The reason of the first gap of the profile that names the file, beside whether one does.
alter table run_files add column gap_reason text;

-- +goose Down

alter table run_files drop column gap_reason;
alter table runs drop column profile_facts;
