import type { VueWrapper } from '@vue/test-utils'

/** The shapes a mark is made of, in the order they are drawn: a ring has no fill. */
export function shapes(wrapper: VueWrapper) {
  return wrapper.findAll('circle, path').map((shape) => {
    if (shape.element.localName === 'path') {
      return 'path'
    }
    return shape.attributes('fill') === 'none' ? 'ring' : 'disc'
  })
}
