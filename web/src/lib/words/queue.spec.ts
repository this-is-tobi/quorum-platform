import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import {
  batchRecorded,
  batchTitle,
  batchWords,
  bulk,
  chips,
  columns,
  conflictToast,
  emptyStates,
  filterLabels,
  footer,
  gridLabel,
  judgementOptions,
  levelOptions,
  listSuppressed,
  loadingWhat,
  notDecided,
  orgLine,
  partial,
  pathPlaceholder,
  place,
  projectLine,
  proofsLine,
  recorded,
  recordedOn,
  removeFilter,
  rowMenu,
  seenCell,
  selectFinding,
  showDiscarded,
  showMore,
  shownOf,
  sortBy,
  sortOptions,
  statusOptions,
  suppressedHidden,
  tooMany,
  unreviewedPrefix,
} from './queue'

describe('the queue\'s words', () => {
  it('says that no proof is validated, the line the summary held before the queue', () => {
    expect(proofsLine).toBe('Proof: none validated, no validator runs on this platform yet.')
  })

  it('says what the page is made of under its title, for a project and across projects', () => {
    expect(projectLine('acme-payments', 12, 24)).toBe('acme-payments · 12 undecided of 24 open')
    expect(projectLine('acme-payments', 1204, 2400)).toBe('acme-payments · 1,204 undecided of 2,400 open')
    expect(orgLine(3, 40, 90)).toBe('3 projects · 40 undecided of 90 open')
    expect(orgLine(1, 4, 9)).toBe('1 project · 4 undecided of 9 open')
  })

  it('labels the bar\'s controls and words their options, the design\'s 5.4', () => {
    expect(filterLabels).toEqual({ filter: 'Filter', status: 'Status', judgement: 'Judgement', profile: 'Profile', level: 'Level', path: 'Path', project: 'Project', sort: 'Sort' })
    expect(statusOptions).toEqual([{ value: 'open', label: 'Open' }, { value: 'resolved', label: 'Resolved' }, { value: 'all', label: 'All' }])
    expect(judgementOptions).toEqual([
      { value: 'undecided', label: 'Undecided' },
      { value: 'true', label: 'True' },
      { value: 'false', label: 'False' },
      { value: 'not-exploitable', label: 'Not exploitable' },
      { value: 'all', label: 'All' },
    ])
    expect(levelOptions).toEqual([
      { value: 'all', label: 'All' },
      { value: 'high', label: 'High' },
      { value: 'medium', label: 'Medium' },
      { value: 'low', label: 'Low' },
      { value: 'unreviewed', label: 'Unreviewed' },
    ])
    expect(pathPlaceholder).toBe('contains…')
    expect(showDiscarded).toBe('Show discarded findings')
    expect(sortOptions).toEqual([
      { value: 'level', label: 'Level, then latest seen' },
      { value: 'first-seen', label: 'Oldest first' },
      { value: 'last-seen', label: 'Newest first' },
      { value: 'file', label: 'Path' },
    ])
  })

  it('words the chips of a link\'s filter, each with the button that removes it', () => {
    expect(chips.run(16)).toBe('Run #16')
    expect(chips.newIn(3)).toBe('New in run #3')
    expect(chips.age(31, 90)).toBe('31 to 90 days old')
    expect(chips.age(31)).toBe('31 days old or more')
    expect(chips.identity).toBe('Possible matches')
    expect(chips.folder('src/a')).toBe('folder src/a')
    expect(chips.folder('.')).toBe('at the root')
    expect(chips.suppressed).toBe('suppressed')
    expect(chips.withSuppressed).toBe('with suppressed')
    expect(removeFilter('Run #16')).toBe('Remove the filter Run #16')
    expect(shownOf(12, 24)).toBe('12 of 24')
    expect(shownOf(1204, 2400)).toBe('1,204 of 2,400')
    expect(chips.clear).toBe('Clear filters')
  })

  it('names the columns and what a row says', () => {
    expect(columns).toEqual({ select: 'Select all shown', project: 'Project', level: 'Level', finding: 'Finding', profile: 'Profile', votes: 'Votes', triage: 'Triage', seen: 'Seen' })
    expect(selectFinding(12)).toBe('Select finding #12')
    expect(sortBy('Seen')).toBe('Sort by Seen')
    expect(seenCell(5, 13, 4)).toBe('#5–#13 · 4 runs')
    expect(seenCell(3, 3, 1)).toBe('#3–#3 · 1 run')
    expect(unreviewedPrefix).toBe('unreviewed: ')
    expect(place('src/api/files.ts', 42, undefined, 12)).toBe('src/api/files.ts:42 · #12')
    expect(place('src/io/save.ts', 8, 'io-errors', 21)).toBe('src/io/save.ts:8 · io-errors · #21')
    expect(place('', 0, undefined, 3)).toBe('(no path) · #3')
  })

  it('words a row\'s menu', () => {
    expect(rowMenu.label(9)).toBe('Triage #9')
    expect(rowMenu.markTrue).toBe('Mark true')
    expect(rowMenu.markFalse).toBe('Mark false…')
    expect(rowMenu.markNotExploitable).toBe('Mark not exploitable…')
    expect(rowMenu.setUndecided).toBe('Set back to undecided')
    expect(rowMenu.resolve).toBe('Resolve')
    expect(rowMenu.reopen).toBe('Reopen')
    expect(rowMenu.open(9)).toBe('Open finding #9')
  })

  it('words the bulk bar and the dialogs\' titles for a batch', () => {
    expect(bulk.label).toBe('Bulk triage')
    expect(bulk.selected(3, 3)).toBe('3 selected')
    expect(bulk.selected(1200, 1000)).toBe('1,000 of 1,200 selected: you cannot decide 200 of them.')
    expect(bulk.selected(3, 0)).toBe('3 selected: you cannot decide them.')
    expect(bulk.selected(1, 0)).toBe('1 selected: you cannot decide it.')
    expect(bulk.clear).toBe('Clear selection')
    expect(bulk.selectAllMatching(80)).toBe('Select all 80 matching this filter')
    expect(batchTitle('Why false?', 3)).toBe('Why false? (3 findings)')
    expect(batchTitle('Why not exploitable?', 1)).toBe('Why not exploitable? (1 finding)')
  })

  it('says what was recorded, and what was not', () => {
    expect(recorded('true')).toBe('Recorded: true.')
    expect(recorded('false: wrong claim')).toBe('Recorded: false: wrong claim.')
    expect(conflictToast).toBe('Someone else decided this finding since you opened it: the page now shows their decision.')
    expect(recordedOn('true', 3)).toBe('Recorded true on 3 findings.')
    expect(recordedOn('resolved', 1)).toBe('Recorded resolved on 1 finding.')
    expect(partial(2, 3, 1)).toBe('Recorded on 2 of 3: 1 finding was decided by someone else since you loaded them. The queue now shows their decisions.')
    expect(partial(1, 4, 3)).toBe('Recorded on 1 of 4: 3 findings were decided by someone else since you loaded them. The queue now shows their decisions.')
    expect(notDecided(2, 3, 1)).toBe('Recorded on 2 of 3: 1 finding could not be decided; the queue now shows them as they are.')
    expect(notDecided(0, 3, 3)).toBe('Recorded on 0 of 3: 3 findings could not be decided; the queue now shows them as they are.')
    expect(tooMany).toBe('At most 100 findings at once: narrow the filter.')
  })

  it('says how many suppressed findings the list leaves out, and the button that lists them', () => {
    expect(suppressedHidden(1)).toBe('1 suppressed finding is not listed.')
    expect(suppressedHidden(2)).toBe('2 suppressed findings are not listed.')
    expect(suppressedHidden(1204)).toBe('1,204 suppressed findings are not listed.')
    expect(listSuppressed).toBe('List them')
  })

  it('says what is under the table: the discarded findings and the run, and the button that reads more', () => {
    expect(footer(3, { number: 16, head: '7b2e4d0f'.repeat(5), view: 'full' })).toBe('unreviewed findings are always shown · 3 discarded hidden · run #16 of 7b2e4d0 is a full result')
    expect(footer(0, { number: 16, view: 'public' })).toBe('unreviewed findings are always shown · 0 discarded hidden · run #16 is a public view')
    expect(footer(2, undefined)).toBe('unreviewed findings are always shown · 2 discarded hidden')
    expect(showMore).toBe('Show more findings')
    expect(loadingWhat).toEqual({ queue: 'the queue', more: 'more findings', dialog: 'the dialog' })
  })

  it('names the grid by the project it lists, or by the organization\'s projects', () => {
    expect(gridLabel('acme-payments')).toBe('Findings of acme-payments')
    expect(gridLabel(undefined)).toBe('Findings across projects')
  })

  it('words the three states of an empty queue', () => {
    expect(emptyStates.noResult).toBe('No result yet. Upload one: run quorum with -f json, then drop the file on Upload.')
    expect(emptyStates.noKept(4, 2)).toBe('No kept finding in 4 read runs; 2 discarded.')
    expect(emptyStates.noKept(1, 0)).toBe('No kept finding in 1 read run; 0 discarded.')
    expect(emptyStates.noMatch).toBe('No finding matches these filters.')
  })

  describe('batchWords', () => {
    type Decision = components['schemas']['Decision']
    const decision = (value: string, extra: object = {}): Decision => ({ id: `d-${value}`, axis: 'judgement', value, createdAt: '2026-12-05T10:00:00Z', decider: { name: 'Tess' }, deciderType: 'person', ...extra })
    const done = (finding: number, value: string, extra: object = {}) => ({ outcome: 'recorded' as const, project: 'acme', finding, decision: decision(value, extra) })
    const result = (...outcomes: Array<ReturnType<typeof done> | { outcome: 'conflict' | 'not-found' | 'archived', project: string, finding: number }>) => ({ batch: 'b', recorded: outcomes.length, outcomes })

    it('says the decision once for every finding recorded, through the sentence it is given', () => {
      expect(batchWords([result(done(1, 'true'), done(2, 'true'))], recordedOn)).toBe('Recorded true on 2 findings.')
      expect(batchWords([result(done(1, 'false', { reason: 'wrong-claim' }))], recordedOn)).toBe('Recorded false: wrong claim on 1 finding.')
      expect(batchWords([result(done(1, 'true'))], words => recorded(words))).toBe('Recorded: true.')
    })

    it('joins the words of the different decisions of several batches, each once', () => {
      const first = result(done(1, 'false', { reason: 'wrong-claim' }))
      const second = result(done(2, 'undecided'), done(3, 'undecided'))

      expect(batchWords([first, second], words => recorded(words))).toBe('Recorded: false: wrong claim and undecided.')
    })

    it('says how many were decided by someone else first, when that is all that was missed', () => {
      const missed = { outcome: 'conflict' as const, project: 'acme', finding: 2 }

      expect(batchWords([result(done(1, 'true'), missed, done(3, 'true'))], recordedOn)).toBe('Recorded on 2 of 3: 1 finding was decided by someone else since you loaded them. The queue now shows their decisions.')
    })

    it('says how many could not be decided at all, when something else was missed', () => {
      expect(batchWords([result(done(1, 'true'), { outcome: 'not-found', project: 'acme', finding: 2 }, { outcome: 'archived', project: 'acme', finding: 3 })], recordedOn)).toBe('Recorded on 1 of 3: 2 findings could not be decided; the queue now shows them as they are.')
    })

    it('counts a finding recorded with no decision as missed, never as recorded', () => {
      expect(batchWords([result(done(1, 'true'), { outcome: 'recorded', project: 'acme', finding: 2 } as never)], recordedOn)).toBe('Recorded on 1 of 2: 1 finding could not be decided; the queue now shows them as they are.')
    })

    it('tells whether every finding was recorded, some, or none, for the toast\'s mark', () => {
      const missed = { outcome: 'conflict' as const, project: 'acme', finding: 2 }

      expect(batchRecorded([result(done(1, 'true'), done(2, 'true'))])).toBe('all')
      expect(batchRecorded([result(done(1, 'true'))])).toBe('all')
      expect(batchRecorded([result(done(1, 'true'), missed)])).toBe('some')
      expect(batchRecorded([result(done(1, 'true')), result(missed)])).toBe('some')
      expect(batchRecorded([result(missed, { outcome: 'archived', project: 'acme', finding: 3 })])).toBe('none')
      expect(batchRecorded([result({ outcome: 'recorded', project: 'acme', finding: 2 } as never)])).toBe('none')
    })
  })
})
