import { describe, expect, it } from 'vitest'
import { casesWords, exportWords, findingsWords, leftOutWords, publicViewWords } from './exports'

describe('findingsWords', () => {
  it.each([
    ['41 findings.', { results: 41, dismissed: 12 }, false],
    ['53 findings, 12 of them set aside.', { results: 41, dismissed: 12 }, true],
    ['1,204 findings.', { results: 1204, dismissed: 0 }, false],
    ['1 finding, set aside.', { results: 0, dismissed: 1 }, true],
    ['1 finding.', { results: 1, dismissed: 0 }, true],
    ['No finding but those people set aside.', { results: 0, dismissed: 2 }, false],
  ])('%s', (words, sarif, suppressed) => {
    expect(findingsWords(sarif, suppressed)).toBe(words)
  })
})

describe('casesWords', () => {
  it.each([
    ['48 cases to tune with: 20 true, 28 false.', 'tune' as const, { cases: 48, true: 20, false: 28 }],
    ['1 case to tune with: 1 true, 0 false.', 'tune' as const, { cases: 1, true: 1, false: 0 }],
    ['9 cases held out: 4 true, 5 false.', 'held-out' as const, { cases: 9, true: 4, false: 5 }],
    ['No case to tune with yet.', 'tune' as const, { cases: 0, true: 0, false: 0 }],
    ['No case held out yet.', 'held-out' as const, { cases: 0, true: 0, false: 0 }],
  ])('%s', (words, split, held) => {
    expect(casesWords(split, held)).toBe(words)
  })
})

describe('leftOutWords', () => {
  it('says why each finding makes no case, in one order whatever the platform\'s', () => {
    expect(leftOutWords('cases', { 'over-bounds': 7, 'not-blind': 4, 'no-text': 1, 'no-path': 2, 'no-line': 1, 'no-commit': 3, disagreement: 2, 'no-label': 1204 })).toEqual([
      '1,204 left out: nobody said true or false.',
      '2 left out: as many people say true as false.',
      '3 left out: their runs name no commit.',
      '1 left out: it has no line.',
      '2 left out: their files are no place in a repository.',
      '1 left out: its claim or its category is empty.',
      '4 left out: held out by their ids, and not labelled blind.',
      '7 left out: a file holds at most 1,000 cases and 1 MiB.',
    ])
  })

  it('says one alone in the singular', () => {
    expect(leftOutWords('cases', { 'no-commit': 1, 'no-path': 1, 'not-blind': 1 })).toEqual([
      '1 left out: its run names no commit.',
      '1 left out: its file is no place in a repository.',
      '1 left out: held out by its id, and not labelled blind.',
    ])
  })

  it('says the bound of the findings\' file, a reason it does not know by its name, and nothing of none', () => {
    expect(leftOutWords('findings', { 'over-bounds': 3, 'a-later-reason': 2, 'no-path': 0 })).toEqual([
      '3 left out: a file holds at most 25,000 findings.',
      '2 left out: a-later-reason.',
    ])
    expect(leftOutWords('findings', {})).toEqual([])
  })
})

describe('publicViewWords', () => {
  it.each([
    ['2 of 5 runs are public views, which withhold what was discarded.', { runs: 2, of: 5 }],
    ['1 of 5 runs is a public view, which withholds what was discarded.', { runs: 1, of: 5 }],
    ['The one run is a public view, which withholds what was discarded.', { runs: 1, of: 1 }],
    ['', { runs: 0, of: 5 }],
  ])('%s', (words, views) => {
    expect(publicViewWords(views)).toBe(words)
  })
})

describe('exportWords', () => {
  it('names how many people set aside, once that is known', () => {
    expect(exportWords.findings.suppressed(12)).toBe('Include the 12 that people set aside')
    expect(exportWords.findings.suppressed(undefined)).toBe('Include those that people set aside')
  })
})
