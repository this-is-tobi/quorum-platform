import type { APIRequestContext, Page } from '@playwright/test'
import { readFile } from 'node:fs/promises'
import { changedResult, decide, expect, freshSlug, giveRole, newProject, queueOf, signedIn, signIn, test, upload } from './fixtures'
import { people } from './server'

// The files that leave the platform: that whoever may export a project saves each from its dialog, whole and under its name, in every
// browser, that the audit log then says who took it, and that a viewer has no way to them.

let admin: APIRequestContext

test.beforeAll(async ({ playwright }) => {
  admin = await signedIn(playwright, people.admin.subject)
  await giveRole(playwright, admin, people.triager.subject, 'triager')
  await giveRole(playwright, admin, people.viewer.subject, 'viewer')
})

test.afterAll(async () => {
  await admin.dispose()
})

/** The line of the first finding whose case is to tune with: the split is of the id, which holds the project's name, the run, the file and the line. */
async function tunedLine(slug: string): Promise<number> {
  for (let line = 1; line < 100; line++) {
    const id = `${slug.slice(0, 20)}-1-handler-${line}`
    const [first] = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(id)))
    if (first! >= 51) {
      return line
    }
  }
  throw new Error('no line of the first hundred makes a case to tune with')
}

/** A project of one kept finding, which an admin judged true. */
async function projectToExport() {
  const slug = freshSlug('exports')
  await newProject(admin, slug)
  const line = await tunedLine(slug)
  const stored = await upload(admin, slug, changedResult('minimal', (result) => {
    (result.kept as Array<Record<string, unknown>>)[0]!.line = line
  }))
  expect(stored.status(), await stored.text()).toBe(201)
  await decide(admin, slug, (await queueOf(admin, slug))[0]!.number, { axis: 'judgement', value: 'true' })
  return slug
}

/** Presses a button of the dialog and reads the file the browser saves. */
async function saves(page: Page, name: string) {
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('dialog').getByRole('button', { name, exact: true }).click()])
  return { name: download.suggestedFilename(), text: await readFile(await download.path(), 'utf8') }
}

test('whoever triages saves the findings and the cases of a project, and the audit log says so', { tag: '@browsers' }, async ({ page }) => {
  const project = await projectToExport()
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${project}/findings`)
  const open = page.getByRole('main').getByRole('button', { name: 'Export', exact: true })
  await open.click()
  const dialog = page.getByRole('dialog', { name: /^Export the findings of / })
  await expect(dialog.getByText('1 finding.', { exact: true })).toBeVisible()
  await expect(dialog.getByText('1 case to tune with: 1 true, 0 false.', { exact: true })).toBeVisible()
  await expect(dialog.getByText('No case held out yet.', { exact: true })).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Download the held-out cases', exact: true })).toHaveCount(0)
  const bench = dialog.getByRole('region', { name: 'Cases for quorum bench', exact: true })
  await expect(bench.getByRole('listitem').first()).toHaveText('Never tune a prompt or a guideline with the held-out cases.')

  const findings = await saves(page, 'Download the findings')
  expect(findings.name).toBe(`${project}.sarif`)
  expect(JSON.parse(findings.text)).toMatchObject({ version: '2.1.0', runs: [{ results: [{ level: 'warning' }] }] })
  await expect(dialog.getByText(`Downloaded ${project}.sarif. The audit log says who took it.`, { exact: true })).toBeVisible()

  const cases = await saves(page, 'Download the cases to tune with')
  expect(cases.name).toBe(`${project}-tune.yaml`)
  expect(cases.text.split('\n').slice(0, 4)).toEqual([`name: "${project}-tune"`, 'kind: "panel"', 'cases:', expect.stringMatching(/^- id: "exports-/)])

  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(open).toBeFocused()

  const { entries } = await (await admin.get(`/v1/audit?project=${project}&action=export.made`)).json() as { entries: Array<{ detail: { format: string, results: number } }> }
  expect(entries.map(({ detail }) => [detail.format, detail.results])).toEqual([['bench-cases', 1], ['sarif', 1]])
})

test('a viewer has no way to the files of a project', async ({ page }) => {
  const project = await projectToExport()
  await signIn(page, people.viewer.subject)
  await page.goto(`/projects/${project}/findings`)
  await expect(page.getByRole('main').getByRole('heading', { name: 'Findings', exact: true })).toBeVisible()
  // The one finding was judged, so the queue lists none: it is read once it says so.
  await expect(page.getByText('No finding matches these filters.', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Export', exact: true })).toHaveCount(0)
  expect((await page.request.get(`/v1/projects/${project}/exports`)).status()).toBe(403)
})

test('says a refusal where the file was asked for, and offers it again', async ({ page }) => {
  const project = await projectToExport()
  await signIn(page, people.triager.subject)
  await page.goto(`/projects/${project}`)
  await page.getByRole('region', { name: 'Labels', exact: true }).getByRole('button', { name: 'Export', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await page.route('**/exports/sarif', route => route.fulfill({
    status: 503,
    contentType: 'application/problem+json',
    body: JSON.stringify({ type: 'about:blank', title: 'Two exports are being made: try again in a few seconds.', status: 503, code: 'export.busy' }),
  }))
  await dialog.getByRole('button', { name: 'Download the findings', exact: true }).click()
  await expect(dialog.getByRole('alert')).toHaveText('Two exports are being made: try again in a few seconds.')

  await page.unroute('**/exports/sarif')
  expect((await saves(page, 'Download the findings')).name).toBe(`${project}.sarif`)
  await expect(dialog.getByRole('alert')).toHaveCount(0)
})
