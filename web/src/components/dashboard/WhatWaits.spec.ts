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
import HalfCircle from '../HalfCircle.vue'
import SeatKey from '../SeatKey.vue'
import WhatWaits from './WhatWaits.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Oldest = components['schemas']['OldestUndecided']

const oldest: Oldest = { days: 21, profile: 'security', level: 'medium', filter: { project: 'acme-payments', q: 'status:open judgement:undecided', sort: 'first-seen' } }
const answer = (counts: GroupCounts) => ({ body: { asOf: '2026-12-07T14:02:00Z', by: 'profile', groups: [], total: openGroup('acme-payments', counts) } })
const drawn: GroupCounts = { undecided: 12, true: 7, notExploitable: 4, false: 8 }

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

interface Given { oldest?: Oldest, mayDecide?: boolean, mayUpload?: boolean }

async function head(given: Given = {}) {
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component },
      { path: '/projects/:project/findings', name: 'queue', component },
      { path: '/projects/:project/findings/:finding', name: 'finding', component },
      { path: '/projects/:project/upload', name: 'upload', component },
    ],
  })
  await router.push('/')
  const Page = defineComponent(() => {
    const open = useStats('/v1/stats/open', () => ({ by: 'profile' as const, project: 'acme-payments' }))
    return () => h(WhatWaits, { project: 'acme-payments', name: 'Acme payments', open, oldest: given.oldest, mayDecide: given.mayDecide ?? true, mayUpload: given.mayUpload ?? true })
  })
  const wrapper = mount(Page, { global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

const title = (wrapper: VueWrapper) => wrapper.get('h1').text()
const sentence = (wrapper: VueWrapper) => wrapper.get('[data-sentence]').text().replaceAll(/\s+/g, ' ')
function linkTo(wrapper: VueWrapper, text: string) {
  const link = wrapper.findAll('a').find(candidate => candidate.text().replaceAll(/\s+/g, ' ') === text)
  return link && new URL(link.attributes('href')!, 'https://example.com')
}
const seats = (wrapper: VueWrapper) => wrapper.getComponent(HalfCircle).props('seating').seats.map(seat => seat.judgement)

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/stats/open', answer(drawn))
  fake.answer('GET /v1/projects/acme-payments/findings', { body: { rows: [{ number: 48 }] } })
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('whatWaits', () => {
  it.each([
    [{ undecided: 12, true: 7 }, 'Twelve findings wait for a person'],
    [{ undecided: 1, true: 7 }, 'One finding waits for a person'],
    [{ true: 7 }, 'Nothing waits for a person'],
    [{ undecided: 13 }, '13 findings wait for a person'],
  ] as const)('titles the page by what waits: %o', async (counts, words) => {
    fake.answer('GET /v1/stats/open', answer(counts))

    expect(title(await head())).toBe(words)
  })

  it('seats every open finding that has a judgement, and captions the half circle with what waits, of what is open', async () => {
    const wrapper = await head()

    expect(seats(wrapper)).toHaveLength(31)
    expect(seats(wrapper).filter(judgement => judgement === 'undecided')).toHaveLength(12)
    expect(wrapper.get('[role="img"]').attributes('aria-label')).toBe('31 open findings: 12 undecided, 7 true, 4 not exploitable, 8 false')
    expect(wrapper.get('figcaption strong').text()).toBe('12')
    expect(linkTo(wrapper, 'wait, of 31 open')?.searchParams.get('q')).toBe('status:open judgement:all suppression:all')
    expect(wrapper.getComponent(SeatKey).props('group').undecided.count).toBe(12)
    expect(wrapper.text()).not.toContain('One seat stands for')
  })

  it('says that a seat stands for several once the findings pass what the half circle seats', async () => {
    fake.answer('GET /v1/stats/open', answer({ undecided: 100, true: 74 }))
    expect((await head()).text()).not.toContain('One seat stands for')

    fake.answer('GET /v1/stats/open', answer({ undecided: 100, true: 75 }))
    const wrapper = await head()
    expect(wrapper.text()).toContain('One seat stands for 5 findings. A judgement with fewer still has a seat.')
    expect(wrapper.get('figcaption strong').text()).toBe('100')
  })

  it('says what the panel kept, what people judged and since when the oldest one waits, the last with its link', async () => {
    const wrapper = await head({ oldest })

    expect(sentence(wrapper)).toBe('The panel kept 31 that are still open. People have judged 19 of them. The oldest one waiting was first seen 21 days ago (security, medium).')
    const link = linkTo(wrapper, '21 days ago')
    expect([link?.searchParams.get('q'), link?.searchParams.get('sort')]).toEqual(['status:open judgement:undecided', 'first-seen'])
    // Who found it is in the sentence, for whoever has no pointer: the age alone is the link, and it has no hidden words.
    expect(wrapper.findAll('[data-sentence] a').map(a => [a.text(), a.attributes('title')])).toEqual([['21 days ago', undefined]])
  })

  it('leaves out of its sentence what says nothing', async () => {
    fake.answer('GET /v1/stats/open', answer({ undecided: 3 }))

    expect(sentence(await head())).toBe('The panel kept 3 that are still open.')
  })

  it('opens the next finding with the button that says what the person may do, and offers the upload to whoever may', async () => {
    const triager = await head()
    expect(linkTo(triager, 'Judge the next one')?.pathname).toBe('/projects/acme-payments/findings/48')
    expect(linkTo(triager, 'Judge the next one')?.searchParams.get('sort')).toBe('level')
    expect(linkTo(triager, 'Upload a result')?.pathname).toBe('/projects/acme-payments/upload')

    const viewer = await head({ mayDecide: false, mayUpload: false })
    expect(linkTo(viewer, 'Read the next one')?.pathname).toBe('/projects/acme-payments/findings/48')
    expect(linkTo(viewer, 'Judge the next one')).toBeUndefined()
    expect(linkTo(viewer, 'Upload a result')).toBeUndefined()
  })

  it('leaves an unseen mark in the button\'s place while it reads which finding is next', async () => {
    let release!: () => void
    const held = new Promise<void>((resolve) => {
      release = resolve
    })
    platform.current = async (request) => {
      if (new URL(request.url).pathname.endsWith('/findings')) {
        await held
      }
      return fake.fetch(request)
    }
    const wrapper = await head()

    expect(wrapper.findAll('[data-loading]').map(mark => mark.attributes('hidden'))).toEqual([''])
    expect(linkTo(wrapper, 'Judge the next one')).toBeUndefined()

    release()
    await flushPromises()

    expect(wrapper.find('[data-loading]').exists()).toBe(false)
    expect(linkTo(wrapper, 'Judge the next one')).toBeDefined()
  })

  it('offers no next one when nothing waits, whatever the list answers', async () => {
    fake.answer('GET /v1/stats/open', answer({ true: 3 }))

    const wrapper = await head()

    expect(linkTo(wrapper, 'Judge the next one')).toBeUndefined()
  })

  it('says that every open finding is suppressed, with a link to them, in a room of free seats', async () => {
    fake.answer('GET /v1/stats/open', answer({ suppressed: 3 }))

    const wrapper = await head()

    expect(title(wrapper)).toBe('Every open finding is suppressed')
    // The suppressed have no seat: the room is drawn, and nobody sits in it.
    expect(seats(wrapper)).toHaveLength(31)
    expect(seats(wrapper).every(judgement => judgement === 'free')).toBe(true)
    expect(wrapper.getComponent(HalfCircle).props('label')).toBe('3 open findings: 3 suppressed')
    expect(linkTo(wrapper, '3 suppressed')?.searchParams.get('q')).toBe('status:open judgement:all suppression:suppressed')
    expect(wrapper.get('figcaption strong').text()).toBe('0')
  })

  it('names what the panel could not review in the half circle, after what is suppressed', async () => {
    fake.answer('GET /v1/stats/open', answer({ ...drawn, suppressed: 3, unreviewed: 2 }))

    const wrapper = await head()

    expect(wrapper.getComponent(HalfCircle).props('label')).toBe('34 open findings: 12 undecided, 7 true, 4 not exploitable, 8 false, 3 suppressed, 2 unreviewed')
  })

  it('says that nothing is open, with free seats and no key', async () => {
    fake.answer('GET /v1/stats/open', answer({}))

    const wrapper = await head()

    expect(title(wrapper)).toBe('Nothing is open')
    expect(seats(wrapper).every(judgement => judgement === 'free')).toBe(true)
    expect(wrapper.getComponent(HalfCircle).props('label')).toBe('0 open findings')
    expect(wrapper.get('figcaption').text()).toBe('0open')
    expect(wrapper.findComponent(SeatKey).exists()).toBe(false)
    expect(wrapper.find('[data-sentence]').exists()).toBe(false)
  })

  it('keeps the project\'s name as its title while the findings load, and says what is loading', async () => {
    vi.useFakeTimers()
    platform.current = () => new Promise<Response>(() => {})
    const wrapper = await head()

    expect(title(wrapper)).toBe('Acme payments')
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.get('[role="status"]').text()).toBe('Loading the open findings…')
    vi.useRealTimers()
  })

  it('says in its place that the findings did not load, and reads them again on Reload', async () => {
    fake.answer('GET /v1/stats/open', problem(500, 'internal', 'The platform failed.'))
    const wrapper = await head()

    expect(title(wrapper)).toBe('Acme payments')
    expect(wrapper.get('[role="alert"]').text()).toContain('The open findings did not load: The platform failed. Reload to try again.')
    fake.answer('GET /v1/stats/open', answer(drawn))
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(title(wrapper)).toBe('Twelve findings wait for a person')
  })
})
