import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useSession } from '~/composables/useSession'
import { projectColumns } from '~/lib/words/overview'
import ProjectTable from './ProjectTable.vue'

type Project = components['schemas']['Project']

const hours = 3_600_000
const days = 24 * hours
const ago = (ms: number) => new Date(Date.now() - ms).toISOString()
const queue = (slug: string, q: string) => ({ project: slug, q })

function project(slug: string, undecided: number, extra: Partial<Project> = {}, lastRun?: components['schemas']['ProjectLastRun'], oldest?: number): Project {
  return {
    slug,
    name: slug,
    repository: `https://code.example.com/acme/${slug}`,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    counts: {
      open: { count: undecided * 2, filter: queue(slug, 'status:open judgement:all') },
      undecided: { count: undecided, filter: queue(slug, 'status:open judgement:undecided') },
      oldestUndecidedDays: oldest,
      lastRun,
    },
    ...extra,
  }
}

const projects: Project[] = [
  project('acme-payments', 12, {}, { number: 16, receivedAt: ago(2 * hours), status: 'read', gaps: 0 }, 41),
  project('acme-web', 6, {}, { number: 31, receivedAt: ago(26 * hours), status: 'read', gaps: 0 }, 104),
  project('acme-api', 4, {}, { number: 9, receivedAt: ago(3 * days), status: 'read', gaps: 2 }, 52),
  project('acme-docs', 0),
]

const mounted: VueWrapper[] = []

const page = { render: () => null }
function router() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: page },
      { path: '/projects/:project', name: 'dashboard', component: page },
      { path: '/projects/:project/findings', name: 'queue', component: page },
      { path: '/projects/:project/settings', name: 'project-settings', component: page },
    ],
  })
}

function table(list: Project[] = projects, props: { limit?: number, variant?: 'overview' | 'list' } = {}) {
  const wrapper = mount(ProjectTable, { props: { projects: list, variant: 'overview', ...props }, global: { plugins: [router()] }, attachTo: document.body })
  mounted.push(wrapper)
  return wrapper
}

const cells = (wrapper: VueWrapper) => wrapper.findAll('tbody tr').map(row => row.findAll('th, td').map(cell => cell.text()))

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  useSession().reset()
})

describe('projectTable, as the overview\'s card', () => {
  it('has the columns Project, Last run, Open, Undecided and Oldest undecided', () => {
    expect(table().findAll('thead th').map(header => header.text())).toEqual(['Project', 'Last run', 'Open', 'Undecided', 'Oldest undecided'])
    expect(table().findAll('thead th').every(header => header.classes().includes('uppercase'))).toBe(true)
  })

  it('says each project\'s last run, its counts and how long its oldest undecided finding has waited', () => {
    expect(cells(table())).toEqual([
      ['acme-payments', '#16 · 2h ago · no gap', '24', '12', '41 days'],
      ['acme-web', '#31 · yesterday · no gap', '12', '6', '104 days'],
      ['acme-api', '#9 · 3 days ago · 2 gaps', '8', '4', '52 days'],
      ['acme-docs', 'awaiting first run', '—', '—', '—'],
    ])
  })

  it('draws a last run\'s time as a time, which holds its date', () => {
    const [time] = table().findAll('time')

    expect(time!.text()).toBe('2h ago')
    expect(time!.attributes('title')).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}/)
  })

  it('stacks under 640 pixels, each cell labelled by its column\'s word and the name its row\'s header', () => {
    const wrapper = table()
    const [row] = wrapper.findAll('tbody tr')

    expect(wrapper.find('table').classes()).toContain('qp-stack')
    expect(row!.find('th').attributes('scope')).toBe('row')
    expect(row!.find('th a').text()).toBe('acme-payments')
    expect(row!.findAll('td').map(cell => cell.attributes('data-label'))).toEqual([projectColumns.lastRun, projectColumns.open, projectColumns.undecided, projectColumns.oldest])
    expect(row!.findAll('td').map(cell => cell.attributes('data-label'))).toEqual(['Last run', 'Open', 'Undecided', 'Oldest undecided'])
  })

  it('says a run stored and not read, and one refused when read, as they are, and a dash where nothing is undecided', () => {
    const list = [
      project('acme-a', 0, {}, { number: 14, receivedAt: ago(2 * hours), status: 'stored-unread' }),
      project('acme-b', 0, {}, { number: 3, receivedAt: ago(2 * hours), status: 'refused' }),
    ]

    expect(cells(table(list))).toEqual([
      ['acme-a', '#14 · 2h ago · stored, not read', '0', '0', '—'],
      ['acme-b', '#3 · 2h ago · refused when read', '0', '0', '—'],
    ])
  })

  it('groups the counts in threes', () => {
    const [row] = cells(table([project('acme-big', 1204, {}, { number: 1, receivedAt: ago(hours), status: 'read', gaps: 0 }, 1)]))

    expect(row!.slice(2)).toEqual(['2,408', '1,204', '1 day'])
  })

  it('puts the projects with the most undecided findings first, then by name', () => {
    const list = [project('acme-d', 1), project('acme-b', 5), project('acme-c', 5), project('acme-a', 1), project('acme-e', 9)]

    expect(cells(table(list)).map(row => row[0])).toEqual(['acme-e', 'acme-b', 'acme-c', 'acme-a', 'acme-d'])
  })

  it('keeps the eight with the most undecided, when it is given that limit, and every project without one', () => {
    const list = Array.from({ length: 10 }, (_, index) => project(`acme-${index}`, index))

    expect(cells(table(list, { limit: 8 })).map(row => row[0])).toEqual(['acme-9', 'acme-8', 'acme-7', 'acme-6', 'acme-5', 'acme-4', 'acme-3', 'acme-2'])
    expect(cells(table(list))).toHaveLength(10)
  })

  it('links a name to the project\'s dashboard', () => {
    const links = table().findAll('tbody tr').map(row => row.find('th a').attributes('href'))

    expect(links).toEqual(['/projects/acme-payments', '/projects/acme-web', '/projects/acme-api', '/projects/acme-docs'])
  })

  it('links a count to the queue the platform says lists it, and a count of nothing to none', () => {
    const wrapper = table([project('acme-a', 3, {}, { number: 1, receivedAt: ago(hours), status: 'read', gaps: 0 }, 5), project('acme-b', 0, {}, { number: 1, receivedAt: ago(hours), status: 'read', gaps: 0 })])
    const [first, second] = wrapper.findAll('tbody tr')
    const q = (href: string | undefined) => new URL(href ?? '', 'https://example.com').searchParams.get('q')

    expect(first!.findAll('th, td')[2]!.find('a').attributes('href')).toContain('/projects/acme-a/findings')
    expect(first!.findAll('th, td').slice(2, 4).map(cell => q(cell.find('a').attributes('href')))).toEqual(['status:open judgement:all', 'status:open judgement:undecided'])
    expect(second!.findAll('th, td').slice(2, 4).map(cell => cell.find('a').exists())).toEqual([false, false])
  })

  it('draws a name a person wrote, and a hidden character in it, as text', () => {
    const name = `acme${String.fromCharCode(0x202E)}<b>x</b>`
    const wrapper = table([project('acme', 1, { name })])

    expect(wrapper.find('th a').text()).toBe('acme<U+202E><b>x</b>')
    expect(wrapper.find('th a b').exists()).toBe(false)
    expect(wrapper.find('th a [data-shown-text]').exists()).toBe(true)
  })

  it('draws a count it was not given as nothing known, never as zero', () => {
    const [row] = cells(table([{ ...project('acme', 0), counts: undefined }]))

    expect(row).toEqual(['acme', 'awaiting first run', '—', '—', '—'])
  })
})

describe('projectTable, as the projects page\'s list', () => {
  const person = (permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role: 'admin', permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
  const admin = person(['projects.read', 'projects.manage'])
  const legacy: Project = { ...project('acme-legacy', 2, {}, { number: 58, receivedAt: ago(40 * days), status: 'read', gaps: 0 }, 9), archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }
  const rows = [projects[0]!, projects[3]!]

  const list = (given: Project[] = rows) => table(given, { variant: 'list' })
  const menu = () => [...document.body.querySelectorAll('[role="menu"] [role="menuitem"]')].map(item => item.textContent?.trim())

  async function openMenu(wrapper: VueWrapper, index = 0) {
    await wrapper.findAll('tbody tr')[index]!.find('button[aria-haspopup="menu"]').trigger('keydown', { key: 'Enter' })
    await flushPromises()
  }

  it('has the columns Project, Repository, Last run, Open and Undecided, and one for the row menu that only a screen reader reads', () => {
    const headers = list().findAll('thead th')

    expect(headers.map(header => header.text())).toEqual(['Project', 'Repository', 'Last run', 'Open', 'Undecided', 'Actions'])
    expect(headers.at(-1)!.find('.sr-only').text()).toBe('Actions')
  })

  it('keeps the order it is given, and says each project\'s name with its slug under it, its repository, its last run and its counts', () => {
    expect(cells(list([projects[3]!, projects[0]!]))).toEqual([
      ['acme-docsacme-docs', 'code.example.com/acme/acme-docs', 'awaiting first run', '—', '—', ''],
      ['acme-paymentsacme-payments', 'code.example.com/acme/acme-payments', '#16 · 2h ago · no gap', '24', '12', ''],
    ])
  })

  it('draws the slug under a name in mono, and links the name to the dashboard', () => {
    const [row] = list().findAll('tbody tr')

    expect(row!.find('th a').attributes('href')).toBe('/projects/acme-payments')
    expect(row!.find('th span.font-mono').text()).toBe('acme-payments')
  })

  it('links the repository built from its validated parts, with its host shown, and says one it cannot link as the text it is', () => {
    const wrapper = list([project('acme-web', 1), { ...project('acme-odd', 1), repository: 'http://code.example.com/acme/odd' }])
    const [linked, odd] = wrapper.findAll('tbody tr').map(row => row.findAll('td')[0]!)

    expect(linked!.find('a').attributes('href')).toBe('https://code.example.com/acme/acme-web')
    expect(linked!.find('a').attributes('rel')).toBe('noopener noreferrer')
    expect(linked!.find('a').attributes('referrerpolicy')).toBe('no-referrer')
    expect(linked!.find('a').text()).toBe('code.example.com/acme/acme-web')
    expect(odd!.find('a').exists()).toBe(false)
    expect(odd!.text()).toBe('http://code.example.com/acme/odd')
    expect(odd!.find('[data-shown-text]').exists()).toBe(true)
  })

  it('breaks a repository after a slash and never inside a word, and keeps its whole address as the link\'s name', () => {
    const link = list([project('acme-web', 1)]).find('tbody td a')

    expect(link.text()).toBe('code.example.com/acme/acme-web')
    expect(link.findAll('wbr')).toHaveLength(2)
    expect(link.html()).toMatch(/code\.example\.com\/<\/span><wbr>.*acme\/<\/span><wbr>.*acme-web<\/span>/)
  })

  it('draws the repository link in the link colour with no underline until it is hovered, as the mockup does', () => {
    const link = list([project('acme-web', 1)]).find('tbody td a')

    expect(link.classes().join(' ')).not.toMatch(/underline/)
  })

  it('draws a name and the counts in the text colour, which stay links', () => {
    const row = list().find('tbody tr')
    const links = row.findAll('a').filter(link => link.attributes('href')?.includes('/findings') || link.attributes('href') === '/projects/acme-payments')

    expect(links).toHaveLength(3)
    for (const link of links) {
      expect(link.classes()).toContain('text-foreground')
    }
  })

  it('sets the column heads in small capitals, which the words do not spell', () => {
    const heads = list().findAll('thead th')

    expect(heads.map(head => head.text())).toEqual(['Project', 'Repository', 'Last run', 'Open', 'Undecided', 'Actions'])
    for (const head of heads) {
      expect(head.classes()).toContain('uppercase')
      expect(head.classes()).toContain('text-muted-foreground')
    }
    expect(list().find('tbody th').classes()).not.toContain('uppercase')
  })

  it('marks an archived project with a badge beside its name', () => {
    const [active, archived] = list([projects[0]!, legacy]).findAll('tbody tr')

    expect(active!.find('th').text()).toBe('acme-paymentsacme-payments')
    expect(archived!.find('th').text()).toBe('acme-legacyarchivedacme-legacy')
  })

  it('draws every text a person wrote as the text it is', () => {
    const name = `acme${String.fromCharCode(0x202E)}<b>x</b>`
    const wrapper = list([{ ...project('acme', 1), name, repository: `https://code.example.com/ac${String.fromCharCode(0x202E)}me/x` }])

    expect(wrapper.find('th a').text()).toBe('acme<U+202E><b>x</b>')
    expect(wrapper.find('th a b').exists()).toBe(false)
    expect(wrapper.findAll('tbody td')[0]!.text()).toBe('https://code.example.com/ac<U+202E>me/x')
    expect(wrapper.find('button[aria-haspopup="menu"]').attributes('aria-label')).toBe('Actions for acme<U+202E><b>x</b>')
  })

  it('stacks under 640 pixels with each cell labelled by its column\'s word', () => {
    const [row] = list().findAll('tbody tr')

    expect(row!.findAll('td').map(cell => cell.attributes('data-label'))).toEqual(['Repository', 'Last run', 'Open', 'Undecided', undefined])
  })

  it('names each row\'s menu button by its project, as a target of 24 pixels at least', () => {
    const buttons = list().findAll('tbody button[aria-haspopup="menu"]')

    expect(buttons.map(button => button.attributes('aria-label'))).toEqual(['Actions for acme-payments', 'Actions for acme-docs'])
    expect(buttons[0]!.classes()).toContain('size-8')
  })

  it('offers an admin Open, Settings and Archive… on an active project', async () => {
    useSession().me.value = admin
    const wrapper = list()

    await openMenu(wrapper)

    expect(menu()).toEqual(['Open', 'Settings', 'Archive…'])
    expect([...document.body.querySelectorAll('[role="menu"] a')].map(link => link.getAttribute('href'))).toEqual(['/projects/acme-payments', '/projects/acme-payments/settings'])
  })

  it('offers an admin Restore, and no Archive…, on an archived project', async () => {
    useSession().me.value = admin
    const wrapper = list([legacy])

    await openMenu(wrapper)

    expect(menu()).toEqual(['Open', 'Settings', 'Restore'])
  })

  it('offers anyone else Open and Settings alone', async () => {
    useSession().me.value = person(['projects.read'])
    const wrapper = list()

    await openMenu(wrapper)

    expect(menu()).toEqual(['Open', 'Settings'])
  })

  it('says which project Archive… and Restore are asked of, and leaves the asking to the page', async () => {
    useSession().me.value = admin
    const wrapper = list([projects[0]!, legacy])

    await openMenu(wrapper)
    ;(document.body.querySelectorAll('[role="menuitem"]')[2] as HTMLElement).click()
    await flushPromises()
    await openMenu(wrapper, 1)
    ;(document.body.querySelectorAll('[role="menuitem"]')[2] as HTMLElement).click()
    await flushPromises()

    expect(wrapper.emitted('archive')).toEqual([[projects[0]]])
    expect(wrapper.emitted('restore')).toEqual([[legacy]])
  })
})
