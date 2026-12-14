import type { components } from '~/types/api'
import { afterEach, describe, expect, it } from 'vitest'
import { announceFinding, cards, claimWords, coverageWords, decisionLine, evidenceRows, expiredLine, expiresOn, findingHead, headSeparator, inBatch, levelWords, noSuchFinding, pager, placeWords, quoteWords, relatedBasisOf, relatedLines, triageCard, voteLines, voteWhy, whereParts, whereWords, withheldWords } from './finding'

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

describe('findingHead', () => {
  it.each<[string, Page, string]>([
    ['security', page({ occurrence: { rule: 'cwe-89' } }), 'security · high · injection · kept by 3 of 3 · rule cwe-89'],
    ['code-review, advisory', page({ profile: 'code-review', category: 'logic-error', occurrence: { run: { ...run, failOn: 'none' } } }), 'code-review · high · logic-error · kept by 3 of 3 · advisory'],
    ['best-practices, with its rule and unmeasured', page({ profile: 'best-practices', category: 'unchecked-io', occurrence: { confidence: 'medium', keptVotes: 2, rule: 'io-errors' } }), 'best-practices · medium · unchecked-io · kept by 2 of 3 · rule io-errors · unmeasured'],
    ['performance, unmeasured', page({ profile: 'performance', category: 'query-in-loop', occurrence: { confidence: 'low' } }), 'performance · low · query-in-loop · kept by 3 of 3 · unmeasured'],
    ['a user\'s own profile', page({ profile: 'team-style', category: 'naming', occurrence: { run: { ...run, failOn: 'none' } } }), 'team-style · high · naming · kept by 3 of 3 · advisory'],
    ['a user\'s own profile that extends one', page({ profile: 'security-strict', category: 'weak-compare', occurrence: { rule: 'cwe-208' } }), 'security-strict · high · weak-compare · kept by 3 of 3 · rule cwe-208'],
    ['a rule that is the category, said once', page({ profile: 'performance', category: 'query-in-loop', occurrence: { confidence: 'low', rule: 'query-in-loop' } }), 'performance · low · query-in-loop · kept by 3 of 3 · unmeasured'],
    ['a rule that is not the category', page({ profile: 'performance', category: 'query-in-loop', occurrence: { confidence: 'low', rule: 'perf-12' } }), 'performance · low · query-in-loop · kept by 3 of 3 · rule perf-12 · unmeasured'],
    ['an unreviewed finding', page({ occurrence: { list: 'unreviewed', confidence: undefined, keptVotes: 0 } }), 'security · unreviewed · injection · kept by 0 of 3'],
    ['a scanner\'s file-level candidate, marked suppressed', page({ category: 'hardcoded-secret', occurrence: { list: 'discarded', confidence: undefined, keptVotes: 0, foundBy: { kind: 'scanner', scanner: 'example-scanner', ruleId: 'EX-1001', fileLevel: true, suppressed: true } } }), 'security · discarded · hardcoded-secret · kept by 0 of 3 · from the scanner example-scanner, rule EX-1001, file-level, marked suppressed in its report, which quorum does not honour'],
    ['a scanner\'s candidate', page({ occurrence: { foundBy: { kind: 'scanner', scanner: 'example-scanner', ruleId: 'EX-7' } } }), 'security · high · injection · kept by 3 of 3 · from the scanner example-scanner, rule EX-7'],
    ['a public view', page({ occurrence: { run: { ...run, view: 'public' } } }), 'security · high · injection · kept by 3 of 3'],
  ])('heads %s', (_name, given, left) => {
    const head = findingHead(given)
    expect(head.right).toBe('first seen run #2 · in 3 runs')
    expect(head.parts.map(part => `${part.separator}${part.text}`).join('')).toBe(left)
  })

  it('puts the separator before every part but the first, so that a page draws the head with none of its own', () => {
    const { parts } = findingHead(page({ occurrence: { rule: 'cwe-89' } }))

    expect(headSeparator).toBe(' · ')
    expect(parts.map(part => part.separator)).toEqual(['', ' · ', ' · ', ' · ', ' · '])
  })

  it('gives the level as the second part, which the page draws with its icon', () => {
    expect(findingHead(page()).parts.slice(0, 2).map(part => part.text)).toEqual(['security', 'high'])
    expect(findingHead(page({ occurrence: { list: 'discarded', confidence: undefined } })).parts.slice(0, 2).map(part => part.text)).toEqual(['security', 'discarded'])
  })

  it('counts one run in the singular', () => {
    expect(findingHead(page({ firstRun: 4, runs: 1 })).right).toBe('first seen run #4 · in 1 run')
  })
})

describe('withheldWords', () => {
  it('says once that a public view withheld what it withheld, and nothing for a full result', () => {
    expect(withheldWords(page({ occurrence: { run: { ...run, view: 'public' } } }))).toBe('the public view withheld reasoning and the finder\'s discarded findings')
    expect(withheldWords(page())).toBeUndefined()
  })
})

describe('whereWords', () => {
  it.each<[string, Page, string]>([
    ['a file and a line', page(), 'src/db/query.ts:88'],
    ['a function', page({ function: 'runQuery' }), 'src/db/query.ts:88 · in runQuery'],
    ['a line it moved to its quote', page({ function: 'runQuery', occurrence: { citedLine: 86 } }), 'src/db/query.ts:88 · in runQuery (cited at line 86, moved to its quote)'],
    ['a cited line that is the line', page({ occurrence: { citedLine: 88 } }), 'src/db/query.ts:88'],
    ['a file-level finding, at line 0', page({ occurrence: { line: 0 } }), 'src/db/query.ts'],
    ['a finding at no line', page({ function: 'runQuery', occurrence: { line: undefined } }), 'src/db/query.ts · in runQuery'],
    ['a finding in the part of a diff that no header names', page({ history: [{ run: 4, file: '', state: 'found', list: 'kept' }] }), '(no path):88'],
    ['a finding with no file and no line', page({ history: [{ run: 4, file: '', state: 'found', list: 'kept' }], occurrence: { line: 0 } }), '(no path)'],
  ])('words %s', (_name, given, words) => {
    expect(whereWords(given)).toBe(words)
  })

  it('splits the path and its line from what follows', () => {
    expect(whereParts(page({ function: 'runQuery', occurrence: { citedLine: 86 } }))).toEqual({ place: 'src/db/query.ts:88', rest: ' · in runQuery (cited at line 86, moved to its quote)' })
    expect(whereParts(page())).toEqual({ place: 'src/db/query.ts:88', rest: '' })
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
    [true, 88, 'the quote matched line 88'],
    [false, 88, 'the quote did not match the cited line'],
    [true, 0, 'the quote matched'],
    [false, 0, 'the quote did not match'],
    [true, undefined, 'the quote matched'],
    [false, -3, 'the quote did not match'],
  ])('says, for a quote that matched: %s at line %s, "%s"', (matched, line, words) => {
    expect(quoteWords(matched, line)).toBe(words)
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

  it('words each excerpt, and when and at which commit the code was read, from the page\'s own fields', () => {
    expect(relatedLines(related('b'.repeat(40)))).toEqual([
      'src/db/client.ts:10-24, the definition of query',
      'src/routes/items.ts:31-40, a caller of runQuery (cut)',
      '(read at 0c41d7e, the merge base)',
    ])
    expect(relatedLines(related(commit)).at(-1)).toBe('(read at 0c41d7e, HEAD)')
    expect(relatedLines(related()).at(-1)).toBe('(read at 0c41d7e, the reviewed commit)')
  })

  it('names no basis for a run that read no commit', () => {
    expect(relatedBasisOf(undefined, 'a')).toBe('')
    expect(relatedBasisOf('', 'a')).toBe('')
    expect(relatedBasisOf('a', 'b')).toBe('the merge base')
    expect(relatedBasisOf('a', 'a')).toBe('HEAD')
    expect(relatedBasisOf('a', undefined)).toBe('the reviewed commit')
  })

  it('says why none was read, in quorum\'s words', () => {
    expect(relatedLines(page({ occurrence: { relatedCode: { excerpts: [], dropped: {}, none: 'cited-file' } } }))).toEqual(['none: the cited file is one related code does not read'])
    expect(relatedLines(page({ occurrence: { relatedCode: { excerpts: [], dropped: {}, none: 'a-later-reason' } } }))).toEqual(['none: a-later-reason'])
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

  it('words the cards, the triage card and the missing finding', () => {
    expect(cards.votes(3, 3)).toBe('Votes · kept by 3 of 3')
    expect([cards.evidence, cards.context, cards.coverage, cards.related, cards.proof, cards.decisions, cards.noDecisions, cards.showAll]).toEqual(['Evidence', 'Context', 'Coverage', 'Related', 'Proof', 'Decisions', 'None yet.', 'Show all'])
    expect(cards.proofWords).toBe('not validated: no validator runs on this platform yet')
    expect([triageCard.title, triageCard.judgement, triageCard.lifecycle, triageCard.open, triageCard.resolved, triageCard.recording, triageCard.action]).toEqual(['Triage', 'Judgement', 'Lifecycle', 'open', 'resolved', 'Recording…', 'triage'])
    expect(triageCard.expires('2027-06-03')).toBe('expires 2027-06-03')
    expect(triageCard.neverExpires).toBe('never expires')
    expect([triageCard.suppress, triageCard.lift]).toEqual(['Suppress', 'Lift the suppression'])
    expect(triageCard.notUndone).toBe('Not undone: another decision of this finding is still being recorded.')
    expect(noSuchFinding).toEqual({ title: 'No such finding.', back: 'Back to the findings' })
  })
})
