import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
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
})

describe('projectTable, as the overview\'s card', () => {
  it('has the columns Project, Last run, Open, Undecided and Oldest undecided', () => {
    expect(table().findAll('thead th').map(header => header.text())).toEqual(['Project', 'Last run', 'Open', 'Undecided', 'Oldest undecided'])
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
