import { describe, expect, it } from 'vitest'
import {
  addCiStep,
  aroundTime,
  defaultBranch,
  emptyDescription,
  findingsCaption,
  findingWords,
  firstRunTitle,
  foldersNote,
  foldersWhat,
  folderWords,
  gapWords,
  judgedSentence,
  judgedWeek,
  judgeNext,
  keptSentence,
  lastRunKept,
  lastRunRead,
  lastRunResult,
  linePill,
  lookingForProject,
  mapNote,
  mapWhat,
  medianLine,
  noSummary,
  noValue,
  oldestSentence,
  openCaption,
  partTitles,
  profilesWhat,
  projectUnchecked,
  readNext,
  seatScale,
  seenWords,
  staleLine,
  summaryWhat,
  suppressedPart,
  suppressedUnlisted,
  tileName,
  unknownProject,
  uploadResult,
  waitCaption,
  waitingIn,
  waitingOf,
  waitingTitle,
} from './dashboard'

describe('the dashboard\'s words', () => {
  it('splits a line around the time it holds, so that the time is drawn as a time', () => {
    expect(aroundTime('last run #16 of 7b2e4d0 (2h ago, a full result)', '2h ago')).toEqual(['last run #16 of 7b2e4d0 (', ', a full result)'])
    expect(aroundTime('2h ago · 4 kept · no gap', '2h ago')).toEqual(['', ' · 4 kept · no gap'])
    expect(aroundTime('nothing of it', '2h ago')).toEqual(['nothing of it', ''])
  })

  it('says the median of the decisions, or that none was timed', () => {
    expect(medianLine(72_000)).toBe('median 1m12s to decide')
    expect(medianLine(undefined)).toBe('no decision timed yet')
  })

  it('says what the stale tile is of', () => {
    expect(staleLine(0)).toBe('none shown 14 days or more')
    expect(staleLine(3)).toBe('of 3 shown 14 days or more')
    expect(staleLine(17)).toBe('of 17 shown 14 days or more')
    expect(staleLine(1204)).toBe('of 1,204 shown 14 days or more')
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

  it('titles the page by how many findings wait, in letters to twelve and in figures after', () => {
    expect(waitingTitle({ open: 31, undecided: 12, suppressed: 0 })).toBe('Twelve findings wait for a person')
    expect(waitingTitle({ open: 31, undecided: 2, suppressed: 0 })).toBe('Two findings wait for a person')
    expect(waitingTitle({ open: 31, undecided: 13, suppressed: 0 })).toBe('13 findings wait for a person')
    expect(waitingTitle({ open: 1240, undecided: 1204, suppressed: 0 })).toBe('1,204 findings wait for a person')
    expect(waitingTitle({ open: 3, undecided: 1, suppressed: 0 })).toBe('One finding waits for a person')
    expect(waitingTitle({ open: 3, undecided: 0, suppressed: 1 })).toBe('Nothing waits for a person')
  })

  it('titles a page with no open finding, and one whose open findings are all suppressed', () => {
    expect(waitingTitle({ open: 0, undecided: 0, suppressed: 0 })).toBe('Nothing is open')
    expect(waitingTitle({ open: 3, undecided: 0, suppressed: 3 })).toBe('Every open finding is suppressed')
  })

  it('says what the panel kept, what people judged and since when the oldest one waits, leaving out what says nothing', () => {
    expect(keptSentence(31)).toBe('The panel kept 31 that are still open.')
    expect(keptSentence(1240)).toBe('The panel kept 1,240 that are still open.')
    expect(keptSentence(1)).toBe('The panel kept 1 that is still open.')
    expect(keptSentence(0)).toBeUndefined()
    expect(judgedSentence(19)).toBe('People have judged 19 of them.')
    expect(judgedSentence(1)).toBe('People have judged 1 of them.')
    expect(judgedSentence(0)).toBeUndefined()
    expect(seenWords(21)).toBe('21 days ago')
    expect(seenWords(1)).toBe('yesterday')
    expect(seenWords(0)).toBe('today')
    // Around the age, which is a link: who found the oldest one, and at what level.
    expect(oldestSentence('security', 'medium')).toEqual(['The oldest one waiting was first seen ', ' (security, medium).'])
    expect(oldestSentence('security', undefined)).toEqual(['The oldest one waiting was first seen ', ' (security, unreviewed).'])
    expect(oldestSentence(`sec${String.fromCharCode(0x202E)}`, 'low')[1]).toBe(' (sec<U+202E>, low).')
  })

  it('names the two buttons of the head, by what the person may do', () => {
    expect(judgeNext).toBe('Judge the next one')
    expect(readNext).toBe('Read the next one')
    expect(uploadResult).toBe('Upload a result')
  })

  it('captions the half circle, and says what a seat stands for', () => {
    expect(waitCaption(12, 31)).toBe('wait, of 31 open')
    expect(waitCaption(1, 3)).toBe('waits, of 3 open')
    expect(waitCaption(0, 1204)).toBe('wait, of 1,204 open')
    expect(findingsCaption).toBe('findings')
    expect(openCaption).toBe('open')
    expect(seatScale(20)).toBe('One seat stands for 20 findings. A judgement with fewer still has a seat.')
  })

  it('names the parts of the page', () => {
    expect(partTitles).toEqual({
      where: 'Where they are',
      profiles: 'By profile',
      last: 'The last run',
      judging: 'How the judging goes',
    })
  })

  it('says a folder, the root as ./, a line of the map and the finding a line is', () => {
    expect(folderWords('src/api')).toBe('src/api/')
    expect(folderWords('.')).toBe('./')
    expect(linePill(48, 12)).toBe('48')
    expect(linePill(0, 12)).toBe('#12')
    expect(findingWords(12, 'handler.ts', 48, 'undecided')).toBe('48 in handler.ts: finding #12, undecided')
    expect(findingWords(12, 'handler.ts', 0, 'not exploitable')).toBe('#12 in handler.ts, not exploitable')
    expect(mapNote).toBe('Each number is a line the panel cited.')
    expect(suppressedUnlisted).toBe('Every open finding is suppressed, so none is listed here.')
  })

  it('says how many of a folder\'s or a profile\'s open findings wait', () => {
    expect(waitingOf(9, 14)).toBe('9 of 14 wait')
    expect(waitingOf(1, 4)).toBe('1 of 4 waits')
    expect(waitingOf(0, 1204)).toBe('0 of 1,204 wait')
    // The suppressed are among the open ones and have no seat: the text says them.
    expect(waitingOf(4, 14, 3)).toBe('4 of 14 wait, 3 suppressed')
    expect(waitingOf(0, 1204, 1204)).toBe('0 of 1,204 wait, 1,204 suppressed')
    expect(waitingOf(1, 4, 0)).toBe('1 of 4 waits')
  })

  it('names a profile\'s link to what waits with what it shows, then the profile', () => {
    expect(waitingIn('4 of 11 wait', 'security')).toBe('4 of 11 wait, profile security')
    expect(waitingIn('1 of 4 waits', `ci${String.fromCharCode(0x202E)}`)).toBe('1 of 4 waits, profile ci<U+202E>')
  })

  it('says which folders the list holds', () => {
    expect(foldersNote(8, 42)).toBe('The 8 folders of 42 with the most to judge. A folder opens its findings.')
    expect(foldersNote(3, 3)).toBe('The folders with the most to judge come first. A folder opens its findings.')
    expect(foldersNote(8, 1204)).toBe('The 8 folders of 1,204 with the most to judge. A folder opens its findings.')
  })

  it('says the last run: what it read, what its result is and what it kept', () => {
    expect(lastRunRead('7b2e4d0')).toBe(' read 7b2e4d0, ')
    expect(lastRunRead(undefined)).toBe(' came ')
    expect(lastRunResult('full')).toBe(': a full result.')
    expect(lastRunResult('public')).toBe(': a public view.')
    expect(lastRunKept(11, 3)).toBe('It kept 11 findings, 3 of them new, and had ')
    expect(lastRunKept(1, 1)).toBe('It kept 1 finding, a new one, and had ')
    expect(lastRunKept(1, 0)).toBe('It kept 1 finding, seen before, and had ')
    expect(lastRunKept(1, undefined)).toBe('It kept 1 finding and had ')
    expect(lastRunKept(4, 0)).toBe('It kept 4 findings, none of them new, and had ')
    expect(lastRunKept(0, 0)).toBe('It kept no finding and had ')
    expect(lastRunKept(1204, undefined)).toBe('It kept 1,204 findings and had ')
  })

  it('says how many were judged in the last 7 days, and how long a decision takes at the median', () => {
    expect(judgedWeek(12, 180_000)).toBe('12 judged in the last 7 days, 3 minutes each at the median.')
    expect(judgedWeek(1, 60_000)).toBe('1 judged in the last 7 days, 1 minute each at the median.')
    expect(judgedWeek(9, 72_000)).toBe('9 judged in the last 7 days, 1 minute each at the median.')
    expect(judgedWeek(9, 1_400)).toBe('9 judged in the last 7 days, 1 second each at the median.')
    expect(judgedWeek(9, 45_000)).toBe('9 judged in the last 7 days, 45 seconds each at the median.')
    expect(judgedWeek(9, 2 * 3_600_000)).toBe('9 judged in the last 7 days, 2 hours each at the median.')
    expect(judgedWeek(9, 3 * 86_400_000)).toBe('9 judged in the last 7 days, 3 days each at the median.')
    expect(judgedWeek(1204, undefined)).toBe('1,204 judged in the last 7 days, no decision timed yet.')
    expect(judgedWeek(0, undefined)).toBe('None judged in the last 7 days.')
  })

  it.each([
    [59_499, '59 seconds'],
    [59_500, '1 minute'],
    [3_570_000, '1 hour'],
    [84_600_000, '1 day'],
    [400, 'under a second'],
    [0, 'under a second'],
  ])('never counts up to the next unit, nor down to nothing: %i ms is %s', (ms, said) => {
    expect(judgedWeek(9, ms)).toBe(`9 judged in the last 7 days, ${said} each at the median.`)
  })

  it('says what a project with no run shows', () => {
    expect(firstRunTitle).toBe('Waiting for a first run')
    expect(emptyDescription('acme-payments', true)).toBe('No result has reached acme-payments yet. Run quorum with -f json and upload the file, or add one step to its CI.')
    expect(emptyDescription('acme-payments', false)).toBe('No result has reached acme-payments yet. Run quorum with -f json and upload the file.')
    expect(addCiStep).toBe('Add one step to its CI')
  })

  it('keeps the words other pages read: the overview\'s tiles, the default branch and what failed', () => {
    expect(noValue).toBe('—')
    expect(suppressedPart(1204)).toBe(' · 1,204 suppressed')
    expect(suppressedPart(0)).toBe('')
    expect(tileName('Open', '24', '12 undecided')).toBe('Open: 24, 12 undecided')
    expect(tileName('Judged, last 7 days', '9', undefined)).toBe('Judged, last 7 days: 9')
    expect(tileName('Undecided', '22', undefined, 'Open the findings')).toBe('Undecided: 22, Open the findings')
    expect(defaultBranch('main')).toBe('default branch main')
    expect(summaryWhat).toBe('the summary')
    expect([mapWhat, foldersWhat, profilesWhat]).toEqual(['the findings by file', 'the findings by folder', 'the findings by profile'])
    expect(noSummary).toBe('the platform sent no summary for the project.')
  })
})
