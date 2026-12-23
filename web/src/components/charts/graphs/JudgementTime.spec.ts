import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { mountGraph } from '~/test/charts'
import { fakePlatform, problem } from '~/test/platform'
import ChartTable from '../ChartTable.vue'
import LineSeries from '../LineSeries.vue'
import JudgementTime from './JudgementTime.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Week = components['schemas']['JudgementWeek']

const day = 86_400_000
// The platform answers the oldest first, a week of nothing judged among them.
const weeks: Week[] = [
  { weekStart: '2026-11-09', judged: 0, belowMinimum: true },
  { weekStart: '2026-11-16', judged: 5, medianMs: 12 * day, p90Ms: 31 * day, belowMinimum: false },
  { weekStart: '2026-11-23', judged: 1, medianMs: 4 * day, p90Ms: 4 * day, belowMinimum: true },
  { weekStart: '2026-11-30', judged: 9, medianMs: 28 * 3_600_000, p90Ms: 9 * day, belowMinimum: false },
]
const answer = (list: Week[]) => ({ body: { asOf: '2026-12-07T14:02:00', minimum: 5, weeks: list } })

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function graph(props: { project?: string } = { project: 'acme-payments' }) {
  const wrapper = await mountGraph(JudgementTime, props)
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/stats/judgement-time', answer(weeks))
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

describe('judgementTime', () => {
  it('reads the project\'s weeks, and titles, describes and captions them in the design\'s words', async () => {
    const wrapper = await graph()

    expect(new URL(fake.made('GET /v1/stats/judgement-time')[0]!.url).searchParams.get('project')).toBe('acme-payments')
    expect(wrapper.find('h2').text()).toBe('Time to a first judgement, by week')
    expect(wrapper.find('p.sr-only').text()).toBe('The last week with 5 first judgements or more took a median of 1d4h.')
    expect(wrapper.find('.qp-caption').text()).toBe('From the run that first found a finding to its first judgement by a person. Batch decisions count here; their time on the page does not count in the median time to decide.')
    expect(wrapper.findAll('.qp-legend li').map(item => item.text())).toEqual(['median', '90th percentile', 'fewer than 5 judged'])
  })

  it('reads every project\'s weeks on the overview', async () => {
    await graph({})

    expect(new URL(fake.made('GET /v1/stats/judgement-time')[0]!.url).searchParams.has('project')).toBe(false)
  })

  it('draws a point a week, hollow under the minimum, and none for a week that judged nothing', async () => {
    const points = (await graph()).findComponent(LineSeries).props('points')

    expect(points.map(point => point.label)).toEqual(['Nov 9', 'Nov 16', 'Nov 23', 'Nov 30'])
    expect(points.map(point => point.hollow)).toEqual([true, false, true, false])
    expect(points.map(point => point.median)).toEqual([undefined, 12 * day, 4 * day, 28 * 3_600_000])
    expect(points.map(point => point.p90)).toEqual([undefined, 31 * day, 4 * day, 9 * day])
  })

  it('says each week\'s tip as the mockup does', async () => {
    const points = (await graph()).findComponent(LineSeries).props('points')

    expect(points[0]!.tip).toEqual(['none judged', 'week of Nov 9'])
    expect(points[2]!.tip).toEqual(['median 4d0h · 90th 4d0h', 'week of Nov 23 · 1 judged, under 5'])
    expect(points[3]!.tip).toEqual(['median 1d4h · 90th 9d0h', 'week of Nov 30 · 9 judged'])
  })

  it('writes the axis in the unit the longest time asks for', async () => {
    const line = (await graph()).findComponent(LineSeries)
    const format = line.props('yFormat')

    expect(format(0, 'd')).toBe('0')
    expect(format(10 * day, 'd')).toBe('10d')
    expect(format(6 * 3_600_000, 'h')).toBe('6h')
  })

  it('draws the table with the newest week first, a dash for a week with no time and the count with its minimum', async () => {
    const wrapper = await graph()
    await wrapper.findAll('[data-slot="toggle-group-item"]')[1]!.trigger('click')
    const table = wrapper.findComponent(ChartTable)

    expect(table.findAll('thead th').map(cell => cell.text())).toEqual(['Week of', 'Judged', 'Median', '90th percentile'])
    expect(table.findAll('tbody tr').map(row => row.findAll('td').map(cell => cell.text()))).toEqual([
      ['Nov 30', '9', '1d4h', '9d0h'],
      ['Nov 23', '1, under 5', '4d0h', '4d0h'],
      ['Nov 16', '5', '12d0h', '31d0h'],
      ['Nov 9', '0', '—', '—'],
    ])
  })

  it('says no week has enough judgements when none has', async () => {
    fake.answer('GET /v1/stats/judgement-time', answer(weeks.filter(week => week.belowMinimum)))

    expect((await graph()).find('p.sr-only').text()).toBe('No week has 5 first judgements yet.')
  })

  it('shows an empty card when no finding was judged in any week', async () => {
    fake.answer('GET /v1/stats/judgement-time', answer([weeks[0]!]))
    const wrapper = await graph()

    expect(wrapper.find('[data-slot="empty"]').text()).toBe('No finding of this project has been judged by a person yet.')
    expect(wrapper.findComponent(LineSeries).exists()).toBe(false)
  })

  it('fails on its own, with the platform\'s title, and reads again on Reload', async () => {
    fake.answer('GET /v1/stats/judgement-time', problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('The time to a first judgement did not load: No such project. Reload to try again.')
    fake.answer('GET /v1/stats/judgement-time', answer(weeks))
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.findComponent(LineSeries).exists()).toBe(true)
  })

  it('says no run came to any project, with the upload, when projects exist and none has a run', async () => {
    useProjects().list.value = [listed('acme-web'), listed('acme-api')]
    useSession().me.value = uploader
    fake.answer('GET /v1/stats/judgement-time', answer([{ weekStart: '2026-11-30', judged: 0, belowMinimum: true }]))
    const wrapper = await graph({})

    expect(wrapper.find('[data-slot="empty"]').text()).toBe('No run yet in any project.Upload a result')
    expect(wrapper.find('[data-slot="empty"] a').attributes('href')).toBe('/upload')
    expect(wrapper.text()).not.toContain('this project')
  })

  it('says no finding of any project was judged, never of this one, when runs came and nobody judged', async () => {
    useProjects().list.value = [listed('acme-web', { number: 2 })]
    fake.answer('GET /v1/stats/judgement-time', answer([{ weekStart: '2026-11-30', judged: 0, belowMinimum: true }]))
    const wrapper = await graph({})

    expect(wrapper.find('[data-slot="empty"]').text()).toBe('No finding has been judged by a person yet.')
    expect(wrapper.text()).not.toContain('this project')
  })
})
