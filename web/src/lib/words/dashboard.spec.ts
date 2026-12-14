import { describe, expect, it } from 'vitest'
import {
  addCiStep,
  aroundTime,
  defaultBranch,
  emptyDescription,
  emptyTitle,
  gapWords,
  headJoin,
  lastRunAfterTime,
  lastRunLine,
  lastRunTile,
  lookingForProject,
  medianLine,
  noSummary,
  nothingUndecided,
  noValue,
  oldestLine,
  oldestValue,
  openLine,
  projectUnchecked,
  settingsLabel,
  staleLine,
  summaryWhat,
  tileLabels,
  tileName,
  unknownProject,
  uploadResult,
} from './dashboard'

describe('the dashboard\'s words', () => {
  it('says the head: the default branch and the last run, with its time and its view', () => {
    expect(defaultBranch('main')).toBe('default branch main')
    expect(lastRunLine(16, '7b2e4d0f'.padEnd(40, '0'), '2h ago', 'full')).toBe('last run #16 of 7b2e4d0 (2h ago, a full result)')
    expect(lastRunLine(15, 'c'.repeat(40), 'yesterday', 'public')).toBe('last run #15 of ccccccc (yesterday, a public view)')
    expect(lastRunLine(3, undefined, 'just now', 'full')).toBe('last run #3 (just now, a full result)')
  })

  it('names the tiles, and the two buttons of the head', () => {
    expect(tileLabels).toEqual({
      open: 'Open',
      lastRun: 'Last run',
      judged: 'Judged, last 7 days',
      oldest: 'Oldest undecided',
      stale: 'No decision after 14 days',
    })
    expect(uploadResult).toBe('Upload a result')
    expect(settingsLabel).toBe('Settings')
    expect(noValue).toBe('—')
  })

  it('says what the open tile counts, leaving out the unreviewed at none', () => {
    expect(openLine(12, 1)).toBe('12 undecided · 1 unreviewed')
    expect(openLine(12, 0)).toBe('12 undecided')
    expect(openLine(1204, 2)).toBe('1,204 undecided · 2 unreviewed')
  })

  it('adds the suppressed findings the open count holds, when there are any', () => {
    expect(openLine(12, 1, 2)).toBe('12 undecided · 1 unreviewed · 2 suppressed')
    expect(openLine(12, 0, 1)).toBe('12 undecided · 1 suppressed')
    expect(openLine(12, 1, 0)).toBe('12 undecided · 1 unreviewed')
    expect(openLine(1204, 0, 1500)).toBe('1,204 undecided · 1,500 suppressed')
  })

  it('says the last run tile: its number, then its time, what it kept and whether it had a gap', () => {
    expect(lastRunTile('2h ago', 4, 0)).toBe('2h ago · 4 kept · no gap')
    expect(lastRunTile('2h ago', 4, 1)).toBe('2h ago · 4 kept · 1 gap')
    expect(lastRunTile('2h ago', 1204, 2)).toBe('2h ago · 1,204 kept · 2 gaps')
    expect(lastRunAfterTime(4, 0)).toBe(' · 4 kept · no gap')
  })

  it('splits a line around the time it holds, so that the time is drawn as a time', () => {
    expect(aroundTime('last run #16 of 7b2e4d0 (2h ago, a full result)', '2h ago')).toEqual(['last run #16 of 7b2e4d0 (', ', a full result)'])
    expect(aroundTime('2h ago · 4 kept · no gap', '2h ago')).toEqual(['', ' · 4 kept · no gap'])
    expect(aroundTime('nothing of it', '2h ago')).toEqual(['nothing of it', ''])
  })

  it('says the median of the decisions, or that none was timed', () => {
    expect(medianLine(72_000)).toBe('median 1m12s to decide')
    expect(medianLine(undefined)).toBe('no decision timed yet')
  })

  it('says the oldest undecided finding, and when there is none', () => {
    expect(oldestValue(41)).toBe('41 days')
    expect(oldestValue(1)).toBe('1 day')
    expect(oldestLine('security', 'medium')).toBe('security, medium · no due dates set')
    expect(oldestLine('security', undefined)).toBe('security, unreviewed · no due dates set')
    expect(nothingUndecided).toBe('nothing undecided')
  })

  it('says what the stale tile is of', () => {
    expect(staleLine(0)).toBe('none shown 14 days or more')
    expect(staleLine(3)).toBe('of 3 shown 14 days or more')
    expect(staleLine(17)).toBe('of 17 shown 14 days or more')
    expect(staleLine(1204)).toBe('of 1,204 shown 14 days or more')
  })

  it('names a tile as one link: its label, its value and its line', () => {
    expect(tileName('Open', '24', '12 undecided · 1 unreviewed')).toBe('Open: 24, 12 undecided · 1 unreviewed')
    expect(tileName('Judged, last 7 days', '9', undefined)).toBe('Judged, last 7 days: 9')
    expect(tileName('Undecided', '22', 'of 51 open findings', 'Open the findings')).toBe('Undecided: 22, of 51 open findings, Open the findings')
    expect(tileName('Undecided', '22', undefined, 'Open the findings')).toBe('Undecided: 22, Open the findings')
  })

  it('says what a project with no run shows', () => {
    expect(emptyTitle).toBe('Awaiting first run')
    expect(emptyDescription('acme-payments', true)).toBe('No result has reached acme-payments yet. Run quorum with -f json and upload the file, or add one step to its CI.')
    expect(emptyDescription('acme-payments', false)).toBe('No result has reached acme-payments yet. Run quorum with -f json and upload the file.')
    expect(addCiStep).toBe('Add one step to its CI')
  })

  it('says that a project in the address is none the list holds, as the text the address is', () => {
    expect(unknownProject('ghost')).toBe('No such project: ghost is not one you can read.')
    expect(unknownProject(`gh${String.fromCharCode(0x202E)}ost`)).toBe('No such project: gh<U+202E>ost is not one you can read.')
    expect(projectUnchecked('ghost')).toBe('Whether ghost is a project you can read is not known: the list of projects did not load. Reload to try again.')
    expect(projectUnchecked(`gh${String.fromCharCode(0x202E)}ost`)).toContain('Whether gh<U+202E>ost is')
    expect(lookingForProject('ghost')).toBe('Looking for ghost…')
    expect(lookingForProject(`gh${String.fromCharCode(0x202E)}ost`)).toBe('Looking for gh<U+202E>ost…')
  })

  it('says the gaps of a run: no gap, 1 gap, 2 gaps', () => {
    expect(gapWords(0)).toBe('no gap')
    expect(gapWords(1)).toBe('1 gap')
    expect(gapWords(2)).toBe('2 gaps')
  })

  it('names what the page loads, for the words of its failure', () => {
    expect(summaryWhat).toBe('the summary')
    expect(noSummary).toBe('the platform sent no summary for the project.')
    expect(headJoin).toBe(' · ')
  })
})
