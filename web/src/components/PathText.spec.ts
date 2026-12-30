import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import PathText from './PathText.vue'

// Mounted in a line of its own, so that what stands in the line is what a caller's element would hold.
const drawn = (text: string) => mount({ components: { PathText }, template: `<p><PathText :text="text" /></p>`, data: () => ({ text }) })

describe('pathText', () => {
  it('draws a path whole, with a place to break after each slash and nowhere else', () => {
    const line = drawn('src/payments/refund.ts')

    expect(line.text()).toBe('src/payments/refund.ts')
    expect(Array.from<Element, string>(line.element.children, child => child.tagName)).toEqual(['SPAN', 'WBR', 'SPAN', 'WBR', 'SPAN'])
    expect(line.findAll('[data-shown-text]').map(part => part.text())).toEqual(['src/', 'payments/', 'refund.ts'])
  })

  it('writes each character a person could not see as its label, as every text of a result is', () => {
    expect(drawn(`src/a${String.fromCharCode(0x202E)}b.ts`).text()).toBe('src/a<U+202E>b.ts')
  })

  it('draws a name with no slash as one part, with no place to break', () => {
    const line = drawn('refund.ts')

    expect(line.findAll('wbr')).toHaveLength(0)
    expect(line.findAll('[data-shown-text]')).toHaveLength(1)
  })
})
