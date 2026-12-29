import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import StateMark from '~/components/marks/StateMark.vue'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { mountGraph } from '~/test/charts'
import { fakePlatform, problem } from '~/test/platform'
import ChartTable from '../ChartTable.vue'
import UndecidedAge from './UndecidedAge.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Bin = components['schemas']['AgeBin']

const counted = (count: number, key: string) => ({ count, filter: { project: 'acme-payments', q: `status:open judgement:undecided age:${key}` } })
// The platform answers the youngest first.
const bins: Bin[] = [
  { key: '0-7', fromDays: 0, toDays: 7, undecided: counted(3, '0-7') },
  { key: '8-30', fromDays: 8, toDays: 30, undecided: counted(1, '8-30') },
  { key: '31-90', fromDays: 31, toDays: 90, undecided: counted(8, '31-90') },
  { key: '91-', fromDays: 91, undecided: counted(0, '91-') },
]
const answer = (list: Bin[]) => ({ body: { asOf: '2026-12-07T14:02:00', bins: list, dueDates: 'none' } })
const ofCounts = (counts: number[]) => answer(bins.map((bin, at) => ({ ...bin, undecided: counted(counts[at]!, bin.key) })))
const rowsOf = (wrapper: VueWrapper) => wrapper.findAll('[role="figure"] li')

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function graph(props: { project?: string } = { project: 'acme-payments' }) {
  const wrapper = await mountGraph(UndecidedAge, props)
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/stats/age', answer(bins))
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  useProjects().reset()
  useSession().reset()
})

function listed(slug: string, lastRun?: { number: number }) {
  return {
    slug,
    name: slug,
    repository: `https://code.example.com/acme/${slug}`,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    counts: { open: { count: 0 }, undecided: { count: 0 }, lastRun: lastRun === undefined ? undefined : { ...lastRun, receivedAt: '2026-12-07T10:00:00Z', status: 'read' as const } },
  }
}
const uploader = { issuerHost: 'sso.example.com', mode: 'oidc' as const, name: 'Ada', projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const }, permissions: ['runs.upload'], role: 'admin', subject: 'ada' }

describe('undecidedAge', () => {
  it('reads the age of the project\'s undecided findings, and titles, leads, describes and captions it', async () => {
    const wrapper = await graph()

    expect(new URL(fake.made('GET /v1/stats/age')[0]!.url).searchParams.get('project')).toBe('acme-payments')
    expect(wrapper.find('h2').text()).toBe('How long they have waited')
    expect(wrapper.text()).toContain('Undecided findings, since a run first found them.')
    expect(wrapper.find('p.sr-only').text()).toBe('No undecided finding is over 90 days old.')
    expect(wrapper.find('.qp-caption').text()).toBe('Age counts from the run that first found the finding, not from when its code was written.')
  })

  it('reads the age of every project\'s findings across projects', async () => {
    await graph({})

    expect(new URL(fake.made('GET /v1/stats/age')[0]!.url).searchParams.has('project')).toBe(false)
  })

  it('draws a row for each bin, the youngest first, a mark a finding and the count as a link to the queue at its age', async () => {
    const wrapper = await graph()
    const rows = rowsOf(wrapper)

    expect(rows.map(row => row.find('span').text())).toEqual(['0 to 7 days', '8 to 30 days', '31 to 90 days', 'over 90 days'])
    expect(rows.map(row => row.findAllComponents(StateMark).length)).toEqual([3, 1, 8, 0])
    expect(wrapper.findAllComponents(StateMark).map(mark => mark.props('judgement'))).toEqual(Array.from({ length: 12 }).fill('undecided'))
    expect(rows.map(row => row.find('b').text())).toEqual(['3', '1', '8', '0'])
    // A bin of nothing opens nothing.
    expect(rows.map(row => row.find('a').exists())).toEqual([true, true, true, false])
    expect(new URL(rows[2]!.find('a').attributes('href')!, 'https://example.com').searchParams.get('q')).toBe('status:open judgement:undecided age:31-90')
    expect(rows[2]!.attributes('title')).toBe('8 undecided, 31 to 90 days old')
    expect(wrapper.text()).toContain('no due dates set')
  })

  it('names each count\'s link, a bare number to the eye, with the number and then what it counts', async () => {
    const links = (await graph()).findAll('li a')

    expect(links.map(link => link.attributes('aria-label'))).toEqual(['3 undecided, 0 to 7 days old', '1 undecided, 8 to 30 days old', '8 undecided, 31 to 90 days old'])
  })

  it('has a seat stand for several once the findings pass 174, says so, and keeps the counts whole', async () => {
    fake.answer('GET /v1/stats/age', ofCounts([96, 40, 34, 4]))
    expect((await graph()).findAllComponents(StateMark)).toHaveLength(174)

    fake.answer('GET /v1/stats/age', ofCounts([96, 40, 36, 3]))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('Undecided findings. One seat stands for 5.')
    expect(rowsOf(wrapper).map(row => row.findAllComponents(StateMark).length)).toEqual([20, 8, 8, 1])
    expect(rowsOf(wrapper).map(row => row.find('b').text())).toEqual(['96', '40', '36', '3'])
  })

  it('describes the findings over 90 days old', async () => {
    fake.answer('GET /v1/stats/age', answer(bins.map(bin => bin.key === '91-' ? { ...bin, undecided: counted(2, '91-') } : bin)))

    expect((await graph()).find('p.sr-only').text()).toBe('2 undecided findings are over 90 days old.')
  })

  it('draws the table in the same order, a link on each count the queue lists', async () => {
    const wrapper = await graph()
    await wrapper.findAll('[data-slot="toggle-group-item"]')[1]!.trigger('click')
    const table = wrapper.findComponent(ChartTable)
    const rows = table.findAll('tbody tr')

    expect(table.findAll('thead th').map(cell => cell.text())).toEqual(['Age', 'Undecided'])
    expect(rows.map(row => row.findAll('td').map(cell => cell.text()))).toEqual([['0 to 7 days', '3'], ['8 to 30 days', '1'], ['31 to 90 days', '8'], ['over 90 days', '0']])
    expect(rows.map(row => row.find('a').exists())).toEqual([true, true, true, false])
    expect(new URL(rows[2]!.find('a').attributes('href')!, 'https://example.com').searchParams.get('q')).toBe('status:open judgement:undecided age:31-90')
  })

  it('is drawn even when no finding is undecided, since four rows of nothing say so', async () => {
    fake.answer('GET /v1/stats/age', ofCounts([0, 0, 0, 0]))
    const wrapper = await graph()

    expect(rowsOf(wrapper)).toHaveLength(4)
  })

  it('fails on its own, with the platform\'s title, and reads again on Reload', async () => {
    fake.answer('GET /v1/stats/age', problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('The age of undecided findings did not load: No such project. Reload to try again.')
    fake.answer('GET /v1/stats/age', answer(bins))
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(rowsOf(wrapper)).toHaveLength(4)
  })

  it('says no run came to any project, with the upload, instead of four empty rows, across projects', async () => {
    useProjects().list.value = [listed('acme-web'), listed('acme-api')]
    useSession().me.value = uploader
    const wrapper = await graph({})

    expect(wrapper.find('[data-slot="empty"]').text()).toBe('No run yet in any project.Upload a result')
    expect(wrapper.find('[data-slot="empty"] a').attributes('href')).toBe('/upload')
    expect(rowsOf(wrapper)).toHaveLength(0)
    expect(wrapper.text()).not.toContain('this project')
  })

  it('draws its bins across projects once a run came to a project, and on a project\'s own dashboard whatever the list says', async () => {
    useProjects().list.value = [listed('acme-web', { number: 2 })]
    expect(rowsOf(await graph({}))).toHaveLength(4)

    useProjects().list.value = [listed('acme-web')]
    expect(rowsOf(await graph())).toHaveLength(4)
  })
})
