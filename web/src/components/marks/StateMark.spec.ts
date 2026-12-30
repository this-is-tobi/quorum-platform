import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import StateMark from './StateMark.vue'

const draw = (judgement: string, size?: number) => mount(StateMark, { props: { judgement, ...(size === undefined ? {} : { size }) } })

/** The shapes a mark is made of, in the order they are drawn: a ring has no fill. */
function shapes(wrapper: ReturnType<typeof draw>) {
  return wrapper.findAll('circle, path').map((shape) => {
    if (shape.element.localName === 'path') {
      return 'path'
    }
    return shape.attributes('fill') === 'none' ? 'ring' : 'disc'
  })
}

describe('stateMark', () => {
  it.each([
    ['undecided', ['ring'], 'text-(--qp-undecided)'],
    ['true', ['disc'], 'text-(--qp-true)'],
    ['not-exploitable', ['ring', 'disc'], 'text-(--qp-not-exploitable)'],
    ['false', ['ring', 'path'], 'text-(--qp-false)'],
  ] as const)('draws %s as its own shape, in its own colour', (judgement, drawn, colour) => {
    const wrapper = draw(judgement)

    expect(shapes(wrapper)).toEqual(drawn)
    expect(wrapper.classes()).toContain(colour)
  })

  it('draws a judgement a later version adds as undecided', () => {
    expect(draw('later').html()).toBe(draw('undecided').html())
  })

  it('does not take the name of a property every object has for a judgement', () => {
    expect(draw('constructor').html()).toBe(draw('undecided').html())
  })

  it('is hidden from a reader, sized in rem by its attributes, 18 px at the usual text size by default, and styled by no attribute', () => {
    const wrapper = draw('true')

    expect(wrapper.attributes('aria-hidden')).toBe('true')
    expect(wrapper.attributes('width')).toBe('1.125rem')
    expect(wrapper.attributes('height')).toBe('1.125rem')
    expect(wrapper.html()).not.toContain('style=')
    expect(draw('true', 12).attributes()).toMatchObject({ width: '0.75rem', height: '0.75rem' })
  })

  it('carries the class by which the app\'s own drawings are told from one a result\'s text could make', () => {
    expect(draw('false').classes()).toContain('qp-glyph')
  })
})
