import type { JudgedCounts } from '~/lib/seats'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { doorSeats, freeSeats, pageRoom, seatsOf } from '~/lib/seats'
import { emptySeatsLabel, halfCircleLabel } from '~/lib/words/seats'
import HalfCircle from './HalfCircle.vue'
import StateShape from './marks/StateShape.vue'

const counts: JudgedCounts = { undecided: 12, true: 7, 'not-exploitable': 4, false: 8 }

const draw = (props: InstanceType<typeof HalfCircle>['$props'], slots: Record<string, string> = {}) => mount(HalfCircle, { props, slots })

describe('halfCircle', () => {
  it('is one image named by what is open and how it is judged', () => {
    const wrapper = draw({ seating: seatsOf(counts, pageRoom), label: halfCircleLabel(31, counts, 0, 0) })

    const images = wrapper.findAll('[role="img"]')
    expect(images).toHaveLength(1)
    expect(images[0]!.attributes('aria-label')).toBe('31 open findings: 12 undecided, 7 true, 4 not exploitable, 8 false')
  })

  it('says in its name what is suppressed, which has no seat', () => {
    const wrapper = draw({ seating: seatsOf(counts, pageRoom), label: halfCircleLabel(34, counts, 3, 0) })

    expect(wrapper.find('[role="img"]').attributes('aria-label')).toBe('34 open findings: 12 undecided, 7 true, 4 not exploitable, 8 false, 3 suppressed')
    expect(wrapper.findAllComponents(StateShape)).toHaveLength(31)
  })

  it('draws a seat of the radius of its seating for each finding, in the colour of its judgement', () => {
    const seating = seatsOf(counts, pageRoom)
    const wrapper = draw({ seating, label: 'a' })

    const shapes = wrapper.findAllComponents(StateShape)
    expect(shapes.map(shape => shape.props('kind'))).toEqual(seating.seats.map(seat => seat.judgement))
    expect(shapes.map(shape => [shape.props('x'), shape.props('y'), shape.props('radius')])).toEqual(seating.seats.map(seat => [seat.x, seat.y, 16]))
    for (const [at, group] of wrapper.findAll('svg > g').entries()) {
      expect(group.classes()).toHaveLength(2)
      expect(group.classes()).toEqual(expect.arrayContaining([`text-(--qp-${seating.seats[at]!.judgement})`, 'forced-colors:text-[CanvasText]']))
    }
  })

  it('draws a free seat as an empty outline in the tone of a control\'s edge, grey under forced colours', () => {
    const wrapper = draw({ seating: freeSeats(31, pageRoom), label: emptySeatsLabel })

    const seats = wrapper.findAll('svg > g')
    expect(seats).toHaveLength(31)
    expect(seats[0]!.classes()).toEqual(['text-(--input)', 'forced-colors:text-[GrayText]'])
    expect(seats[0]!.find('circle').attributes()).toMatchObject({ r: '13.6', fill: 'none', stroke: 'currentColor', 'stroke-width': '3.52' })
    expect(wrapper.findAllComponents(StateShape)).toHaveLength(0)
    expect(wrapper.find('[role="img"]').attributes('aria-label')).toBe('No finding yet: every seat is empty')
  })

  it('draws the seat that is yours as a full disc in the text\'s colour, which forced colours keep', () => {
    const wrapper = draw({ seating: doorSeats() })

    const yours = wrapper.findAll('svg > g').filter(group => group.classes().includes('text-foreground'))
    expect(yours).toHaveLength(1)
    expect(yours[0]!.classes()).toContain('forced-colors:text-[CanvasText]')
    expect(yours[0]!.find('circle').attributes()).toMatchObject({ r: '16', fill: 'currentColor' })
    expect(wrapper.findAllComponents(StateShape)).toHaveLength(0)
  })

  it('is no image without a name, so that the seats of a door say nothing', () => {
    const wrapper = draw({ seating: doorSeats() })

    expect(wrapper.find('[role="img"]').exists()).toBe(false)
    expect(wrapper.find('[aria-label]').exists()).toBe(false)
    expect(wrapper.find('svg').attributes('aria-hidden')).toBe('true')
  })

  it('draws in the size of its room, filling its place and never wider than it', () => {
    const svg = draw({ seating: seatsOf(counts, pageRoom), label: 'a' }).find('svg')

    expect(svg.attributes('viewBox')).toBe('0 0 488 260')
    expect(svg.classes()).toEqual(expect.arrayContaining(['block', 'h-auto', 'w-full']))
    expect(svg.attributes('width')).toBeUndefined()
  })

  it('hides its svg, which carries the class by which the app\'s own drawings are told from one a result\'s text could make', () => {
    const wrapper = draw({ seating: seatsOf(counts, pageRoom), label: 'a' })

    expect(wrapper.find('svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.find('svg').classes()).toContain('qp-glyph')
    expect(wrapper.find('[role="img"]').element.contains(wrapper.find('svg').element)).toBe(true)
  })

  it('takes no focus and styles nothing by an attribute', () => {
    const wrapper = draw({ seating: seatsOf(counts, pageRoom), label: 'a' })

    expect(wrapper.find('a, button, input, [tabindex]').exists()).toBe(false)
    expect(wrapper.html()).not.toContain('style=')
  })

  it('lays the caption over the drawing, outside the image, and draws none without one', () => {
    const captioned = draw({ seating: seatsOf(counts, pageRoom), label: 'a' }, { caption: '<strong>12</strong>' })
    const bare = draw({ seating: seatsOf(counts, pageRoom), label: 'a' })

    expect(captioned.find('figcaption strong').text()).toBe('12')
    expect(captioned.find('[role="img"] figcaption').exists()).toBe(false)
    expect(bare.find('figcaption').exists()).toBe(false)
  })
})
