-- name: ProposeMatches :execrows
-- For each finding the run made, which is a finding whose first run is the run's and whose function is neither
-- null nor empty, the proposal that it may be the same as the finding of its coarse key that was seen most
-- recently: one of the project with the new finding's profile, file, category and function, that the run did not
-- find, that is not merged, and that no confirmed or split proposal pairs with the new finding, in either order.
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
      select 1 from match_proposals decided
      where decided.state in ('confirmed', 'split')
        and ((decided.finding_id = made.id and decided.candidate_id = candidate.id)
          or (decided.finding_id = candidate.id and decided.candidate_id = made.id)))
order by made.id, candidate.last_seen_at desc, candidate.number desc
on conflict do nothing;
