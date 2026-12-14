-- name: ProposeMatches :execrows
-- For each finding the run made, which is a finding whose first run is the run's and whose function is neither
-- null nor empty, the proposal that it may be the same as the finding of its coarse key that was seen most
-- recently: one of the project with the new finding's profile, file, category and function, that the run did not
-- find (nor by the fingerprint of an alias merged into it), that is not merged, and that no confirmed or split
-- proposal pairs with the new finding, in either order.
-- A finding whose first run is the run's was found by it, so the new findings are told by the run's occurrences.
-- Each text is compared by its digest, which the index of the key holds, and by itself, so that two texts of one
-- digest are never read as each other. Nothing of the older finding is copied: a proposal is all there is of
-- it, and the new finding is as undecided as any (T28). One proposal for each new finding, and none for one that
-- has its own already, which a run read again after a failure meets. Returns how many were written.
insert into match_proposals (org_id, project_id, finding_id, candidate_id, run_id)
select distinct on (made.id) app_org(), made.project_id, made.id, candidate.id, r.id
from runs r
join occurrences o on o.run_id = r.id
join findings made on made.id = o.finding_id and made.first_run = r.number and made.project_id = r.project_id
join findings candidate on candidate.org_id = made.org_id and candidate.project_id = made.project_id
    and text_sha256(candidate.profile) = text_sha256(made.profile) and candidate.profile = made.profile
    and text_sha256(candidate.file) = text_sha256(made.file) and candidate.file = made.file
    and text_sha256(candidate.category) = text_sha256(made.category) and candidate.category = made.category
    and text_sha256(candidate.function) = text_sha256(made.function) and candidate.function = made.function
    and candidate.function is not null and candidate.function <> ''
    and candidate.id <> made.id and candidate.merged_into is null
where r.id = sqlc.arg(run_id)::uuid
  and made.function is not null and made.function <> ''
  and not exists (select 1 from occurrences seen where seen.run_id = r.id and seen.finding_id = candidate.id)
  and not exists (
      select 1 from findings alias join occurrences seen on seen.finding_id = alias.id
      where alias.merged_into is not null and alias.merged_into = candidate.id and seen.run_id = r.id)
  and not exists (
      select 1 from match_proposals decided
      where decided.state in ('confirmed', 'split')
        and ((decided.finding_id = made.id and decided.candidate_id = candidate.id)
          or (decided.finding_id = candidate.id and decided.candidate_id = made.id)))
order by made.id, candidate.last_seen_at desc, candidate.number desc
on conflict do nothing;

-- name: FindingProposals :many
-- The proposals of a project in which a finding is either side, the oldest first, or the one the caller names when it
-- names one: each with the finding it is about, which is the new finding, and the candidate, as the person who answers
-- it needs to see them: the number, file, last run, and the line, summary and evidence of the last occurrence. With who
-- answered it and when, none while it waits.
--
-- The last occurrence of a side is read as finding_state reads it: the finding's own occurrence of its last run, or,
-- where it has none, the one of its lowest numbered alias that the run found. It is probed by that run and that finding
-- in a lateral subquery of its own for each side, which reads the proposals' two findings and no others: the view,
-- joined twice, was planned over every finding of the organization, and the read grew with them, on the card's every
-- page and twice inside each confirm and split, which hold the project against an upload.
select
    mp.id, mp.state, mp.finding_id, mp.candidate_id, r.number as run, mp.decided_at,
    coalesce(nullif(p.name, ''), p.subject, '')::text as decider,
    nf.number as finding_number, nf.file as finding_file, nf.last_run as finding_last_run, nf.profile, nf.category, nf.function,
    ne.line as finding_line, ne.summary as finding_summary, ne.evidence as finding_evidence,
    cf.number as candidate_number, cf.file as candidate_file, cf.last_run as candidate_last_run,
    ce.line as candidate_line, ce.summary as candidate_summary, ce.evidence as candidate_evidence
from match_proposals mp
join runs r on r.id = mp.run_id
join findings nf on nf.id = mp.finding_id
join findings cf on cf.id = mp.candidate_id
cross join lateral (
    select o.line, o.summary, o.evidence
    from runs lr
    cross join lateral (
        select oo.line, oo.summary, oo.evidence, 0 as nth from occurrences oo
        where oo.run_id = lr.id and oo.finding_id = nf.id
        union all
        select oo.line, oo.summary, oo.evidence, a.number as nth from findings a
        join occurrences oo on oo.run_id = lr.id and oo.finding_id = a.id
        where a.merged_into is not null and a.merged_into = nf.id
    ) o
    where lr.project_id = nf.project_id and lr.number = nf.last_run
    order by o.nth
    limit 1
) ne
cross join lateral (
    select o.line, o.summary, o.evidence
    from runs lr
    cross join lateral (
        select oo.line, oo.summary, oo.evidence, 0 as nth from occurrences oo
        where oo.run_id = lr.id and oo.finding_id = cf.id
        union all
        select oo.line, oo.summary, oo.evidence, a.number as nth from findings a
        join occurrences oo on oo.run_id = lr.id and oo.finding_id = a.id
        where a.merged_into is not null and a.merged_into = cf.id
    ) o
    where lr.project_id = cf.project_id and lr.number = cf.last_run
    order by o.nth
    limit 1
) ce
left join principals p on p.id = mp.decided_by
where mp.project_id = sqlc.arg(project_id)::uuid
  and (mp.finding_id = sqlc.arg(finding)::uuid or mp.candidate_id = sqlc.arg(finding)::uuid)
  and (sqlc.narg(proposal)::uuid is null or mp.id = sqlc.narg(proposal)::uuid)
order by mp.created_at, mp.id;

-- name: LockFindingPair :many
-- Two findings of a confirm, held until the transaction ends, in the order of their ids whichever the caller names
-- first: two confirms that share a finding take its row one after the other, and never each the other's. With the finding
-- each was merged into, none for one that was not, as the rows are now that the lock is held.
select id, merged_into from findings
where id in (sqlc.arg(first)::uuid, sqlc.arg(second)::uuid)
order by id
for update;

-- name: DecideProposal :one
-- A person's answer to a proposal that waits: its state, who answered, when, and how long they took, as a decision's
-- is kept. No row comes back for a proposal that does not wait, which another answer decided first.
update match_proposals set
    state = sqlc.arg(state)::text, decided_by = sqlc.arg(decided_by)::uuid, decided_at = sqlc.arg(decided_at)::timestamptz,
    decision_ms = sqlc.narg(decision_ms)::int
where id = sqlc.arg(id)::uuid and state = 'pending'
returning id;

-- name: ProposalState :one
-- What a proposal is now, for the answer that was too late to decide it.
select state from match_proposals where id = $1;

-- name: MergeFinding :exec
-- The finding a confirm makes an alias of another, and when. Its last run, last seen and count of runs are its own
-- again, as its occurrences say: an alias that had aliases of its own took on theirs, and no occurrence of theirs is its
-- own, which finding_state reads the last run's occurrence by. No occurrence or decision of it moves.
update findings f set
    merged_into = sqlc.arg(canonical)::uuid,
    merged_at = sqlc.arg(merged_at)::timestamptz,
    last_run = own.last_run,
    last_seen_at = own.last_seen_at,
    occurrences = own.occurrences
from (
    select max(r.number)::int as last_run, max(r.received_at) as last_seen_at, count(*)::int as occurrences
    from occurrences o join runs r on r.id = o.run_id
    where o.finding_id = sqlc.arg(alias)::uuid
) own
where f.id = sqlc.arg(alias)::uuid;

-- name: RepointAliases :exec
-- The aliases of a finding that is merged into another, which are the other's from now on: no alias is merged into an
-- alias, so that what reads a finding's aliases reads all of them.
update findings set merged_into = sqlc.arg(canonical)::uuid where merged_into = sqlc.arg(alias)::uuid;

-- name: AbsorbFinding :exec
-- What an alias had of its own that the canonical finding takes on: the later of the two last runs and of the two last seen,
-- and the runs that found either, which a finding that two runs did not both find counts once for each.
update findings c set
    last_run = greatest(c.last_run, a.last_run),
    last_seen_at = greatest(c.last_seen_at, a.last_seen_at),
    occurrences = c.occurrences + a.occurrences
from findings a
where c.id = sqlc.arg(canonical)::uuid and a.id = sqlc.arg(alias)::uuid;

-- name: RepointProposals :exec
-- The proposals that wait and name a finding that is an alias now as the one the new finding may be, which name the finding it
-- was merged into from now on: what the new finding may be is what the alias was, and the canonical finding answers for it. Not
-- those the canonical finding cannot be proposed to: the one whose new finding is the canonical finding itself, and the one whose
-- pair a person answered already. A finding has one proposal, so a pair that was answered is the canonical finding's own, with the
-- new finding as its candidate. Those are left to SupersedeProposals.
update match_proposals mp set candidate_id = sqlc.arg(canonical)::uuid
where mp.candidate_id = sqlc.arg(alias)::uuid and mp.state = 'pending'
  and mp.finding_id <> sqlc.arg(canonical)::uuid
  and not exists (
      select 1 from match_proposals answered
      where answered.state in ('confirmed', 'split')
        and answered.finding_id = sqlc.arg(canonical)::uuid and answered.candidate_id = mp.finding_id);

-- name: SupersedeProposals :exec
-- The proposals that wait and still name a finding that is an alias now as the one the new finding may be, which RepointProposals
-- could not point at the canonical finding: the alias is no finding to be the same as, and the canonical one is none that this
-- new finding may be.
update match_proposals set state = 'superseded' where candidate_id = $1 and state = 'pending';

-- name: FindingMerge :one
-- What a finding that is an alias says of itself: the number of the finding it was merged into, when, and the name of the
-- person who confirmed it, none that is empty when the proposal is not found. No row for a finding that was not merged.
select c.number, f.merged_at, coalesce(nullif(p.name, ''), p.subject, '')::text as decider
from findings f
join findings c on c.id = f.merged_into
left join match_proposals mp on mp.finding_id = f.id and mp.state = 'confirmed'
left join principals p on p.id = mp.decided_by
where f.id = $1;

-- name: FindingAliases :many
-- The numbers of the findings that were merged into a finding, the lowest first.
select number from findings where merged_into = $1 order by number;

-- name: FindingProposalRef :one
-- The proposal of a finding that waits, for its page: its own when it is a new finding, else the latest of those that name
-- it as the candidate, with the number of the finding on the other side and the finding's role, new or candidate. No row
-- when none waits.
select mp.id, (case when mp.finding_id = $1 then 'new' else 'candidate' end)::text as role, o.number as other
from match_proposals mp
join findings o on o.id = (case when mp.finding_id = $1 then mp.candidate_id else mp.finding_id end)
where mp.state = 'pending' and (mp.finding_id = $1 or mp.candidate_id = $1)
order by (mp.finding_id = $1) desc, mp.created_at desc, mp.id
limit 1;
