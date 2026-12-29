import type { JudgedCounts } from '~/lib/seats'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import StateMark from './marks/StateMark.vue'
import SeatRow from './SeatRow.vue'

const draw = (counts: JudgedCounts) => mount(SeatRow, { props: { counts } })

describe('seatRow', () => {
  it('draws a mark for each finding, by judgement in the order of the seats', () => {
    const wrapper = draw({ undecided: 2, true: 1, 'not-exploitable': 0, false: 3 })

    expect(wrapper.findAllComponents(StateMark).map(mark => mark.props())).toEqual(
      ['undecided', 'undecided', 'true', 'false', 'false', 'false'].map(judgement => ({ judgement, size: 16 })),
    )
  })

  it('is one image named by its counts, in which nothing takes the focus', () => {
    const wrapper = draw({ undecided: 9, true: 3, 'not-exploitable': 0, false: 2 })

    expect(wrapper.attributes('role')).toBe('img')
    expect(wrapper.attributes('aria-label')).toBe('9 undecided, 3 true, 2 false')
    expect(wrapper.find('a, button, [tabindex]').exists()).toBe(false)
    expect(wrapper.html()).not.toContain('style=')
  })

  it('draws nothing where there is nothing, not an image with no name', () => {
    expect(draw({ undecided: 0, true: 0, 'not-exploitable': 0, false: 0 }).find('[role="img"]').exists()).toBe(false)
  })
})
