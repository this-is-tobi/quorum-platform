import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import StateMark from './StateMark.vue'
import VoteMark from './VoteMark.vue'

const draw = (kind: 'keep' | 'reject' | 'failed', size?: number) => mount(VoteMark, { props: { kind, ...(size === undefined ? {} : { size }) } })

/** The shapes a mark is made of, in the order they are drawn: a ring has no fill. */
function shapes(wrapper: ReturnType<typeof draw>) {
  return wrapper.findAll('circle, path').map((shape) => {
    if (shape.element.localName === 'path') {
      return 'path'
    }
    return shape.attributes('fill') === 'none' ? 'ring' : 'disc'
  })
}

describe('voteMark', () => {
  it.each([
    ['keep', ['disc'], 'text-foreground'],
    ['reject', ['ring'], 'text-foreground'],
    ['failed', ['ring', 'path'], 'text-muted-foreground'],
  ] as const)('draws %s as its own shape, in a text colour', (kind, drawn, colour) => {
    const wrapper = draw(kind)

    expect(shapes(wrapper)).toEqual(drawn)
    expect(wrapper.classes()).toContain(colour)
  })

  // Both are struck rings: the colour alone must not tell a failed vote from a judgement of false.
  it('strikes a failed vote the other way from a false judgement, with a ring as heavy as a reject\'s', () => {
    const failed = draw('failed')
    const judged = mount(StateMark, { props: { judgement: 'false' } })

    expect(failed.get('path').attributes('d')).not.toBe(judged.get('path').attributes('d'))
    expect(failed.get('circle').attributes('stroke-width')).toBe(draw('reject').get('circle').attributes('stroke-width'))
  })

  it('is hidden from a reader, sized in rem by its attributes, 18 px at the usual text size by default, and styled by no attribute', () => {
    const wrapper = draw('keep')

    expect(wrapper.attributes('aria-hidden')).toBe('true')
    expect(wrapper.attributes('width')).toBe('1.125rem')
    expect(wrapper.attributes('height')).toBe('1.125rem')
    expect(wrapper.html()).not.toContain('style=')
    expect(wrapper.classes()).toContain('qp-glyph')
    expect(draw('failed', 14).attributes()).toMatchObject({ width: '0.875rem', height: '0.875rem' })
  })
})
