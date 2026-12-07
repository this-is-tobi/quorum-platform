import type { Locator, Page } from '@playwright/test'
import { people } from './server'

/** What a view's address names: the project and a finding of it. */
export interface Where {
  project: string
  finding: number
  /** A project no result has reached, for the views of one. */
  empty?: string
}

/** A view of the app, as the specs that open every view say it. */
export interface View {
  name: string
  path: (where: Where) => string
  /** Who is signed in: none for the sign-in page. */
  as: string | null
  /** What shows once the view has what it draws, which a check of the page must not look before. */
  ready: (page: Page) => Locator
  /** What the page is told before it opens the view: a route the view's state needs refused. */
  before?: (page: Page) => Promise<void>
}

const heading = (name: string | RegExp) => (page: Page) => page.getByRole('heading', { name })

// The last graph of the dashboard is done once its figures are read: a figure its title names, or its empty card.
const lastGraph = (page: Page) => page.getByRole('figure', { name: /^How often the panel/ }).or(page.getByText('No kept finding judged', { exact: true }))

// The overview is done once its last graph is: the time to a first judgement, or its empty card.
const lastOverviewGraph = (page: Page) => page.getByRole('figure', { name: 'Time to a first judgement, by week' }).or(page.getByText('No finding has been judged by a person yet.', { exact: true }))

/** Answers the read of the age of undecided findings with the platform's problem, so that one graph fails alone. */
async function refuseAge(page: Page) {
  await page.route('**/v1/stats/age*', route => route.fulfill({
    status: 500,
    contentType: 'application/problem+json',
    body: JSON.stringify({ status: 500, code: 'internal', title: 'Something went wrong on the platform\'s side.' }),
  }))
}

/** The views of the shared server, which a project of a result and a finding of it open. */
export const mainViews: View[] = [
  { name: 'sign-in', path: () => '/sign-in', as: null, ready: heading('Sign in to quorum-platform') },
  { name: 'no-role', path: () => '/no-role', as: people.newcomer.subject, ready: heading('No role yet') },
  { name: 'upload', path: () => '/upload', as: people.admin.subject, ready: heading('Upload a result') },
  { name: 'queue', path: ({ project }) => `/projects/${project}/findings`, as: people.admin.subject, ready: page => page.locator('tr[aria-selected="true"]') },
  { name: 'finding', path: ({ project, finding }) => `/projects/${project}/findings/${finding}`, as: people.admin.subject, ready: page => page.getByText('the quote matched line') },
  { name: 'run', path: ({ project }) => `/projects/${project}/runs/1`, as: people.admin.subject, ready: heading(/^Run #1 · /) },
  { name: 'runs', path: ({ project }) => `/projects/${project}/runs`, as: people.admin.subject, ready: page => page.getByText(/^Run #1 · /) },
  { name: 'project-upload', path: ({ project }) => `/projects/${project}/upload`, as: people.admin.subject, ready: heading('Upload a result') },
  { name: 'dashboard', path: ({ project }) => `/projects/${project}`, as: people.admin.subject, ready: lastGraph },
  { name: 'dashboard-empty', path: ({ empty }) => `/projects/${empty}`, as: people.admin.subject, ready: page => page.getByText('Awaiting first run', { exact: true }) },
  { name: 'dashboard-failed', path: ({ project }) => `/projects/${project}`, as: people.admin.subject, ready: page => page.getByText('The age of undecided findings did not load', { exact: false }), before: refuseAge },
  { name: 'overview', path: () => '/', as: people.admin.subject, ready: lastOverviewGraph },
  { name: 'members', path: () => '/settings/members', as: people.admin.subject, ready: heading('Members') },
  { name: 'platform', path: () => '/settings/platform', as: people.admin.subject, ready: heading('What the platform chose') },
  { name: 'not-found', path: () => '/nothing/here', as: people.admin.subject, ready: heading(/^Nothing here: /) },
]

/** The overview of projects no run has reached, which needs a platform whose projects have none. */
export const overviewNoRun: View = { name: 'overview-no-run', path: () => '/', as: people.admin.subject, ready: page => page.getByText('No run yet in any project.').first() }

/** The first run page, which needs a platform with no project. */
export const welcome: View = { name: 'welcome', path: () => '/', as: people.admin.subject, ready: heading('Welcome. No project yet.') }

/** The view of the shared server by its name. */
export function viewNamed(name: string): View {
  const view = mainViews.find(candidate => candidate.name === name)
  if (view === undefined) {
    throw new Error(`no view is named ${name}`)
  }
  return view
}
