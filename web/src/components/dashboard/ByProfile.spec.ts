import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useStats } from '~/composables/useStats'
import { openGroup } from '~/test/open'
import { fakePlatform, problem } from '~/test/platform'
import SeatRow from '../SeatRow.vue'
import StateBar from '../StateBar.vue'
import ByProfile from './ByProfile.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Group = components['schemas']['OpenGroup']

const openPath = 'GET /v1/stats/open'

const security = openGroup('security', { undecided: 4, true: 3, notExploitable: 2, false: 2 }, 'profile:security')
const workflows = openGroup('ci-workflows', { undecided: 1, true: 1, notExploitable: 1, false: 1 }, 'profile:ci-workflows')

const answer = (groups: Group[], total: Parameters<typeof openGroup>[1]) => ({ asOf: '2026-12-07T14:02:00Z', by: 'profile', groups, total: openGroup('acme-payments', total) })

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function part() {
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component },
      { path: '/projects/:project/findings', name: 'queue', component },
    ],
  })
  await router.push('/')
  const Page = defineComponent(() => {
    const open = useStats('/v1/stats/open', () => ({ by: 'profile' as const, project: 'acme-payments' }))
    return () => h(ByProfile, { open })
  })
  const wrapper = mount(Page, { global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

const rowsOf = (wrapper: VueWrapper) => wrapper.findAll('[data-profile]')
const asked = (href: string | undefined) => new URL(href!, 'https://example.com').searchParams.get('q')

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer(openPath, { body: answer([security, workflows], { undecided: 5, true: 4, notExploitable: 3, false: 3 }) })
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('byProfile', () => {
  it('draws each profile as a seat for each finding, with how many wait in text', async () => {
    const wrapper = await part()

    expect(wrapper.get('h2').text()).toBe('By profile')
    expect(rowsOf(wrapper).map(row => [row.get('[data-name]').text(), row.get('[data-waiting]').text()])).toEqual([['security', '4 of 11 wait'], ['ci-workflows', '1 of 4 waits']])
    expect(wrapper.findAllComponents(SeatRow).map(row => row.props('counts'))).toEqual([{ undecided: 4, true: 3, 'not-exploitable': 2, false: 2 }, { undecided: 1, true: 1, 'not-exploitable': 1, false: 1 }])
    expect(wrapper.findAllComponents(StateBar)).toHaveLength(0)
  })

  it('opens a profile\'s findings from its name, and the ones that wait from their count', async () => {
    const row = rowsOf(await part())[0]!

    expect(asked(row.get('a[data-name]').attributes('href'))).toBe('status:open judgement:all suppression:all profile:security')
    expect(asked(row.get('a[data-waiting]').attributes('href'))).toBe('status:open judgement:undecided profile:security')
  })

  it('says how many of a profile\'s open findings are suppressed, which have no seat in its row', async () => {
    fake.answer(openPath, { body: answer([openGroup('security', { undecided: 4, true: 7, suppressed: 3 }, 'profile:security')], { undecided: 4, true: 7, suppressed: 3 }) })

    const row = rowsOf(await part())[0]!

    expect(row.get('[data-waiting]').text()).toBe('4 of 14 wait, 3 suppressed')
  })

  it('names each profile\'s link to what waits with what it shows, then the profile', async () => {
    const rows = rowsOf(await part())

    expect(rows.map(row => row.get('a[data-waiting]').attributes('aria-label'))).toEqual(['4 of 11 wait, profile security', '1 of 4 waits, profile ci-workflows'])
  })

  it('writes a count of nothing that waits as text', async () => {
    fake.answer(openPath, { body: answer([openGroup('security', { true: 2 }, 'profile:security')], { true: 2 }) })

    const row = rowsOf(await part())[0]!

    expect(row.find('a[data-waiting]').exists()).toBe(false)
    expect(row.get('[data-waiting]').text()).toBe('0 of 2 wait')
    expect(row.get('[data-waiting]').attributes('aria-label')).toBeUndefined()
  })

  it('draws bars past what a page seats, each as long as its profile\'s share of the largest', async () => {
    const large = openGroup('security', { undecided: 150, true: 20 }, 'profile:security')
    const small = openGroup('code-review', { undecided: 3, false: 7 }, 'profile:code-review')
    fake.answer(openPath, { body: answer([large, small], { undecided: 153, true: 20, false: 7 }) })

    const wrapper = await part()

    expect(wrapper.findAllComponents(SeatRow)).toHaveLength(0)
    expect(wrapper.findAllComponents(StateBar).map(bar => [bar.props('max'), bar.props('label')])).toEqual([[170, 'security: 150 undecided, 20 true'], [170, 'code-review: 3 undecided, 7 false']])
  })

  it('keeps today\'s table, each count a link to exactly its findings', async () => {
    const wrapper = await part()
    await wrapper.findAll('button').find(button => button.text() === 'Table')!.trigger('click')

    const table = wrapper.get('[data-profile-table] table')
    expect(table.findAll('th').map(head => head.text())).toEqual(['Profile', 'Open', 'Undecided', 'True', 'Not exploitable', 'False', 'Unreviewed'])
    expect(table.findAll('tbody tr')[0]!.findAll('td').map(cell => cell.text())).toEqual(['security', '11', '4', '3', '2', '2', '0'])
    expect(table.findAll('tbody tr')[0]!.findAll('a').map(link => asked(link.attributes('href')))).toEqual([
      'status:open judgement:all suppression:all profile:security',
      'status:open judgement:undecided profile:security',
      'status:open judgement:true profile:security',
      'status:open judgement:not-exploitable profile:security',
      'status:open judgement:false profile:security',
    ])
  })

  it('says that no finding is open in one plain sentence, as the part on where they are does', async () => {
    fake.answer(openPath, { body: answer([], {}) })

    const wrapper = await part()

    expect(wrapper.get('h2').text()).toBe('By profile')
    expect(wrapper.get('p.text-muted-foreground').text()).toBe('This project has no open finding.')
    expect(wrapper.find('[data-slot="empty"]').exists()).toBe(false)
    expect(rowsOf(wrapper)).toHaveLength(0)
  })

  it('keeps its heading while it loads, and says what is loading', async () => {
    vi.useFakeTimers()
    platform.current = () => new Promise<Response>(() => {})
    const wrapper = await part()

    expect(wrapper.get('h2').text()).toBe('By profile')
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.get('[role="status"]').text()).toBe('Loading the findings by profile…')
    vi.useRealTimers()
  })

  it('says in its place that it did not load, and reads again on Reload', async () => {
    fake.answer(openPath, problem(500, 'internal', 'The platform failed.'))
    const wrapper = await part()

    expect(wrapper.get('h2').text()).toBe('By profile')
    expect(wrapper.get('[role="alert"]').text()).toContain('The findings by profile did not load: The platform failed. Reload to try again.')
    fake.answer(openPath, { body: answer([security], { undecided: 4 }) })
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(rowsOf(wrapper)).toHaveLength(1)
  })
})
