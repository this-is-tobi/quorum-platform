import { count } from './values'

export { searchProjects } from './shell'

/** The page's title. */
export const projectsPageTitle = 'Projects'

/** The head's button, and the add dialog's title, that add a project. */
export const addProject = 'Add a project'

/** The tab of the projects that take results, with how many there are. */
export function activeTab(n: number): string {
  return `Active (${count(n)})`
}

/** The tab of the archived projects, with how many there are. */
export function archivedTab(n: number): string {
  return `Archived (${count(n)})`
}

/** The table's columns. */
export const listColumns = { project: 'Project', repository: 'Repository', lastRun: 'Last run', open: 'Open', undecided: 'Undecided', actions: 'Actions' } as const

/** The name of a row's menu button. */
export function actionsFor(project: string): string {
  return `Actions for ${project}`
}

/** A repository as a person reads its link: its host and its owner and name. */
export function repositoryAt(host: string, path: string): string {
  return `${host}/${path}`
}

/** The row menu's entry that opens the project's dashboard. */
export const openAction = 'Open'

/** The row menu's entry that opens the project's settings. */
export const settingsAction = 'Settings'

/** The row menu's entry that asks whether to archive the project. */
export const archiveAction = 'Archive…'

/** The row menu's entry, and the banner's button, that restore an archived project. */
export const restoreAction = 'Restore'

/** What marks an archived project's name where the list shows both kinds. */
export const archivedBadge = 'archived'

/** The add dialog's title, labels, helps and buttons. */
export const addForm = {
  title: addProject,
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
} as const

/** The toast of a project added. */
export function addedToast(project: string): string {
  return `Added ${project}.`
}

/** A project's settings: the page's title, the details card and the archive card. */
export const settingsWords = {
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
} as const

/** The alert dialog that asks before a project is archived. */
export const archiveDialog = {
  title: (project: string) => `Archive ${project}?`,
  description: 'Its findings, runs and decisions stay readable. Uploads, CI\'s submissions and runs are refused until an admin restores it.',
  cancel: 'Cancel',
  confirm: 'Archive',
} as const

/** The toast of a project archived, whose action takes it back. */
export function archivedToast(project: string): string {
  return `Archived ${project}.`
}

/** The toast's action that restores the project just archived. */
export const undo = 'Undo'

/** The toast of a project restored. */
export function restoredToast(project: string): string {
  return `Restored ${project}.`
}

/** The banner on every page of an archived project. */
export const archivedBanner = 'This project is archived: it reads as it was and takes no new result.'

/** The empty state of an organization with no project. */
export const noProjectsTitle = 'No project yet.'

/** What anyone but an admin is told while the organization has no project. */
export const anAdminAdds = 'An admin adds the first repository.'

/** The empty state of the Active tab while every project of the organization is archived. */
export const noActive = 'No active project.'

/** The empty state of the Archived tab. */
export const noArchived = 'No archived project.'

/** The empty state of a search that holds no project: the words are a person's, drawn as the text they are. */
export function noMatch(words: string): string {
  return `No project matches “${words}”.`
}

/** The empty state's button that empties the search. */
export const clearSearch = 'Clear the search'
