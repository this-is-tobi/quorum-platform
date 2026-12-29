import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { fakePlatform, problem } from '~/test/platform'
import LabelsCard from './LabelsCard.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const path = 'GET /v1/projects/example/labels'
const progress: components['schemas']['LabelProgress'] = {
  true: 41,
  false: 62,
  blind: 80,
  target: { from: 150, to: 170 },
  pairs: { bothTrue: 5, bothFalse: 4, firstTrue: 2, secondTrue: 1, leftOut: 0 },
  minPairs: 30,
  disagreements: 3,
}

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function card(given: Partial<{ project: string, name: string, mayLabel: boolean, mayExport: boolean }> = {}) {
  const props = { project: 'example', name: 'Example', mayLabel: true, mayExport: true, ...given }
  const component = { render: () => null }
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component }, { path: '/projects/:project/labels', name: 'blind-labels', component }] })
  await router.push('/')
  const wrapper = mount(LabelsCard, { props, global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer(path, { body: progress })
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('labelsCard', () => {
  it('says first how far the project is from a measurement, then line by line how its labels are, and leads whoever may label to the page', async () => {
    const wrapper = await card()

    expect(wrapper.get('section').attributes('aria-label')).toBe('Labels')
    expect(wrapper.get('h2').text()).toBe('Labels')
    expect(wrapper.findAll('p').map(line => line.text())).toEqual([
      '41 of the 150 to 170 true labels a measurement of the panel needs.',
      '41 findings labelled true, 62 false. 80 of the 103 labels are blind.',
      '9 of 12 pairs agree: 5 both true, 4 both false. Too few to correct for chance, which starts at 30 pairs.',
      '3 disagreements wait for one more person.',
    ])
    const link = wrapper.get('a')
    expect(link.text()).toBe('Label findings blind')
    expect(link.attributes('href')).toBe('/projects/example/labels')
  })

  it('draws how far the true labels are from what a measurement needs, as an image named by the two figures', async () => {
    const meter = (await card()).get('[role="img"]')

    expect(meter.attributes('aria-label')).toBe('41 of 150')
    expect(meter.get('span').attributes('style')).toContain('width: 27.33')

    fake.answer(path, { body: { ...progress, true: 163 } })
    expect((await card()).get('[role="img"]').get('span').attributes('style')).toContain('width: 100%')
  })

  it('has no line for a disagreement there is none of, nor a link for who may not label', async () => {
    fake.answer(path, { body: { ...progress, disagreements: 0 } })
    const wrapper = await card({ mayLabel: false })

    expect(wrapper.findAll('p').map(line => line.text())).toEqual([
      expect.stringContaining('41 of the 150 to 170'),
      expect.stringContaining('41 findings labelled true'),
      expect.stringContaining('9 of 12 pairs agree'),
    ])
    expect(wrapper.find('a').exists()).toBe(false)
  })

  it('offers the export to whoever may take it, whether or not they may label', async () => {
    const wrapper = await card({ mayLabel: false })
    expect(wrapper.findAll('button').map(button => button.text())).toEqual(['Export'])

    await wrapper.setProps({ mayExport: false })
    expect(wrapper.find('button').exists()).toBe(false)
  })

  it('says that a disagreement waits when it is all the labels the project has', async () => {
    fake.answer(path, { body: { ...progress, true: 0, false: 0, blind: 0, pairs: { bothTrue: 0, bothFalse: 0, firstTrue: 1, secondTrue: 0, leftOut: 0 }, disagreements: 1 } })
    const wrapper = await card()

    expect(wrapper.findAll('p').map(line => line.text())).toEqual([
      '0 of the 150 to 170 true labels a measurement of the panel needs.',
      'No finding is labelled yet.',
      '0 of 1 pair agrees: 0 both true, 0 both false. Too few to correct for chance, which starts at 30 pairs.',
      '1 disagreement waits for one more person.',
    ])
  })

  it('says that nothing is labelled yet, and nothing of an agreement or a target reached by none', async () => {
    fake.answer(path, { body: { ...progress, true: 0, false: 0, blind: 0, pairs: { bothTrue: 0, bothFalse: 0, firstTrue: 0, secondTrue: 0, leftOut: 0 }, disagreements: 0 } })
    const wrapper = await card()

    expect(wrapper.findAll('p').map(line => line.text())).toEqual([
      'No finding is labelled yet.',
      'A label says whether a finding\'s claim is true: what people answer before they see the verdict, or judge after.',
    ])
    expect(wrapper.get('a').text()).toBe('Label findings blind')
    expect(wrapper.find('[role="img"]').exists()).toBe(false)
  })

  it('keeps its heading while it loads, and says what it is loading once that takes long', async () => {
    vi.useFakeTimers()
    platform.current = () => new Promise<Response>(() => {})
    const wrapper = await card()

    expect(wrapper.get('h2').text()).toBe('Labels')
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.get('[role="status"]').text()).toBe('Loading the labels…')
    vi.useRealTimers()
  })

  it('says on its own that it did not load, and reads again', async () => {
    fake.answer(path, problem(500, 'internal', 'The platform failed.'))
    const wrapper = await card()
    expect(wrapper.get('[role="alert"]').text()).toContain('The labels did not load: The platform failed. Reload to try again.')

    fake.answer(path, { body: progress })
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('41 findings labelled true')
  })

  it('reads the other project\'s when the address changes', async () => {
    const wrapper = await card()
    fake.answer('GET /v1/projects/other/labels', { body: { ...progress, true: 7 } })

    await wrapper.setProps({ project: 'other' })
    await flushPromises()

    expect(wrapper.text()).toContain('7 findings labelled true')
    expect(wrapper.get('a').attributes('href')).toBe('/projects/other/labels')
  })
})
