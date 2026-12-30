import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import RunMark from './RunMark.vue'

type State = 'whole' | 'gaps' | 'unread' | 'refused'

const draw = (state: State, size?: number) => mount(RunMark, { props: { state, ...(size === undefined ? {} : { size }) } })

/** The shapes a mark is made of, in the order they are drawn: a ring has no fill. */
function shapes(wrapper: ReturnType<typeof draw>) {
  return wrapper.findAll('circle, path').map((shape) => {
    if (shape.element.localName === 'path') {
      return 'path'
    }
    return shape.attributes('fill') === 'none' ? 'ring' : 'disc'
  })
}

describe('runMark', () => {
  it.each([
    ['whole', ['disc', 'path'], 'text-(--qp-good)'],
    ['gaps', ['path', 'path'], 'text-(--qp-undecided)'],
    ['unread', ['ring'], 'text-muted-foreground'],
    ['refused', ['disc', 'path'], 'text-(--qp-true)'],
  ] as const)('draws a run that is %s as its own shape, in its own colour', (state, drawn, colour) => {
    const wrapper = draw(state)

    expect(shapes(wrapper)).toEqual(drawn)
    expect(wrapper.classes()).toContain(colour)
  })

  it('draws the sign inside a filled shape in the colour that stands on it', () => {
    for (const state of ['whole', 'gaps', 'refused'] as const) {
      const sign = draw(state).findAll('path').at(-1)

      expect(sign?.classes()).toContain('stroke-(--qp-on)')
    }
  })

  it('tells a whole run from a refused one by its sign, not by the colour of its disc alone', () => {
    const whole = draw('whole').findAll('path').at(-1)?.attributes('d')
    const refused = draw('refused').findAll('path').at(-1)?.attributes('d')

    expect(whole).toBeDefined()
    expect(whole).not.toBe(refused)
  })

  it('is hidden from a reader, sized in rem by its attributes, 18 px at the usual text size by default, and styled by no attribute', () => {
    const wrapper = draw('gaps')

    expect(wrapper.attributes('aria-hidden')).toBe('true')
    expect(wrapper.attributes('width')).toBe('1.125rem')
    expect(wrapper.attributes('height')).toBe('1.125rem')
    expect(wrapper.html()).not.toContain('style=')
    expect(wrapper.classes()).toContain('qp-glyph')
    expect(draw('whole', 24).attributes()).toMatchObject({ width: '1.5rem', height: '1.5rem' })
  })
})
