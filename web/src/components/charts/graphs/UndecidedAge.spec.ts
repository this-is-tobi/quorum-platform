import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { mountGraph } from '~/test/charts'
import { fakePlatform, problem } from '~/test/platform'
import ChartTable from '../ChartTable.vue'
import ColumnStack from '../ColumnStack.vue'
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
  it('reads the age of the project\'s undecided findings, and titles, describes and captions it in the design\'s words', async () => {
    const wrapper = await graph()

    expect(new URL(fake.made('GET /v1/stats/age')[0]!.url).searchParams.get('project')).toBe('acme-payments')
    expect(wrapper.find('h2').text()).toBe('Age of undecided findings')
    expect(wrapper.find('p.sr-only').text()).toBe('No undecided finding is over 90 days old.')
    expect(wrapper.find('.qp-caption').text()).toBe('Age counts from the run that first found the finding, not from when its code was written.')
  })

  it('reads the age of every project\'s on the overview', async () => {
    await graph({})

    expect(new URL(fake.made('GET /v1/stats/age')[0]!.url).searchParams.has('project')).toBe(false)
  })

  it('draws the bins oldest first, each a link to the queue at its age, with no due dates said under the axis', async () => {
    const wrapper = await graph()
    const columns = wrapper.findComponent(ColumnStack).props('columns')

    expect(columns.map(column => column.label)).toEqual(['over 90 days', '31–90 days', '8–30 days', '0–7 days'])
    expect(columns.map(column => column.segments[0]!.value)).toEqual([0, 8, 1, 3])
    expect(columns.map(column => column.segments[0]!.mark)).toEqual(['count', 'count', 'count', 'count'])
    expect(columns[1]!.segments[0]!.to).toEqual({ name: 'queue', params: { project: 'acme-payments' }, query: { q: 'status:open judgement:undecided age:31-90' } })
    expect(columns[1]!.segments[0]!.tip).toEqual(['8 undecided', '31–90 days old'])
    expect(wrapper.text()).toContain('no due dates set')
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
    expect(rows.map(row => row.findAll('td').map(cell => cell.text()))).toEqual([['over 90 days', '0'], ['31–90 days', '8'], ['8–30 days', '1'], ['0–7 days', '3']])
    expect(rows.map(row => row.find('a').exists())).toEqual([false, true, true, true])
    expect(new URL(rows[1]!.find('a').attributes('href')!, 'https://example.com').searchParams.get('q')).toBe('status:open judgement:undecided age:31-90')
  })

  it('is drawn even when no finding is undecided, since four columns of nothing say so', async () => {
    fake.answer('GET /v1/stats/age', answer(bins.map(bin => ({ ...bin, undecided: counted(0, bin.key) }))))
    const wrapper = await graph()

    expect(wrapper.findComponent(ColumnStack).exists()).toBe(true)
  })

  it('fails on its own, with the platform\'s title, and reads again on Reload', async () => {
    fake.answer('GET /v1/stats/age', problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('The age of undecided findings did not load: No such project. Reload to try again.')
    fake.answer('GET /v1/stats/age', answer(bins))
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.findComponent(ColumnStack).exists()).toBe(true)
  })

  it('says no run came to any project, with the upload, instead of four empty bins, on the overview', async () => {
    useProjects().list.value = [listed('acme-web'), listed('acme-api')]
    useSession().me.value = uploader
    const wrapper = await graph({})

    expect(wrapper.find('[data-slot="empty"]').text()).toBe('No run yet in any project.Upload a result')
    expect(wrapper.find('[data-slot="empty"] a').attributes('href')).toBe('/upload')
    expect(wrapper.findComponent(ColumnStack).exists()).toBe(false)
    expect(wrapper.text()).not.toContain('this project')
  })

  it('draws its bins on the overview once a run came to a project, and on a project\'s own dashboard whatever the list says', async () => {
    useProjects().list.value = [listed('acme-web', { number: 2 })]
    expect((await graph({})).findComponent(ColumnStack).exists()).toBe(true)

    useProjects().list.value = [listed('acme-web')]
    expect((await graph()).findComponent(ColumnStack).exists()).toBe(true)
  })
})
