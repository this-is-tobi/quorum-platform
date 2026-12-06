#!/bin/sh
# Runs once, when the database's volume is empty, as the image's superuser, which only creates roles and
# a database (PF18): the owner of the schema, which is no superuser and bypasses no row-level security,
# its database, and the role the platform serves as. The passwords are read from the files Compose
# mounts, by psql itself, so that none is on a command line, in the environment or in a log.
set -eu

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres <<'SQL'
\set owner_password `cat /run/secrets/owner_password`
\set app_password `cat /run/secrets/app_password`

create role quorum_platform login nosuperuser nobypassrls createdb password :'owner_password';
create role quorum_platform_app login nosuperuser nobypassrls nocreatedb password :'app_password';

-- From template0 and UTF8: the history's text digests rest on the encoding.
create database quorum_platform owner quorum_platform template template0 encoding 'UTF8';
SQL
