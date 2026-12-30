import { describe, expect, it } from 'vitest'
import {
  actionsFor,
  activeTab,
  addedToast,
  addForm,
  addProject,
  archiveAction,
  archivedBadge,
  archivedBanner,
  archiveDialog,
  archivedTab,
  archivedToast,
  clearSearch,
  countInProject,
  dialogWhat,
  findingsByProjectWhat,
  firstStepsWhat,
  lastRunState,
  noActive,
  noMatch,
  noRunYet,
  nothingToJudge,
  ofOpen,
  oldestLine,
  oneSeatIs,
  openAction,
  projectsPageTitle,
  readWhole,
  repositoryAt,
  restoreAction,
  restoredToast,
  runName,
  searchProjects,
  sendAResult,
  settingsAction,
  settingsWords,
  summaryOfAllWhat,
  undo,
  waitingHeadline,
  waitWord,
  weekSentences,
} from './projects'

describe('the projects page\'s words', () => {
  it('titles the page, the button that adds a project and the tabs with their counts', () => {
    expect(projectsPageTitle).toBe('Projects')
    expect(addProject).toBe('Add a project')
    expect(activeTab(4)).toBe('Active (4)')
    expect(archivedTab(1)).toBe('Archived (1)')
    expect(activeTab(1204)).toBe('Active (1,204)')
    expect(searchProjects).toBe('Search projects')
  })

  it('names the row menu', () => {
    expect(actionsFor('acme-payments')).toBe('Actions for acme-payments')
    expect([openAction, settingsAction, archiveAction, restoreAction]).toEqual(['Open', 'Settings', 'Archive…', 'Restore'])
    expect(archivedBadge).toBe('archived')
    expect(repositoryAt('code.example.com', 'acme/payments')).toBe('code.example.com/acme/payments')
  })

  it('words the add dialog', () => {
    expect(addForm).toEqual({
      title: 'Add a project',
      repository: 'Repository',
      repositoryExample: 'https://code.example.com/acme/payments',
      repositoryHelp: 'https, its host, owner and name; no credentials, port, query or fragment.',
      name: 'Name',
      nameExample: 'payments',
      slug: 'Slug',
      slugExample: 'acme-payments',
      slugHelp: 'Used in addresses and by CI. It cannot change later.',
      defaultBranch: 'Default branch',
      cancel: 'Cancel',
      submit: 'Add the project',
    })
    expect(addedToast('acme-payments')).toBe('Added acme-payments.')
  })

  it('words a project\'s settings', () => {
    expect(settingsWords.archiveButton('payments')).toBe('Archive payments')
    expect(settingsWords).toEqual({
      title: 'Settings',
      details: 'Details',
      name: 'Name',
      repository: 'Repository',
      defaultBranch: 'Default branch',
      slugLead: 'The slug names the project in addresses and in CI\'s trust, and never changes: ',
      save: 'Save changes',
      saved: 'Saved.',
      archive: 'Archive',
      archiveNote: 'Archiving keeps every finding, run and decision readable, and refuses new results until the project is restored.',
      archiveButton: expect.any(Function),
    })
  })

  it('words the archive dialog, its toast and the restore\'s', () => {
    expect(archiveDialog.title('acme-payments')).toBe('Archive acme-payments?')
    expect(archiveDialog.description).toBe('Its findings, runs and decisions stay readable. Uploads, CI\'s submissions and runs are refused until an admin restores it.')
    expect([archiveDialog.cancel, archiveDialog.confirm]).toEqual(['Cancel', 'Archive'])
    expect(archivedToast('acme-payments')).toBe('Archived acme-payments.')
    expect(undo).toBe('Undo')
    expect(restoredToast('acme-payments')).toBe('Restored acme-payments.')
    expect(archivedBanner).toBe('This project is archived: it reads as it was and takes no new result.')
  })

  it('words each empty state', () => {
    expect(noActive).toBe('No active project.')
    expect(noMatch('web')).toBe('No project matches “web”.')
    expect(clearSearch).toBe('Clear the search')
  })

  it('says across the projects what waits for a person, and in how many of them', () => {
    expect(waitingHeadline(433, 4, 5)).toBe('433 findings wait in 4 projects')
    expect(waitingHeadline(1, 1, 3)).toBe('1 finding waits in 1 project')
    expect(waitingHeadline(1204, 12, 12)).toBe('1,204 findings wait in 12 projects')
    expect(waitingHeadline(0, 0, 4)).toBe('Nothing waits in your 4 projects')
    expect(waitingHeadline(0, 0, 1)).toBe('Nothing waits in your project')
    expect(waitingHeadline(0, 0, 0)).toBe('Every project is archived')
  })

  it('says the week\'s runs, then what they did not read and which projects none reached, each part left out at none', () => {
    const week = (runs: number, withGap: number, storedUnread: number) => ({ runs, withGap, storedUnread })

    expect(weekSentences(week(41, 2, 0), 1)).toBe('41 runs came in the last 7 days. Two read less than they were given, and one project has had no run yet.')
    expect(weekSentences(week(41, 2, 1), 1)).toBe('41 runs came in the last 7 days. Two read less than they were given, one is stored and not read, and one project has had no run yet.')
    expect(weekSentences(week(1, 1, 0), 0)).toBe('One run came in the last 7 days. One read less than it was given.')
    expect(weekSentences(week(13, 0, 2), 0)).toBe('13 runs came in the last 7 days. Two are stored and not read.')
    expect(weekSentences(week(3, 0, 0), 2)).toBe('Three runs came in the last 7 days. Two projects have had no run yet.')
    expect(weekSentences(week(0, 0, 0), 14)).toBe('14 projects have had no run yet.')
    expect(weekSentences(week(1204, 0, 0), 0)).toBe('1,204 runs came in the last 7 days.')
    expect(weekSentences(week(0, 0, 0), 0)).toBeUndefined()
  })

  it('says of the projects no run reached what it can without the week\'s figures', () => {
    expect(weekSentences(undefined, 1)).toBe('One project has had no run yet.')
    expect(weekSentences(undefined, 0)).toBeUndefined()
  })

  it('writes a row\'s counts under one another', () => {
    expect([waitWord(12), waitWord(1), waitWord(0)]).toEqual(['wait', 'waits', 'wait'])
    expect(ofOpen(31)).toBe('of 31 open')
    expect(ofOpen(1240)).toBe('of 1,240 open')
    expect(oneSeatIs(50)).toBe('one seat is 50')
    expect(oneSeatIs(1000)).toBe('one seat is 1,000')
    expect([oldestLine(21), oldestLine(1), oldestLine(0), oldestLine(1204)]).toEqual(['the oldest 21 days', 'the oldest 1 day', 'the oldest seen today', 'the oldest 1,204 days'])
    expect(nothingToJudge).toBe('Nothing to judge')
  })

  it('names a row\'s count with what it shows, then the project, which it alone does not say', () => {
    expect(countInProject('12 wait', 'payments')).toBe('12 wait, project payments')
    expect(countInProject('of 31 open', `pay${String.fromCharCode(0x202E)}`)).toBe('of 31 open, project pay<U+202E>')
  })

  it('writes a row\'s last run by its number, and what became of it when it was not read whole', () => {
    expect(runName(24)).toBe('Run #24')
    expect(lastRunState({ status: 'read' })).toBeUndefined()
    expect(lastRunState({ status: 'read', gaps: 0 })).toBeUndefined()
    expect(lastRunState({ status: 'read', gaps: 11 })).toBe('11 gaps')
    expect(lastRunState({ status: 'read', gaps: 1 })).toBe('1 gap')
    expect(lastRunState({ status: 'read', gaps: 1204 })).toBe('1,204 gaps')
    expect(lastRunState({ status: 'stored-unread' })).toBe('stored, not read')
    expect(lastRunState({ status: 'refused' })).toBe('refused when read')
    expect(noRunYet).toBe('No run yet')
    expect(sendAResult).toBe('Upload a result, or send one from CI')
    expect(readWhole).toBe('read whole')
  })

  it('names what the page reads of every project when it does not load', () => {
    expect(summaryOfAllWhat).toBe('the summary of every project')
    expect(findingsByProjectWhat).toBe('the findings by project')
    expect([firstStepsWhat, dialogWhat]).toEqual(['the first steps', 'the dialog'])
  })
})
