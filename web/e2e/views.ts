import type { Locator, Page } from '@playwright/test'
import { expect } from '@playwright/test'
import { placeholders } from './fixtures'
import { people } from './server'

/** What a view's address names: the project and a finding of it. */
export interface Where {
  project: string
  finding: number
  /** A finding the seed judged and resolved, for the views of one. */
  decided?: number
  /** A finding the seed suppressed, with a re-check on its row, for the view of one. */
  suppressed?: number
  /** A finding a rule resolved after three complete runs on main, for the view of one. */
  resolvedByRule?: number
  /** A project whose rule is on, for the views of the Rules card. */
  ruled?: string
  /** A project holding a public view, and the number of its finding, for the view of one. */
  publicProject?: string
  publicFinding?: number
  /** A project no result has reached, for the views of one. */
  empty?: string
  /** A project whose findings are too many for a seat each, and one whose findings are all suppressed, for their dashboards. */
  large?: string
  allSuppressed?: string
  /** An archived project, for the views of one. */
  archived?: string
  /** A project that holds a trust binding, for the views of CI's trust. */
  ci?: string
  /** A project whose first run is a CI job's, with GitHub's claims, and the number of a finding of it, for the views of a CI run. */
  ciRun?: string
  ciRunFinding?: number
  /** A project whose newest finding is proposed as an older one, and the numbers of the two, for the views of a proposal. */
  proposed?: string
  proposedFinding?: number
  /** A project whose newest finding was confirmed as an older one, and the number of that alias, for the view of one. */
  merged?: string
  mergedFinding?: number
  /** A team of two people, with a role on the project and on the archived one, for the views of a team. */
  team?: string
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
  /** What a person does on the opened view to reach the state it names (a tab, a dialog), which a reload undoes. */
  steps?: (page: Page, where: Where) => Promise<void>
  /** The one width the view is there at, for a part a narrow screen alone has; every width when there is none. */
  onlyAt?: 375
}

const heading = (name: string | RegExp) => (page: Page) => page.getByRole('heading', { name })

// A dashboard is drawn once its last part is: each part loads on its own, which a check of the page waits out too.
const lastPart = heading(/^Labels$/)

// A `ready` of the run, the first page and the platform page that waited on a role and a name for a region or a figure crashed
// Playwright's Firefox in the axe scan that follows, on the same page and every time (measured with no fixture of the suite in the
// way): those three wait on a heading, a text or an attribute selector instead, as the dashboard does. No rule is known beyond
// them: `runs` waits on a named figure and passes in Firefox.
/** Waits until the dashboard has said how far the project's labels are, which its graphs do not wait for. */
async function labelsSaid(page: Page) {
  await expect(page.locator('section[aria-label="Labels"] p').first()).toBeVisible()
}

/** Waits until the dashboard has drawn the change line of a pull request's run, which the graphs below it do not wait for. */
async function changeLineDrawn(page: Page) {
  await expect(page.locator('[data-change]')).toBeVisible()
}

/** Answers the read of the age of undecided findings with the platform's problem, so that one graph fails alone. */
async function refuseAge(page: Page) {
  await page.route('**/v1/stats/age*', route => route.fulfill({
    status: 500,
    contentType: 'application/problem+json',
    body: JSON.stringify({ status: 500, code: 'internal', title: 'Something went wrong on the platform\'s side.' }),
  }))
}

// The runs page is done once its last graph is, and its table when the runs it lists are drawn.
const lastRunsGraph = (page: Page) => page.getByRole('figure', { name: 'Coverage of each run' })
async function runsTableDrawn(page: Page) {
  await expect(page.getByRole('table', { name: /^Runs of .+, newest first$/ })).toBeVisible()
}

/** Answers the read of a run with a run the platform refused when it read it, which no upload leaves on a platform that holds every release. */
async function refuseRun(page: Page) {
  await page.route(/\/v1\/projects\/[^/]+\/runs\/1$/, route => route.fulfill({
    contentType: 'application/json',
    body: JSON.stringify({ number: 1, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '9.0.0', status: 'refused', profiles: [], receivedAt: '2026-11-30T10:12:00Z', refusal: { code: 'upload.not-valid', title: 'The result is not one quorum 9.0.0 writes, at meta.profiles.' } }),
  }))
}

// The projects page is done once its last part is, under the rows: each part loads on its own.
const projectsLastPart = heading(/^How the judging goes$/)
const projectRows = (page: Page) => page.getByRole('list', { name: 'Projects', exact: true })

/** Opens the Archived tab of the projects page. */
async function showArchived(page: Page) {
  await expect(projectRows(page)).toBeVisible()
  await page.getByRole('tab', { name: /^Archived \(/ }).click()
}

/** Opens a project's row menu on the projects page and picks `Archive…`, which asks before it archives. */
async function askToArchive(page: Page, { project }: Where) {
  await expect(projectRows(page)).toBeVisible()
  // A slow runner can take longer than the page waits for its figures, and a menu follows its row as they move it.
  await expect(page.locator(placeholders)).toHaveCount(0)
  await page.getByRole('button', { name: `Actions for ${project}`, exact: true }).click()
  await page.getByRole('menuitem', { name: 'Archive…', exact: true }).click()
}

// The queue is done once its grid is drawn.
const queueGrid = (page: Page) => page.getByRole('grid')

/** Ticks the first three rows of the queue, which shows the bulk bar. */
async function selectRows(page: Page) {
  await expect(queueGrid(page)).toBeVisible()
  const boxes = page.getByRole('checkbox', { name: /^Select finding/ })
  for (const index of [0, 1, 2]) {
    await boxes.nth(index).click()
  }
}

/** Ticks every row of the queue across projects, some of which the person reads and does not decide: the first, and the last with Shift. */
async function selectEveryRow(page: Page) {
  await expect(queueGrid(page)).toBeVisible()
  const boxes = page.getByRole('checkbox', { name: /^Select finding/ })
  await boxes.first().click()
  await boxes.last().click({ modifiers: ['Shift'] })
}

/** Ticks the first row of the queue and takes the pointer off it, so that the row is drawn as selected and nothing else. */
async function selectOneRow(page: Page) {
  await expect(queueGrid(page)).toBeVisible()
  await page.getByRole('checkbox', { name: /^Select finding/ }).first().click()
  await page.mouse.move(0, 0)
}

/** Opens the menu of the queue's first row, and with a name picks that item of it. */
function rowMenu(item?: string) {
  return async (page: Page) => {
    await expect(queueGrid(page)).toBeVisible()
    await page.getByRole('button', { name: /^Triage #/ }).first().click()
    if (item !== undefined) {
      await page.getByRole('menuitem', { name: item, exact: true }).click()
    }
  }
}

/** Ticks the first three rows of the queue and asks why they are false, from the bulk bar. */
async function askWhyThreeAreFalse(page: Page) {
  await selectRows(page)
  await page.getByRole('region', { name: 'Selected findings' }).getByRole('button', { name: 'False', exact: true }).click()
}

/** Opens the person's menu, in the header at every width: the display choices and the way out. */
async function openPersonMenu(page: Page) {
  await page.getByRole('button', { name: people.admin.name }).click()
}

/** Opens the bar's menu, which a screen under 940 pixels has in the place of the bar's pages. */
async function openBarMenu(page: Page) {
  await page.getByRole('button', { name: 'Menu', exact: true }).click()
}

/**
 * The project switcher's button, beside the brand in the bar. It alone of the bar's buttons holds a project's name: under
 * 940 pixels the bar's Menu button opens a popup too.
 */
export function switcherOf(page: Page) {
  return page.locator('header button[aria-haspopup="dialog"]').filter({ has: page.locator('[data-shown-text]') }).first()
}

/** Opens the project switcher's popup, in the bar of a project's pages. */
async function openSwitcher(page: Page) {
  const switcher = switcherOf(page)
  await expect(switcher).toBeVisible()
  await switcher.click()
}

/** Opens the question that asks before a proposal is confirmed, which merges two findings. */
async function askToConfirm(page: Page) {
  const confirm = page.locator('[data-action="confirm"]')
  await expect(confirm).toBeVisible()
  await confirm.click()
}

/** Asks to judge a judged finding again, which opens the form with nothing chosen. */
async function judgeAgain(page: Page) {
  await page.locator('[data-action="again"]').click()
}

/** Records the judgement with none chosen, which the form refuses. */
async function recordNothing(page: Page) {
  await page.locator('[data-action="record"]').click()
}

/** Answers the read of a finding with a judgement that has expired, which no decision can reach without days going by. */
async function expireTheJudgement(page: Page) {
  await page.route(/\/v1\/projects\/[^/]+\/findings\/\d+(\?.*)?$/, async (route) => {
    const answer = await route.fetch()
    const finding = await answer.json() as object
    await route.fulfill({ response: answer, json: { ...finding, judgement: { value: 'undecided', expired: { on: '2026-03-26T10:00:00Z' } } } })
  })
}

/** Opens the dialog of the finding page's `Suppress` button, whose code the page reads when it is first asked for. */
async function askToSuppress(page: Page) {
  const trigger = page.locator('[data-action="suppress"]')
  await expect(trigger).toBeVisible()
  await trigger.click()
}

/** Chooses a judgement of the finding page's form, which shows the reasons it needs, whose code the page reads when it is first asked for. */
function chooseJudgement(choice: string) {
  return async (page: Page) => {
    const radio = page.getByRole('radio', { name: choice, exact: true })
    await expect(radio).toBeVisible()
    await radio.click()
  }
}

/** Answers the read of a project's queue with the platform's problem, so that the queue says it did not load. */
async function refuseQueue(page: Page) {
  await page.route(/\/v1\/projects\/[^/]+\/findings(\?.*)?$/, route => route.fulfill({
    status: 500,
    contentType: 'application/problem+json',
    body: JSON.stringify({ status: 500, code: 'internal', title: 'Something went wrong on the platform\'s side.' }),
  }))
}

// The members page is done once its table is drawn.
const membersTable = (page: Page) => page.getByRole('table', { name: 'Members' })

/** Types into the members' search a name nobody holds. */
async function searchNobody(page: Page) {
  await expect(membersTable(page)).toBeVisible()
  await page.getByRole('searchbox', { name: 'Search people' }).fill('nobody-is-called-this')
}

/** Lowers the one admin to viewer, which the platform refuses: the refusal shows under their select. */
async function lowerTheOneAdmin(page: Page) {
  await expect(membersTable(page)).toBeVisible()
  await page.getByRole('combobox', { name: new RegExp(`^Role of ${people.admin.name}: `) }).selectOption('viewer')
}

// A team's page is done once its projects are listed, and a project's members once its teams are.
const teamProjects = (page: Page) => page.getByRole('region', { name: 'Projects', exact: true }).getByRole('listitem').first()
const teamsHere = (page: Page) => page.getByRole('table', { name: 'Teams' })

/** Answers the read of the teams with none, so that the page says what a team is for. */
async function answerNoTeam(page: Page) {
  await page.route('**/v1/teams', route => route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }))
}

/** Says of whoever is signed in that their sign-in is old, and how they confirm that it is them, as the platform does 10 minutes after it. */
function signedInLongAgo(how: 'provider' | 'code') {
  return async (page: Page) => {
    await page.route('**/v1/me', async (route) => {
      const answer = await route.fetch()
      await route.fulfill({ response: answer, json: { ...await answer.json(), stepUp: { secondsLeft: 0, how } } })
    })
  }
}

/** The dialog that asks a person to confirm it is them, with the way on it offers. */
const confirmation = (page: Page) => page.getByRole('dialog', { name: 'Confirm it is you', exact: true })

/** The number of the newest entry of the audit log, which is drawn once its page is read. */
const firstEntry = (page: Page) => page.locator('li[data-entry] [data-number]').first()

/**
 * Says of the trail's chain what the platform says once an entry was altered in the database, of the second entry listed, so
 * that the entry, its disc and its words are on the page.
 */
async function breakTheChain(page: Page) {
  await page.route('**/v1/audit', async (route) => {
    const answer = await route.fetch()
    const body = await answer.json()
    const brokenAt = body.entries[1].seq
    await route.fulfill({ response: answer, json: { ...body, check: { at: new Date().toISOString(), entries: brokenAt - 1, holds: false, brokenAt, why: 'changed' } } })
  })
}

/** Answers the audit log with no entry and no check, as before the platform has recorded any. */
async function answerNoEntry(page: Page) {
  await page.route('**/v1/audit', route => route.fulfill({ status: 200, contentType: 'application/json', body: '{"entries":[]}' }))
}

// The page of the blind labels is done once it draws a claim.
const claimToLabel = (page: Page) => page.locator('#label-claim')

/** Answers an answer with a verdict of its own and keeps none, since an answer is given once and a view is opened many times. */
async function answerNoAnswer(page: Page) {
  await page.route('**/v1/projects/*/audit-answers', route => route.fulfill({
    status: 201,
    contentType: 'application/json',
    body: JSON.stringify({
      number: 1,
      run: 1,
      stage: 'blind',
      answer: 'false',
      judgement: { value: 'undecided' },
      verdict: {
        list: 'kept',
        level: 'medium',
        votes: [
          { lens: 'reachability', keep: true, reasoning: 'The handler is a route of the public API.' },
          { lens: 'impact', keep: true, reasoning: 'The row it writes is another person\'s.' },
          { lens: 'defenses', keep: false, reasoning: 'The caller checks the owner first.' },
        ],
      },
    }),
  }))
}

/** Answers the claim shown, whose verdict then takes the question's place. */
async function answerTheClaim(page: Page) {
  await expect(claimToLabel(page)).toBeVisible()
  await page.getByRole('radio', { name: /^False: / }).click()
  await page.getByRole('button', { name: 'Answer', exact: true }).click()
}

/** Answers the claim shown and asks to change the answer, whose form then takes the buttons' place. */
async function changeTheAnswer(page: Page) {
  await answerTheClaim(page)
  await page.getByRole('button', { name: 'Change my answer', exact: true }).click()
}

/** Opens the dialog of a project's exports, which a page's button does. */
async function askToExport(page: Page) {
  await page.getByRole('main').getByRole('button', { name: 'Export', exact: true }).click()
}

/** Asks for a new team, and leaves the dialog open with its fields. */
async function askForATeam(page: Page) {
  await page.getByRole('button', { name: 'New team', exact: true }).click()
}

/** Asks to delete the team, and leaves the question open. */
async function askToDeleteTeam(page: Page) {
  await page.getByRole('button', { name: 'Delete the team', exact: true }).click()
}

/** The words a refused copy draws beside the button (the live region says them too, which is not them). */
export const copyFailure = (page: Page) => page.getByText('Not copied: select the identity and copy it.', { exact: true }).and(page.locator('span'))

/** Makes the clipboard refuse, as a browser does that was not allowed to write to it, so that a copy says it failed. */
export async function refuseTheClipboard(page: Page) {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'clipboard', { value: { writeText: () => Promise.reject(new DOMException('denied', 'NotAllowedError')) }, configurable: true })
  })
}

/** Presses the first `Copy` of the page, which the refused clipboard answers with its words. */
async function pressCopy(page: Page) {
  const copy = page.getByRole('button', { name: /^Copy / }).first()
  await expect(copy).toBeVisible()
  await copy.click()
}

/** Answers the read of the members with the platform's problem, so that the page says they did not load. */
async function refuseMembers(page: Page) {
  await page.route('**/v1/admin/members', route => route.fulfill({
    status: 500,
    contentType: 'application/problem+json',
    body: JSON.stringify({ status: 500, code: 'internal', title: 'Something went wrong on the platform\'s side.' }),
  }))
}

/** Answers the read of the platform's choices with the platform's problem, so that the page says they did not load. */
async function refuseChoices(page: Page) {
  await page.route('**/v1/admin/choices', route => route.fulfill({
    status: 500,
    contentType: 'application/problem+json',
    body: JSON.stringify({ status: 500, code: 'internal', title: 'Something went wrong on the platform\'s side.' }),
  }))
}

/** Answers the read of the expiries with the platform's problem, so that the card of the days a decision holds says they did not load. */
async function refuseExpiries(page: Page) {
  await page.route('**/v1/settings/triage', route => route.fulfill({
    status: 500,
    contentType: 'application/problem+json',
    body: JSON.stringify({ status: 500, code: 'internal', title: 'Something went wrong on the platform\'s side.' }),
  }))
}

// The card of the days a decision holds is done once it draws its fields, which it does after the platform's choices and its own read.
const triageField = (page: Page) => page.locator('#triage-not-exploitable')

/** Waits until the card of the days has its fields: under the failure of the platform's choices it reads a call of its own. */
async function triageDrawn(page: Page) {
  await expect(triageField(page)).toBeVisible()
}

/** Sends the card's suppression with no days, which the platform refuses under that field. Nothing is saved. */
async function sendNoDays(page: Page) {
  await expect(page.locator('#triage-suppression')).toBeVisible()
  await page.locator('#triage-suppression').fill('0')
  await page.locator('#triage-suppression').press('Enter')
}

/** Answers the read of a project's trust bindings as a platform would that trusts no CI issuer, so that the card says it. */
async function trustNoIssuer(page: Page) {
  await page.route('**/v1/projects/*/trust-bindings', route => route.fulfill({
    contentType: 'application/json',
    body: JSON.stringify({ items: [], issuers: [], project: 'no-issuer', submitURL: 'https://platform.example.com' }),
  }))
}

/** Waits until the card of CI's trust of a project that holds no binding has read it, which the page's own parts do not wait for. */
async function cardOfCiRead(page: Page) {
  await expect(page.getByText('No trust binding yet.', { exact: true })).toBeVisible()
}

// The dialog that suppresses a finding is done once it says until when, which it reads: the days the organization set.
const suppressUntil = (page: Page) => page.getByText(/^Until \d{4}-\d{2}-\d{2} \(\d+ days?, the organization's setting\)$/)

// The reasons of a not exploitable judgement, in a dialog or on a finding's page, are done once they say after how many days it expires, which they read.
const expiresAfter = (page: Page) => page.getByText(/^It expires after \d+ days?, then reads undecided again\.$/)

// The same, with the admin's `Never expire` checked, is done once the line says that the judgement never expires.
const neverExpires = (page: Page) => page.getByText('It never expires.', { exact: true })

/** Chooses `Not exploitable` on the finding page, waits until it has read the days, and checks `Never expire`. */
async function chooseNeverExpires(page: Page) {
  await chooseJudgement('Not exploitable')(page)
  await expect(expiresAfter(page)).toBeVisible()
  await page.getByRole('checkbox', { name: 'Never expire', exact: true }).click()
}

// The card of CI's trust is done once it has what it draws: with a binding, the job to copy; the dialogs by their first field.
const jobToCopy = (page: Page) => page.getByText('The job to copy', { exact: true })
const bindingForm = (page: Page) => page.locator('[role="dialog"] #ci-name')

/** Opens the form that adds a trust binding. */
async function askToAddBinding(page: Page) {
  await expect(jobToCopy(page)).toBeVisible()
  await page.locator('#ci-add').click()
}

/** Sends the form of a trust binding with its two ids empty, which the platform refuses under them. */
async function sendNoIds(page: Page) {
  await askToAddBinding(page)
  await expect(bindingForm(page)).toBeVisible()
  await page.locator('[role="dialog"] button[type="submit"]').click()
}

/** Opens the question that asks before a trust binding is removed. */
async function askToRemoveBinding(page: Page) {
  await expect(jobToCopy(page)).toBeVisible()
  await page.locator('#ci-remove-ci').click()
}

// The device page is done once its first field is drawn, which is also where the focus lands.
const deviceCode = (page: Page) => page.locator('#device-code')

/**
 * Begins a terminal's sign-in at the project as `quorum-runner` does (a form, no session), and types the code it was given on the
 * project's page, which asks the platform and shows what the terminal asks. The code is in the body of both requests, never in an address.
 */
async function reviewTheRequest(page: Page, { project }: Where) {
  const origin = new URL(page.url()).origin
  const begun = await page.request.post(`${origin}/auth/device`, {
    form: { client_id: 'quorum-runner', resource: `${origin}/v1/projects/${project}` },
    headers: { 'X-Quorum-Platform': '1' },
  })
  expect(begun.status(), await begun.text()).toBe(200)
  const { user_code: code } = await begun.json() as { user_code: string }
  await expect(deviceCode(page)).toBeVisible()
  await deviceCode(page).fill(code)
  await page.locator('#device-continue').click()
}

/**
 * Answers the check of a code with the platform's problem for a code no sign-in waits under. The platform counts the wrong codes of a
 * person (five in ten minutes, then it refuses them all), which the eight passes of a view that typed one would spend.
 */
async function refuseTheCode(page: Page) {
  await page.route('**/v1/projects/*/device-sign-ins/check', route => route.fulfill({
    status: 404,
    contentType: 'application/problem+json',
    body: JSON.stringify({ status: 404, code: 'device.unknown-code', title: 'No sign-in waits for this code at this project: check the code on your terminal, or start again.' }),
  }))
}

/** Types a code, as a person does who has read it off the terminal. */
async function typeACode(page: Page) {
  await expect(deviceCode(page)).toBeVisible()
  await deviceCode(page).fill('BCDF-GHJK')
  await page.locator('#device-continue').click()
}

/** The views of the shared server, which a project of a result and a finding of it open. */
export const mainViews: View[] = [
  { name: 'sign-in', path: () => '/sign-in', as: null, ready: heading('Sign in to quorum-platform') },
  { name: 'sign-in-failed', path: () => '/sign-in?failed=unavailable', as: null, ready: page => page.getByRole('alert').filter({ hasText: 'The identity provider did not answer: try again in a few seconds.' }) },
  { name: 'no-role', path: () => '/no-role', as: people.newcomer.subject, ready: heading('No role yet') },
  { name: 'no-role-copy-refused', path: () => '/no-role', as: people.newcomer.subject, ready: copyFailure, before: refuseTheClipboard, steps: pressCopy },
  { name: 'upload', path: () => '/upload', as: people.admin.subject, ready: page => page.getByRole('combobox', { name: 'Project', exact: true }) },
  { name: 'queue', path: ({ project }) => `/projects/${project}/findings`, as: people.admin.subject, ready: queueGrid },
  { name: 'queue-chips', path: ({ project }) => `/projects/${project}/findings?q=status:open+judgement:all+run:1+new:1+age:0-`, as: people.admin.subject, ready: page => page.getByText('Run #1', { exact: true }) },
  { name: 'queue-sorted', path: ({ project }) => `/projects/${project}/findings?sort=last-seen`, as: people.admin.subject, ready: page => page.getByRole('grid').locator('[data-place]').first() },
  { name: 'queue-selected', path: ({ project }) => `/projects/${project}/findings`, as: people.admin.subject, ready: page => page.getByRole('region', { name: 'Selected findings' }), steps: selectRows },
  { name: 'queue-selected-false', path: ({ project }) => `/projects/${project}/findings?q=status:all+judgement:false`, as: people.admin.subject, ready: page => page.getByRole('region', { name: 'Selected findings' }), steps: selectOneRow },
  { name: 'queue-menu', path: ({ project }) => `/projects/${project}/findings`, as: people.admin.subject, ready: page => page.getByRole('menu'), steps: rowMenu() },
  { name: 'queue-why-false', path: ({ project }) => `/projects/${project}/findings`, as: people.admin.subject, ready: page => page.getByRole('dialog', { name: 'Why false?', exact: true }), steps: rowMenu('Mark false…') },
  { name: 'queue-why-not-exploitable', path: ({ project }) => `/projects/${project}/findings`, as: people.admin.subject, ready: expiresAfter, steps: rowMenu('Mark not exploitable…') },
  { name: 'queue-bulk-why-false', path: ({ project }) => `/projects/${project}/findings`, as: people.admin.subject, ready: page => page.getByRole('dialog', { name: 'Why false? (3 findings)', exact: true }), steps: askWhyThreeAreFalse },
  { name: 'queue-empty', path: ({ empty }) => `/projects/${empty}/findings`, as: people.admin.subject, ready: page => page.getByText('No result yet. Upload one: run quorum with -f json, then drop the file on Upload.', { exact: true }) },
  { name: 'queue-no-match', path: ({ project }) => `/projects/${project}/findings?q=file:no-such-path`, as: people.admin.subject, ready: page => page.getByText('No finding matches these filters.', { exact: true }) },
  { name: 'queue-filter-refused', path: ({ project }) => `/projects/${project}/findings?q=colour:red`, as: people.admin.subject, ready: page => page.getByRole('alert').filter({ hasText: 'Unknown filter colour' }) },
  { name: 'queue-compact', path: ({ project }) => `/projects/${project}/findings`, as: people.admin.subject, ready: queueGrid, before: async (page) => { await page.addInitScript(() => localStorage.setItem('qp-density', 'compact')) } },
  { name: 'queue-viewer', path: ({ project }) => `/projects/${project}/findings`, as: people.viewer.subject, ready: queueGrid },
  { name: 'queue-failed', path: ({ project }) => `/projects/${project}/findings`, as: people.admin.subject, ready: page => page.getByText(/^The queue did not load/), before: refuseQueue },
  { name: 'findings', path: () => '/findings', as: people.admin.subject, ready: page => page.getByRole('grid', { name: 'Findings across projects', exact: true }) },
  { name: 'findings-outsider', path: () => '/findings', as: people.outsider.subject, ready: page => page.getByText(/^\d+ of \d+ selected: you cannot decide \d+ of them\.$/), steps: selectEveryRow },
  { name: 'finding', path: ({ project, finding }) => `/projects/${project}/findings/${finding}`, as: people.admin.subject, ready: page => page.getByText('the quoted code is in these lines') },
  { name: 'finding-ci', path: ({ ciRun, ciRunFinding }) => `/projects/${ciRun}/findings/${ciRunFinding}`, as: people.admin.subject, ready: page => page.getByText('View on github.com', { exact: true }) },
  { name: 'finding-public', path: ({ publicProject, publicFinding }) => `/projects/${publicProject}/findings/${publicFinding}`, as: people.admin.subject, ready: page => page.getByText('the public view withheld reasoning and the finder\'s discarded findings') },
  { name: 'finding-decided', path: ({ project, decided }) => `/projects/${project}/findings/${decided}`, as: people.admin.subject, ready: page => page.getByRole('button', { name: 'Reopen', exact: true }) },
  { name: 'finding-judge-again', path: ({ project, decided }) => `/projects/${project}/findings/${decided}`, as: people.admin.subject, ready: page => page.getByRole('button', { name: 'Record the judgement', exact: true }), steps: judgeAgain },
  { name: 'finding-judged-expired', path: ({ project, finding }) => `/projects/${project}/findings/${finding}`, as: people.admin.subject, ready: page => page.getByText('Not exploitable expired on 2026-03-26, so it is undecided again.'), before: expireTheJudgement },
  { name: 'finding-choose-refused', path: ({ project, finding }) => `/projects/${project}/findings/${finding}`, as: people.admin.subject, ready: page => page.getByRole('alert').filter({ hasText: 'Choose a judgement.' }), steps: recordNothing },
  { name: 'finding-suppressed', path: ({ project, suppressed }) => `/projects/${project}/findings/${suppressed}`, as: people.admin.subject, ready: page => page.getByText(/Suppressed by .+ · until \d{4}-\d{2}-\d{2} · re-check when its row changes/) },
  { name: 'finding-resolved-by-rule', path: ({ project, resolvedByRule }) => `/projects/${project}/findings/${resolvedByRule}`, as: people.admin.subject, ready: page => page.getByText(/^Resolved by the rule after 3 complete runs on main: not seen in runs #\d+, #\d+ and #\d+ \(.+ reviewed whole\)/) },
  { name: 'finding-suppress-dialog', path: ({ project, finding }) => `/projects/${project}/findings/${finding}`, as: people.admin.subject, ready: suppressUntil, steps: askToSuppress },
  { name: 'finding-why-false', path: ({ project, finding }) => `/projects/${project}/findings/${finding}`, as: people.admin.subject, ready: page => page.getByRole('radio', { name: /^Wrong claim/ }), steps: chooseJudgement('False') },
  { name: 'finding-why-not-exploitable', path: ({ project, finding }) => `/projects/${project}/findings/${finding}`, as: people.admin.subject, ready: expiresAfter, steps: chooseJudgement('Not exploitable') },
  { name: 'finding-why-not-exploitable-never', path: ({ project, finding }) => `/projects/${project}/findings/${finding}`, as: people.admin.subject, ready: neverExpires, steps: chooseNeverExpires },
  { name: 'finding-viewer', path: ({ project, finding }) => `/projects/${project}/findings/${finding}`, as: people.viewer.subject, ready: page => page.getByText('Your role, viewer, cannot triage: a triager or an admin can.', { exact: true }) },
  { name: 'finding-proposal', path: ({ proposed, proposedFinding }) => `/projects/${proposed}/findings/${proposedFinding}`, as: people.admin.subject, ready: page => page.locator('[data-action="confirm"]') },
  { name: 'finding-proposal-confirm', path: ({ proposed, proposedFinding }) => `/projects/${proposed}/findings/${proposedFinding}`, as: people.admin.subject, ready: page => page.locator('[role="alertdialog"]'), steps: askToConfirm },
  { name: 'finding-merged', path: ({ merged, mergedFinding }) => `/projects/${merged}/findings/${mergedFinding}`, as: people.admin.subject, ready: page => page.locator('[data-slot="merged-banner"]') },
  { name: 'finding-not-found', path: ({ project }) => `/projects/${project}/findings/999999`, as: people.admin.subject, ready: page => page.getByText('No such finding.', { exact: true }) },
  { name: 'blind-label', path: ({ project }) => `/projects/${project}/labels`, as: people.admin.subject, ready: claimToLabel },
  { name: 'blind-label-revealed', path: ({ project }) => `/projects/${project}/labels`, as: people.admin.subject, ready: page => page.getByText('You said false. The panel kept it with medium confidence, 2 votes of 3.', { exact: true }), before: answerNoAnswer, steps: answerTheClaim },
  { name: 'blind-label-changing', path: ({ project }) => `/projects/${project}/labels`, as: people.admin.subject, ready: page => page.getByText('Your first answer stays, and is the one that counts as blind.', { exact: true }), before: answerNoAnswer, steps: changeTheAnswer },
  { name: 'blind-label-empty', path: ({ empty }) => `/projects/${empty}/labels`, as: people.admin.subject, ready: page => page.getByText('Nothing to label', { exact: true }) },
  { name: 'blind-label-viewer', path: ({ project }) => `/projects/${project}/labels`, as: people.viewer.subject, ready: page => page.getByText('Your role, viewer, cannot label findings: a triager or an admin can.', { exact: true }) },
  { name: 'export-dialog', path: ({ project }) => `/projects/${project}/findings`, as: people.admin.subject, ready: page => page.getByRole('dialog').getByRole('button', { name: 'Download the findings', exact: true }), steps: askToExport },
  { name: 'export-dialog-nothing', path: ({ empty }) => `/projects/${empty}/findings`, as: people.admin.subject, ready: page => page.getByRole('dialog').getByText('Nothing to export yet.', { exact: true }), steps: askToExport },
  { name: 'run', path: ({ project }) => `/projects/${project}/runs/1`, as: people.admin.subject, ready: page => page.getByText('What it covered', { exact: true }) },
  { name: 'run-ci', path: ({ ciRun }) => `/projects/${ciRun}/runs/1`, as: people.admin.subject, ready: page => page.getByText('What CI says it ran: the platform checked which job submitted, not what it ran.', { exact: true }) },
  { name: 'run-public', path: ({ project }) => `/projects/${project}/runs/2`, as: people.admin.subject, ready: page => page.getByText('withheld from a public view').first() },
  { name: 'run-stored', path: ({ project }) => `/projects/${project}/runs/3`, as: people.admin.subject, ready: page => page.getByText('Not read yet', { exact: true }) },
  { name: 'run-refused', path: ({ project }) => `/projects/${project}/runs/1`, as: people.admin.subject, ready: page => page.getByText('Refused when read', { exact: true }), before: refuseRun },
  { name: 'run-not-found', path: ({ project }) => `/projects/${project}/runs/999999`, as: people.admin.subject, ready: page => page.getByText('No such run.', { exact: true }) },
  { name: 'runs', path: ({ project }) => `/projects/${project}/runs`, as: people.admin.subject, ready: lastRunsGraph, steps: runsTableDrawn },
  { name: 'runs-empty', path: ({ empty }) => `/projects/${empty}/runs`, as: people.admin.subject, ready: page => page.getByText('No run yet.', { exact: true }) },
  { name: 'project-upload', path: ({ project }) => `/projects/${project}/upload`, as: people.admin.subject, ready: page => page.getByTestId('drop-zone') },
  { name: 'project-upload-viewer', path: ({ project }) => `/projects/${project}/upload`, as: people.viewer.subject, ready: page => page.getByText('Your role, viewer, cannot upload: a triager or an admin can.', { exact: true }) },
  { name: 'project-upload-archived', path: ({ archived }) => `/projects/${archived}/upload`, as: people.admin.subject, ready: page => page.getByText(/ is archived: it takes no new result\.$/) },
  { name: 'device', path: ({ project }) => `/projects/${project}/device`, as: people.admin.subject, ready: deviceCode },
  { name: 'device-wrong-code', path: ({ project }) => `/projects/${project}/device`, as: people.admin.subject, ready: page => page.locator('#device-code-error'), before: refuseTheCode, steps: typeACode },
  { name: 'device-review', path: ({ project }) => `/projects/${project}/device`, as: people.admin.subject, ready: page => page.locator('[data-step="review"] #device-allow'), steps: reviewTheRequest },
  { name: 'device-viewer', path: ({ project }) => `/projects/${project}/device`, as: people.viewer.subject, ready: page => page.getByText('Your role, viewer, cannot submit results: a triager or an admin can.', { exact: true }) },
  { name: 'device-archived', path: ({ archived }) => `/projects/${archived}/device`, as: people.admin.subject, ready: page => page.getByText('This project is archived', { exact: false }) },
  { name: 'dashboard', path: ({ project }) => `/projects/${project}`, as: people.admin.subject, ready: lastPart, steps: labelsSaid },
  { name: 'dashboard-change', path: ({ ciRun }) => `/projects/${ciRun}`, as: people.admin.subject, ready: lastPart, steps: changeLineDrawn },
  { name: 'dashboard-large', path: ({ large }) => `/projects/${large}`, as: people.admin.subject, ready: lastPart, steps: labelsSaid },
  { name: 'dashboard-suppressed', path: ({ allSuppressed }) => `/projects/${allSuppressed}`, as: people.admin.subject, ready: lastPart, steps: labelsSaid },
  { name: 'dashboard-empty', path: ({ empty }) => `/projects/${empty}`, as: people.admin.subject, ready: heading('Waiting for a first run') },
  { name: 'dashboard-failed', path: ({ project }) => `/projects/${project}`, as: people.admin.subject, ready: page => page.getByText('The age of undecided findings did not load', { exact: false }), before: refuseAge },
  { name: 'projects', path: () => '/', as: people.admin.subject, ready: projectsLastPart },
  { name: 'projects-archived', path: () => '/', as: people.admin.subject, ready: page => page.getByRole('tab', { name: /^Archived \(/, selected: true }), steps: showArchived },
  { name: 'projects-add', path: () => '/#add-project', as: people.admin.subject, ready: page => page.getByRole('dialog', { name: 'Add a project', exact: true }) },
  { name: 'projects-archive-dialog', path: () => '/', as: people.admin.subject, ready: page => page.getByRole('alertdialog', { name: /^Archive .+\?$/ }), steps: askToArchive },
  { name: 'projects-viewer', path: () => '/', as: people.viewer.subject, ready: projectsLastPart },
  { name: 'project-settings', path: ({ project }) => `/projects/${project}/settings`, as: people.admin.subject, ready: page => page.getByRole('button', { name: 'Save changes', exact: true }), steps: cardOfCiRead },
  { name: 'settings-ci', path: ({ ci }) => `/projects/${ci}/settings`, as: people.admin.subject, ready: jobToCopy },
  { name: 'settings-ci-off', path: ({ project }) => `/projects/${project}/settings`, as: people.admin.subject, ready: page => page.getByText('This platform trusts no CI issuer, so results arrive by upload, or from a terminal with a person\'s sign-in. An operator sets QUORUM_PLATFORM_CI_ISSUERS.', { exact: true }), before: trustNoIssuer },
  { name: 'settings-ci-viewer', path: ({ ci }) => `/projects/${ci}/settings`, as: people.viewer.subject, ready: page => page.getByText('Your role, viewer, cannot manage CI\'s trust: an admin can.', { exact: true }) },
  { name: 'settings-ci-add', path: ({ ci }) => `/projects/${ci}/settings`, as: people.admin.subject, ready: bindingForm, steps: askToAddBinding },
  { name: 'settings-ci-add-refused', path: ({ ci }) => `/projects/${ci}/settings`, as: people.admin.subject, ready: page => page.locator('#ci-ids-error'), steps: sendNoIds },
  { name: 'settings-ci-remove', path: ({ ci }) => `/projects/${ci}/settings`, as: people.admin.subject, ready: page => page.locator('[role="alertdialog"]'), steps: askToRemoveBinding },
  { name: 'settings-rules', path: ({ ruled }) => `/projects/${ruled}/settings`, as: people.admin.subject, ready: page => page.locator('#rules-on[aria-checked="true"]') },
  { name: 'project-settings-viewer', path: ({ project }) => `/projects/${project}/settings`, as: people.viewer.subject, ready: page => page.getByRole('region', { name: 'Details', exact: true }) },
  // The last view that opens a project is this one, archived: `/upload` leads a person to the project they opened last unless it is archived, and the `upload` view of a later pass needs the chooser.
  { name: 'project-settings-archived', path: ({ archived }) => `/projects/${archived}/settings`, as: people.admin.subject, ready: page => page.getByText('This project is archived', { exact: false }), steps: cardOfCiRead },
  { name: 'members', path: () => '/settings/members', as: people.admin.subject, ready: membersTable },
  { name: 'members-no-match', path: () => '/settings/members', as: people.admin.subject, ready: page => page.getByText('No person matches this search.', { exact: true }), steps: searchNobody },
  { name: 'members-role-refused', path: () => '/settings/members', as: people.admin.subject, ready: page => page.getByRole('alert').filter({ hasText: 'The organization keeps at least one admin.' }), steps: lowerTheOneAdmin },
  { name: 'members-copy-refused', path: () => '/settings/members', as: people.admin.subject, ready: copyFailure, before: refuseTheClipboard, steps: pressCopy },
  { name: 'members-triager', path: () => '/settings/members', as: people.triager.subject, ready: page => page.getByText(/^The members did not load: Your role, triager, cannot open the members page/) },
  { name: 'members-failed', path: () => '/settings/members', as: people.admin.subject, ready: page => page.getByText(/^The members did not load/), before: refuseMembers },
  { name: 'teams', path: () => '/settings/teams', as: people.admin.subject, ready: teamsHere },
  { name: 'teams-empty', path: () => '/settings/teams', as: people.admin.subject, ready: page => page.getByText('No team yet. Make one to give several people a role on a project at once.', { exact: true }), before: answerNoTeam },
  { name: 'teams-new', path: () => '/settings/teams', as: people.admin.subject, ready: page => page.getByRole('dialog', { name: 'New team', exact: true }), steps: askForATeam },
  { name: 'step-up', path: () => '/settings/teams', as: people.admin.subject, ready: page => confirmation(page).getByRole('link', { name: 'Sign in again', exact: true }), before: signedInLongAgo('provider'), steps: askForATeam },
  { name: 'step-up-code', path: () => '/settings/teams', as: people.admin.subject, ready: page => confirmation(page).getByRole('button', { name: 'Get a new code', exact: true }), before: signedInLongAgo('code'), steps: askForATeam },
  { name: 'step-up-refused', path: () => '/sign-in?failed=step-up-strength&step-up=true&return=/settings/teams', as: people.admin.subject, ready: page => page.getByRole('link', { name: 'Go back', exact: true }) },
  { name: 'team', path: ({ team }) => `/settings/teams/${team}`, as: people.admin.subject, ready: teamProjects },
  { name: 'team-not-found', path: () => '/settings/teams/no-such-team', as: people.admin.subject, ready: heading('No such team: no-such-team.') },
  { name: 'delete-team', path: ({ team }) => `/settings/teams/${team}`, as: people.admin.subject, ready: page => page.getByRole('alertdialog', { name: /^Delete .+\?$/ }), steps: askToDeleteTeam },
  { name: 'project-members', path: ({ project }) => `/projects/${project}/settings/members`, as: people.admin.subject, ready: teamsHere },
  { name: 'project-members-viewer', path: ({ project }) => `/projects/${project}/settings/members`, as: people.viewer.subject, ready: page => page.getByText('Your role, viewer, cannot see who can do what on this project: an admin can.', { exact: true }) },
  { name: 'project-members-archived', path: ({ archived }) => `/projects/${archived}/settings/members`, as: people.admin.subject, ready: teamsHere },
  { name: 'platform', path: () => '/settings/platform', as: people.admin.subject, ready: triageField },
  { name: 'platform-triage', path: () => '/settings/platform', as: people.admin.subject, ready: page => page.locator('#triage-suppression-error'), steps: sendNoDays },
  { name: 'platform-triage-failed', path: () => '/settings/platform', as: people.admin.subject, ready: page => page.getByText(/^The expiries did not load/), before: refuseExpiries },
  { name: 'platform-failed', path: () => '/settings/platform', as: people.admin.subject, ready: page => page.getByText(/^The platform's choices did not load/), before: refuseChoices, steps: triageDrawn },
  { name: 'audit-log', path: () => '/settings/audit', as: people.admin.subject, ready: firstEntry },
  { name: 'audit-log-broken', path: () => '/settings/audit', as: people.admin.subject, ready: page => page.getByText('the chain breaks here', { exact: true }), before: breakTheChain },
  { name: 'audit-log-empty', path: () => '/settings/audit', as: people.admin.subject, ready: page => page.getByText('Nothing is recorded yet.', { exact: true }), before: answerNoEntry },
  { name: 'audit-log-no-match', path: ({ empty }) => `/settings/audit?what=runs&project=${empty}`, as: people.admin.subject, ready: page => page.getByText('Nothing recorded matches.', { exact: true }) },
  { name: 'person-menu', path: () => '/', as: people.admin.subject, ready: page => page.getByRole('menu'), steps: openPersonMenu },
  { name: 'project-switcher', path: ({ project }) => `/projects/${project}/runs`, as: people.admin.subject, ready: page => page.getByRole('listbox'), steps: openSwitcher },
  { name: 'bar-menu', path: () => '/', as: people.admin.subject, ready: page => page.getByRole('dialog', { name: 'Menu', exact: true }), steps: openBarMenu, onlyAt: 375 },
  { name: 'not-found', path: () => '/nothing/here', as: people.admin.subject, ready: heading('Nothing is at this address') },
]

/** The projects page while no run has reached any project, which needs a platform whose projects have none. */
export const projectsNoRun: View = { name: 'projects-no-run', path: () => '/', as: people.admin.subject, ready: page => page.getByText('No run yet in any project.').first() }

/** The first run page of an admin, which needs a platform with no project. */
export const welcome: View = { name: 'welcome', path: () => '/', as: people.admin.subject, ready: heading('No project yet') }

/** The first run page of a viewer, who is told who adds the first repository. */
export const welcomeViewer: View = { name: 'welcome-viewer', path: () => '/', as: people.viewer.subject, ready: page => page.getByText('An admin adds the first repository.', { exact: true }) }

/** The members of an organization of one person, which needs a platform no one else has signed in to. */
export const membersAlone: View = { name: 'members-alone', path: () => '/settings/members', as: people.admin.subject, ready: page => page.getByText('Invite colleagues: they appear here after their first sign-in.', { exact: true }) }

/** The sign-in page of the local mode, which needs a platform of that mode. */
export const signInLocal: View = { name: 'sign-in-local', path: () => '/sign-in/local', as: null, ready: heading('Sign in on this machine') }

/** The view of the shared server by its name. */
export function viewNamed(name: string): View {
  const view = mainViews.find(candidate => candidate.name === name)
  if (view === undefined) {
    throw new Error(`no view is named ${name}`)
  }
  return view
}
