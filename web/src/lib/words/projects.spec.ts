import { describe, expect, it } from 'vitest'
import {
  actionsFor,
  activeTab,
  addedToast,
  addForm,
  addProject,
  anAdminAdds,
  archiveAction,
  archivedBadge,
  archivedBanner,
  archiveDialog,
  archivedTab,
  archivedToast,
  clearSearch,
  listColumns,
  noActive,
  noArchived,
  noMatch,
  noProjectsTitle,
  openAction,
  projectsPageTitle,
  repositoryAt,
  restoreAction,
  restoredToast,
  searchProjects,
  settingsAction,
  settingsWords,
  undo,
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

  it('names the columns and the row menu', () => {
    expect(listColumns).toEqual({ project: 'Project', repository: 'Repository', lastRun: 'Last run', open: 'Open', undecided: 'Undecided', actions: 'Actions' })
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
    expect(settingsWords).toEqual({
      title: 'Settings',
      details: 'Details',
      name: 'Name',
      repository: 'Repository',
      defaultBranch: 'Default branch',
      slug: 'Slug',
      slugNote: 'The slug names the project in addresses and in CI\'s trust: it does not change.',
      save: 'Save changes',
      saved: 'Saved.',
      archive: 'Archive',
      archiveNote: 'Archiving keeps every finding, run and decision readable, and refuses new results until the project is restored.',
      archiveButton: 'Archive this project…',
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
    expect(noProjectsTitle).toBe('No project yet.')
    expect(anAdminAdds).toBe('An admin adds the first repository.')
    expect(noArchived).toBe('No archived project.')
    expect(noActive).toBe('No active project.')
    expect(noMatch('web')).toBe('No project matches “web”.')
    expect(clearSearch).toBe('Clear the search')
  })
})
