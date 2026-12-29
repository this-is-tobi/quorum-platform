import type { components } from '~/types/api'
import { afterEach, describe, expect, it } from 'vitest'
import { acts, announceFinding, answerWords, cards, claimWords, coverageWords, decisionLine, evidenceNames, evidenceRows, excerptParts, expiredLine, expiredVerdictWords, expiresOn, expiryWords, facts, fileOf, foundWords, inBatch, insideWords, judgedBy, judgeWords, lastSeenWords, levelWords, movedWords, noSuchFinding, pager, panelWords, placeWords, profileWords, quoteWords, relatedBasisOf, relatedLines, runName, scannerWords, suppressedWords, tally, triageCard, verdictWords, voteKind, voteLines, votesName, voteWhy, withheldWords } from './finding'

type Page = components['schemas']['FindingPage']
type Occurrence = components['schemas']['Occurrence']
type Row = components['schemas']['FindingRow']

const run = { number: 4, view: 'full' as const, failOn: 'high' }
function occurrence(extra: Partial<Occurrence> = {}): Occurrence {
  return {
    list: 'kept',
    summary: 'The claim.',
    line: 88,
    keptVotes: 3,
    totalVotes: 3,
    confidence: 'high',
    run,
    votes: [],
    ...extra,
  }
}
function page(extra: Omit<Partial<Page>, 'occurrence'> & { occurrence?: Partial<Occurrence> } = {}): Page {
  const { occurrence: found, ...rest } = extra
  return {
    number: 7,
    profile: 'security',
    file: 'src/db/query.ts',
    category: 'injection',
    fingerprint: '1a2b3c4d5e6f7081:1',
    firstRun: 2,
    lastRun: 4,
    runs: 3,
    suppression: { value: 'none' },
    judgement: { value: 'undecided' },
    lifecycle: 'open',
    decisions: [],
    history: [{ run: 4, file: 'src/db/query.ts', state: 'found', list: 'kept' }],
    neighbours: { total: 1 },
    aliases: [],
    occurrence: occurrence(found),
    ...rest,
  }
}

describe('foundWords', () => {
  it.each<[string, { profile: string, category: string, rule?: string }, string]>([
    ['its profile and its category', { profile: 'security', category: 'injection' }, 'Found by security under injection.'],
    ['the rule it cites', { profile: 'access-control', category: 'missing-ownership', rule: 'CWE-639' }, 'Found by access-control under missing-ownership, rule CWE-639.'],
    ['a rule that is the category, said once', { profile: 'performance', category: 'query-in-loop', rule: 'query-in-loop' }, 'Found by performance under query-in-loop.'],
  ])('says %s', (_name, from, words) => {
    expect(foundWords(from)).toBe(words)
  })
})

describe('panelWords', () => {
  it.each<[string, string | undefined, string, string]>([
    ['kept', 'high', 'The panel\'s confidence is high.', 'high'],
    ['kept', undefined, 'The panel kept it.', ''],
    ['unreviewed', undefined, 'The panel left it unreviewed.', ''],
    ['discarded', undefined, 'The panel discarded it.', ''],
  ])('says what the panel made of a finding in the %s list, at %s', (list, confidence, words, level) => {
    const said = panelWords(list, confidence)

    expect(`${said.before}${said.level}${said.after}`).toBe(words)
    expect(said.level).toBe(level)
  })
})

describe('profileWords', () => {
  it.each<[string, Page, string | undefined]>([
    ['nothing of a profile that fails a run and is measured', page(), undefined],
    ['that it is advisory', page({ profile: 'code-review', occurrence: { run: { ...run, failOn: 'none' } } }), 'code-review, advisory'],
    ['that it is unmeasured', page({ profile: 'performance' }), 'performance, unmeasured'],
    ['both', page({ profile: 'best-practices', occurrence: { run: { ...run, failOn: 'none' } } }), 'best-practices, advisory, unmeasured'],
  ])('says %s', (_name, given, words) => {
    expect(profileWords(given)).toBe(words)
  })
})

describe('scannerWords', () => {
  it('names the scanner, its rule, a file-level candidate and a suppression quorum does not honour', () => {
    expect(scannerWords({ kind: 'scanner', scanner: 'example-scanner', ruleId: 'EX-1001', fileLevel: true, suppressed: true }))
      .toBe('example-scanner, rule EX-1001, file-level, marked suppressed in its report, which quorum does not honour')
    expect(scannerWords({ kind: 'scanner', scanner: 'example-scanner', ruleId: 'EX-7' })).toBe('example-scanner, rule EX-7')
    expect(scannerWords({ kind: 'scanner', scanner: 'example-scanner' })).toBe('example-scanner')
  })

  it('says nothing of a finding a model reported, or of a record it cannot read', () => {
    expect(scannerWords(undefined)).toBeUndefined()
    expect(scannerWords({ kind: 'model' })).toBeUndefined()
    expect(scannerWords({ kind: 'scanner' })).toBeUndefined()
  })
})

describe('withheldWords', () => {
  it('says once that a public view withheld what it withheld, and nothing for a full result', () => {
    expect(withheldWords(page({ occurrence: { run: { ...run, view: 'public' } } }))).toBe('the public view withheld reasoning and the finder\'s discarded findings')
    expect(withheldWords(page())).toBeUndefined()
  })
})

describe('where a finding is', () => {
  it('names the file\'s function, and says when the harness moved the line a model cited', () => {
    expect(insideWords('runQuery')).toBe('in runQuery')
    expect(movedWords(88, 86)).toBe('(cited at line 86, moved to its quote)')
    expect(movedWords(88, 88)).toBe('')
    expect(movedWords(88, undefined)).toBe('')
  })

  it('reads the file a finding is in from its history, none for a finding with none', () => {
    expect(fileOf(page())).toBe('src/db/query.ts')
    expect(fileOf(page({ history: [] }))).toBe('')
  })
})

describe('the queue\'s words', () => {
  const row = (extra: Partial<Row> = {}): Row => ({
    number: 1,
    file: 'src/a.ts',
    line: 12,
    list: 'kept',
    level: 'high',
    profile: 'security',
    summary: 'The claim.',
    run: 1,
    firstSeen: '2026-12-01T10:00:00Z',
    firstRun: 1,
    runs: 1,
    lifecycle: 'open',
    judgement: { value: 'undecided' },
    votes: { kept: 3, total: 3, dissent: [], failed: [] },
    ...extra,
  })

  it.each<[Row, string]>([
    [row(), 'high'],
    [row({ level: 'low', rule: 'io-errors' }), 'low'],
    [row({ list: 'unreviewed', level: undefined }), '—'],
    [row({ list: 'discarded', level: undefined }), '—'],
  ])('says the level of %#', (given, level) => {
    expect(levelWords(given)).toBe(level)
  })

  it.each<[string, number | undefined, string]>([
    ['src/a.ts', 12, 'src/a.ts:12'],
    ['src/a.ts', 0, 'src/a.ts'],
    ['src/a.ts', undefined, 'src/a.ts'],
    ['', 12, '(no path):12'],
    ['', 0, '(no path)'],
  ])('says the place of %s at line %s', (file, line, where) => {
    expect(placeWords(file, line)).toBe(where)
  })

  it('puts the list before the claim of an unreviewed or a discarded finding', () => {
    expect(claimWords(row())).toBe('The claim.')
    expect(claimWords(row({ list: 'unreviewed' }))).toBe('unreviewed: The claim.')
    expect(claimWords(row({ list: 'discarded' }))).toBe('discarded: The claim.')
  })
})

describe('quoteWords', () => {
  it.each([
    [true, 'the quoted code is in these lines'],
    [false, 'the quoted code is not in these lines'],
  ])('says, for a quote found in the evidence: %s, "%s"', (matched, words) => {
    expect(quoteWords(matched)).toBe(words)
  })
})

describe('evidenceRows', () => {
  it('numbers + and space rows, gives a - row none, and marks the evidence row', () => {
    const evidence = [' function f() {', '-  old()', '+  one()', '+  two()', ' }'].join('\n')

    expect(evidenceRows(evidence, 2, 42)).toEqual([
      { number: 41, marker: ' ', text: 'function f() {', cited: false },
      { number: null, marker: '-', text: '  old()', cited: false },
      { number: 42, marker: '+', text: '  one()', cited: true },
      { number: 43, marker: '+', text: '  two()', cited: false },
      { number: 44, marker: ' ', text: '}', cited: false },
    ])
  })

  it('numbers none and marks none when no row shows the cited line', () => {
    expect(evidenceRows('-gone()\n-also()', undefined, 9)).toEqual([
      { number: null, marker: '-', text: 'gone()', cited: false },
      { number: null, marker: '-', text: 'also()', cited: false },
    ])
    expect(evidenceRows('-gone()\n+kept()', 0, 9).map(row => [row.number, row.cited])).toEqual([[null, false], [null, false]])
    expect(evidenceRows('+kept()', 3, 9).map(row => [row.number, row.cited])).toEqual([[null, false]])
    expect(evidenceRows('+kept()', -1, 9).map(row => [row.number, row.cited])).toEqual([[null, false]])
  })

  it('numbers no row of a file-level finding, at line 0, and none below line 1', () => {
    const evidence = [' first()', '+  one()', ' }'].join('\n')

    expect(evidenceRows(evidence, 1, 0)).toEqual([
      { number: null, marker: ' ', text: 'first()', cited: false },
      { number: null, marker: '+', text: '  one()', cited: true },
      { number: null, marker: ' ', text: '}', cited: false },
    ])
    expect(evidenceRows([' a', ' b', '+c'].join('\n'), 2, 1).map(row => row.number)).toEqual([null, null, 1])
  })

  it('reads an empty row as a context row, and an empty evidence as no row', () => {
    expect(evidenceRows('+a\n\n+b', 0, 5).map(row => [row.number, row.marker, row.text])).toEqual([[5, '+', 'a'], [6, ' ', ''], [7, '+', 'b']])
    expect(evidenceRows('', undefined, 5)).toEqual([])
    expect(evidenceRows(undefined, undefined, 5)).toEqual([])
  })

  it('shows a tab as four spaces and keeps a hidden character in the text for ShownText to label', () => {
    expect(evidenceRows(`+\tx${String.fromCharCode(0x202E)}`, 0, 1)[0]?.text).toBe(`    x${String.fromCharCode(0x202E)}`)
  })
})

describe('voteLines', () => {
  const votes: Occurrence['votes'] = [
    { lens: 'reachability', keep: true, reasoning: 'It comes from the request.' },
    { lens: 'impact', keep: false, reasoning: 'Nothing happens.' },
    { lens: 'defenses', keep: false, failure: { kind: 'http', status: 503 }, error: 'the provider answered 503' },
  ]

  it('says what each lens voted, with its reasoning, and how a vote that gave no answer failed', () => {
    expect(voteLines(page({ occurrence: { votes } }))).toEqual([
      { lens: 'reachability', answer: 'keep', reasoning: 'It comes from the request.' },
      { lens: 'impact', answer: 'reject', reasoning: 'Nothing happens.' },
      { lens: 'defenses', answer: 'failed: an http 503 error' },
    ])
  })

  it('leaves out the reasoning of a public view, which holds none', () => {
    expect(voteLines(page({ occurrence: { run: { ...run, view: 'public' }, votes: [{ lens: 'impact', keep: true }] } }))).toEqual([{ lens: 'impact', answer: 'keep' }])
  })

  it('puts the cited line\'s coverage beside the absent vote of best-practices', () => {
    const asked: Occurrence['votes'] = [{ lens: 'asked', keep: true, reasoning: 'Yes.' }, { lens: 'absent', keep: true, reasoning: 'No test.' }]
    expect(voteLines(page({ profile: 'best-practices', occurrence: { testCoverage: 'zero', votes: asked } }))).toEqual([
      { lens: 'asked', answer: 'keep', reasoning: 'Yes.' },
      { lens: 'absent', answer: 'keep', reasoning: 'No test.', coverage: 'the cited line: zero' },
    ])
    expect(voteLines(page({ profile: 'security', occurrence: { testCoverage: 'zero', votes: asked } })).map(line => line.coverage)).toEqual([undefined, undefined])
  })
})

describe('voteWhy', () => {
  it('puts the reasoning first and the coverage after it, and says whichever there is alone', () => {
    expect(voteWhy({ lens: 'absent', answer: 'keep', reasoning: 'No test.', coverage: 'the cited line: zero' })).toBe('No test. · the cited line: zero')
    expect(voteWhy({ lens: 'absent', answer: 'keep', coverage: 'the cited line: zero' })).toBe('the cited line: zero')
    expect(voteWhy({ lens: 'impact', answer: 'keep', reasoning: 'Yes.' })).toBe('Yes.')
    expect(voteWhy({ lens: 'impact', answer: 'keep' })).toBe('')
  })
})

describe('coverageWords', () => {
  it.each([
    ['covered', 'the cited line: covered'],
    ['partial', 'the cited line: partial'],
    ['zero', 'the cited line: zero'],
    ['not-measured', 'the cited line: not measured'],
    ['a-later-state', 'the cited line: a-later-state'],
  ])('words %s', (state, words) => {
    expect(coverageWords(state)).toBe(words)
  })
})

describe('relatedLines', () => {
  const excerpts = [
    { file: 'src/db/client.ts', start: 10, end: 24, kind: 'definition', name: 'query', bytes: 412 },
    { file: 'src/routes/items.ts', start: 31, end: 40, kind: 'caller', name: 'runQuery', bytes: 233, cut: true },
  ]
  const commit = '0c41d7e'.padEnd(40, '0')
  const read = { status: 'on', commit }
  const related = (head?: string) => page({ occurrence: { relatedCode: { excerpts, dropped: {} }, run: { ...run, ...(head === undefined ? {} : { head }), relatedCode: read } } })

  it('words each excerpt, its place apart, and when and at which commit the code was read, from the page\'s own fields', () => {
    expect(relatedLines(related('b'.repeat(40)))).toEqual([
      { place: 'src/db/client.ts:10-24', words: ', the definition of query' },
      { place: 'src/routes/items.ts:31-40', words: ', a caller of runQuery (cut)' },
      { words: '(read at 0c41d7e, the merge base)' },
    ])
    expect(relatedLines(related(commit)).at(-1)).toEqual({ words: '(read at 0c41d7e, HEAD)' })
    expect(relatedLines(related()).at(-1)).toEqual({ words: '(read at 0c41d7e, the reviewed commit)' })
    expect(excerptParts({ file: 'src/a.ts', start: 1, end: 4, kind: 'definition', name: 'query', cut: false })).toEqual({ place: 'src/a.ts:1-4', words: ', the definition of query' })
  })

  it('names no basis for a run that read no commit', () => {
    expect(relatedBasisOf(undefined, 'a')).toBe('')
    expect(relatedBasisOf('', 'a')).toBe('')
    expect(relatedBasisOf('a', 'b')).toBe('the merge base')
    expect(relatedBasisOf('a', 'a')).toBe('HEAD')
    expect(relatedBasisOf('a', undefined)).toBe('the reviewed commit')
  })

  it('says why none was read, in quorum\'s words', () => {
    expect(relatedLines(page({ occurrence: { relatedCode: { excerpts: [], dropped: {}, none: 'cited-file' } } }))).toEqual([{ words: 'none: the cited file is one related code does not read' }])
    expect(relatedLines(page({ occurrence: { relatedCode: { excerpts: [], dropped: {}, none: 'a-later-reason' } } }))).toEqual([{ words: 'none: a-later-reason' }])
  })

  it('says nothing for a verdict that was given no related code, and reads a malformed record as none', () => {
    expect(relatedLines(page())).toEqual([])
    expect(relatedLines(page({ occurrence: { relatedCode: { excerpts: 'nonsense' } } }))).toEqual([])
    expect(relatedLines(page({ occurrence: { relatedCode: { excerpts: [{ file: 1 }, null] } } }))).toEqual([])
  })
})

describe('decisionLine', () => {
  const decision = (extra: Partial<components['schemas']['Decision']>): components['schemas']['Decision'] => ({
    id: 'a',
    axis: 'judgement',
    value: 'true',
    createdAt: '2026-12-05T11:00:00Z',
    decider: { name: 'Tess' },
    deciderType: 'person',
    ...extra,
  })

  it('words a decision in three parts, who made it, when (which the page draws as a time) and what follows, with its note on its own', () => {
    expect(decisionLine(decision({}))).toEqual({ head: 'true · Tess · ', at: '2026-12-05T11:00:00Z', tail: '' })
    expect(decisionLine(decision({ axis: 'lifecycle', value: 'resolved', createdAt: '2026-12-05T11:59:50Z' }))).toEqual({ head: 'resolved · Tess · ', at: '2026-12-05T11:59:50Z', tail: '' })
    expect(decisionLine(decision({ axis: 'lifecycle', value: 'open', createdAt: '2026-12-03T12:00:00Z' })).head).toBe('reopened · Tess · ')
    expect(decisionLine(decision({ value: 'not-exploitable', reason: 'mitigated', expiresAt: '2027-06-03T11:00:00Z', note: 'A proxy stops it.' })))
      .toEqual({ head: 'not exploitable: mitigated · Tess · ', at: '2026-12-05T11:00:00Z', tail: ' · expires 2027-06-03', note: 'A proxy stops it.' })
  })

  it('says a not exploitable judgement with no date never expires, which no other judgement says', () => {
    expect(decisionLine(decision({ value: 'not-exploitable', reason: 'mitigated' })))
      .toEqual({ head: 'not exploitable: mitigated · Tess · ', at: '2026-12-05T11:00:00Z', tail: ' · never expires' })
    expect(decisionLine(decision({ value: 'true' })).tail).toBe('')
    expect(decisionLine(decision({ value: 'false', reason: 'wrong-claim' })).tail).toBe('')
    expect(decisionLine(decision({ value: 'none' })).tail).toBe('')
    expect(decisionLine(decision({ axis: 'lifecycle', value: 'resolved' })).tail).toBe('')
  })

  it('says a decision made with others was one of a batch, after its expiry', () => {
    expect(decisionLine(decision({ batch: { id: 'b', size: 10 } })).tail).toBe(' · in a batch of 10')
    expect(decisionLine(decision({ value: 'not-exploitable', reason: 'mitigated', expiresAt: '2027-06-03T11:00:00Z', batch: { id: 'b', size: 2 } })).tail)
      .toBe(' · expires 2027-06-03 · in a batch of 2')
    expect(inBatch(100)).toBe(' · in a batch of 100')
  })
})

describe('decisionLine, of a suppression', () => {
  const suppression = (extra: Partial<components['schemas']['Decision']>): components['schemas']['Decision'] => ({
    id: 'a',
    axis: 'suppression',
    value: 'suppressed',
    createdAt: '2026-12-05T11:00:00Z',
    decider: { name: 'Ada Lovelace' },
    deciderType: 'person',
    expiresAt: '2027-06-09T11:00:00Z',
    ...extra,
  })

  it('says who suppressed it, until when and which re-check lifts it early, the time after them', () => {
    expect(decisionLine(suppression({ recheck: 'row' }))).toEqual({ head: 'Suppressed by Ada Lovelace · until 2027-06-09 · re-check when its row changes · ', at: '2026-12-05T11:00:00Z', tail: '' })
    expect(decisionLine(suppression({ recheck: 'file' })).head).toBe('Suppressed by Ada Lovelace · until 2027-06-09 · re-check when its file changes · ')
  })

  it('says no re-check of a suppression that holds until its date, and that an admin\'s never expires', () => {
    expect(decisionLine(suppression({})).head).toBe('Suppressed by Ada Lovelace · until 2027-06-09 · ')
    expect(decisionLine(suppression({ recheck: 'file', expiresAt: undefined })).head).toBe('Suppressed by Ada Lovelace · re-check when its file changes · never expires · ')
  })

  it('keeps the note on a line of its own and says a batch after the rest', () => {
    expect(decisionLine(suppression({ note: 'A fixture.', batch: { id: 'b', size: 3 } }))).toEqual({
      head: 'Suppressed by Ada Lovelace · until 2027-06-09 · ',
      at: '2026-12-05T11:00:00Z',
      tail: ' · in a batch of 3',
      note: 'A fixture.',
    })
  })

  it('says a person lifted it, and that a rule lifted it, with the re-check that fired and the run that fired it', () => {
    expect(decisionLine(suppression({ value: 'none', expiresAt: undefined })).head).toBe('Suppression lifted by Ada Lovelace · ')
    expect(decisionLine(suppression({ value: 'none', expiresAt: undefined, deciderType: 'rule', recheck: 'row', run: 20, decider: { name: '' } })).head).toBe('Suppression lifted by the rule: its row changed in run #20 · ')
    expect(decisionLine(suppression({ value: 'none', expiresAt: undefined, deciderType: 'rule', recheck: 'file', run: 20 })).head).toBe('Suppression lifted by the rule: its file changed in run #20 · ')
    expect(decisionLine(suppression({ value: 'none', expiresAt: undefined, deciderType: 'rule' })).head).toBe('Suppression lifted by the rule · ')
  })

  const byRule = (extra: Partial<components['schemas']['Decision']>): components['schemas']['Decision'] => ({
    id: 'r',
    axis: 'lifecycle',
    value: 'resolved',
    createdAt: '2026-12-05T11:00:00Z',
    decider: { name: '' },
    deciderType: 'rule',
    after: 3,
    branch: 'main',
    absences: [{ run: 15, file: 'src/a.ts' }, { run: 16, file: 'src/a.ts' }, { run: 17, file: 'src/a.ts' }],
    ...extra,
  })

  it('says a rule resolved it, after how many complete runs on which branch, in which runs it was not seen and the file they reviewed whole', () => {
    expect(decisionLine(byRule({}))).toEqual({
      head: 'Resolved by the rule after 3 complete runs on main: not seen in runs #15, #16 and #17 (src/a.ts reviewed whole) · ',
      at: '2026-12-05T11:00:00Z',
      tail: '',
    })
  })

  it('reads the count and the branch the decision kept, and lists two runs and two files as a sentence does', () => {
    expect(decisionLine(byRule({ after: 2, branch: 'trunk', absences: [{ run: 4, file: 'src/a.ts' }, { run: 9, file: 'src/a.ts' }] })).head)
      .toBe('Resolved by the rule after 2 complete runs on trunk: not seen in runs #4 and #9 (src/a.ts reviewed whole) · ')
    expect(decisionLine(byRule({ absences: [{ run: 4, file: 'src/a.ts' }, { run: 9, file: 'src/b.ts' }, { run: 11, file: 'src/a.ts' }] })).head)
      .toBe('Resolved by the rule after 3 complete runs on main: not seen in runs #4, #9 and #11 (src/a.ts and src/b.ts reviewed whole) · ')
  })

  it('says only what a decision of a rule holds, none of a count or a run a later release leaves out', () => {
    expect(decisionLine(byRule({ after: undefined, branch: undefined, absences: undefined })).head).toBe('Resolved by the rule · ')
    expect(decisionLine(byRule({ absences: undefined })).head).toBe('Resolved by the rule after 3 complete runs on main · ')
  })

  it('says a rule reopened it, with the run that found it again', () => {
    expect(decisionLine(byRule({ value: 'open', after: undefined, branch: undefined, absences: undefined, foundIn: 20 })).head).toBe('Reopened by the rule: found again in run #20 · ')
    expect(decisionLine(byRule({ value: 'open', after: undefined, branch: undefined, absences: undefined })).head).toBe('Reopened by the rule · ')
  })

  it('leaves what a person resolved or reopened in the words it always had', () => {
    expect(decisionLine(byRule({ deciderType: 'person', decider: { name: 'Ada Lovelace' }, after: undefined, branch: undefined, absences: undefined })).head).toBe('resolved · Ada Lovelace · ')
    expect(decisionLine(byRule({ value: 'open', deciderType: 'person', decider: { name: 'Ada Lovelace' }, after: undefined, branch: undefined, absences: undefined })).head).toBe('reopened · Ada Lovelace · ')
  })

  it('words a suppression that expired, with the date its days were over', () => {
    expect(expiredLine('2027-06-09T11:00:00Z')).toBe('Suppression expired on 2027-06-09')
  })
})

describe('expiresOn', () => {
  const zone = process.env.TZ

  afterEach(() => {
    if (zone === undefined) {
      delete process.env.TZ
    } else {
      process.env.TZ = zone
    }
  })

  it('is the date in the browser\'s zone, which the UTC date of an instant near midnight is not', () => {
    process.env.TZ = 'Pacific/Auckland'
    expect(expiresOn('2027-06-03T13:00:00Z')).toBe('2027-06-04')
    process.env.TZ = 'America/New_York'
    expect(expiresOn('2027-06-04T02:00:00Z')).toBe('2027-06-03')
    process.env.TZ = 'UTC'
    expect(expiresOn('2027-06-03T11:00:00Z')).toBe('2027-06-03')
  })
})

describe('the finding page\'s words', () => {
  it('words the pager, with the count of a list that no longer holds the finding', () => {
    expect([pager.label, pager.previous, pager.next, pager.title(31)]).toEqual(['Findings in the queue', 'Previous', 'Next', 'Finding #31'])
    expect(pager.position(3, 12)).toBe('3 of 12')
    expect(pager.position(1, 1204)).toBe('1 of 1,204')
    expect(pager.unlisted(12)).toBe('12 in the list')
  })

  it('announces the finding drawn by its heading and where it stands, never by its claim', () => {
    expect(announceFinding(31, { position: 3, total: 12 })).toBe('Finding #31, 3 of 12.')
    expect(announceFinding(31, { position: 1, total: 1204 })).toBe('Finding #31, 1 of 1,204.')
    expect(announceFinding(31, { total: 12 })).toBe('Finding #31, 12 in the list.')
    expect(announceFinding(31, undefined)).toBe('Finding #31.')
  })

  it('words the facts, the acts and the missing finding', () => {
    expect([facts.title, facts.status, facts.place, facts.firstSeen, facts.lastSeen, facts.identity, facts.profile, facts.scanner, facts.tests, facts.related, facts.proof, facts.decisions])
      .toEqual(['What is known of it', 'Status', 'Place', 'First seen', 'Last seen', 'Identity', 'Profile', 'Scanner', 'Tests', 'Related code', 'Proof', 'Decisions'])
    expect([facts.open, facts.resolved]).toEqual(['open', 'resolved'])
    expect(facts.proofWords).toBe('not validated: no validator runs on this platform yet')
    expect([cards.noDecisions, cards.showAll]).toEqual(['None yet.', 'Show all'])
    expect([acts.label, acts.undecided]).toEqual(['Other acts', 'Set undecided'])
    expect([triageCard.suppress, triageCard.lift, triageCard.recording, triageCard.action]).toEqual(['Suppress', 'Lift the suppression', 'Recording…', 'triage'])
    expect(triageCard.notUndone).toBe('Not undone: another decision of this finding is still being recorded.')
    expect(noSuchFinding).toEqual({ title: 'No such finding.', back: 'Back to the findings' })
  })

  it('names the runs a finding was seen in', () => {
    expect(runName(24)).toBe('run #24')
    expect(lastSeenWords(3)).toBe(', found in 3 runs')
    expect(lastSeenWords(1)).toBe(', found in 1 run')
  })

  it('names the lists of the code and of the votes', () => {
    expect([evidenceNames.all, evidenceNames.before, evidenceNames.after]).toEqual(['Evidence', 'Evidence, up to the cited line', 'Evidence, after the cited line'])
    expect(votesName).toBe('Votes')
  })
})

describe('the panel\'s words', () => {
  const vote = (lens: string, answer: string) => ({ lens, answer })

  it.each<[string, string, string]>([
    ['keep', 'keep', 'keeps it'],
    ['reject', 'reject', 'rejects it'],
    ['failed: a timeout', 'failed', 'failed: a timeout'],
  ])('reads %s as the vote that is %s and says "%s"', (answer, kind, words) => {
    expect(voteKind(answer)).toBe(kind)
    expect(answerWords(answer)).toBe(words)
  })

  it('always counts who keeps and who rejects, and who failed only when a vote did', () => {
    expect(tally([vote('a', 'keep'), vote('b', 'keep'), vote('c', 'reject')])).toEqual([{ count: 2, words: 'keep it' }, { count: 1, words: 'rejects it' }])
    expect(tally([vote('a', 'keep'), vote('b', 'failed: a timeout'), vote('c', 'keep')])).toEqual([{ count: 2, words: 'keep it' }, { count: 0, words: 'reject it' }, { count: 1, words: 'failed' }])
    expect(tally([vote('a', 'reject'), vote('b', 'reject')])).toEqual([{ count: 0, words: 'keep it' }, { count: 2, words: 'reject it' }])
    expect(tally([vote('a', 'keep')])[0]).toEqual({ count: 1, words: 'keeps it' })
    expect(tally([])).toEqual([{ count: 0, words: 'keep it' }, { count: 0, words: 'reject it' }])
  })
})

describe('the judgement\'s words on the page', () => {
  it('words the form: its three choices, what a press with none chosen says, and the button that records', () => {
    expect(judgeWords.legend).toBe('Your judgement')
    expect(judgeWords.choices.map(choice => [choice.value, choice.label])).toEqual([['true', 'True'], ['not-exploitable', 'Not exploitable'], ['false', 'False']])
    expect(judgeWords.choose).toBe('Choose a judgement.')
    expect(judgeWords.record('')).toBe('Record the judgement')
    expect(judgeWords.record('true')).toBe('Record it as true')
    expect(judgeWords.record('not-exploitable')).toBe('Record it as not exploitable')
    expect(judgeWords.record('false')).toBe('Record it as false')
    expect([judgeWords.again, judgeWords.cancel]).toEqual(['Judge it again', 'Cancel'])
  })

  it.each<[{ value: string, reason?: string }, string]>([
    [{ value: 'undecided' }, 'Undecided'],
    [{ value: 'true' }, 'True'],
    [{ value: 'false', reason: 'checked-elsewhere' }, 'False: checked elsewhere'],
    [{ value: 'false', reason: 'wrong-claim' }, 'False: wrong claim'],
    [{ value: 'not-exploitable', reason: 'mitigated' }, 'Not exploitable: mitigated'],
    [{ value: 'a-later-value', reason: 'a-later-reason' }, 'A-later-value: a-later-reason'],
  ])('says the verdict %o', (judgement, words) => {
    expect(verdictWords(judgement)).toBe(words)
  })

  it('says who judged it, when it expires, and when an expiry made it undecided again', () => {
    const at = '2026-12-01T12:00:00Z'
    expect(judgedBy('Tariq Triager', at, new Date('2026-12-01T12:40:00Z'))).toBe('Tariq Triager judged it ')
    // From 31 days on the time is said as a date, which takes `on`.
    expect(judgedBy('Tariq Triager', at, new Date('2027-01-01T11:59:59Z'))).toBe('Tariq Triager judged it ')
    expect(judgedBy('Tariq Triager', at, new Date('2027-01-01T12:00:00Z'))).toBe('Tariq Triager judged it on ')
    expect(expiryWords('2027-06-27T11:00:00Z')).toBe('It expires on 2027-06-27.')
    expect(expiryWords(undefined)).toBe('It never expires.')
    expect(expiredVerdictWords('2027-03-26T11:00:00Z')).toBe('Not exploitable expired on 2027-03-26, so it is undecided again.')
  })

  const suppressed = (extra: Partial<components['schemas']['Decision']>): components['schemas']['Decision'] => ({
    id: 's',
    axis: 'suppression',
    value: 'suppressed',
    createdAt: '2026-12-05T11:00:00Z',
    decider: { name: 'Ada Admin' },
    deciderType: 'person',
    expiresAt: '2027-03-26T11:00:00Z',
    ...extra,
  })

  it.each<[string, Partial<components['schemas']['Decision']>, string, string]>([
    ['a re-check of its row', { recheck: 'row' }, 'Suppressed by Ada Admin until 2027-03-26.', 'It is out of the list until then, or until the line it cites changes.'],
    ['a re-check of its file', { recheck: 'file' }, 'Suppressed by Ada Admin until 2027-03-26.', 'It is out of the list until then, or until its file changes.'],
    ['a date and no re-check', {}, 'Suppressed by Ada Admin until 2027-03-26.', 'It is out of the list until then.'],
    ['no date and a re-check of its row', { recheck: 'row', expiresAt: undefined }, 'Suppressed by Ada Admin.', 'It is out of the list until the line it cites changes.'],
    ['no date and a re-check of its file', { recheck: 'file', expiresAt: undefined }, 'Suppressed by Ada Admin.', 'It is out of the list until its file changes.'],
    ['no date and no re-check', { expiresAt: undefined }, 'Suppressed by Ada Admin.', 'It is out of the list until a person lifts it.'],
  ])('says what ends a suppression with %s', (_name, extra, lead, rest) => {
    expect(suppressedWords(suppressed(extra))).toEqual({ lead, rest })
  })

  it('says no more than that it is suppressed where the page holds no decision of it', () => {
    expect(suppressedWords(undefined)).toEqual({ lead: 'Suppressed.', rest: '' })
  })
})
