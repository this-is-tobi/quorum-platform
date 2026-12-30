import type { VoteLine } from '~/lib/words/finding'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'
import { stubResizeObserver } from '~/test/resize'
import FindingDesk from './FindingDesk.vue'

let observer: ReturnType<typeof stubResizeObserver>

beforeEach(() => {
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: query === '(min-width: 58.75rem)', media: query, addEventListener: () => {}, removeEventListener: () => {} }))
  observer = stubResizeObserver()
})

afterEach(() => {
  vi.unstubAllGlobals()
  document.body.replaceChildren()
})

// happy-dom lays nothing out: each element says its own box, which a browser would have measured.
function boxed(element: Element, left: number, top: number, width: number, height: number) {
  element.getBoundingClientRect = () => ({ left, top, width, height, right: left + width, bottom: top + height, x: left, y: top, toJSON: () => ({}) })
}

const votes: VoteLine[] = [{ lens: 'reachability', answer: 'keep' }, { lens: 'impact', answer: 'failed: a timeout' }, { lens: 'defenses', answer: 'reject' }]

/** A desk with the claim at 300px down and, where one is cited, a line at 100px, and a mark for each vote. */
async function desk({ cited }: { cited: boolean }, cast: VoteLine[] = votes) {
  const wrapper = mount(FindingDesk, {
    props: { votes: cast },
    slots: {
      default: () => h('article', { 'data-sheet': '' }, [
        h('div', { 'data-line': '', 'aria-current': cited ? 'location' : undefined }),
        h('h2', { 'data-claim': '' }, 'The claim.'),
      ]),
      panel: () => cast.map(vote => h('span', { 'data-seat': vote.answer.startsWith('failed') ? 'failed' : vote.answer })),
    },
    attachTo: document.body,
  })
  const element = wrapper.element as HTMLElement
  boxed(element, 0, 0, 1000, 600)
  boxed(element.querySelector('article')!, 0, 0, 600, 600)
  boxed(element.querySelector('[data-line]')!, 0, 100, 600, 20)
  boxed(element.querySelector('[data-claim]')!, 0, 300, 600, 40)
  element.querySelectorAll('[data-seat]').forEach((mark, at) => boxed(mark, 700, 50 * at, 28, 28))
  observer.resize(element, 1000)
  await flushPromises()
  return wrapper
}

const paths = (wrapper: Awaited<ReturnType<typeof desk>>) => wrapper.findAll('svg[data-wires] path').map(path => path.attributes('d')!.split(/[A-Z]/)[1]!.trim())

describe('findingDesk', () => {
  it('stands the panel after the code', async () => {
    const wrapper = await desk({ cited: true })

    expect(wrapper.get('article').element.compareDocumentPosition(wrapper.get('[data-slot="panel"]').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(wrapper.get('[data-slot="panel"]').findAll('[data-seat]')).toHaveLength(3)
  })

  it('wires the cited line to each vote that says something', async () => {
    const wrapper = await desk({ cited: true })

    expect(paths(wrapper)).toEqual(['606 110', '606 110'])
  })

  it('wires from the claim where no line is cited', async () => {
    const wrapper = await desk({ cited: false })

    expect(paths(wrapper)).toEqual(['606 316', '606 316'])
  })

  it('draws no wire with no vote', async () => {
    const wrapper = await desk({ cited: true }, [])

    expect(wrapper.find('svg').exists()).toBe(false)
  })
})
