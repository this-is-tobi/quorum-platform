import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { stubResizeObserver } from '~/test/resize'
import { useWires } from './useWires'

interface Box { left: number, top: number, width: number, height: number }

// happy-dom lays nothing out: each element says its own box, which a browser would have measured.
function boxed(element: Element, box: Box) {
  element.getBoundingClientRect = () => ({ ...box, right: box.left + box.width, bottom: box.top + box.height, x: box.left, y: box.top, toJSON: () => box })
}

let wide = true
const listeners = new Set<(event: { matches: boolean }) => void>()
let observer: ReturnType<typeof stubResizeObserver>

/** The window crosses 940px, either way, and tells who listens. */
function cross(to: boolean) {
  wide = to
  listeners.forEach(listener => listener({ matches: to }))
}

beforeEach(() => {
  wide = true
  listeners.clear()
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: wide && query === '(min-width: 940px)',
    media: query,
    addEventListener: (_: string, listener: (event: { matches: boolean }) => void) => listeners.add(listener),
    removeEventListener: (_: string, listener: (event: { matches: boolean }) => void) => listeners.delete(listener),
  }))
  observer = stubResizeObserver()
})

afterEach(() => {
  vi.unstubAllGlobals()
})

interface Given { line?: Box, cited?: boolean, marks?: Box[], claim?: boolean }

async function desk(given: Given) {
  const root = ref<HTMLElement | null>(null)
  let wires: ReturnType<typeof useWires> | undefined
  const marks = ref(given.marks ?? [])
  // What the component reads when it draws: changed, it is drawn again with nothing resized.
  const drawn = ref(0)
  const wrapper = mount(defineComponent({
    setup() {
      wires = useWires(root, () => root.value?.querySelector('[data-line]') ?? null, () => [...root.value?.querySelectorAll('[data-seat]') ?? []])
      return () => h('div', { ref: root, id: 'desk', 'data-drawn': drawn.value }, [
        h('article', { 'data-sheet': '' }, given.line === undefined ? [] : [h('div', { 'data-line': '', 'aria-current': given.cited === false ? undefined : 'location' })]),
        h('div', marks.value.map((_, at) => h('span', { 'data-seat': '', key: at }))),
      ])
    },
  }), { attachTo: document.body })
  const element = wrapper.element as HTMLElement
  boxed(element, { left: 100, top: 50, width: 1000, height: 600 })
  boxed(element.querySelector('article')!, { left: 100, top: 50, width: 700, height: 600 })
  if (given.line !== undefined) {
    boxed(element.querySelector('[data-line]')!, given.line)
  }
  element.querySelectorAll('[data-seat]').forEach((mark, at) => boxed(mark, marks.value[at]!))
  observer.resize(element, 1000)
  await flushPromises()
  async function redraw() {
    drawn.value++
    await flushPromises()
  }
  return { wrapper, element, wires: wires!, redraw }
}

const line = { left: 100, top: 150, width: 2000, height: 26 }
const marks = [{ left: 870, top: 60, width: 28, height: 28 }, { left: 870, top: 150, width: 28, height: 28 }]

describe('useWires', () => {
  it('runs a wire from the right edge of the sheet at the middle of the cited line to each mark, four pixels short of it', async () => {
    const { wrapper, wires } = await desk({ line, marks })

    expect(wires.value).toEqual([
      { d: 'M706 113C740 113 732 24 766 24', end: { x: 700, y: 113 } },
      { d: 'M706 113C740 113 732 114 766 114', end: { x: 700, y: 113 } },
    ])
    wrapper.unmount()
  })

  it('wires the votes to the claim when no line is cited, near its top', async () => {
    const { wrapper, wires } = await desk({ line, cited: false, marks: [marks[0]!] })

    expect(wires.value).toEqual([{ d: 'M706 116C740 116 732 24 766 24', end: { x: 700, y: 116 } }])
    wrapper.unmount()
  })

  it('draws nothing under 940px, where the panel is under the code', async () => {
    wide = false
    const { wrapper, wires } = await desk({ line, marks })

    expect(wires.value).toEqual([])
    wrapper.unmount()
  })

  it('draws nothing with nothing to leave from, or nothing to reach', async () => {
    expect((await desk({ marks })).wires.value).toEqual([])
    expect((await desk({ line, marks: [] })).wires.value).toEqual([])
  })

  it('measures again when the desk or either side of it changes its size', async () => {
    const { wrapper, element, wires } = await desk({ line, marks: [marks[0]!] })

    boxed(element.querySelector('[data-seat]')!, { left: 870, top: 80, width: 28, height: 28 })
    observer.resize(element.children[1]!, 300)
    await flushPromises()

    expect(wires.value[0]!.d).toBe('M706 113C740 113 732 44 766 44')
    boxed(element.querySelector('[data-line]')!, { ...line, top: 200 })
    observer.resize(element.children[0]!, 700)
    await flushPromises()

    expect(wires.value[0]!.d).toBe('M706 163C740 163 732 44 766 44')
    wrapper.unmount()
  })

  it('measures again when the component is drawn again, with no size changed', async () => {
    const { wrapper, element, wires, redraw } = await desk({ line, marks: [marks[0]!] })

    boxed(element.querySelector('[data-seat]')!, { left: 870, top: 80, width: 28, height: 28 })
    await redraw()

    expect(wires.value[0]!.d).toBe('M706 113C740 113 732 44 766 44')
    wrapper.unmount()
  })

  it('draws the wires when the window reaches 940px and takes them away when it falls under it', async () => {
    wide = false
    const { wrapper, wires } = await desk({ line, marks })
    expect(wires.value).toEqual([])

    cross(true)
    await flushPromises()
    expect(wires.value).toHaveLength(2)

    cross(false)
    await flushPromises()
    expect(wires.value).toEqual([])
    wrapper.unmount()
  })

  it('leaves no element observed and no listener of the window behind it once the component is gone', async () => {
    const { wrapper } = await desk({ line, marks })
    expect(observer.observed()).not.toEqual([])
    expect(listeners.size).toBeGreaterThan(0)

    wrapper.unmount()

    expect(observer.observed()).toEqual([])
    expect(listeners.size).toBe(0)
  })
})
