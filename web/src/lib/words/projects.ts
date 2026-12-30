import type { components } from '~/types/api'
import { shownText } from '~/lib/shown-text'
import { count, counted, countInWords, numbered, startingCapital } from './values'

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
  // Ends on a space: the slug itself follows, in the code's face, then the full stop.
  slugLead: 'The slug names the project in addresses and in CI\'s trust, and never changes: ',
  save: 'Save changes',
  saved: 'Saved.',
  archive: 'Archive',
  archiveNote: 'Archiving keeps every finding, run and decision readable, and refuses new results until the project is restored.',
  archiveButton: (project: string) => `Archive ${project}`,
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

/** The empty state of the Active tab while every project of the organization is archived. */
export const noActive = 'No active project.'

/** The empty state of a search that holds no project: the words are a person's, drawn as the text they are. */
export function noMatch(words: string): string {
  return `No project matches “${words}”.`
}

/** The empty state's button that empties the search. */
export const clearSearch = 'Clear the search'

/**
 * The page's headline: how many findings wait for a person and in how many of the active projects, so that it adds up to
 * the rows under it, or why none does.
 */
export function waitingHeadline(findings: number, waiting: number, active: number): string {
  if (active === 0) {
    return 'Every project is archived'
  }
  if (findings === 0) {
    return active === 1 ? 'Nothing waits in your project' : `Nothing waits in your ${count(active)} projects`
  }
  return `${count(findings)} ${findings === 1 ? 'finding waits' : 'findings wait'} in ${count(waiting)} ${waiting === 1 ? 'project' : 'projects'}`
}

/**
 * The sentences under the headline: the week's runs, then what some of them did not read and the projects no run has
 * reached, each part left out when it is none, and nothing at all when every part is. Without the week's figures, what
 * the list alone says of the projects with no run stands.
 */
export function weekSentences(week: { runs: number, withGap: number, storedUnread: number } | undefined, noRun: number): string | undefined {
  const { runs = 0, withGap = 0, storedUnread = 0 } = week ?? {}
  const came = runs === 0 ? '' : `${startingCapital(countInWords(runs))} ${runs === 1 ? 'run' : 'runs'} came in the last 7 days.`
  const short = [
    withGap > 0 ? `${countInWords(withGap)} read less than ${withGap === 1 ? 'it was' : 'they were'} given` : '',
    storedUnread > 0 ? `${countInWords(storedUnread)} ${storedUnread === 1 ? 'is' : 'are'} stored and not read` : '',
    noRun > 0 ? `${countInWords(noRun)} ${noRun === 1 ? 'project has' : 'projects have'} had no run yet` : '',
  ].filter(part => part !== '')
  const rest = short.length === 0 ? '' : `${startingCapital(short.length === 1 ? short[0]! : `${short.slice(0, -1).join(', ')}, and ${short.at(-1)}`)}.`
  return [came, rest].filter(sentence => sentence !== '').join(' ') || undefined
}

/** The word beside a row's count of what waits. */
export function waitWord(undecided: number): string {
  return undecided === 1 ? 'waits' : 'wait'
}

/** How many of a project's findings are open, under how many of them wait. */
export function ofOpen(open: number): string {
  return `of ${count(open)} open`
}

/** What a seat of a row's half circle stands for, where the findings are too many for one each. */
export function oneSeatIs(per: number): string {
  return `one seat is ${count(per)}`
}

/** How long ago the platform first saw the oldest undecided finding of a project, under its counts. */
export function oldestLine(days: number): string {
  return days === 0 ? 'the oldest seen today' : `the oldest ${count(days)} ${days === 1 ? 'day' : 'days'}`
}

/** The name of a row's count: what the link shows, then the project, which the link alone does not say. */
export function countInProject(shown: string, project: string): string {
  return `${shown}, project ${shownText(project)}`
}

/** What stands for the counts of a project no run has reached. */
export const nothingToJudge = 'Nothing to judge'

/** A row's last run, by its number. */
export function runName(run: number): string {
  return `Run ${numbered(run)}`
}

/** What became of a run, nothing for one that was read whole: after a project's last run, and in the runs' list. */
export function lastRunState(run: Pick<components['schemas']['ProjectLastRun'], 'gaps' | 'status'>): string | undefined {
  if (run.status === 'read') {
    return run.gaps ? counted(run.gaps, 'gap') : undefined
  }
  return run.status === 'stored-unread' ? 'stored, not read' : 'refused when read'
}

/** A run read whole: the runs' list writes it, and a project's last run tells it to a screen reader, where the eye has the mark. */
export const readWhole = 'read whole'

/** A row's last run of a project no result has reached. */
export const noRunYet = 'No run yet'

/** How a project no result has reached gets one. */
export const sendAResult = 'Upload a result, or send one from CI'

/** What the page names while it loads the first run's code, or when that did not load. */
export const firstStepsWhat = 'the first steps'

/** What the page names while it loads a dialog's code, or when that did not load. */
export const dialogWhat = 'the dialog'

/** What the page names when the summary of every project it reads did not load. */
export const summaryOfAllWhat = 'the summary of every project'

/** What the page names when the figures of the rows' half circles did not load. */
export const findingsByProjectWhat = 'the findings by project'
