-- +goose Up

-- When the session's person signed in, by the platform's clock: what the provider's ID token says (its auth_time), or the moment the
-- code of one machine was typed. A session whose provider does not say, or that was begun before this column, holds none, and
-- its person signs in again before they change who can do what.
alter table sessions add column auth_at timestamptz;

-- A sign-in begun to confirm who is at the browser (a step-up): the person it must be, and the session it ends once it is them.
-- The provider's answer comes from another site, which the session's Strict cookie is not sent with, so the login keeps both.
alter table logins add column step_up_person uuid references principals (id);
alter table logins add column step_up_session bytea check (octet_length(step_up_session) = 32);
alter table logins add constraint logins_step_up check ((step_up_person is null) = (step_up_session is null));

-- +goose Down
alter table logins drop constraint logins_step_up;
alter table logins drop column step_up_session;
alter table logins drop column step_up_person;
alter table sessions drop column auth_at;
