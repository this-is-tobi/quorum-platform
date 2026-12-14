import { describe, expect, it } from 'vitest'
import { openLine } from './dashboard'
import {
  addProject,
  allProjects,
  awaitingFirstRun,
  lastRunCell,
  medianLine,
  noValue,
  oldestCell,
  openTheFindings,
  overviewTileLabels,
  overviewTitle,
  overviewWhat,
  projectColumns,
  projectsAsOf,
  projectsTitle,
  proposalsWhat,
  runsLine,
  staleLine,
  undecidedLine,
} from './overview'

describe('the overview\'s words', () => {
  it('titles the page and says how many projects its figures are of, and when they were read', () => {
    expect(overviewTitle).toBe('Overview')
    expect(overviewWhat).toBe('the summary of every project')
    expect(proposalsWhat).toBe('the proposals measure')
    expect(projectsAsOf(4, new Date(2026, 11, 7, 14, 2))).toBe('4 projects · as of 14:02')
    expect(projectsAsOf(1, new Date(2026, 11, 7, 9, 5))).toBe('1 project · as of 09:05')
    expect(projectsAsOf(2, '')).toBe('2 projects')
    expect(addProject).toBe('Add a project')
  })

  it('names the four tiles', () => {
    expect(overviewTileLabels).toEqual({
      undecided: 'Undecided',
      judged: 'Judged, last 7 days',
      stale: 'No decision after 14 days',
      runs: 'Runs, last 7 days',
    })
    expect(openTheFindings).toBe('Open the findings')
  })

  it('says what the undecided tile is of, with the noun at one', () => {
    expect(undecidedLine(51)).toBe('of 51 open findings')
    expect(undecidedLine(1)).toBe('of 1 open finding')
    expect(undecidedLine(1204)).toBe('of 1,204 open findings')
    expect(undecidedLine(0)).toBe('of 0 open findings')
  })

  it('adds, to the open count, how many of the open findings are suppressed, in the words of the dashboard\'s open line, when any is', () => {
    expect(undecidedLine(51, 2)).toBe('of 51 open findings · 2 suppressed')
    expect(undecidedLine(1, 1)).toBe('of 1 open finding · 1 suppressed')
    expect(undecidedLine(2000, 1500)).toBe('of 2,000 open findings · 1,500 suppressed')
    expect(undecidedLine(51, 0)).toBe('of 51 open findings')
    expect(undecidedLine(51, 2)).toContain(openLine(0, 0, 2).replace('0 undecided', ''))
  })

  it('says the judged and the stale tiles in the dashboard\'s words', () => {
    expect(medianLine(68_000)).toBe('median 1m08s to decide')
    expect(medianLine(undefined)).toBe('no decision timed yet')
    expect(staleLine(47)).toBe('of 47 shown 14 days or more')
    expect(staleLine(0)).toBe('none shown 14 days or more')
  })

  it('says the runs tile, each part left out at zero and the line when both are', () => {
    expect(runsLine(2, 1)).toBe('2 with a gap · 1 stored, not read')
    expect(runsLine(2, 0)).toBe('2 with a gap')
    expect(runsLine(0, 3)).toBe('3 stored, not read')
    expect(runsLine(0, 0)).toBeUndefined()
  })

  it('names the projects card, its columns and its link', () => {
    expect(projectsTitle).toBe('Projects')
    expect(projectColumns).toEqual({ project: 'Project', lastRun: 'Last run', open: 'Open', undecided: 'Undecided', oldest: 'Oldest undecided' })
    expect(allProjects).toBe('All projects')
    expect(awaitingFirstRun).toBe('awaiting first run')
    expect(noValue).toBe('—')
  })

  it('says the last run of a project: its number, its time and what became of it', () => {
    expect(lastRunCell({ number: 16, status: 'read', gaps: 0 }, '2h ago')).toBe('#16 · 2h ago · no gap')
    expect(lastRunCell({ number: 16, status: 'read' }, '2h ago')).toBe('#16 · 2h ago · no gap')
    expect(lastRunCell({ number: 9, status: 'read', gaps: 1 }, '3 days ago')).toBe('#9 · 3 days ago · 1 gap')
    expect(lastRunCell({ number: 9, status: 'read', gaps: 2 }, '3 days ago')).toBe('#9 · 3 days ago · 2 gaps')
    expect(lastRunCell({ number: 14, status: 'stored-unread' }, 'yesterday')).toBe('#14 · yesterday · stored, not read')
    expect(lastRunCell({ number: 3, status: 'refused' }, 'just now')).toBe('#3 · just now · refused when read')
  })

  it('says the days the oldest undecided finding has waited, or a dash with none', () => {
    expect(oldestCell(41)).toBe('41 days')
    expect(oldestCell(1)).toBe('1 day')
    expect(oldestCell(0)).toBe('0 days')
    expect(oldestCell(undefined)).toBe('—')
  })
})
