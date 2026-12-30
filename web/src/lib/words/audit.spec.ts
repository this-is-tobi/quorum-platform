import type { AuditEntry } from './audit'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { auditActions, auditActor, auditFilterLabels, auditFilters, auditLine, auditTarget, brokenWords, chainBreaksHere, chainWords, checkedWords, dayHeading, entriesHold, entryWhen, sealedWords } from './audit'

const ada = { type: 'person', id: 'a', name: 'Ada' }
const tess = { type: 'person', id: 't', name: 'Tess' }
const payments = { type: 'team', id: 'p', name: 'Payments' }
const acme = { id: 'x', slug: 'acme', name: 'Acme' }
const run = { type: 'run', id: '41' }
const finding = { type: 'finding', id: '3' }

function entry(action: AuditEntry['action'], given: Partial<AuditEntry> = {}): AuditEntry {
  return { seq: 1, at: '2026-12-23T09:30:00Z', actor: ada, action, object: ada, detail: {}, hash: '0'.repeat(64), ...given }
}
const line = (action: AuditEntry['action'], given: Partial<AuditEntry> = {}) => auditLine(entry(action, given)).what

/** Every action the API's document lists, as the platform that serves this app records them. */
const recorded = (JSON.parse(readFileSync(resolve(import.meta.dirname, '../../../../api/openapi.json'), 'utf8')) as {
  components: { schemas: { AuditEntry: { properties: { action: { enum: AuditEntry['action'][] } } } } }
}).components.schemas.AuditEntry.properties.action.enum

describe('what an entry of the audit trail says', () => {
  it.each<[string, string]>([
    ['signed in', line('session.began', { detail: { mode: 'oidc', acr: '1', amr: 'pwd', stepUp: false } })],
    ['signed in again, to confirm it was them', line('session.began', { detail: { mode: 'oidc', stepUp: true } })],
    ['signed out', line('session.ended')],
    ['gave Tess the role triager (was viewer)', line('member.role-changed', { object: tess, detail: { from: 'viewer', to: 'triager' } })],
    ['gave Tess the role viewer', line('member.role-changed', { object: tess, detail: { from: 'none', to: 'viewer' } })],
    ['took the role viewer from Tess', line('member.role-changed', { object: tess, detail: { from: 'viewer', to: 'none' } })],
    ['made Ada the first admin', line('member.role-changed', { detail: { from: 'none', to: 'admin', bootstrap: true } })],
    ['made the team Payments', line('team.created', { object: payments, detail: { team: 'payments' } })],
    ['renamed the team Payments', line('team.renamed', { object: payments, detail: { team: 'payments' } })],
    ['deleted the team ledger, with 1 person and 2 projects', line('team.deleted', { object: { type: 'team', id: 'p' }, detail: { team: 'ledger', people: 1, projects: 2 } })],
    ['put Tess in the team Payments', line('team.member-added', { object: payments, person: tess, detail: { team: 'payments', person: 't' } })],
    ['took Tess out of the team Payments', line('team.member-removed', { object: payments, person: tess, detail: { team: 'payments', person: 't' } })],
    ['gave Tess the role admin (was viewer)', line('project.member-role-changed', { object: tess, project: acme, detail: { from: 'viewer', to: 'admin' } })],
    ['gave the team Payments the role viewer', line('project.team-role-changed', { object: payments, project: acme, detail: { from: 'none', to: 'viewer', team: 'payments' } })],
    ['took the role viewer from the team Payments', line('project.team-role-changed', { object: payments, project: acme, detail: { from: 'viewer', to: 'none', team: 'payments' } })],
    ['added the project', line('project.created', { project: acme })],
    ['changed the project\'s name', line('project.changed', { project: acme, detail: { slug: 'acme', fields: 'name' } })],
    ['changed the project\'s name, repository and default branch', line('project.changed', { project: acme, detail: { slug: 'acme', fields: 'name repository defaultBranch' } })],
    ['archived the project', line('project.archived', { project: acme })],
    ['restored the project', line('project.restored', { project: acme })],
    ['saved the trust binding main', line('trust-binding.saved', { project: acme, detail: { binding: 'main', repositoryId: '7' } })],
    ['removed the trust binding main', line('trust-binding.removed', { project: acme, detail: { binding: 'main', repositoryId: '7' } })],
    ['set the rule that resolves a finding to 3 runs without it', line('rules.changed', { project: acme, detail: { resolveAfterRunsTo: 3 } })],
    ['set the rule that resolves a finding to 1 run without it (was 5)', line('rules.changed', { project: acme, detail: { resolveAfterRunsFrom: 5, resolveAfterRunsTo: 1 } })],
    ['turned off the rule that resolves a finding (was 3 runs)', line('rules.changed', { project: acme, detail: { resolveAfterRunsFrom: 3 } })],
    ['set not exploitable to hold 90 days (was 180)', line('triage-settings.changed', { detail: { notExploitableDaysFrom: 180, notExploitableDaysTo: 90 } })],
    ['set not exploitable to hold 1 day (was 180) and a suppression 30 days (was 60)', line('triage-settings.changed', { detail: { notExploitableDaysFrom: 180, notExploitableDaysTo: 1, suppressionDaysFrom: 60, suppressionDaysTo: 30 } })],
    ['set a suppression to hold 30 days (was 60)', line('triage-settings.changed', { detail: { suppressionDaysFrom: 60, suppressionDaysTo: 30 } })],
    ['uploaded run #41', line('run.received', { object: run, project: acme, detail: { run: 41, provenance: 'upload', status: 'read', sha256: '' } })],
    ['submitted run #41', line('run.received', { object: run, project: acme, detail: { run: 41, provenance: 'ci', status: 'read', sha256: '' } })],
    ['uploaded run #41, stored and not read', line('run.received', { object: run, project: acme, detail: { run: 41, provenance: 'upload', status: 'stored-unread', sha256: '' } })],
    ['allowed the sign-in of a terminal', line('device-sign-in.allowed')],
    ['denied the sign-in of a terminal', line('device-sign-in.denied')],
    ['judged finding #3 false: wrong claim (was undecided)', line('decision.recorded', { object: finding, project: acme, detail: { finding: 3, axis: 'judgement', from: 'undecided', to: 'false', reason: 'wrong-claim' } })],
    ['judged finding #3 not exploitable: mitigated (was true)', line('decision.recorded', { object: finding, project: acme, detail: { finding: 3, axis: 'judgement', from: 'true', to: 'not-exploitable', reason: 'mitigated' } })],
    ['judged finding #3 false: checked elsewhere (was not exploitable)', line('decision.recorded', { object: finding, project: acme, detail: { finding: 3, axis: 'judgement', from: 'not-exploitable', to: 'false', reason: 'checked-elsewhere' } })],
    ['set finding #3 back to undecided (was true)', line('decision.recorded', { object: finding, project: acme, detail: { finding: 3, axis: 'judgement', from: 'true', to: 'undecided' } })],
    ['resolved finding #3', line('decision.recorded', { object: finding, project: acme, detail: { finding: 3, axis: 'lifecycle', from: 'open', to: 'resolved' } })],
    ['reopened finding #3', line('decision.recorded', { object: finding, project: acme, detail: { finding: 3, axis: 'lifecycle', from: 'resolved', to: 'open' } })],
    ['suppressed finding #3', line('decision.recorded', { object: finding, project: acme, detail: { finding: 3, axis: 'suppression', from: 'none', to: 'suppressed' } })],
    ['lifted the suppression of finding #3', line('decision.recorded', { object: finding, project: acme, detail: { finding: 3, axis: 'suppression', from: 'suppressed', to: 'none' } })],
    ['resolved 3 findings after run #41', line('rules.applied', { object: run, project: acme, detail: { run: 41, resolved: 3, reopened: 0, unsuppressed: 0 } })],
    ['resolved 1 finding, reopened 2 findings and lifted 1 suppression after run #41', line('rules.applied', { object: run, project: acme, detail: { run: 41, resolved: 1, reopened: 2, unsuppressed: 1 } })],
    ['said finding #9 is finding #3', line('match.confirmed', { object: { type: 'finding', id: '9' }, project: acme, detail: { finding: 9, other: 3 } })],
    ['said finding #9 is not finding #3', line('match.split', { object: { type: 'finding', id: '9' }, project: acme, detail: { finding: 9, other: 3 } })],
    ['labelled finding #3 blind', line('label.answered', { object: finding, project: acme, detail: { finding: 3, stage: 'blind' } })],
    ['exported 41 findings as SARIF', line('export.made', { object: { type: 'project', id: 'x' }, project: acme, detail: { format: 'sarif', suppressed: false, results: 41, leftOut: 3, sha256: '0'.repeat(64) } })],
    ['exported 48 cases for quorum bench, to tune with', line('export.made', { object: { type: 'project', id: 'x' }, project: acme, detail: { format: 'bench-cases', split: 'tune', results: 48, leftOut: 3, sha256: '0'.repeat(64) } })],
    ['exported 1 case for quorum bench, held out', line('export.made', { object: { type: 'project', id: 'x' }, project: acme, detail: { format: 'bench-cases', split: 'held-out', results: 1, leftOut: 0, sha256: '0'.repeat(64) } })],
    ['exported 1 finding as SARIF, with those set aside', line('export.made', { object: { type: 'project', id: 'x' }, project: acme, detail: { format: 'sarif', suppressed: true, results: 1, leftOut: 0, sha256: '0'.repeat(64) } })],
    ['changed their label of finding #3', line('label.answered', { object: finding, project: acme, detail: { finding: 3, stage: 'revised' } })],
  ])('%s', (words, written) => {
    expect(written).toBe(words)
  })

  it('has words for every action the platform records, and for none of them its code', () => {
    expect([...auditActions].sort()).toEqual([...recorded].sort())
    for (const action of recorded) {
      expect(line(action), action).not.toContain(action)
      // An entry altered past reading has no detail: it is drawn all the same.
      expect(line(action, { detail: {}, object: { type: 'team' } }), action).not.toMatch(/undefined|NaN|null/)
    }
  })

  it('says an action it has no words for by its code', () => {
    expect(line('coffee.made' as AuditEntry['action'])).toBe('coffee.made')
  })

  it('says who acted', () => {
    expect(auditActor({ type: 'person', id: 'a', name: 'Ada' })).toBe('Ada')
    expect(auditActor({ type: 'person', id: 'a' })).toBe('a person no longer known')
    expect(auditActor({ type: 'ci', id: 'b', name: 'main' })).toBe('the CI job of the binding main')
    expect(auditActor({ type: 'ci', id: 'b' })).toBe('a CI job')
    expect(auditActor({ type: 'rule' })).toBe('a rule')
    expect(auditActor({ type: 'platform' })).toBe('the platform')
  })

  it('says what it was done on: the project by its name of today, else the organization', () => {
    expect(auditLine(entry('project.archived', { project: acme })).on).toBe('Acme')
    expect(auditLine(entry('project.archived', { project: { id: 'x', slug: 'acme' } })).on).toBe('acme')
    expect(auditLine(entry('project.archived', { project: { id: 'x' } })).on).toBe('a project no longer known')
    expect(auditLine(entry('team.created')).on).toBe('the organization')
  })

  it('leads to the run or the finding it names, on its project', () => {
    expect(auditTarget(entry('run.received', { object: run, project: acme }))).toEqual({ name: 'run', params: { project: 'acme', run: '41' } })
    expect(auditTarget(entry('decision.recorded', { object: finding, project: acme }))).toEqual({ name: 'finding', params: { project: 'acme', finding: '3' } })
    expect(auditTarget(entry('run.received', { object: run }))).toBeUndefined()
    expect(auditTarget(entry('team.created', { object: payments }))).toBeUndefined()
    // What is no number is no page's: the address is not made of it.
    expect(auditTarget(entry('run.received', { object: { type: 'run', id: '../x' }, project: acme }))).toBeUndefined()
  })
})

describe('the filter by what was done', () => {
  // The platform reads a kind as every action that begins with it and a dot.
  const lists = (names: readonly string[], action: string) => names.some(name => action === name || action.startsWith(`${name}.`))

  it('lists each action under one filter and no other', () => {
    const [everything, ...others] = auditFilters
    expect(everything).toEqual({ value: '', label: 'everything', actions: [] })
    expect(others.map(filter => filter.label)).toEqual(['roles and teams', 'projects and settings', 'decisions', 'labels', 'runs', 'exports', 'sign-ins'])
    for (const action of recorded) {
      expect(others.filter(filter => lists(filter.actions, action)).map(filter => filter.value), action).toHaveLength(1)
    }
  })

  it('names nothing the platform does not record', () => {
    for (const name of auditFilters.flatMap(filter => filter.actions)) {
      expect(recorded.some(action => lists([name], action)), name).toBe(true)
    }
  })
})

describe('the state of the chain', () => {
  const check = { at: '2026-12-23T06:30:00Z', entries: 1204, holds: true }

  it('says that it holds, where it is broken, or that it was not checked yet', () => {
    expect(chainWords(check)).toEqual({ state: 'holds', title: 'The chain holds' })
    expect(chainWords({ ...check, entries: 811, holds: false, brokenAt: 812, why: 'changed' })).toEqual({ state: 'broken', title: 'The chain is broken at entry 812' })
    expect(chainWords(undefined)).toEqual({ state: 'unchecked', title: 'Not checked yet' })
  })

  // Past a month the time reads as its date, which a sentence puts `on` before.
  it('says when the entries were checked, with `on` before a date', () => {
    const now = new Date('2026-03-01T12:00:00Z')

    expect(checkedWords(1204, '2026-03-01T09:00:00Z', now)).toBe('1,204 entries checked ')
    expect(checkedWords(1, '2026-02-01T09:00:00Z', now)).toBe('1 entry checked ')
    expect(checkedWords(2, '2026-01-01T09:00:00Z', now)).toBe('2 entries checked on ')
  })

  // Two entries at least, since one has none before it to seal; a chain that is broken is not said to be whole.
  it('says that each entry seals the one before it, of a chain that holds two or more', () => {
    expect(sealedWords(check)).toBe('Each one seals the entry before it.')
    expect(sealedWords({ ...check, entries: 2 })).toBe('Each one seals the entry before it.')
    expect([sealedWords({ ...check, entries: 1 }), sealedWords({ ...check, entries: 0 }), sealedWords({ ...check, holds: false })]).toEqual(['', '', ''])
  })

  it('counts the entries that were checked', () => {
    expect([entriesHold(0), entriesHold(1), entriesHold(1204)]).toEqual(['0 entries', '1 entry', '1,204 entries'])
  })

  it('says what is wrong with the entry', () => {
    expect(brokenWords('changed')).toBe('Its content is not what was recorded.')
    expect(brokenWords('unlinked')).toBe('It does not follow the entry before it.')
    expect(brokenWords('missing')).toBe('One or more entries are missing here.')
    expect(brokenWords(undefined)).toBe('It does not hold.')
  })
})

describe('the sentence of the two filters', () => {
  it('reads Show everything on every project, each select named for a screen reader', () => {
    expect([auditFilterLabels.show, auditFilters[0]!.label, auditFilterLabels.on, auditFilterLabels.everyProject]).toEqual(['Show', 'everything', 'on', 'every project'])
    expect([auditFilterLabels.what, auditFilterLabels.project]).toEqual(['What', 'Project'])
  })
})

describe('the days of the trail', () => {
  let zone: string | undefined
  beforeEach(() => {
    zone = process.env.TZ
    process.env.TZ = 'America/New_York'
  })
  afterEach(() => {
    if (zone === undefined) {
      delete process.env.TZ
    } else {
      process.env.TZ = zone
    }
  })
  // 12:00 in New York on 3 March, which is 17:00 UTC.
  const now = () => new Date('2026-03-03T17:00:00Z')

  it('heads a day with Today, Yesterday, then its date', () => {
    expect([dayHeading('2026-03-03', now()), dayHeading('2026-03-02', now()), dayHeading('2026-03-01', now())]).toEqual(['Today', 'Yesterday', '2026-03-01'])
  })

  it('says yesterday across the day a clock moves forward, which is 23 hours long', () => {
    // 00:30 on 9 March in New York, the day after the clocks moved.
    expect(dayHeading('2026-03-08', new Date('2026-03-09T04:30:00Z'))).toBe('Yesterday')
  })

  it('says how long ago an entry of today was written, and the hour of one before today', () => {
    const today = entryWhen('2026-03-03')
    expect(today('2026-03-03T16:52:00Z', now())).toBe('8 minutes ago')
    expect(entryWhen('2026-03-02')('2026-03-03T04:59:59Z', now())).toBe('23:59')
    expect(entryWhen('2026-03-01')('2026-03-01T14:02:30Z', now())).toBe('09:02')
  })

  it('counts hours for an entry of today more than 24 hours old, on the day the clocks move back', () => {
    // 00:10 and 23:50 on 1 November in New York, a day of 25 hours.
    expect(entryWhen('2026-11-01')('2026-11-01T04:10:00Z', new Date('2026-11-02T04:50:00Z'))).toBe('24 hours ago')
  })

  it('says the day too of an entry that stands under another day\'s heading', () => {
    expect(entryWhen('2026-03-01')('2026-03-02T05:00:00Z', now())).toBe('2026-03-02 00:00')
    expect(entryWhen('2026-03-02')('2026-03-03T05:00:00Z', now())).toBe('12 hours ago')
  })

  it('says where the chain breaks', () => {
    expect(chainBreaksHere).toBe('the chain breaks here')
  })
})
