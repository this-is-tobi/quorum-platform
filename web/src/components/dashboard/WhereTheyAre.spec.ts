import type { VueWrapper } from '@vue/test-utils'
import type { GroupCounts } from '~/test/open'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useStats } from '~/composables/useStats'
import { openGroup } from '~/test/open'
import { fakePlatform, problem } from '~/test/platform'
import StateBar from '../StateBar.vue'
import WhereTheyAre from './WhereTheyAre.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Row = components['schemas']['FindingRow']
type Group = components['schemas']['OpenGroup']

const findingsPath = 'GET /v1/projects/acme-payments/findings'
const openPath = 'GET /v1/stats/open'

function row(number: number, file: string, line: number, judgement: Row['judgement']['value'] = 'undecided'): Partial<Row> {
  return { number, file, line, judgement: { value: judgement } }
}

const rows = [
  row(1, 'src/refunds/handler.ts', 91),
  row(2, 'src/refunds/handler.ts', 48),
  row(3, 'src/refunds/limits.ts', 17, 'true'),
  row(4, 'src/orders/total.ts', 64, 'false'),
  row(5, 'Dockerfile', 0, 'not-exploitable'),
]

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []
let total: GroupCounts
let folders: { groups: Group[], folders: number }

function openAnswer(request: Request) {
  const by = new URL(request.url).searchParams.get('by')!
  const of = by === 'folder' ? folders : { groups: [] }
  return { asOf: '2026-12-07T14:02:00Z', by, total: openGroup('acme-payments', total), ...of }
}

async function part() {
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component },
      { path: '/projects/:project/findings', name: 'queue', component },
      { path: '/projects/:project/findings/:finding', name: 'finding', component },
    ],
  })
  await router.push('/')
  const Page = defineComponent(() => {
    const open = useStats('/v1/stats/open', () => ({ by: 'profile' as const, project: 'acme-payments' }))
    return () => h(WhereTheyAre, { project: 'acme-payments', open })
  })
  const wrapper = mount(Page, { global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

const askedOfFindings = () => fake.made(findingsPath).map(request => Object.fromEntries(new URL(request.url).searchParams))
const readByFolder = () => fake.made(openPath).filter(request => new URL(request.url).searchParams.get('by') === 'folder')
const mapOf = (wrapper: VueWrapper) => wrapper.findAll('[data-map] section').map(folder => [folder.get('h3').text(), folder.findAll('li').map(file => [file.get('[data-file]').text(), file.findAll('a').map(link => link.text())])])
const barRows = (wrapper: VueWrapper) => wrapper.findAll('[data-folder]')

beforeEach(() => {
  fake = fakePlatform()
  total = { undecided: 2, true: 1, notExploitable: 1, false: 1 }
  folders = { groups: [], folders: 0 }
  // The open figures answer by what is asked: the profiles with the total, or the folders.
  platform.current = async (request) => {
    if (new URL(request.url).pathname === '/v1/stats/open') {
      fake.answer(openPath, { body: openAnswer(request) })
    }
    return fake.fetch(request)
  }
  fake.answer(findingsPath, { body: { rows, shown: rows.length, total: rows.length } })
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('whereTheyAre', () => {
  it('lists the findings that have a seat by folder and file, the folders with most undecided first', async () => {
    const wrapper = await part()

    expect(wrapper.get('h2').text()).toBe('Where they are')
    // Open, judged or not, and neither suppressed nor discarded: the queue's default for what it is not asked.
    expect(askedOfFindings()).toEqual([{ q: 'status:open judgement:all', sort: 'file', limit: '200' }])
    expect(mapOf(wrapper)).toEqual([
      ['src/refunds/', [['handler.ts', ['48', '91']], ['limits.ts', ['17']]]],
      ['./', [['Dockerfile', ['#5']]]],
      ['src/orders/', [['total.ts', ['64']]]],
    ])
    expect(wrapper.text()).toContain('Each number is a line the panel cited.')
    expect(readByFolder()).toEqual([])
  })

  it('makes each line a link to its finding, named by what it shows and told apart by more than its colour', async () => {
    const link = (await part()).findAll('[data-map] a')

    expect(link[0]!.attributes('href')).toBe('/projects/acme-payments/findings/2')
    expect(link[0]!.attributes('aria-label')).toBe('48 in handler.ts: finding #2, undecided')
    expect(link[0]!.attributes('title')).toBe('undecided')
    expect(link.map(a => a.classes().filter(name => name.startsWith('qp-pill-')))).toEqual([['qp-pill-undecided'], ['qp-pill-undecided'], ['qp-pill-true'], ['qp-pill-not-exploitable'], ['qp-pill-false']])
  })

  it('reads the next page while there is one, so that 174 seats draw a whole map', async () => {
    total = { undecided: 174, suppressed: 60 }
    const first = Array.from({ length: 100 }, (_, at) => row(at + 1, 'src/a.ts', at + 1))
    const second = Array.from({ length: 74 }, (_, at) => row(at + 101, 'src/b.ts', at + 1))
    fake.answer(findingsPath, () => fake.made(findingsPath).length === 1
      ? { body: { rows: first, shown: 174, total: 234, next: 'page-2' } }
      : { body: { rows: second, shown: 174, total: 234 } })

    const wrapper = await part()

    expect(askedOfFindings().map(asked => asked.cursor)).toEqual([undefined, 'page-2'])
    expect(wrapper.findAll('[data-map] a')).toHaveLength(174)
    expect(barRows(wrapper)).toHaveLength(0)
  })

  it('says that the list did not load when a later page of it fails, and never draws the first as the whole', async () => {
    total = { undecided: 174 }
    const first = Array.from({ length: 100 }, (_, at) => row(at + 1, 'src/a.ts', at + 1))
    fake.answer(findingsPath, () => fake.made(findingsPath).length === 1
      ? { body: { rows: first, shown: 174, total: 174, next: 'page-2' } }
      : problem(500, 'internal', 'The platform failed.'))

    const wrapper = await part()

    expect(wrapper.get('[role="alert"]').text()).toContain('The findings by file did not load: The platform failed. Reload to try again.')
    expect(wrapper.find('[data-map]').exists()).toBe(false)
  })

  it('draws the folders as bars past what a page seats, and reads no list of findings', async () => {
    total = { undecided: 100, true: 75 }
    folders = { folders: 42, groups: [openGroup('apps/checkout', { undecided: 61, true: 19, false: 60 }, 'folder:apps/checkout'), openGroup('.', { undecided: 1, false: 1 }, 'folder:.')] }

    const wrapper = await part()

    expect(readByFolder()).toHaveLength(1)
    expect(new URL(readByFolder()[0]!.url).searchParams.get('project')).toBe('acme-payments')
    expect(askedOfFindings()).toEqual([])
    expect(barRows(wrapper).map(folder => [folder.get('[data-name]').text(), folder.get('[data-waiting]').text()])).toEqual([['apps/checkout/', '61 of 140 wait'], ['./', '1 of 2 waits']])
    const bars = wrapper.findAllComponents(StateBar)
    expect(bars.map(bar => [bar.props('max'), bar.props('counts').undecided])).toEqual([[140, 61], [140, 1]])
    expect(bars[0]!.props('label')).toBe('apps/checkout/: 61 undecided, 19 true, 60 false')
    expect(wrapper.text()).toContain('The 2 folders of 42 with the most to judge. A folder opens its findings.')
  })

  it('says a folder\'s suppressed findings, and holds the bar\'s place in a folder that has only those', async () => {
    total = { undecided: 200, suppressed: 7 }
    folders = { folders: 2, groups: [openGroup('apps', { undecided: 200, suppressed: 5 }, 'folder:apps'), openGroup('old', { suppressed: 2 }, 'folder:old')] }

    const rows = barRows(await part())

    expect(rows.map(folder => folder.get('[data-waiting]').text())).toEqual(['200 of 205 wait, 5 suppressed', '0 of 2 wait, 2 suppressed'])
    // The second draws no bar: without its cell the figure would take the bar's column.
    expect(rows.map(folder => [folder.findAll('[data-bar]').length, folder.findAll('[role="img"]').length])).toEqual([[1, 1], [1, 0]])
  })

  it('opens a folder\'s findings from its name, and the ones that wait from their count', async () => {
    total = { undecided: 200 }
    folders = { folders: 1, groups: [openGroup('apps/checkout', { undecided: 61, true: 19 }, 'folder:apps/checkout')] }

    const folder = barRows(await part())[0]!
    const asked = (selector: string) => new URL(folder.get(selector).attributes('href')!, 'https://example.com').searchParams.get('q')

    expect(asked('[data-name] a')).toBe('status:open judgement:all suppression:all folder:apps/checkout')
    expect(asked('a[data-waiting]')).toBe('status:open judgement:undecided folder:apps/checkout')
    // The figure alone does not say whose it is: its link's name holds what it shows, then the folder.
    expect(folder.get('a[data-waiting]').attributes('aria-label')).toBe('61 of 80 wait, folder apps/checkout/')
    expect(folder.get('a[data-waiting]').text()).toBe('61 of 80 wait')
  })

  it('names no count that is not a link', async () => {
    total = { undecided: 200 }
    folders = { folders: 1, groups: [openGroup('apps', { true: 2 }, 'folder:apps')] }

    const figure = barRows(await part())[0]!.get('[data-waiting]')

    expect(figure.element.tagName).toBe('SPAN')
    expect(figure.attributes('aria-label')).toBeUndefined()
  })

  it('draws a folder with no filter as text, and a character a person could not see made visible', async () => {
    total = { undecided: 200 }
    const hidden = `src/a${String.fromCharCode(0x202E)}b`
    const group = openGroup(hidden, { undecided: 200 })
    folders = { folders: 1, groups: [{ ...group, open: { count: 200 }, undecided: { count: 200 } }] }

    const folder = barRows(await part())[0]!

    expect(folder.find('a').exists()).toBe(false)
    expect(folder.get('[data-name]').text()).toBe('src/a<U+202E>b/')
    expect(folder.getComponent(StateBar).props('label')).toBe('src/a<U+202E>b/: 200 undecided')
  })

  it('says that nothing is open, or that all of it is suppressed, and reads nothing more', async () => {
    total = {}
    expect((await part()).text()).toContain('This project has no open finding.')

    total = { suppressed: 3 }
    const wrapper = await part()
    expect(wrapper.text()).toContain('Every open finding is suppressed, so none is listed here.')
    expect(askedOfFindings()).toEqual([])
    expect(readByFolder()).toEqual([])
  })

  it('keeps its heading while it loads, and says what is loading', async () => {
    vi.useFakeTimers()
    platform.current = () => new Promise<Response>(() => {})
    const wrapper = await part()

    expect(wrapper.get('h2').text()).toBe('Where they are')
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.get('[role="status"]').text()).toBe('Loading the findings by file…')
    vi.useRealTimers()
  })

  it('says that the folders are loading, once that has taken 300 ms', async () => {
    total = { undecided: 200 }
    const answered = platform.current!
    platform.current = async request => new URL(request.url).searchParams.get('by') === 'folder' ? new Promise<Response>(() => {}) : answered(request)
    vi.useFakeTimers()
    const wrapper = await part()

    expect(wrapper.get('[role="status"]').text()).toBe('')
    await vi.advanceTimersByTimeAsync(300)

    expect(wrapper.get('[role="status"]').text()).toBe('Loading the findings by folder…')
    vi.useRealTimers()
  })

  it('says in its place that the list did not load, and reads it again on Reload', async () => {
    fake.answer(findingsPath, problem(500, 'internal', 'The platform failed.'))
    const wrapper = await part()

    expect(wrapper.get('[role="alert"]').text()).toContain('The findings by file did not load: The platform failed. Reload to try again.')
    fake.answer(findingsPath, { body: { rows, shown: 5, total: 5 } })
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.findAll('[data-map] a')).toHaveLength(5)
  })

  it('says in its place that the folders did not load, and reads them again on Reload', async () => {
    total = { undecided: 200 }
    const answered = platform.current!
    let refused = true
    platform.current = async (request) => {
      if (refused && new URL(request.url).searchParams.get('by') === 'folder') {
        fake.answer(openPath, problem(500, 'internal', 'The platform failed.'))
        return fake.fetch(request)
      }
      return answered(request)
    }
    folders = { folders: 1, groups: [openGroup('apps', { undecided: 200 })] }
    const wrapper = await part()

    expect(wrapper.get('[role="alert"]').text()).toContain('The findings by folder did not load: The platform failed. Reload to try again.')
    refused = false
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(barRows(wrapper)).toHaveLength(1)
  })

  it('says in its place that the findings did not load at all', async () => {
    platform.current = fake.fetch
    fake.answer(openPath, problem(500, 'internal', 'The platform failed.'))

    const wrapper = await part()

    expect(wrapper.get('h2').text()).toBe('Where they are')
    expect(wrapper.get('[role="alert"]').text()).toContain('The findings by file did not load: The platform failed. Reload to try again.')
  })
})
