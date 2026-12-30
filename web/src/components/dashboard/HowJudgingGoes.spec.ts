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

  it('draws no sheet inside its own around a graph that did not load', async () => {
    fake.answer('GET /v1/stats/age', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const wrapper = await part({ project: 'acme-payments' })

    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    expect(wrapper.findAll('.qp-sheet .qp-sheet')).toHaveLength(0)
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

  it.each([{ project: 'acme-payments' }, {}])('says no week while the page has not read it, and reads no summary of its own: %o', async (props) => {
    const wrapper = await part(props)

    expect(wrapper.find('[data-week]').exists()).toBe(false)
    expect(fake.made(summaryPath)).toHaveLength(0)
  })

  it('reads every project the person holds when it is given none, without the graph that needs one, its week the page\'s', async () => {
    const wrapper = await part({ week: { judged: 40, medianMs: 120_000 } })

    expect(asked()).toEqual(['/v1/stats/age', '/v1/stats/judgement-time'])
    expect(wrapper.get('[data-week]').text()).toBe('40 judged in the last 7 days, 2 minutes each at the median.')
    expect(graphsOf(wrapper)).toEqual(['How long they have waited', 'How soon a first judgement comes'])
  })
})
