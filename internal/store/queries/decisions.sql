-- name: FindingIDByNumber :one
-- The finding of a project that a route's path names by its number.
select id from findings where project_id = $1 and number = $2;

-- name: LockFindingToDecide :one
-- The finding of a project that a decision is on, held for key share until the transaction ends, with the finding it
-- was merged into, none for one that was not. A confirm takes the same row for update, which a key share holds up, so
-- a decision that comes while a confirm has the row waits for it and reads the merge it made, and one that has the row
-- first holds the confirm back until it is recorded: a decision never lands after the merge. A key share is the lock
-- the decision's insert takes of the row anyway, so nothing else that writes the finding waits for it more than for that.
select id, merged_into from findings where project_id = $1 and number = $2 for key share;

-- name: FindingNumber :one
-- The number a finding has in its project.
select number from findings where id = $1;

-- name: CurrentDecision :one
-- The decision that holds one axis of a finding now: the one no other decision follows. Each axis is
-- one chain, since a decision is followed by at most one and a chain has one first decision, so
-- there is at most one. The decider is the name the person signed in under, or their subject when the
-- provider gave no name. A decision of a batch names it, and how many decisions it made on the finding's own project:
-- the whole number would tell a person of one project that the batch reached others.
select d.id, d.axis, d.value, d.reason, d.locations, d.note, d.created_at, d.expires_at, d.supersedes,
       coalesce(nullif(p.name, ''), p.subject, '')::text as decider,
       d.batch, (select count(*) from decisions b join findings bf on bf.id = b.finding_id
                 where b.batch = d.batch and bf.project_id = f.project_id)::int as batch_size,
       d.decider_type, d.trigger, (case when d.decider_type = 'rule' then d.evidence end)::jsonb as rule_evidence
from decisions d
join findings f on f.id = d.finding_id
left join principals p on p.id = d.decider_id
where d.finding_id = $1 and d.axis = $2 and not exists (select 1 from decisions s where s.supersedes = d.id);

-- name: InsertDecision :one
-- A person's decision, with what they were shown, how long they took, and the batch it was recorded in, when
-- it was one of many, and, for a suppression, its trigger: the re-check it holds until and, for a re-check of the
-- row, the digest of the row the person was shown. It is the only write a person's decision ever has: a decision is
-- never updated, and the one it follows is not touched. A decision
-- that follows one that another decision follows already, or that is the first of an axis which has
-- one, meets a unique key and writes nothing, so that no row comes back: that is the person who
-- decided second.
insert into decisions (org_id, finding_id, axis, value, reason, locations, note, decider_type, decider_id,
                       evidence, created_at, expires_at, supersedes, decision_ms, batch, trigger)
values (app_org(), $1, $2, $3, sqlc.narg(reason), sqlc.narg(locations), sqlc.narg(note), 'person', $4,
        $5, $6, sqlc.narg(expires_at), sqlc.narg(supersedes), sqlc.narg(decision_ms), sqlc.narg(batch), sqlc.narg(trigger))
on conflict do nothing
returning id;

-- name: InsertRuleDecision :one
-- The decision a rule makes after the one that holds an axis now, which the caller read: a decision of the kind rule, that
-- no person made, of the value given, with its trigger, dated at the time of the database, and never before the
-- decision it follows. It is written in the transaction that reads a run, and written as a person's decision is: it follows
-- the decision it read, and a decision that follows one that another decision follows already meets the unique key and writes
-- nothing, so that no row comes back. That is a person's decision made at the same time, which the rule leaves be: the rule
-- skips the finding for this run, since a person's decision is the later reading of what holds.
insert into decisions (org_id, finding_id, axis, value, decider_type, created_at, trigger, supersedes)
select app_org(), h.finding_id, h.axis, sqlc.arg(value)::text, 'rule', greatest(now(), h.created_at + interval '1 microsecond'),
       sqlc.arg(trigger)::jsonb, h.id
from decisions h
where h.id = sqlc.arg(head)::uuid
on conflict do nothing
returning id;

-- name: FindingDecisions :many
-- Every decision of a finding on every axis, the newest first, with the name of the person who made it, and
-- for a decision of a batch the batch's id and how many decisions it made on the finding's own project.
select d.id, d.axis, d.value, d.reason, d.locations, d.note, d.created_at, d.expires_at, d.supersedes,
       coalesce(nullif(p.name, ''), p.subject, '')::text as decider,
       d.batch, (select count(*) from decisions b join findings bf on bf.id = b.finding_id
                 where b.batch = d.batch and bf.project_id = f.project_id)::int as batch_size,
       d.decider_type, d.trigger, (case when d.decider_type = 'rule' then d.evidence end)::jsonb as rule_evidence
from decisions d
join findings f on f.id = d.finding_id
left join principals p on p.id = d.decider_id
where d.finding_id = $1
order by d.created_at desc, d.id;
