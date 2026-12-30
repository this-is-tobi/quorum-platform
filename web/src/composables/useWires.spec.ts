import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { stubResizeObserver } from '~/test/resize'
import { useBus, useWires } from './useWires'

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
    matches: wide && query === '(min-width: 58.75rem)',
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

interface Team { people: number, projects: number }

/** A team's two sheets side by side, each a list of rows 58px high under each other, the people's on the left. */
async function teamDesk({ people, projects }: Team) {
  const root = ref<HTMLElement | null>(null)
  const listed = ref({ people, projects })
  let bus: ReturnType<typeof useBus> | undefined
  const rows = (kind: 'person' | 'project') => [...root.value?.querySelectorAll(`[data-${kind}]`) ?? []]
  const wrapper = mount(defineComponent({
    setup() {
      bus = useBus(root, () => rows('person'), () => rows('project'))
      const sheet = (kind: 'person' | 'project', length: number) => h('div', { 'data-sheet': kind }, h('ul', Array.from({ length }, (_, at) => h('li', { [`data-${kind}`]: '', key: at }))))
      return () => h('div', { ref: root }, [sheet('person', listed.value.people), sheet('project', listed.value.projects)])
    },
  }), { attachTo: document.body })
  const element = wrapper.element as HTMLElement
  const measure = () => {
    boxed(element, { left: 100, top: 50, width: 1000, height: 600 })
    boxed(element.querySelector('[data-sheet="person"]')!, { left: 100, top: 80, width: 452, height: 300 })
    boxed(element.querySelector('[data-sheet="project"]')!, { left: 648, top: 80, width: 452, height: 300 })
    for (const kind of ['person', 'project']) {
      element.querySelectorAll(`[data-${kind}]`).forEach((row, at) => boxed(row, { left: kind === 'person' ? 100 : 648, top: 90 + 58 * at, width: 452, height: 58 }))
    }
  }
  measure()
  observer.resize(element, 1000)
  await flushPromises()
  async function list(next: Team) {
    listed.value = next
    await flushPromises()
    measure()
    observer.resize(element, 1000)
    await flushPromises()
  }
  return { wrapper, bus: bus!, list }
}

describe('useBus', () => {
  it('runs one line beside the people and one wire from it to each project, with a ring at each end', async () => {
    const { wrapper, bus } = await teamDesk({ people: 3, projects: 3 })

    expect(bus.value.paths).toEqual([
      'M452 69H472M452 127H472M452 185H472M472 69V185',
      'M472 127C512 127 508 69 548 69',
      'M472 127C512 127 508 127 548 127',
      'M472 127C512 127 508 185 548 185',
    ])
    expect(bus.value.rings).toEqual([{ x: 452, y: 69 }, { x: 452, y: 127 }, { x: 452, y: 185 }, { x: 548, y: 69 }, { x: 548, y: 127 }, { x: 548, y: 185 }])
    wrapper.unmount()
  })

  it.each([
    ['nobody', { people: 0, projects: 3 }],
    ['no project', { people: 3, projects: 0 }],
    ['15 people', { people: 15, projects: 3 }],
    ['15 projects', { people: 3, projects: 15 }],
  ])('draws nothing for a team with %s', async (_, team) => {
    const { wrapper, bus } = await teamDesk(team)

    expect(bus.value).toEqual({ paths: [], rings: [] })
    wrapper.unmount()
  })

  it('draws 14 people and 14 projects', async () => {
    const { wrapper, bus } = await teamDesk({ people: 14, projects: 14 })

    expect(bus.value.paths).toHaveLength(15)
    wrapper.unmount()
  })

  it('draws nothing at 939px, where the sheets are one under the other, and again at 940px', async () => {
    wide = false
    const { wrapper, bus } = await teamDesk({ people: 3, projects: 3 })
    expect(bus.value.paths).toEqual([])

    cross(true)
    await flushPromises()

    expect(bus.value.paths).toHaveLength(4)
    wrapper.unmount()
  })

  it('follows a row that leaves, and draws nothing once the last one has', async () => {
    const { wrapper, bus, list } = await teamDesk({ people: 2, projects: 1 })
    expect(bus.value.paths).toEqual(['M452 69H472M452 127H472M472 69V127', 'M472 98C512 98 508 69 548 69'])

    await list({ people: 1, projects: 1 })
    expect(bus.value.paths).toEqual(['M452 69H472M472 69V69', 'M472 69C512 69 508 69 548 69'])

    await list({ people: 0, projects: 1 })
    expect(bus.value).toEqual({ paths: [], rings: [] })
    wrapper.unmount()
  })
})
