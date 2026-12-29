import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { fakePlatform, problem } from '~/test/platform'
import HowJudgingGoes from './HowJudgingGoes.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const asOf = '2026-12-07T14:02:00Z'
const counted = (count: number, q: string) => ({ count, filter: { project: 'acme-payments', q } })
const age = { asOf, dueDates: 'none', bins: [{ key: '0-7', fromDays: 0, toDays: 7, undecided: counted(3, 'status:open judgement:undecided age:0-7') }] }
const judgement = { asOf, minimum: 5, weeks: [{ weekStart: '2026-11-23', judged: 2, medianMs: 7_200_000, p90Ms: 86_400_000, belowMinimum: true }, { weekStart: '2026-11-30', judged: 9, medianMs: 100_800_000, p90Ms: 777_600_000, belowMinimum: false }] }
const held = { asOf, by: 'agreement', minimum: 5, notCounted: { undecided: { count: 11 }, notByAPerson: 0 }, groups: [{ key: 'all-kept', judged: 12, held: 9, interval: { low: 0.4677, high: 0.9111 }, didNotHold: { count: 3 } }] }

const summaryPath = 'GET /v1/stats/summary'

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function part(props: InstanceType<typeof HowJudgingGoes>['$props']) {
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component },
      { path: '/projects/:project/findings', name: 'queue', component },
      { path: '/findings', name: 'findings', component },
    ],
  })
  await router.push('/')
  const wrapper = mount(HowJudgingGoes, { props, global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

const asked = () => fake.requests.map(request => `${new URL(request.url).pathname}${new URL(request.url).search}`).toSorted()
const graphsOf = (wrapper: VueWrapper) => wrapper.findAll('h3').map(title => title.text())

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/stats/age', { body: age })
  fake.answer('GET /v1/stats/judgement-time', { body: judgement })
  fake.answer('GET /v1/stats/held', { body: held })
  fake.answer('GET /v1/stats/runs', { body: { asOf, runs: [] } })
  fake.answer(summaryPath, { body: { asOf, judgedLast7Days: 40, medianDecisionMs: 120_000 } })
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('howJudgingGoes', () => {
  it('says how many were judged in the week and how long a decision took, then draws three graphs of the project', async () => {
    const wrapper = await part({ project: 'acme-payments', week: { judged: 12, medianMs: 180_000 } })

    expect(wrapper.get('h2').text()).toBe('How the judging goes')
    expect(wrapper.get('[data-week]').text()).toBe('12 judged in the last 7 days, 3 minutes each at the median.')
    expect(graphsOf(wrapper)).toEqual(['How long they have waited', 'How soon a first judgement comes', 'How often the panel was right'])
    expect(asked()).toEqual(['/v1/stats/age?project=acme-payments', '/v1/stats/held?project=acme-payments&by=agreement', '/v1/stats/judgement-time?project=acme-payments'])
  })

  it('says that the week across projects is loading, once that has taken 300 ms', async () => {
    vi.useFakeTimers()
    platform.current = () => new Promise<Response>(() => {})
    const wrapper = await part({})
    const week = () => wrapper.get('h2 + p[role="status"]').text()

    expect(week()).toBe('')
    await vi.advanceTimersByTimeAsync(300)

    expect(week()).toBe('Loading the summary…')
    vi.useRealTimers()
  })

  it('draws a week with fewer than 5 judged as hollow', async () => {
    const wrapper = await part({ project: 'acme-payments', week: { judged: 12 } })

    expect(wrapper.findAll('.qp-week-hollow')).toHaveLength(1)
    expect(wrapper.findAll('.qp-week')).toHaveLength(1)
  })

  it('gives each of the three graphs its table', async () => {
    const wrapper = await part({ project: 'acme-payments', week: { judged: 12 } })
    for (const button of wrapper.findAll('button').filter(button => button.text() === 'Table')) {
      await button.trigger('click')
    }

    expect(wrapper.findAll('table caption').map(caption => caption.text())).toEqual(['How long they have waited', 'How soon a first judgement comes', 'How often the panel was right'])
  })

  it('reads nothing of the week while the project\'s page has not said it', async () => {
    const wrapper = await part({ project: 'acme-payments' })

    expect(wrapper.find('[data-week]').exists()).toBe(false)
    expect(fake.made(summaryPath)).toHaveLength(0)
  })

  it('reads every project the person holds when it is given none, without the graph that needs one', async () => {
    const wrapper = await part({})

    expect(asked()).toEqual(['/v1/stats/age', '/v1/stats/judgement-time', '/v1/stats/summary'])
    expect(wrapper.get('[data-week]').text()).toBe('40 judged in the last 7 days, 2 minutes each at the median.')
    expect(graphsOf(wrapper)).toEqual(['How long they have waited', 'How soon a first judgement comes'])
  })

  it('says in place of the week\'s sentence that the figures of every project did not load', async () => {
    fake.answer(summaryPath, problem(500, 'internal', 'The platform failed.'))
    const wrapper = await part({})

    expect(wrapper.get('[role="alert"]').text()).toContain('The summary did not load: The platform failed. Reload to try again.')
    fake.answer(summaryPath, { body: { asOf, judgedLast7Days: 0 } })
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-week]').text()).toBe('None judged in the last 7 days.')
  })
})
