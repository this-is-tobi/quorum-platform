-- The organization the timing test measures, built from series and never from chance, in the organization the
-- connection is bound to (app.org) and at the time seed.now says. acme-payments is the project the dashboards
-- are drawn for: 100 runs an hour apart, ending an hour before seed.now, and 1,000 findings, each with an
-- occurrence in every run from the one that found it to the last that saw it, three votes on every occurrence,
-- the files each profile reviewed in every run, and the judgements and resolutions of the last 12 weeks. Three
-- more projects of 50 findings and 10 runs make the organization's queries cross projects. Every tenth
-- judgement is one of a batch: it keeps no time, and the findings of each hundred share one batch. Findings 801 to 900
-- are suppressed, half until a change of the row they cite and half until a change of their file, as a re-check of a
-- suppression lifts it; and the findings of 901 to 1000 that most of the runs found are the aliases of the short-lived
-- ones of the same range: a person confirmed they are the same, so that each canonical finding is the last occurrence of
-- the alias that the 100 runs found.
create temp table seed_projects on commit drop as
select p.id, p.slug, x.runs, x.findings
from (values ('acme-payments', 100, 1000), ('ledger-core', 10, 50), ('mobile-app', 10, 50), ('docs-site', 10, 50)) as x(slug, runs, findings)
join projects p on p.slug = x.slug;

insert into runs (org_id, project_id, number, provenance, quorum_version, view, source, profiles, digest, bytes_gz, size_bytes,
                  status, meta, counts, started_at, duration_ms, received_at, read_at)
select
    app_org(), sp.id, n, 'upload', '0.18.0',
    case when n % 20 = 0 then 'public' else 'full' end,
    jsonb_build_object('kind', 'range', 'head', repeat('3', 40)),
    '{security,code-review,best-practices}'::text[],
    decode(md5(sp.slug || ':' || n::text) || md5(n::text || ':' || sp.slug), 'hex'), '\x00'::bytea, 2, 'read',
    jsonb_build_object('version', '0.18.0', 'usage', jsonb_build_object('inputTokens', 100000 + n * 1000, 'outputTokens', 20000 + n * 100))
        || case when n % 10 = 0
                then jsonb_build_object('incomplete', jsonb_build_array(jsonb_build_object('profile', 'security', 'reason', 'vote-failed', 'file', 'src/a.ts', 'detail', 'a vote failed')))
                else '{}'::jsonb end,
    (select jsonb_object_agg(profile, jsonb_build_object('kept', 100, 'new', n % 7, 'seen', 100 - n % 7, 'unreviewed', 10, 'discarded', 10))
     from unnest('{security,code-review,best-practices}'::text[]) as profile),
    received - interval '4 minutes', 240000 + n, received, received
from seed_projects sp
cross join lateral generate_series(1, sp.runs) as n
cross join lateral (select current_setting('seed.now')::timestamptz - make_interval(hours => sp.runs - n + 1) as received) t;

insert into findings (org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run, first_seen_at, last_seen_at, occurrences)
select
    app_org(), sp.id, i, sp.slug || ':' || i::text,
    (array['security', 'code-review', 'best-practices'])[1 + i % 3],
    'src/mod' || (i % 120)::text || '.ts', 'category-' || (i % 12)::text, 'fn' || (i % 40)::text,
    f.first_run, f.last_run,
    current_setting('seed.now')::timestamptz - make_interval(hours => sp.runs - f.first_run + 1),
    current_setting('seed.now')::timestamptz - make_interval(hours => sp.runs - f.last_run + 1),
    f.last_run - f.first_run + 1
from seed_projects sp
cross join lateral generate_series(1, sp.findings) as i
cross join lateral (
    select 1 + i % sp.runs as first_run,
           case when i % 10 < 7 then sp.runs else least(sp.runs, 1 + i % sp.runs + i % 7) end as last_run
) f;

insert into occurrences (org_id, run_id, finding_id, list, position, line, category, rule, summary, kept_votes, total_votes, confidence, function)
select
    app_org(), r.id, f.id,
    case f.number % 10 when 8 then 'unreviewed' when 9 then 'discarded' else 'kept' end,
    f.number % 50, 10 + f.number % 200, f.category, 'rule-' || (f.number % 20)::text,
    'Finding ' || f.number::text || ' of ' || sp.slug,
    case f.number % 10 when 8 then 0 when 9 then 1 when 4 then 2 when 0 then 2 else 3 end, 3,
    case when f.number % 10 < 8 then (array['high', 'medium', 'low'])[1 + f.number % 3] end,
    f.function
from findings f
join seed_projects sp on sp.id = f.project_id
join runs r on r.project_id = f.project_id and r.number between f.first_run and f.last_run;

insert into votes (org_id, occurrence_id, position, lens, keep, reasoning, error)
select
    app_org(), o.id, p, (array['real', 'impact', 'style'])[1 + p], p < o.kept_votes, 'The vote of lens ' || p::text,
    case when (f.number + r.number) % 30 = 0 and p = 0 then 'the model did not answer' end
from occurrences o
join findings f on f.id = o.finding_id
join runs r on r.id = o.run_id
cross join lateral generate_series(0, 2) as p;

insert into run_files (org_id, run_id, profile, path, status, has_left, has_gap)
select
    app_org(), r.id, prof, 'src/mod' || p::text || '.ts',
    case m when 7 then 'partial' when 8 then 'excluded' when 9 then 'skipped' else 'reviewed' end,
    m = 5, m = 6
from runs r
join seed_projects sp on sp.id = r.project_id and sp.slug = 'acme-payments'
cross join unnest('{security,code-review,best-practices}'::text[]) with ordinality as pr(prof, k)
cross join lateral generate_series(0, 119) as p
cross join lateral (select (p + r.number + k) % 10 as m) t;

-- 700 judgements over the last 12 weeks: true 8 in 20, false 5, not exploitable 2, undecided 5 (the rest of the
-- 700 are the first 700 findings'), a time kept on nine in ten.
insert into decisions (org_id, finding_id, axis, value, reason, decider_type, created_at, expires_at, decision_ms, batch)
select
    app_org(), f.id, 'judgement',
    case when f.number % 20 < 8 then 'true' when f.number % 20 < 13 then 'false' when f.number % 20 < 15 then 'not-exploitable' else 'undecided' end,
    case when f.number % 20 between 8 and 12 then 'wrong-claim' when f.number % 20 in (13, 14) then 'mitigated' end,
    'person', d.at, case when f.number % 20 in (13, 14) then d.at + interval '180 days' end,
    case when f.number % 10 = 0 then null else 2000 + (f.number * 37) % 60000 end,
    case when f.number % 10 = 0 then md5('batch:' || (f.number / 100)::text)::uuid end
from findings f
join seed_projects sp on sp.id = f.project_id and sp.slug = 'acme-payments'
cross join lateral (
    select current_setting('seed.now')::timestamptz - make_interval(hours => 1 + (f.number * 7919) % (12 * 7 * 24)) as at
) d
where f.number <= 700;

-- 100 resolutions, of findings no judgement was made of.
insert into decisions (org_id, finding_id, axis, value, decider_type, created_at, decision_ms)
select app_org(), f.id, 'lifecycle', 'resolved', 'person',
       current_setting('seed.now')::timestamptz - make_interval(hours => 1 + (f.number * 104729) % (12 * 7 * 24)), null
from findings f
join seed_projects sp on sp.id = f.project_id and sp.slug = 'acme-payments'
where f.number between 701 and 800;

-- 50 judgements that a second judgement follows: the first is true, and the second says false.
insert into decisions (org_id, finding_id, axis, value, reason, decider_type, created_at, decision_ms, supersedes)
select app_org(), d.finding_id, 'judgement', 'false', 'wrong-claim', 'person', d.created_at + interval '30 minutes', 9000, d.id
from decisions d
join findings f on f.id = d.finding_id
where d.axis = 'judgement' and d.supersedes is null and f.number <= 50 and f.number % 20 < 8;

-- 100 suppressions, of findings no other decision was made of: 50 until the row the finding cites changes, whose
-- decision keeps the digest of the row the person was shown, and 50 until its file does. Each holds for 90 days more, and
-- was made of what a run between the 50th and the 89th showed.
insert into decisions (org_id, finding_id, axis, value, decider_type, created_at, expires_at, evidence, trigger, decision_ms)
select app_org(), f.id, 'suppression', 'suppressed', 'person',
       current_setting('seed.now')::timestamptz - make_interval(hours => 1 + f.number % 200),
       current_setting('seed.now')::timestamptz + interval '90 days',
       jsonb_build_object('run', 50 + f.number % 40),
       case when f.number % 2 = 0
            then jsonb_build_object('recheck', 'row', 'row', encode(sha256(convert_to('row:' || f.number::text, 'UTF8')), 'hex'))
            else jsonb_build_object('recheck', 'file') end,
       5000
from findings f
join seed_projects sp on sp.id = f.project_id and sp.slug = 'acme-payments'
where f.number between 801 and 900;

-- The confirmed aliases: each finding of 901 to 1000 that the last run found and that was found in the first 40, which
-- is an occurrence in 60 runs or more, is merged into one of the findings of the range that no run after the first
-- 40 found. The canonical finding takes the alias's last run, as a confirm leaves it, and its own occurrences stay in the
-- runs where it was found: the queue reads the alias's occurrence of the last run through it.
create temp table seed_aliases on commit drop as
select a.id as alias, c.id as canonical, a.first_run, a.last_run, a.first_seen_at, a.last_seen_at, a.occurrences
from (
    select f.id, f.first_run, f.last_run, f.first_seen_at, f.last_seen_at, f.occurrences, row_number() over (order by f.number) as k
    from findings f
    join seed_projects sp on sp.id = f.project_id and sp.slug = 'acme-payments'
    where f.number between 901 and 1000 and f.last_run = sp.runs and f.first_run <= 40
) a
join (
    select f.id, row_number() over (order by f.number) as k
    from findings f
    join seed_projects sp on sp.id = f.project_id and sp.slug = 'acme-payments'
    where f.number between 901 and 1000 and f.last_run < sp.runs
) c on c.k = a.k;

update findings c set
    first_run = least(c.first_run, a.first_run), last_run = a.last_run,
    first_seen_at = least(c.first_seen_at, a.first_seen_at), last_seen_at = a.last_seen_at,
    occurrences = c.occurrences + a.occurrences
from seed_aliases a where c.id = a.canonical;

update findings f set
    merged_into = a.canonical, merged_at = current_setting('seed.now')::timestamptz - interval '1 hour'
from seed_aliases a where f.id = a.alias;

analyze runs;
analyze findings;
analyze occurrences;
analyze votes;
analyze run_files;
analyze decisions;
