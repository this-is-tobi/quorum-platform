import type { components } from '~/types/api'
import { shownText } from '~/lib/shown-text'
import { count, plural, relativeTime } from '~/lib/words/values'

type LastRun = Pick<components['schemas']['ProjectLastRun'], 'receivedAt' | 'status'>

/** The platform's name, in the sidebar's head and at the end of the document's title. */
export const productName = 'quorum-platform'

/** The sidebar's group of the organization's pages. */
export const organizationLabel = 'Organization'

/** The sidebar's group of an admin's pages. */
export const administrationLabel = 'Administration'

/**
 * The releases of quorum the platform reads, from the first it holds to the last, wherever the platform says what it
 * reads: the last by its minor, `0.22.x`, since every later patch of it is read too. `between` joins the two.
 */
export function releaseRange(first: string, last: string, between = ' to '): string {
  return `${first}${between}${last.replace(/\.\d+$/, '.x')}`
}

/** The sidebar's foot: the releases of quorum the platform reads, as the platform's config says them. */
export function readsQuorum(first: string, last: string): string {
  return `Reads quorum ${releaseRange(first, last, '–')}`
}

/** The first run's page: the releases of quorum whose results the platform reads. */
export function readsResultsOf(first: string, last: string): string {
  return `Reads results of quorum ${releaseRange(first, last)}`
}

/** The tooltip of the sidebar's foot. */
export function platformVersion(version: string): string {
  return `${productName} ${version}`
}

/** The header's button while the sidebar is shown. */
export const hideSidebar = 'Hide the sidebar'

/** The header's button while the sidebar is hidden. */
export const showSidebar = 'Show the sidebar'

/** The header's button on a narrow screen, which opens the sidebar as a sheet. */
export const openMenu = 'Open the menu'

/** The sheet's button that closes it. */
export const closeMenu = 'Close the menu'

/** The first link of the page, to the page's content. */
export const skipToPage = 'Skip to the page'

/** The name of the sidebar's navigation. */
export const mainNavLabel = 'Main'

/** The name of the header's breadcrumbs. */
export const breadcrumbLabel = 'Breadcrumb'

/** The name of the button that opens the crumbs a narrow header folds away. */
export const earlierPages = 'Earlier pages'

/** The name of the switcher's list of projects. */
export const switcherLabel = 'Choose a project'

/** What the sidebar's items, the crumbs and the document's title call each page. */
export const pageNames = {
  overview: 'Overview',
  projects: 'Projects',
  dashboard: 'Dashboard',
  findings: 'Findings',
  runs: 'Runs',
  labels: 'Blind labels',
  upload: 'Upload',
  settings: 'Settings',
  device: 'Allow a submission',
  members: 'Members',
  teams: 'Teams',
  platform: 'Platform',
  audit: 'Audit log',
  nothingHere: 'Nothing here',
  signIn: 'Sign in',
  noRole: 'No role',
} as const

/** What the count beside `Findings` is of, which only a screen reader hears. */
export const undecidedHidden = ' undecided'

/** A sidebar item's tooltip while the sidebar is collapsed: its name, and the count it holds. */
export function navTooltip(label: string, undecided?: number): string {
  return undecided === undefined ? label : `${label}, ${count(undecided)}${undecidedHidden}`
}

/** The switcher's search field. */
export const searchProjects = 'Search projects'

/** What the switcher says when the search holds no project. */
export const noProjectMatches = 'No project matches.'

/** The switcher's last entry, which opens the projects page. */
export const allProjects = 'All projects'

/** The switcher's group of the projects that take no new result. */
export const archivedGroup = 'Archived'

/** The switcher's sub line of a project that no result has come to. */
export const awaitingFirstRun = 'awaiting first run'

/** The switcher's sub line of an archived project. */
export const archivedSub = 'archived'

/** What the switcher names while the organization has no project. */
export const noProjectYet = 'No project yet'

/**
 * A project's sub line in the switcher: its default branch and when its last run came, or what became of a
 * last run that was not read; `awaiting first run` while none came.
 */
export function switcherSub(branch: string, lastRun: LastRun | undefined, now: Date = new Date()): string {
  if (lastRun === undefined) {
    return awaitingFirstRun
  }
  const when = lastRun.status === 'read'
    ? relativeTime(lastRun.receivedAt, now)
    : lastRun.status === 'stored-unread' ? 'stored, not read' : 'refused when read'
  return `${branch} · ${when}`
}

/** The person's menu's group of the theme. */
export const themeLabel = 'Theme'

/** The person's menu's group of the contrast. */
export const contrastLabel = 'Contrast'

/** The person's menu's group of the density of the tables' rows. */
export const densityLabel = 'Density'

/** The theme that follows the system's. */
export const systemLabel = 'System'

/** The light theme. */
export const lightLabel = 'Light'

/** The dark theme. */
export const darkLabel = 'Dark'

/** The usual contrast. */
export const standardLabel = 'Standard'

/** The contrast above the usual. */
export const moreLabel = 'More'

/** The roomy rows. */
export const comfortableLabel = 'Comfortable'

/** The tight rows. */
export const compactLabel = 'Compact'

/** The person's menu's last entry. */
export const signOutLabel = 'Sign out'

/** The no-role page's button, which reads who is signed in again once an admin may have given the role. */
export const checkAgainLabel = 'Check again'

/** What the no-role page says once the person asked and still holds none. */
export const stillNoRole = 'Still no role. An admin gives it on the Members page.'

/** What the person's menu says of who signed in with the local mode's one-time code. */
export const localSignIn = 'a one-time code on this machine · admin'

/** What the person's menu says of who signed in through an identity provider: its host and their role. */
export function identityLine(host: string, role: string): string {
  return `${host} · ${role}`
}

/** What the person's menu says in place of a role of who holds none in the organization, and on how many projects they do. */
export function rolesOnProjects(projects: number): string {
  return `a role on ${plural(projects, 'project')}`
}

/** What a screen reader hears when a display choice changes. */
export function announce(control: string, value: string): string {
  return `${control} is now ${value}.`
}

/** A sign-out the platform refused, with the title it gave. */
export function signOutRefused(title: string): string {
  return `The platform did not sign you out: ${title} Try again.`
}

/** The lead of a sign-out that never reached the platform. */
export const signOutUnreached = 'The sign-out did not reach the platform'

/** What the switcher and the pages that need the list say when the projects did not load. */
export function projectsFailed(title: string): string {
  return `Projects did not load: ${title} Reload to try again.`
}

/** The button that asks for the projects again. */
export const reloadLabel = 'Reload'

/** What the dialog that asks a person to confirm it is them is called while its code loads, and when it did not. */
export const stepUpDialogName = 'the dialog'

/** The breadcrumbs' separator, which the breadcrumb draws as an icon. */
export const crumbSeparator = '›'

/** What joins the parts of the document's title. */
export const titleJoiner = ' · '

/** The not-found page's heading: the path that was asked for, as the text it is, since a person typed it. */
export function notFound(path: string): string {
  return `Nothing here: ${shownText(path)} is no page of the platform.`
}

/** The not-found page's button, which leads back to the overview. */
export const goToOverview = 'Go to the overview'

/** What the shell says in the page's place when the page's code did not load twice in a row, as after a deploy. */
export const pageFailed = 'This page did not load. Reload to try again.'

/** What the shell says of a page that did not load at an address off this site, which no reload loads: it offers the way back. */
export const pageFailedOffSite = 'This page did not load.'
