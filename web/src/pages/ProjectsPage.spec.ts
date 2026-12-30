import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import ProjectsPage from './ProjectsPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

// The first run and the two dialogs are read when they are first needed: a spec holds a read back with a gate, to see the
// page while it is on its way, and makes it fail with what a chunk that did not load throws when the gate opens.
const parts = vi.hoisted(() => ({ gate: undefined as undefined | Promise<void>, failure: undefined as undefined | Error, asked: [] as string[] }))

vi.mock('~/lib/project-parts', async (original) => {
  const module = await original<typeof import('~/lib/project-parts')>()
  const held = <T>(name: string, load: () => Promise<T>) => async (): Promise<T> => {
    parts.asked.push(name)
    await parts.gate
    if (parts.failure !== undefined) {
      throw parts.failure
    }
    return load()
  }
  return { loadFirstRun: held('first run', module.loadFirstRun), loadAddProjectDialog: held('add', module.loadAddProjectDialog), loadArchiveDialog: held('archive', module.loadArchiveDialog) }
})

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Project = components['schemas']['Project']
type Summary = components['schemas']['OrgSummary']

const hours = 3_600_000
const asOf = '2026-12-07T14:02:00Z'

interface Counts { undecided?: number, open?: number, run?: boolean }

function listed(slug: string, name: string, counts: Counts = {}, extra: Partial<Project> = {}): Project {
  const { undecided = 2, open = undecided * 2, run = true } = counts
  return {
    slug,
    name,
    repository: `https://code.example.com/acme/${slug}`,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    counts: {
      open: { count: open, filter: { project: slug, q: 'status:open judgement:all' } },
      undecided: { count: undecided, filter: { project: slug, q: 'status:open judgement:undecided' } },
      lastRun: run ? { number: 16, receivedAt: new Date(Date.now() - 2 * hours).toISOString(), status: 'read', gaps: 0 } : undefined,
    },
    ...extra,
  }
}

const payments = listed('acme-payments', 'Acme payments', { undecided: 12, open: 31 })
const web = listed('acme-web', 'Acme web', { undecided: 6, open: 14 })
const docs = listed('acme-docs', 'Acme docs', { run: false, undecided: 0, open: 0 })
const legacy = listed('acme-legacy', 'Acme legacy', {}, { archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } })
const everyProject = [payments, web, docs, legacy]

// Enough projects for the search, which a list of eight or fewer is drawn without.
const nine = [...everyProject, ...[1, 2, 3, 4, 5].map(n => listed(`acme-more-${n}`, `Acme more ${n}`, { undecided: 0, open: 0 }))]

const summary: Summary = {
  asOf,
  projects: 3,
  open: { count: 45, filter: { q: 'status:open judgement:all' } },
  undecided: { count: 18, filter: { q: 'status:open judgement:undecided' } },
  suppressed: 0,
  judgedLast7Days: 77,
  medianDecisionMs: 120_000,
  noDecisionAfter14Days: { count: 4, of: 9, filter: { q: 'status:open judgement:undecided age:15-' }, ofFilter: { q: 'status:all judgement:all age:15-' } },
  runsLast7Days: { count: 41, withGap: 2, storedUnread: 0 },
}

function group(slug: string, undecided: number, rest: number) {
  const of = (count: number) => ({ count, filter: { project: slug, q: '' } })
  return { key: slug, label: slug, open: of(undecided + rest), undecided: of(undecided), true: of(rest), notExploitable: of(0), false: of(0), suppressed: of(0), unreviewed: of(0) }
}

const open = { asOf, by: 'project', groups: [group('acme-payments', 12, 19), group('acme-web', 6, 8)] }
const age = { asOf, dueDates: 'none', bins: [{ key: '0-7', fromDays: 0, toDays: 7, undecided: { count: 6, filter: { q: 'status:open judgement:undecided age:0-7' } } }] }
const judgement = { asOf, minimum: 5, weeks: [{ weekStart: '2026-11-30', judged: 17, medianMs: 100_800_000, p90Ms: 777_600_000, belowMinimum: false }] }

const person = (permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role: 'admin', permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const admin = person(['projects.read', 'projects.manage', 'runs.upload', 'decisions.write'])
const viewer = person(['projects.read'])

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

// The first run and the dialogs are read when they are first drawn: a step of the page is settled once its code is in.
async function settle() {
  await flushPromises()
  await vi.dynamicImportSettled()
  await flushPromises()
}

async function page(options: { me?: ReturnType<typeof person>, list?: Project[] | null, path?: string, mode?: 'oidc' | 'local' } = {}) {
  useSession().me.value = options.me ?? admin
  useSession().config.value = platformConfig(options.mode === 'local' ? { mode: 'local', issuerHost: '' } : { issuerHost: 'sso.example.com' })
  useProjects().list.value = options.list === undefined ? everyProject : options.list
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'projects', component: ProjectsPage },
      { path: '/projects/:project', name: 'dashboard', component },
      { path: '/projects/:project/findings', name: 'queue', component },
      { path: '/projects/:project/runs/:run', name: 'run', component },
      { path: '/projects/:project/settings', name: 'project-settings', component },
      { path: '/findings', name: 'findings', component },
      { path: '/upload', name: 'upload-chooser', component },
    ],
  })
  await router.push(options.path ?? '/')
  mounted = mount(ProjectsPage, { global: { plugins: [router] }, attachTo: document.body })
  await settle()
  return { wrapper: mounted, router }
}

const rows = (wrapper: VueWrapper) => wrapper.findAll('li h2 a').map(link => link.text())
const title = (wrapper: VueWrapper) => wrapper.find('h1').text()
const lead = (wrapper: VueWrapper) => wrapper.find('header p')
const tabs = (wrapper: VueWrapper) => wrapper.findAll('[role="tab"]')
const search = (wrapper: VueWrapper) => wrapper.find('input[type="search"]')
const button = (wrapper: VueWrapper, words: string) => wrapper.findAll('button').find(candidate => candidate.text() === words)
const alerts = (wrapper: VueWrapper, words: string) => wrapper.findAll('[role="alert"]').filter(alert => alert.text().includes(words))
const pictures = (wrapper: VueWrapper) => wrapper.findAll('li [role="img"]')
const failed = problem(500, 'internal', 'The platform failed.')

async function openMenu(wrapper: VueWrapper, name: string) {
  await wrapper.find(`button[aria-label="Actions for ${name}"]`).trigger('keydown', { key: 'Enter' })
  await settle()
}

const menuItem = (name: string) => [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find(item => item.textContent?.trim() === name)!

async function archivedTab(wrapper: VueWrapper) {
  await tabs(wrapper)[1]!.trigger('mousedown', { button: 0 })
  await settle()
}

// Holds the reads of parts back until the spec opens the gate.
function holdParts() {
  let open!: () => void
  parts.gate = new Promise<void>((resolve) => {
    open = resolve
  })
  return open
}

const said = () => vi.mocked(toast).mock.lastCall as unknown as [string, { action?: { label: string, onClick: () => void } }]
const dialog = () => document.body.querySelector('[role="dialog"]')
const question = () => document.body.querySelector('[role="alertdialog"]')
const cancelDialog = () => [...document.body.querySelectorAll<HTMLElement>('[role="dialog"] button')].find(found => found.textContent?.trim() === 'Cancel')!.click()

beforeEach(() => {
  parts.gate = undefined
  parts.failure = undefined
  parts.asked = []
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
  fake.answer('GET /v1/projects', { body: everyProject })
  fake.answer('GET /v1/stats/summary', { body: summary })
  fake.answer('GET /v1/stats/open', { body: open })
  fake.answer('GET /v1/stats/age', { body: age })
  fake.answer('GET /v1/stats/judgement-time', { body: judgement })
  fake.answer('GET /v1/stats/proposals', { body: { asOf, confirmed: 0, split: 0, pending: 0 } })
  fake.answer('GET /v1/attention', { body: { asOf, items: [] } })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  useSession().reset()
  useProjects().reset()
})

describe('projectsPage', () => {
  describe('the headline', () => {
    it('says how many findings wait across the active projects, and in how many, from the list', async () => {
      const { wrapper } = await page()

      expect(title(wrapper)).toBe('18 findings wait in 2 projects')
    })

    it('says one finding waits in one project', async () => {
      const { wrapper } = await page({ list: [listed('acme-web', 'Acme web', { undecided: 1 }), docs] })

      expect(title(wrapper)).toBe('1 finding waits in 1 project')
    })

    it('says nothing waits in the active projects while none has an undecided finding', async () => {
      const { wrapper } = await page({ list: [listed('acme-web', 'Acme web', { undecided: 0 }), docs, legacy] })

      expect(title(wrapper)).toBe('Nothing waits in your 2 projects')
    })

    it('says every project is archived, and counts none of their findings', async () => {
      const { wrapper } = await page({ list: [legacy] })

      expect(title(wrapper)).toBe('Every project is archived')
    })
  })

  describe('the sentence under it', () => {
    it('says the week\'s runs, what they did not read and the projects no run has reached', async () => {
      const { wrapper } = await page()

      expect(lead(wrapper).text()).toBe('41 runs came in the last 7 days. Two read less than they were given, and one project has had no run yet.')
      expect(fake.made('GET /v1/stats/summary')).toHaveLength(1)
    })

    it('draws no sentence while there is nothing to say', async () => {
      fake.answer('GET /v1/stats/summary', { body: { ...summary, runsLast7Days: { count: 0, withGap: 0, storedUnread: 0 } } })
      const { wrapper } = await page({ list: [payments] })

      expect(lead(wrapper).exists()).toBe(false)
    })

    it('says once that the summary did not load, keeps the rows and what the list alone says, and reads it again on Reload', async () => {
      fake.answer('GET /v1/stats/summary', failed)
      const { wrapper } = await page()

      expect(alerts(wrapper, 'The summary of every project did not load')).toHaveLength(1)
      expect(alerts(wrapper, 'did not load')).toHaveLength(1)
      expect(alerts(wrapper, 'did not load')[0]!.text()).toContain('The summary of every project did not load: The platform failed. Reload to try again.')
      expect(lead(wrapper).text()).toBe('One project has had no run yet.')
      expect(title(wrapper)).toBe('18 findings wait in 2 projects')
      expect(rows(wrapper)).toHaveLength(3)
      expect(wrapper.find('[data-week]').exists()).toBe(false)

      fake.answer('GET /v1/stats/summary', { body: summary })
      await alerts(wrapper, 'did not load')[0]!.find('button').trigger('click')
      await settle()

      expect(alerts(wrapper, 'did not load')).toEqual([])
      expect(lead(wrapper).text()).toContain('41 runs came in the last 7 days.')
    })
  })

  describe('the rows', () => {
    it('lists the active projects with the most undecided first, then by name, one with no run last among its equals', async () => {
      const list = [
        listed('b', 'Bravo', { undecided: 0 }),
        listed('a', 'Alpha', { undecided: 0, run: false }),
        listed('e', 'Echo', { undecided: 3 }),
        listed('d', 'Delta', { undecided: 9 }),
        listed('c', 'Charlie', { undecided: 3 }),
      ]
      const { wrapper } = await page({ list })

      expect(rows(wrapper)).toEqual(['Delta', 'Charlie', 'Echo', 'Bravo', 'Alpha'])
    })

    it('draws a small half circle on each row from one read of the figures by project', async () => {
      const { wrapper } = await page()

      expect(fake.made('GET /v1/stats/open').map(request => new URL(request.url).search)).toEqual(['?by=project'])
      expect(pictures(wrapper).map(picture => picture.attributes('aria-label'))).toEqual(['31 open findings: 12 undecided, 19 true', '14 open findings: 6 undecided, 8 true'])
    })

    it('keeps the rows and their counts when the figures of the half circles do not load, and says so once above them', async () => {
      fake.answer('GET /v1/stats/open', failed)
      const { wrapper } = await page()

      expect(alerts(wrapper, 'did not load')).toHaveLength(1)
      expect(alerts(wrapper, 'did not load')[0]!.text()).toContain('The findings by project did not load: The platform failed. Reload to try again.')
      expect(pictures(wrapper)).toEqual([])
      expect(wrapper.find('[data-waits]').text()).toContain('12 wait')
      expect(alerts(wrapper, 'did not load')[0]!.element.compareDocumentPosition(wrapper.find('li').element) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0)

      fake.answer('GET /v1/stats/open', { body: open })
      await alerts(wrapper, 'did not load')[0]!.find('button').trigger('click')
      await settle()

      expect(pictures(wrapper)).toHaveLength(2)
      expect(alerts(wrapper, 'did not load')).toEqual([])
    })

    it('marks what is still being read, for what waits for the whole page', async () => {
      platform.current = () => new Promise<Response>(() => {})
      const { wrapper } = await page()

      expect(wrapper.find('[data-loading]').exists()).toBe(true)
    })
  })

  describe('the tabs', () => {
    it('draws none while no project is archived', async () => {
      const { wrapper } = await page({ list: [payments, web] })

      expect(wrapper.find('[role="tablist"]').exists()).toBe(false)
      expect(wrapper.find('[role="tabpanel"]').exists()).toBe(false)
    })

    it('has Active and Archived with their counts once a project is, the active ones first', async () => {
      const { wrapper } = await page()

      expect(tabs(wrapper).map(tab => tab.text())).toEqual(['Active (3)', 'Archived (1)'])
      expect(tabs(wrapper).map(tab => tab.attributes('aria-selected'))).toEqual(['true', 'false'])
      expect(wrapper.find('[role="tablist"]').attributes('aria-label')).toBe('Projects')
      expect(wrapper.find('[role="tabpanel"]').attributes('aria-label')).toBe('Projects')
      expect(wrapper.find('[role="tabpanel"]').attributes('aria-labelledby')).toBeUndefined()
      expect(rows(wrapper)).toEqual(['Acme payments', 'Acme web', 'Acme docs'])
    })

    it('shows the archived projects on the Archived tab, by name, badged and with no half circle', async () => {
      const older = listed('acme-ancient', 'Acme ancient', { undecided: 0 }, { archivedAt: '2026-12-02T09:00:00Z' })
      const { wrapper } = await page({ list: [...everyProject, older] })

      await archivedTab(wrapper)

      expect(rows(wrapper)).toEqual(['Acme ancient', 'Acme legacy'])
      expect(wrapper.find('li [data-archived]').text()).toBe('archived')
      expect(pictures(wrapper)).toEqual([])
    })
  })

  describe('the search', () => {
    it('is not drawn for eight projects or fewer', async () => {
      const { wrapper } = await page({ list: nine.slice(0, 8) })

      expect(search(wrapper).exists()).toBe(false)
    })

    it('is named Search projects, and finds a project by its name, its slug or its repository, in the browser', async () => {
      const { wrapper } = await page({ list: nine })
      expect(search(wrapper).attributes('aria-label')).toBe('Search projects')

      await search(wrapper).setValue('PAYMENTS')
      expect(rows(wrapper)).toEqual(['Acme payments'])

      await search(wrapper).setValue('acme-web')
      expect(rows(wrapper)).toEqual(['Acme web'])

      await search(wrapper).setValue('code.example.com/acme/acme-docs')
      expect(rows(wrapper)).toEqual(['Acme docs'])
      expect(fake.made('GET /v1/projects')).toHaveLength(0)
    })

    it('searches the tab it is on, and keeps the words across the tabs', async () => {
      const { wrapper } = await page({ list: nine })
      await search(wrapper).setValue('legacy')
      expect(rows(wrapper)).toEqual([])

      await archivedTab(wrapper)

      expect(rows(wrapper)).toEqual(['Acme legacy'])
    })

    it('says no project matches the words, as the text they are, and empties them on Clear the search, which gives the field the focus', async () => {
      const { wrapper } = await page({ list: nine })

      await search(wrapper).setValue(`zz${String.fromCharCode(0x202E)}<b>`)

      const empty = wrapper.find('[data-slot="empty"]')
      expect(empty.text()).toContain('No project matches “zz<U+202E><b>”.')
      expect(empty.find('b').exists()).toBe(false)
      expect(empty.find('[data-shown-text]').exists()).toBe(true)
      expect(rows(wrapper)).toEqual([])

      const clear = empty.find('button')
      ;(clear.element as HTMLElement).focus()
      await clear.trigger('click')
      await settle()

      expect((search(wrapper).element as HTMLInputElement).value).toBe('')
      expect(rows(wrapper)).toHaveLength(8)
      expect(document.activeElement).toBe(search(wrapper).element)
    })
  })

  describe('while every project is archived', () => {
    const allArchived = [legacy, listed('acme-old', 'Acme old', {}, { archivedAt: '2026-12-02T09:00:00Z' })]

    it('says there is no active project on the Active tab, with Add a project for an admin, which opens the dialog', async () => {
      const { wrapper } = await page({ list: allArchived })

      const empty = wrapper.find('[data-slot="empty"]')
      expect(empty.text()).toContain('No active project.')
      expect(empty.findAll('button').map(found => found.text())).toEqual(['Add a project'])
      expect(tabs(wrapper).map(tab => tab.text())).toEqual(['Active (0)', 'Archived (2)'])

      await empty.find('button').trigger('click')
      await settle()

      expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('Add the project')
    })

    it('says the same, with no action, to anyone else', async () => {
      const { wrapper } = await page({ list: allArchived, me: viewer })

      const empty = wrapper.find('[data-slot="empty"]')
      expect(empty.text()).toContain('No active project.')
      expect(empty.find('button').exists()).toBe(false)
    })
  })

  describe('under the list', () => {
    it('says what else needs a person across projects, with the findings nobody decided for 14 days from the summary', async () => {
      const { wrapper } = await page()

      const attention = wrapper.find('section[aria-label="What else needs a person"]')
      expect(attention.findAll('li').map(line => line.find('span').text())).toEqual(['4 have had no decision for 14 days, of 9 shown that long'])
      expect(attention.find('a').attributes('href')).toBe('/findings?q=status:open+judgement:undecided+age:15-')
      expect(attention.find('a').text()).toBe('Judge them')
    })

    it('says how the judging goes across projects, the week from the one read of the summary', async () => {
      const { wrapper } = await page()

      expect(wrapper.find('[data-week]').text()).toBe('77 judged in the last 7 days, 2 minutes each at the median.')
      expect(wrapper.findAll('h2').map(heading => heading.text())).toContain('How the judging goes')
      expect(wrapper.findAll('h3').map(heading => heading.text())).toEqual(['How long they have waited', 'How soon a first judgement comes'])
      expect(fake.made('GET /v1/stats/summary')).toHaveLength(1)
    })

    it('says no run came to any project in each graph, with the upload, while none did', async () => {
      fake.answer('GET /v1/stats/judgement-time', { body: { asOf, minimum: 5, weeks: [{ weekStart: '2026-11-30', judged: 0, belowMinimum: true }] } })
      const { wrapper } = await page({ list: [docs] })

      expect(wrapper.findAll('[data-slot="empty"]').map(empty => empty.text())).toEqual(['No run yet in any project.Upload a result', 'No run yet in any project.Upload a result'])
    })
  })

  describe('the menu of a row', () => {
    it('opens the alert dialog on Archive…, archives on Archive with a toast that offers Undo, and reads the figures again', async () => {
      fake.answer('POST /v1/projects/acme-web/archive', { body: { ...web, archivedAt: '2026-12-08T09:00:00Z' } })
      const { wrapper } = await page()
      await openMenu(wrapper, 'Acme web')

      menuItem('Archive…').click()
      await settle()

      const dialog = document.body.querySelector('[role="alertdialog"]')!
      expect(dialog.textContent).toContain('Archive Acme web?')
      expect(fake.made('POST /v1/projects/acme-web/archive')).toHaveLength(0)

      fake.answer('GET /v1/projects', { body: [payments, { ...web, archivedAt: '2026-12-08T09:00:00Z' }, docs, legacy] })
      ;[...dialog.querySelectorAll('button')].find(found => found.textContent?.trim() === 'Archive')!.click()
      await settle()

      expect(fake.made('POST /v1/projects/acme-web/archive')).toHaveLength(1)
      expect(document.body.querySelector('[role="alertdialog"]')).toBeNull()
      expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('Archived Acme web.')
      expect(tabs(wrapper).map(tab => tab.text())).toEqual(['Active (2)', 'Archived (2)'])
      expect(rows(wrapper)).toEqual(['Acme payments', 'Acme docs'])
      expect(title(wrapper)).toBe('12 findings wait in 1 project')
      expect(fake.made('GET /v1/stats/summary')).toHaveLength(2)
      expect(fake.made('GET /v1/stats/open')).toHaveLength(2)
      expect(fake.made('GET /v1/attention')).toHaveLength(2)
      expect(fake.made('GET /v1/stats/age')).toHaveLength(2)
    })

    it('does not archive on Cancel, and gives the focus back to the project\'s menu button', async () => {
      const { wrapper } = await page()
      await openMenu(wrapper, 'Acme web')
      menuItem('Archive…').click()
      await settle()

      ;[...document.body.querySelectorAll<HTMLElement>('[role="alertdialog"] button')].find(found => found.textContent?.trim() === 'Cancel')!.click()
      await settle()

      await vi.waitFor(() => expect(document.body.querySelector('[role="alertdialog"]')).toBeNull())
      expect(fake.made('POST /v1/projects/acme-web/archive')).toHaveLength(0)
      expect(document.activeElement?.getAttribute('aria-label')).toBe('Actions for Acme web')
    })

    it.each([
      ['the search', nine, () => document.querySelector('input[type="search"]')],
      ['the title, where there is no search', everyProject, () => document.querySelector('h1')],
    ])('gives the focus to %s when the archived project has left the list', async (_, list, held) => {
      fake.answer('POST /v1/projects/acme-web/archive', { body: { ...web, archivedAt: '2026-12-08T09:00:00Z' } })
      const { wrapper } = await page({ list })
      await openMenu(wrapper, 'Acme web')
      menuItem('Archive…').click()
      await settle()
      fake.answer('GET /v1/projects', { body: list.map(project => project.slug === 'acme-web' ? { ...web, archivedAt: '2026-12-08T09:00:00Z' } : project) })

      ;[...document.body.querySelectorAll<HTMLElement>('[role="alertdialog"] button')].find(found => found.textContent?.trim() === 'Archive')!.click()
      await settle()
      await vi.waitFor(() => expect(document.body.querySelector('[role="alertdialog"]')).toBeNull())

      expect(document.activeElement).toBe(held())
    })

    it('restores an archived project at once on Restore, and follows it to the list, which has no tab left', async () => {
      fake.answer('POST /v1/projects/acme-legacy/restore', { body: { ...legacy, archivedAt: undefined } })
      const { wrapper } = await page()
      await archivedTab(wrapper)
      await openMenu(wrapper, 'Acme legacy')

      fake.answer('GET /v1/projects', { body: [payments, web, docs, { ...legacy, archivedAt: undefined, archivedBy: undefined }] })
      menuItem('Restore').click()
      await settle()

      expect(fake.made('POST /v1/projects/acme-legacy/restore')).toHaveLength(1)
      expect(toast).toHaveBeenLastCalledWith('Restored Acme legacy.', expect.anything())
      expect(tabs(wrapper)).toEqual([])
      expect(rows(wrapper)).toContain('Acme legacy')
      expect(document.activeElement?.getAttribute('aria-label')).toBe('Actions for Acme legacy')
    })

    it('gives the focus to the title when the restored row leaves the Archived tab, which holds others', async () => {
      const older = listed('acme-ancient', 'Acme ancient', {}, { archivedAt: '2026-12-02T09:00:00Z' })
      fake.answer('POST /v1/projects/acme-legacy/restore', { body: { ...legacy, archivedAt: undefined } })
      const { wrapper } = await page({ list: [...everyProject, older] })
      await archivedTab(wrapper)
      await openMenu(wrapper, 'Acme legacy')

      fake.answer('GET /v1/projects', { body: [payments, web, docs, { ...legacy, archivedAt: undefined, archivedBy: undefined }, older] })
      menuItem('Restore').click()
      await settle()

      expect(rows(wrapper)).toEqual(['Acme ancient'])
      expect(document.activeElement).toBe(wrapper.find('h1').element)
    })

    it('says the title of a restore the platform refused, as the text it is, and keeps the focus on the row\'s menu button', async () => {
      fake.answer('POST /v1/projects/acme-legacy/restore', problem(403, 'authz.denied', `Your role${String.fromCharCode(0x202E)} cannot do this.`))
      const { wrapper } = await page()
      await archivedTab(wrapper)
      await openMenu(wrapper, 'Acme legacy')

      menuItem('Restore').click()
      await settle()

      const refusal = alerts(wrapper, 'cannot do this')[0]!
      expect(refusal.text()).toBe('Your role<U+202E> cannot do this.')
      expect(refusal.find('[data-shown-text]').exists()).toBe(true)
      await vi.waitFor(() => expect(document.activeElement?.getAttribute('aria-label')).toBe('Actions for Acme legacy'))
    })
  })

  describe('the add dialog', () => {
    it('opens on Add a project, and the address says so', async () => {
      const { wrapper, router } = await page()

      await button(wrapper, 'Add a project')!.trigger('click')
      await settle()

      expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('Add a project')
      expect(router.currentRoute.value.hash).toBe('#add-project')
    })

    it('draws no Add a project for anyone else', async () => {
      const { wrapper } = await page({ me: viewer })

      expect(wrapper.text()).not.toContain('Add a project')
    })

    it('opens at once for an admin who comes by #add-project, and once closed leaves the address clean and the focus on Add a project', async () => {
      const { wrapper, router } = await page({ path: '/#add-project' })

      expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()

      cancelDialog()
      await settle()

      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(router.currentRoute.value.fullPath).toBe('/')
      expect(document.activeElement).toBe(button(wrapper, 'Add a project')!.element)
    })

    it('does not open for anyone else', async () => {
      await page({ me: viewer, path: '/#add-project' })

      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    })

    it('leaves the list as the shell holds it when a project is added, which the dialog has read again', async () => {
      const added = listed('acme-new', 'Acme new')
      fake.answer('POST /v1/projects', { status: 201, body: added })
      fake.answer('GET /v1/projects', { body: [...everyProject, added] })
      const { wrapper, router } = await page({ path: '/#add-project' })
      const input = document.body.querySelector<HTMLInputElement>('#add-repository')!
      input.value = added.repository
      input.dispatchEvent(new Event('input', { bubbles: true }))
      await settle()

      document.body.querySelector('[role="dialog"] form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await settle()

      expect(router.currentRoute.value.fullPath).toBe('/projects/acme-new')
      expect(useProjects().list.value?.map(project => project.slug)).toContain('acme-new')
      // The focus is the dashboard's to place.
      expect(document.activeElement).not.toBe(button(wrapper, 'Add a project')!.element)
    })
  })

  describe('with no project', () => {
    it('draws the first run, which an admin adds the first project from, and no dialog beside its form', async () => {
      const { wrapper } = await page({ list: [], path: '/#add-project' })

      expect(title(wrapper)).toBe('No project yet')
      expect(wrapper.find('form').exists()).toBe(true)
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(wrapper.find('p[data-first-run-foot]').text()).toBe('Reads results of quorum 0.18.0 to 0.22.x · your sign-in: sso.example.com')
      expect(wrapper.find('[data-week]').exists()).toBe(false)
    })

    it('says in the local mode that the sign-in is a one-time code', async () => {
      const { wrapper } = await page({ list: [], mode: 'local' })

      expect(wrapper.find('p[data-first-run-foot]').text()).toBe('Reads results of quorum 0.18.0 to 0.22.x · your sign-in: a one-time code on this machine')
    })

    it('tells anyone but an admin that an admin adds the first repository', async () => {
      const { wrapper } = await page({ list: [], me: viewer })

      expect(title(wrapper)).toBe('No project yet')
      expect(wrapper.text()).toContain('An admin adds the first repository.')
      expect(wrapper.find('form').exists()).toBe(false)
    })

    it('stays the first run, with its first step done, until the move to the new dashboard is made: the page never says 0 projects', async () => {
      const added = listed('acme-payments', 'payments', { run: false, undecided: 0, open: 0 })
      fake.answer('POST /v1/projects', { status: 201, body: added })
      const { wrapper, router } = await page({ list: [] })
      await wrapper.find('#first-repository').setValue('https://code.example.com/acme/payments')
      fake.answer('GET /v1/projects', { body: [added] })
      // The dashboard's chunk may take a while to load: the move waits, and what is drawn meanwhile is read.
      let release: () => void = () => undefined
      const held = new Promise<void>((resolve) => { release = resolve })
      router.beforeEach(async (to) => {
        if (to.name === 'dashboard') {
          await held
        }
      })

      await wrapper.find('form').trigger('submit')
      await settle()

      expect(useProjects().list.value?.map(project => project.slug)).toEqual(['acme-payments'])
      expect(router.currentRoute.value.fullPath).toBe('/')
      expect(title(wrapper)).toBe('No project yet')
      expect(wrapper.findAll('li')[0]!.text()).toContain('done')
      expect(wrapper.find('header').exists()).toBe(false)

      release()
      await settle()
      expect(router.currentRoute.value.fullPath).toBe('/projects/acme-payments')
    })
  })

  describe('when a part read on demand does not load', () => {
    const failure = new Error('Failed to fetch dynamically imported module: /assets/part.js')
    const failedWords = (what: string) => `${what} did not load: ${failure.message}. Reload to try again.`

    it('reads neither the first run nor a dialog until one is needed', async () => {
      await page()

      expect(parts.asked).toEqual([])
    })

    it('says the first steps did not load under the page\'s title, and draws them once Reload has read them', async () => {
      parts.failure = failure
      const { wrapper } = await page({ list: [] })

      expect(title(wrapper)).toBe('Projects')
      expect(wrapper.get('[role="alert"] p').text()).toBe(failedWords('The first steps'))

      parts.failure = undefined
      await wrapper.get('[role="alert"] button').trigger('click')
      await settle()

      expect(title(wrapper)).toBe('No project yet')
      expect(parts.asked).toEqual(['first run', 'first run'])
    })

    it('says it is loading the first steps once that has taken 300 ms, under the page\'s title', async () => {
      vi.useFakeTimers()
      try {
        const open = holdParts()
        const { wrapper } = await page({ list: [] })
        expect(title(wrapper)).toBe('Projects')
        expect(wrapper.text()).not.toContain('Loading')

        await vi.advanceTimersByTimeAsync(300)

        expect(wrapper.get('[role="status"]').text()).toBe('Loading the first steps…')
        expect(wrapper.find('[data-loading]').exists()).toBe(true)
        open()
        await settle()
        expect(title(wrapper)).toBe('No project yet')
        expect(wrapper.find('[data-loading]').exists()).toBe(false)
      } finally {
        vi.useRealTimers()
      }
    })

    it('says the add dialog did not load, leaves the address clean, gives the focus back to the button, and asks again on the next click', async () => {
      const open = holdParts()
      parts.failure = failure
      const { wrapper, router } = await page()
      const add = button(wrapper, 'Add a project')!
      ;(add.element as HTMLElement).focus()
      await add.trigger('click')
      await settle()
      expect(router.currentRoute.value.hash).toBe('#add-project')
      ;(add.element as HTMLElement).blur()

      open()
      await settle()

      expect(said()[0]).toBe(failedWords('The dialog'))
      expect(said()[1].action!.label).toBe('Reload')
      expect(dialog()).toBeNull()
      expect(router.currentRoute.value.fullPath).toBe('/')
      expect(document.activeElement).toBe(add.element)

      parts.failure = undefined
      await add.trigger('click')
      await settle()

      expect(dialog()?.textContent).toContain('Add a project')
      expect(router.currentRoute.value.hash).toBe('#add-project')
      expect(parts.asked).toEqual(['add', 'add'])
    })

    it('opens the add dialog that #add-project asked for once the toast\'s Reload has read it, and gives Add a project the focus when it closes', async () => {
      parts.failure = failure
      const { wrapper, router } = await page({ path: '/#add-project' })
      expect(router.currentRoute.value.fullPath).toBe('/')

      // The toast's Reload holds the focus when it is pressed, and goes with its toast.
      const toasted = document.body.appendChild(document.createElement('div'))
      toasted.setAttribute('data-sonner-toast', '')
      toasted.appendChild(document.createElement('button')).focus()
      parts.failure = undefined
      said()[1].action!.onClick()
      await settle()
      toasted.remove()

      expect(dialog()?.textContent).toContain('Add a project')
      expect(router.currentRoute.value.hash).toBe('#add-project')

      cancelDialog()
      await settle()

      expect(document.activeElement).toBe(button(wrapper, 'Add a project')!.element)
    })

    it('opens nothing and says nothing when the person has left the page while the add dialog loaded', async () => {
      const open = holdParts()
      parts.failure = failure
      const { wrapper } = await page({ path: '/#add-project' })

      wrapper.unmount()
      mounted = undefined
      open()
      await settle()

      expect(dialog()).toBeNull()
      expect(toast).not.toHaveBeenCalled()
    })

    it('opens nothing and says nothing when the right to add is lost while the dialog loads and its load then fails', async () => {
      const open = holdParts()
      parts.failure = failure
      await page({ path: '/#add-project' })

      useSession().me.value = viewer
      await settle()
      open()
      await settle()

      expect(dialog()).toBeNull()
      expect(toast).not.toHaveBeenCalled()
    })

    it('says nothing more when the right to add is lost while a toast\'s Reload reads the add dialog', async () => {
      parts.failure = failure
      await page({ path: '/#add-project' })
      const reload = said()[1].action!.onClick
      vi.mocked(toast).mockClear()
      const open = holdParts()
      reload()

      useSession().me.value = viewer
      await settle()
      open()
      await settle()

      expect(parts.asked).toEqual(['add', 'add'])
      expect(toast).not.toHaveBeenCalled()
    })

    it('opens nothing when the address stops asking for the dialog while it loads', async () => {
      const open = holdParts()
      const { router } = await page({ path: '/#add-project' })

      await router.push('/')
      open()
      await settle()

      expect(dialog()).toBeNull()
      expect(router.currentRoute.value.fullPath).toBe('/')
    })

    it('says the archive dialog did not load, gives the focus back to the row\'s menu button, and asks again', async () => {
      const open = holdParts()
      parts.failure = failure
      const { wrapper } = await page()
      const actions = () => wrapper.find('button[aria-label="Actions for Acme web"]').element as HTMLElement
      await openMenu(wrapper, 'Acme web')
      menuItem('Archive…').click()
      await settle()
      await vi.waitFor(() => expect(document.activeElement).toBe(actions()))
      actions().blur()

      open()
      await settle()

      expect(said()[0]).toBe(failedWords('The dialog'))
      expect(question()).toBeNull()
      expect(document.activeElement).toBe(actions())

      parts.failure = undefined
      await openMenu(wrapper, 'Acme web')
      menuItem('Archive…').click()
      await settle()

      expect(question()?.textContent).toContain('Archive Acme web?')
      expect(parts.asked).toEqual(['archive', 'archive'])
    })

    it('opens no question and says nothing when the person has left the page while its dialog loaded', async () => {
      const open = holdParts()
      parts.failure = failure
      const { wrapper } = await page()
      await openMenu(wrapper, 'Acme web')
      menuItem('Archive…').click()
      await settle()

      wrapper.unmount()
      mounted = undefined
      open()
      await settle()

      expect(question()).toBeNull()
      expect(toast).not.toHaveBeenCalled()
    })

    it('opens no question when the right to archive is lost while its dialog loads', async () => {
      const open = holdParts()
      const { wrapper } = await page()
      await openMenu(wrapper, 'Acme web')
      menuItem('Archive…').click()
      await settle()

      useSession().me.value = viewer
      await settle()
      open()
      await settle()

      expect(question()).toBeNull()
    })
  })

  describe('while the list is not there', () => {
    it('says it did not load, with a Reload, and draws no action of an admin', async () => {
      useProjects().failure.value = 'Something went wrong on the platform\'s side.'
      const { wrapper } = await page({ list: null })

      expect(title(wrapper)).toBe('Projects')
      expect(wrapper.find('[role="alert"] p').text()).toBe('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(wrapper.find('[role="alert"] button').text()).toBe('Reload')
      expect(wrapper.text()).not.toContain('Add a project')
      expect(wrapper.find('ul').exists()).toBe(false)
    })

    it('draws no action either when a list that was shown has failed to load again', async () => {
      useProjects().failure.value = 'Something went wrong on the platform\'s side.'
      const { wrapper } = await page()

      expect(wrapper.text()).not.toContain('Add a project')
      expect(rows(wrapper)).toEqual([])
    })

    it('draws a skeleton after 300 ms while it loads, never an empty state', async () => {
      vi.useFakeTimers()
      try {
        const { wrapper } = await page({ list: null })
        expect(wrapper.find('[data-slot="skeleton"]').exists()).toBe(false)

        await vi.advanceTimersByTimeAsync(300)

        expect(wrapper.find('[data-slot="skeleton"]').exists()).toBe(true)
        expect(wrapper.find('[data-slot="empty"]').exists()).toBe(false)
        expect(title(wrapper)).toBe('Projects')
      } finally {
        vi.useRealTimers()
      }
    })
  })

  describe('its first draw', () => {
    const summaryRead = '/v1/stats/summary'
    const openRead = '/v1/stats/open'

    // Holds back the answers to the paths, each until the spec releases it.
    function hold(...paths: string[]) {
      const gates = new Map(paths.map((path) => {
        let release!: () => void
        const gate = new Promise<void>((resolve) => {
          release = resolve
        })
        return [path, { gate, release }]
      }))
      platform.current = async (request) => {
        await gates.get(new URL(request.url).pathname)?.gate
        return fake.fetch(request)
      }
      return async (path: string) => {
        gates.get(path)!.release()
        await settle()
      }
    }

    const attentionPart = (wrapper: VueWrapper) => wrapper.find('section[aria-label="What else needs a person"]')

    it.each([
      [summaryRead, openRead],
      [openRead, summaryRead],
    ])('waits for both figures, %s first, and draws the head, the rows and what is under them together', async (first, second) => {
      const release = hold(summaryRead, openRead)
      const { wrapper } = await page()
      const drawsNothingOfThem = () => {
        expect(title(wrapper)).toBe('Projects')
        expect(lead(wrapper).exists()).toBe(false)
        expect(button(wrapper, 'Add a project')).toBeUndefined()
        expect(tabs(wrapper)).toEqual([])
        expect(rows(wrapper)).toEqual([])
        expect(attentionPart(wrapper).exists()).toBe(false)
        expect(wrapper.find('[data-loading]').exists()).toBe(true)
        // What the router waits on before it goes back to a place in the page.
        expect(wrapper.find('[data-draw-pending]').exists()).toBe(true)
      }
      drawsNothingOfThem()

      await release(first)
      drawsNothingOfThem()

      await release(second)
      expect(title(wrapper)).toBe('18 findings wait in 2 projects')
      expect(lead(wrapper).text()).toContain('41 runs came in the last 7 days.')
      expect(button(wrapper, 'Add a project')).toBeDefined()
      expect(tabs(wrapper)).toHaveLength(2)
      expect(rows(wrapper)).toHaveLength(3)
      expect(pictures(wrapper)).toHaveLength(2)
      expect(attentionPart(wrapper).exists()).toBe(true)
      expect(wrapper.find('[data-loading]').exists()).toBe(false)
      expect(wrapper.find('[data-draw-pending]').exists()).toBe(false)
    })

    it.each([
      ['the summary', summaryRead, openRead],
      ['the figures by project', openRead, summaryRead],
    ])('draws the rows once %s has failed and the other figure is there', async (_, failing, other) => {
      fake.answer(`GET ${failing}`, failed)
      const release = hold(summaryRead, openRead)
      const { wrapper } = await page()

      await release(failing)
      expect(rows(wrapper)).toEqual([])

      await release(other)
      expect(rows(wrapper)).toHaveLength(3)
      expect(alerts(wrapper, 'did not load')).toHaveLength(1)
    })

    it('draws what it has after 300 ms, a figure still on its way, and adds that one once it comes', async () => {
      vi.useFakeTimers()
      try {
        const release = hold(openRead)
        const { wrapper } = await page()
        await vi.advanceTimersByTimeAsync(299)
        expect(rows(wrapper)).toEqual([])
        expect(title(wrapper)).toBe('Projects')

        await vi.advanceTimersByTimeAsync(1)

        expect(title(wrapper)).toBe('18 findings wait in 2 projects')
        expect(rows(wrapper)).toHaveLength(3)
        expect(pictures(wrapper)).toEqual([])
        // Drawn, though a figure is still read: the two marks part here.
        expect(wrapper.find('[data-draw-pending]').exists()).toBe(false)
        expect(wrapper.find('[data-loading]').exists()).toBe(true)

        await release(openRead)
        expect(pictures(wrapper)).toHaveLength(2)
      } finally {
        vi.useRealTimers()
      }
    })

    it('draws a list that comes after those 300 ms at once, a figure still on its way', async () => {
      vi.useFakeTimers()
      try {
        hold(openRead)
        const { wrapper } = await page({ list: null })
        await vi.advanceTimersByTimeAsync(300)

        useProjects().list.value = everyProject
        await settle()

        expect(wrapper.find('[data-slot="skeleton"]').exists()).toBe(false)
        expect(rows(wrapper)).toHaveLength(3)
      } finally {
        vi.useRealTimers()
      }
    })

    it('opens the dialog #add-project asks for once the page is drawn, so that Add a project is there to take the focus back', async () => {
      const release = hold(openRead)
      const { wrapper } = await page({ path: '/#add-project' })
      expect(dialog()).toBeNull()

      await release(openRead)
      expect(dialog()).not.toBeNull()

      cancelDialog()
      await settle()
      expect(document.activeElement).toBe(button(wrapper, 'Add a project')!.element)
    })

    it('waits for no figure where no row is to be drawn: the first run, and a list that did not load', async () => {
      hold(summaryRead, openRead)
      const { wrapper } = await page({ list: [] })
      expect(title(wrapper)).toBe('No project yet')
      wrapper.unmount()

      useProjects().failure.value = 'Something went wrong on the platform\'s side.'
      const again = await page({ list: null })
      expect(alerts(again.wrapper, 'Projects did not load')).toHaveLength(1)
    })

    it('keeps what is drawn while a figure that failed is read again on Reload', async () => {
      fake.answer(`GET ${openRead}`, failed)
      const { wrapper } = await page()
      hold(openRead)

      await alerts(wrapper, 'did not load')[0]!.find('button').trigger('click')
      await settle()

      expect(title(wrapper)).toBe('18 findings wait in 2 projects')
      expect(rows(wrapper)).toHaveLength(3)
    })

    it('keeps what is drawn while the figures are read again after an archive', async () => {
      fake.answer('POST /v1/projects/acme-web/archive', { body: { ...web, archivedAt: '2026-12-08T09:00:00Z' } })
      // A figure that failed is read again with the others, and is neither there nor failed while it is.
      fake.answer(`GET ${summaryRead}`, failed)
      const { wrapper } = await page()
      await openMenu(wrapper, 'Acme web')
      menuItem('Archive…').click()
      await settle()
      fake.answer('GET /v1/projects', { body: [payments, { ...web, archivedAt: '2026-12-08T09:00:00Z' }, docs, legacy] })
      hold(summaryRead, openRead)

      ;[...document.body.querySelectorAll<HTMLElement>('[role="alertdialog"] button')].find(found => found.textContent?.trim() === 'Archive')!.click()
      await settle()

      expect(title(wrapper)).toBe('12 findings wait in 1 project')
      expect(rows(wrapper)).toEqual(['Acme payments', 'Acme docs'])
    })
  })
})
