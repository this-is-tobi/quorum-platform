import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { claimWords, coverageWords, decisionLine, evidenceRows, findingHead, levelWords, placeWords, quoteWords, relatedLines, voteLines, whereWords, withheldWords } from './finding'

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
    judgement: { value: 'undecided' },
    lifecycle: 'open',
    decisions: [],
    history: [{ run: 4, file: 'src/db/query.ts', state: 'found', list: 'kept' }],
    neighbours: { total: 1 },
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
    ['an unreviewed finding', page({ occurrence: { list: 'unreviewed', confidence: undefined, keptVotes: 0 } }), 'security · unreviewed · injection · kept by 0 of 3'],
    ['a scanner\'s file-level candidate, marked suppressed', page({ category: 'hardcoded-secret', occurrence: { list: 'discarded', confidence: undefined, keptVotes: 0, foundBy: { kind: 'scanner', scanner: 'example-scanner', ruleId: 'EX-1001', fileLevel: true, suppressed: true } } }), 'security · discarded · hardcoded-secret · kept by 0 of 3 · from the scanner example-scanner, rule EX-1001, file-level, marked suppressed in its report, which quorum does not honour'],
    ['a scanner\'s candidate', page({ occurrence: { foundBy: { kind: 'scanner', scanner: 'example-scanner', ruleId: 'EX-7' } } }), 'security · high · injection · kept by 3 of 3 · from the scanner example-scanner, rule EX-7'],
    ['a public view', page({ occurrence: { run: { ...run, view: 'public' } } }), 'security · high · injection · kept by 3 of 3'],
  ])('heads %s', (_name, given, left) => {
    expect(findingHead(given)).toEqual({ left, right: 'first seen run #2 · in 3 runs · identity: exact' })
  })

  it('counts one run in the singular', () => {
    expect(findingHead(page({ firstRun: 4, runs: 1 })).right).toBe('first seen run #4 · in 1 run · identity: exact')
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
  const read = { status: 'on', commit: '0c41d7e'.padEnd(40, '0') }

  it('words each excerpt, and when and at which commit the code was read', () => {
    const given = page({ occurrence: { relatedCode: { excerpts, dropped: {} }, run: { ...run, relatedCode: read } } })
    expect(relatedLines(given, { kind: 'range', base: 'a', mergeBase: 'b', head: 'c', objectFormat: 'sha1' })).toEqual([
      'src/db/client.ts:10-24, the definition of query',
      'src/routes/items.ts:31-40, a caller of runQuery (cut)',
      '(read at 0c41d7e, the merge base)',
    ])
    expect(relatedLines(given, { kind: 'local', head: 'c', objectFormat: 'sha1' }).at(-1)).toBe('(read at 0c41d7e, HEAD)')
    expect(relatedLines(given, { kind: 'paths', commit: 'c', paths: ['.'], skips: true, objectFormat: 'sha1' }).at(-1)).toBe('(read at 0c41d7e, the reviewed commit)')
    expect(relatedLines(given, undefined).at(-1)).toBe('(read at 0c41d7e)')
    expect(relatedLines(given, { kind: 'diff' }).at(-1)).toBe('(read at 0c41d7e)')
  })

  it('says why none was read, in quorum\'s words', () => {
    expect(relatedLines(page({ occurrence: { relatedCode: { excerpts: [], dropped: {}, none: 'cited-file' } } }), undefined)).toEqual(['none: the cited file is one related code does not read'])
    expect(relatedLines(page({ occurrence: { relatedCode: { excerpts: [], dropped: {}, none: 'a-later-reason' } } }), undefined)).toEqual(['none: a-later-reason'])
  })

  it('says nothing for a verdict that was given no related code, and reads a malformed record as none', () => {
    expect(relatedLines(page(), undefined)).toEqual([])
    expect(relatedLines(page({ occurrence: { relatedCode: { excerpts: 'nonsense' } } }), undefined)).toEqual([])
    expect(relatedLines(page({ occurrence: { relatedCode: { excerpts: [{ file: 1 }, null] } } }), undefined)).toEqual([])
  })
})

describe('decisionLine', () => {
  const now = new Date('2026-12-05T12:00:00Z')
  const decision = (extra: Partial<components['schemas']['Decision']>): components['schemas']['Decision'] => ({
    id: 'a',
    axis: 'judgement',
    value: 'true',
    createdAt: '2026-12-05T11:00:00Z',
    decider: { name: 'Tess' },
    ...extra,
  })

  it('words a decision, who made it and when, with its expiry and its note on their own', () => {
    expect(decisionLine(decision({}), now)).toEqual({ line: 'true · Tess · 1h ago' })
    expect(decisionLine(decision({ axis: 'lifecycle', value: 'resolved', createdAt: '2026-12-05T11:59:50Z' }), now)).toEqual({ line: 'resolved · Tess · just now' })
    expect(decisionLine(decision({ axis: 'lifecycle', value: 'open', createdAt: '2026-12-03T12:00:00Z' }), now)).toEqual({ line: 'reopened · Tess · 2 days ago' })
    expect(decisionLine(decision({ value: 'not-exploitable', reason: 'mitigated', expiresAt: '2027-06-03T11:00:00Z', note: 'A proxy stops it.' }), now))
      .toEqual({ line: 'not exploitable: mitigated · Tess · 1h ago · expires 2027-06-03', note: 'A proxy stops it.' })
  })
})
