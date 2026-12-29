import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import OverviewPage from './OverviewPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Project = components['schemas']['Project']
type Summary = components['schemas']['OrgSummary']
type Me = components['schemas']['Me']

const hours = 3_600_000
const everywhere = (q: string) => ({ q })

const summary: Summary = {
  asOf: new Date(2026, 11, 7, 14, 2).toISOString(),
  projects: 4,
  open: { count: 51, filter: everywhere('status:open judgement:all') },
  undecided: { count: 22, filter: everywhere('status:open judgement:undecided') },
  suppressed: 0,
  judgedLast7Days: 17,
  medianDecisionMs: 68_000,
  noDecisionAfter14Days: { count: 16, of: 47, filter: everywhere('status:open judgement:undecided age:14-'), ofFilter: everywhere('status:all judgement:all age:14-') },
  runsLast7Days: { count: 11, withGap: 2, storedUnread: 1 },
}

function listed(slug: string, undecided: number, withRun = true): Project {
  return {
    slug,
    name: slug,
    repository: `https://code.example.com/acme/${slug}`,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    counts: {
      open: { count: undecided * 2, filter: { project: slug, q: 'status:open judgement:all' } },
      undecided: { count: undecided, filter: { project: slug, q: 'status:open judgement:undecided' } },
      oldestUndecidedDays: undecided > 0 ? 41 : undefined,
      lastRun: withRun ? { number: 16, receivedAt: new Date(Date.now() - 2 * hours).toISOString(), status: 'read', gaps: 0 } : undefined,
    },
  }
}

const person = (role: string, permissions: string[]): Me => ({ issuerHost: 'sso.example.com', mode: 'oidc', name: 'Ada', projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const }, permissions, role, subject: 'ada' })
const admin = person('admin', ['projects.read', 'projects.manage', 'runs.read', 'findings.read', 'runs.upload', 'decisions.write'])
const viewer = person('viewer', ['projects.read', 'runs.read', 'findings.read'])

const asOf = '2026-12-07T14:02:00'
const counted = (count: number, slug: string, q: string) => ({ count, filter: { project: slug, q } })
function group(slug: string, [undecided, yes, no]: number[]) {
  return {
    key: slug,
    label: slug,
    open: counted(undecided! + yes! + no!, slug, 'status:open judgement:all'),
    undecided: counted(undecided!, slug, 'status:open judgement:undecided'),
    true: counted(yes!, slug, 'status:open judgement:true'),
    notExploitable: counted(0, slug, 'status:open judgement:not-exploitable'),
    false: counted(no!, slug, 'status:open judgement:false'),
    unreviewed: counted(0, slug, 'status:open list:unreviewed'),
  }
}
const open = { asOf, by: 'project', groups: [group('acme-payments', [12, 8, 4]), group('acme-web', [6, 4, 4])] }
const age = { asOf, dueDates: 'none', bins: [{ key: '0-7', fromDays: 0, toDays: 7, undecided: { count: 6, filter: { q: 'status:open judgement:undecided age:0-7' } } }, { key: '91-', fromDays: 91, undecided: { count: 1, filter: { q: 'status:open judgement:undecided age:91-' } } }] }
const judgement = { asOf, minimum: 5, weeks: [{ weekStart: '2026-11-30', judged: 17, medianMs: 100_800_000, p90Ms: 777_600_000, belowMinimum: false }] }
const attention = { asOf, items: [
  { kind: 'undecided-old', project: { slug: 'acme-payments', name: 'acme-payments' }, count: 8, filter: { project: 'acme-payments', q: 'status:open judgement:undecided age:31-' } },
  { kind: 'run-refused', project: { slug: 'acme-web', name: 'acme-web' }, run: 4, reason: 'The result is not valid.' },
] }

const proposals = { asOf, confirmed: 12, split: 3, pending: 2 }

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined
let router: ReturnType<typeof createRouter>

function answerAll() {
  fake.answer('GET /v1/stats/summary', { body: summary })
  fake.answer('GET /v1/stats/open', { body: open })
  fake.answer('GET /v1/stats/age', { body: age })
  fake.answer('GET /v1/stats/judgement-time', { body: judgement })
  fake.answer('GET /v1/attention', { body: attention })
  fake.answer('GET /v1/stats/proposals', { body: proposals })
}

async function page(options: { me?: Me, list?: Project[], routes?: string[], mode?: 'oidc' | 'local' } = {}) {
  useSession().me.value = options.me ?? admin
  useSession().config.value = { version: '0.2.0', mode: options.mode ?? 'oidc', issuerHost: options.mode === 'local' ? '' : 'sso.example.com', quorum: { first: '0.18.0', last: '0.22.0' }, cspReportOnly: false, roles: [] }
  useProjects().list.value = options.list ?? [listed('acme-payments', 12), listed('acme-web', 6)]
  const component = { render: () => null }
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'overview', component },
      { path: '/projects/:project', name: 'dashboard', component },
      { path: '/projects/:project/findings', name: 'queue', component },
      { path: '/projects/:project/runs/:run', name: 'run', component },
      { path: '/upload', name: 'upload-chooser', component },
      ...(options.routes ?? []).map(name => ({ path: `/${name}`, name, component })),
    ],
  })
  await router.push('/')
  mounted = mount(OverviewPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const queryOf = (href: string | undefined) => new URL(href ?? '', 'https://example.com').searchParams

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  answerAll()
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  useSession().reset()
  useProjects().reset()
})

describe('overviewPage', () => {
  it('titles the page and says how many projects its figures are of, and when they were read', async () => {
    const wrapper = await page()

    expect(wrapper.find('h1').text()).toBe('Overview')
    expect(wrapper.find('header p').text()).toBe('4 projects · as of 14:02')
  })

  it('keeps the head\'s parts 16 pixels apart across, as the design does, and 12 below', async () => {
    const wrapper = await page()

    expect(wrapper.find('header').classes()).toEqual(expect.arrayContaining(['gap-x-4', 'gap-y-3']))
    expect(wrapper.find('header').classes()).not.toContain('gap-x-6')
  })

  it('draws the four tiles from the summary: their values and their lines', async () => {
    const wrapper = await page()
    const tiles = wrapper.findAll('[data-tile]')

    expect(tiles).toHaveLength(4)
    expect(tiles.map(tile => tile.text().replaceAll(/\s+/g, ' ').trim())).toEqual([
      'Undecided 22 of 51 open findings',
      'Judged, last 7 days 17 median 1m08s to decide',
      'No decision after 14 days 16 of 47 shown 14 days or more',
      'Runs, last 7 days 11 2 with a gap · 1 stored, not read',
    ])
    expect(fake.made('GET /v1/stats/summary')).toHaveLength(1)
  })

  it('says on the undecided tile how many of the open findings are suppressed, when any is, in the dashboard\'s words', async () => {
    fake.answer('GET /v1/stats/summary', { body: { ...summary, suppressed: 3 } })
    const wrapper = await page({ routes: ['findings'] })
    const tile = wrapper.find('[data-tile]')

    expect(tile.text().replaceAll(/\s+/g, ' ').trim()).toBe('Undecided 22 of 51 open findings · 3 suppressed Open the findings')
    expect(tile.attributes('aria-label')).toBe('Undecided: 22, of 51 open findings · 3 suppressed, Open the findings')
  })

  it('leaves the runs line out when no run had a gap or was stored unread, and says no decision was timed', async () => {
    fake.answer('GET /v1/stats/summary', { body: { ...summary, medianDecisionMs: undefined, runsLast7Days: { count: 3, withGap: 0, storedUnread: 0 } } })
    const tiles = (await page()).findAll('[data-tile]')

    expect(tiles[1]!.text()).toContain('no decision timed yet')
    expect(tiles[3]!.text().replaceAll(/\s+/g, ' ').trim()).toBe('Runs, last 7 days 3')
  })

  it('draws the counts across projects as text while the router has no findings route', async () => {
    const wrapper = await page()

    expect(wrapper.findAll('[data-tile]').map(tile => tile.element.localName)).toEqual(['div', 'div', 'div', 'div'])
    expect(wrapper.find('[data-tile]').text()).not.toContain('Open the findings')
  })

  it('opens the undecided findings from the first tile and the stale ones from the third, once the router has findings', async () => {
    const wrapper = await page({ routes: ['findings'] })
    const tiles = wrapper.findAll('[data-tile]')

    expect(tiles[0]!.attributes('href')).toMatch(/^\/findings\?/)
    expect(queryOf(tiles[0]!.attributes('href')).get('q')).toBe('status:open judgement:undecided')
    expect(tiles[0]!.attributes('aria-label')).toBe('Undecided: 22, of 51 open findings, Open the findings')
    expect(tiles[0]!.text()).toContain('Open the findings')
    expect(queryOf(tiles[2]!.attributes('href')).get('q')).toBe('status:open judgement:undecided age:14-')
    expect(tiles[1]!.element.localName).toBe('div')
    expect(tiles[3]!.element.localName).toBe('div')
  })

  it('draws a tile whose count is nothing as text, with no link and no words of one', async () => {
    fake.answer('GET /v1/stats/summary', { body: { ...summary, undecided: { ...summary.undecided, count: 0 }, noDecisionAfter14Days: { ...summary.noDecisionAfter14Days, count: 0 } } })
    const tiles = (await page({ routes: ['findings'] })).findAll('[data-tile]')

    expect(tiles.map(tile => tile.element.localName)).toEqual(['div', 'div', 'div', 'div'])
    expect(tiles[0]!.attributes('aria-label')).toBeUndefined()
    expect(tiles[0]!.text()).not.toContain('Open the findings')
    expect(tiles[2]!.text()).toContain('0')
  })

  it('says none was shown 14 days or more, not of 0, when the stale tile is of nothing', async () => {
    fake.answer('GET /v1/stats/summary', { body: { ...summary, noDecisionAfter14Days: { ...summary.noDecisionAfter14Days, count: 0, of: 0 } } })
    const tiles = (await page({ routes: ['findings'] })).findAll('[data-tile]')

    expect(tiles[2]!.text().replaceAll(/\s+/g, ' ')).toContain('none shown 14 days or more')
    expect(tiles[2]!.text()).not.toContain('of 0')
  })

  it('reads the open findings by project, the ages and the time to a judgement of every project, and what needs attention of them all', async () => {
    const wrapper = await page()

    const open = queryOf(fake.made('GET /v1/stats/open')[0]!.url)
    expect([open.get('by'), open.has('project')]).toEqual(['project', false])
    expect(queryOf(fake.made('GET /v1/stats/age')[0]!.url).has('project')).toBe(false)
    expect(queryOf(fake.made('GET /v1/stats/judgement-time')[0]!.url).has('project')).toBe(false)
    expect(queryOf(fake.made('GET /v1/attention')[0]!.url).has('project')).toBe(false)
    expect(queryOf(fake.made('GET /v1/stats/proposals')[0]!.url).has('project')).toBe(false)
    expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual([
      'Open findings by judgement, per project',
      'How long they have waited',
      'How soon a first judgement comes',
      'What else needs a person',
      'Projects',
    ])
  })

  it('names the projects section by its heading\'s own words, and never by a reference to the heading', async () => {
    const wrapper = await page()
    const section = wrapper.findAll('section').find(candidate => candidate.find('h2').text() === 'Projects')!

    expect(section.attributes('aria-label')).toBe('Projects')
    expect(section.attributes('aria-labelledby')).toBeUndefined()
  })

  it('names the project on each line of what needs attention, and opens it', async () => {
    const wrapper = await page()
    const card = wrapper.findAll('section').find(section => section.find('h2').text() === 'What else needs a person')!
    const items = card.findAll('li')

    expect(items.map(item => item.find('span').text())).toEqual([
      '8 undecided findings older than 30 days in acme-payments',
      'Run #4 of acme-web was refused when read: The result is not valid.',
    ])
    expect(items[1]!.find('a').attributes('href')).toBe('/projects/acme-web/runs/4')
  })

  describe('the proposals\' measure', () => {
    const under = (wrapper: VueWrapper) => wrapper.findAll('section').find(section => section.find('h2').text() === 'What else needs a person')!.element.nextElementSibling

    it('says under what else needs a person how many of the proposals decided were confirmed, how many split and how many wait', async () => {
      const wrapper = await page()

      expect(under(wrapper)?.textContent).toBe('Proposals: 12 of 15 decided were confirmed, 3 split, 2 waiting')
      expect(under(wrapper)?.tagName).toBe('P')
    })

    it('says none was decided yet when only waiting proposals are there', async () => {
      fake.answer('GET /v1/stats/proposals', { body: { asOf, confirmed: 0, split: 0, pending: 2 } })
      const wrapper = await page()

      expect(under(wrapper)?.textContent).toBe('Proposals: none decided yet, 2 waiting')
    })

    it('draws no line when the platform made no proposal', async () => {
      fake.answer('GET /v1/stats/proposals', { body: { asOf, confirmed: 0, split: 0, pending: 0 } })
      const wrapper = await page()

      expect(wrapper.text()).not.toContain('Proposals:')
      expect(under(wrapper)).toBeNull()
    })

    it('fails alone, in the line\'s place, and reads again on Reload', async () => {
      fake.answer('GET /v1/stats/proposals', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      const wrapper = await page()

      expect(wrapper.text()).toContain('The proposals measure did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(wrapper.findAll('[data-tile]')[0]!.text()).toContain('22')
      fake.answer('GET /v1/stats/proposals', { body: proposals })
      await under(wrapper)!.querySelector('button')!.click()
      await flushPromises()

      expect(fake.made('GET /v1/stats/proposals')).toHaveLength(2)
      expect(under(wrapper)?.textContent).toBe('Proposals: 12 of 15 decided were confirmed, 3 split, 2 waiting')
    })
  })

  it('draws the projects card: its title, its rows from the shell\'s list, and no list of its own', async () => {
    const wrapper = await page()
    const card = wrapper.findAll('section').find(section => section.find('h2').text() === 'Projects')!

    expect(card.findAll('thead th').map(header => header.text())).toEqual(['Project', 'Last run', 'Open', 'Undecided', 'Oldest undecided'])
    expect(card.findAll('tbody tr').map(row => row.find('th').text())).toEqual(['acme-payments', 'acme-web'])
    expect(fake.made('GET /v1/projects')).toHaveLength(0)
  })

  it('shows the eight projects with the most undecided findings', async () => {
    const list = Array.from({ length: 10 }, (_, index) => listed(`acme-${index}`, index))
    const wrapper = await page({ list })

    expect(wrapper.findAll('tbody tr').filter(row => row.find('th a[href^="/projects/"]').exists())).toHaveLength(8)
  })

  it('links to all projects once the projects page has its route, and not before', async () => {
    expect((await page()).text()).not.toContain('All projects')
    mounted?.unmount()

    const wrapper = await page({ routes: ['projects'] })
    expect(wrapper.find('a[href="/projects"]').text()).toBe('All projects')
  })

  it('draws no button to add a project before the projects page has its route', async () => {
    expect((await page()).text()).not.toContain('Add a project')
  })

  it('offers an admin Add a project, which opens the dialog on the projects page, and anyone else nothing of the kind', async () => {
    const wrapper = await page({ routes: ['projects'] })
    const add = wrapper.findAll('a').find(link => link.text() === 'Add a project')!

    expect(add.attributes('href')).toBe('/projects#add-project')
    mounted?.unmount()

    expect((await page({ me: viewer, routes: ['projects'] })).text()).not.toContain('Add a project')
  })

  it('lists and counts the projects that take results alone: an archived project is in the switcher and the projects page, not here', async () => {
    const legacy = { ...listed('acme-legacy', 30), archivedAt: '2026-12-02T09:00:00Z' }
    const wrapper = await page({ list: [listed('acme-payments', 12), legacy, listed('acme-web', 6)] })
    const card = wrapper.findAll('section').find(section => section.find('h2').text() === 'Projects')!

    expect(card.findAll('tbody tr').map(row => row.find('th').text())).toEqual(['acme-payments', 'acme-web'])
  })

  it('draws no projects card, and no welcome, while every project is archived', async () => {
    const legacy = { ...listed('acme-legacy', 30), archivedAt: '2026-12-02T09:00:00Z' }
    const wrapper = await page({ list: [legacy] })

    expect(wrapper.findAll('section').find(section => section.find('h2').text() === 'Projects')).toBeUndefined()
    expect(wrapper.text()).not.toContain('Welcome')
    expect(wrapper.text()).toContain('Overview')
  })

  describe('with projects and no run', () => {
    const none = [listed('acme-web', 0, false), listed('acme-docs', 0, false)]

    beforeEach(() => {
      fake.answer('GET /v1/stats/summary', { body: { ...summary, projects: 2, open: { count: 0 }, undecided: { count: 0 }, judgedLast7Days: 0, medianDecisionMs: undefined, noDecisionAfter14Days: { count: 0, of: 0 }, runsLast7Days: { count: 0, withGap: 0, storedUnread: 0 } } })
      fake.answer('GET /v1/stats/open', { body: { asOf, by: 'project', groups: [] } })
      fake.answer('GET /v1/stats/judgement-time', { body: { asOf, minimum: 5, weeks: [{ weekStart: '2026-11-30', judged: 0, belowMinimum: true }] } })
      fake.answer('GET /v1/attention', { body: { asOf, items: [] } })
    })

    it('reads a dash in each tile', async () => {
      const wrapper = await page({ list: none })

      expect(wrapper.findAll('[data-tile]').map(tile => tile.text().replaceAll(/\s+/g, ' ').trim())).toEqual([
        'Undecided —',
        'Judged, last 7 days —',
        'No decision after 14 days —',
        'Runs, last 7 days —',
      ])
    })

    it('says no run came to any project in each chart, with the upload, and never says this project', async () => {
      const wrapper = await page({ list: none })
      const empties = wrapper.findAll('[data-slot="empty"]')

      expect(empties.map(empty => empty.text())).toEqual(Array.from({ length: 3 }).fill('No run yet in any project.Upload a result'))
      expect(empties.map(empty => empty.find('a').attributes('href'))).toEqual(['/upload', '/upload', '/upload'])
      expect(wrapper.text()).not.toContain('this project')
      expect(wrapper.find('[role="figure"]').exists()).toBe(false)
    })

    it('offers no upload to a person who may not upload', async () => {
      const wrapper = await page({ list: none, me: viewer })

      expect(wrapper.findAll('[data-slot="empty"]')).toHaveLength(3)
      expect(wrapper.find('[data-slot="empty"] a').exists()).toBe(false)
    })

    it('lists the projects as awaiting their first run', async () => {
      const wrapper = await page({ list: none })

      expect(wrapper.findAll('tbody tr').map(row => row.findAll('th, td').map(cell => cell.text()))).toEqual([
        ['acme-docs', 'awaiting first run', '—', '—', '—'],
        ['acme-web', 'awaiting first run', '—', '—', '—'],
      ])
    })
  })

  describe('a card that does not load', () => {
    it('says once, in the tiles\' place, that the summary did not load, never a zero, and draws the rest', async () => {
      fake.answer('GET /v1/stats/summary', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      const wrapper = await page()
      const alerts = wrapper.findAll('[role="alert"]').filter(alert => alert.text().includes('The summary of every project did not load'))

      expect(wrapper.findAll('[data-tile]')).toHaveLength(0)
      expect(alerts).toHaveLength(1)
      expect(alerts[0]!.text()).toContain('The summary of every project did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(wrapper.find('header p').exists()).toBe(false)
      expect(wrapper.find('[role="figure"]').exists()).toBe(true)
    })

    it('reads the summary again on Reload', async () => {
      fake.answer('GET /v1/stats/summary', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      const wrapper = await page()
      fake.answer('GET /v1/stats/summary', { body: summary })

      await wrapper.find('[role="alert"] button').trigger('click')
      await flushPromises()

      expect(fake.made('GET /v1/stats/summary')).toHaveLength(2)
      expect(wrapper.findAll('[data-tile]')[0]!.text()).toContain('22')
    })

    it('fails the age graph alone', async () => {
      fake.answer('GET /v1/stats/age', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      const wrapper = await page()

      expect(wrapper.text()).toContain('The age of undecided findings did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(wrapper.findAll('[data-tile]')[0]!.text()).toContain('22')
      expect(wrapper.text()).toContain('Open findings by judgement, per project')
    })
  })

  describe('with no project', () => {
    it('draws the first run, which an admin adds the first project from', async () => {
      const wrapper = await page({ list: [] })

      expect(wrapper.find('h1').text()).toBe('Welcome to quorum-platform')
      expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Add a repository', 'Send a first result', 'Read and triage'])
      expect(wrapper.find('p[data-first-run-foot]').text()).toBe('Reads results of quorum 0.18.0 to 0.22.x · your sign-in: sso.example.com')
      expect(wrapper.find('[data-tile]').exists()).toBe(false)
    })

    it('says in the local mode that the sign-in is a one-time code', async () => {
      const wrapper = await page({ list: [], mode: 'local' })

      expect(wrapper.find('p[data-first-run-foot]').text()).toBe('Reads results of quorum 0.18.0 to 0.22.x · your sign-in: a one-time code on this machine')
    })

    it('asks an admin to add the first repository, to a person who is not one', async () => {
      const wrapper = await page({ list: [], me: viewer })

      expect(wrapper.find('h1').text()).toBe('Welcome. No project yet: an admin adds the first repository.')
    })

    it('says the list did not load, as the first run does, when the shell\'s load failed', async () => {
      useProjects().failure.value = 'Something went wrong on the platform\'s side.'
      const wrapper = await page({ list: [] })
      useProjects().list.value = null
      await flushPromises()

      expect(wrapper.text()).toContain('Something went wrong on the platform\'s side.')
      expect(wrapper.find('[data-tile]').exists()).toBe(false)
    })

    it('stays the first run, with its first step Done, until the move to the new dashboard is made: the overview never reads 0 projects', async () => {
      const added = { ...listed('acme-payments', 0, false), name: 'payments' }
      fake.answer('GET /v1/stats/summary', { body: { ...summary, projects: 0 } })
      fake.answer('POST /v1/projects', { status: 201, body: added })
      const wrapper = await page({ list: [] })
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
      await flushPromises()

      expect(useProjects().list.value?.map(project => project.slug)).toEqual(['acme-payments'])
      expect(router.currentRoute.value.fullPath).toBe('/')
      expect(wrapper.text()).toContain('Welcome to quorum-platform')
      expect(wrapper.findAll('li')[0]!.text()).toContain('Done')
      expect(wrapper.text()).not.toContain('0 projects')
      expect(wrapper.find('header p').exists()).toBe(false)

      release()
      await flushPromises()
      expect(router.currentRoute.value.fullPath).toBe('/projects/acme-payments')
    })
  })
})
