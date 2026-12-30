import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import FactList from './FactList.vue'

const facts = [
  { label: 'Gaps', items: [{ text: 'security: the file was held back as a secret', under: 'src/a.ts' }, { text: 'code-review: quota' }] },
  { label: 'Left out', items: [{ path: 'bun.lock', text: ': a path review skipped the file (a lockfile)' }] },
]
const draw = (props: Partial<{ title: string, facts: Array<{ label: string, items: object[] }> }> = {}) => mount(FactList, { props: { title: 'What it met', facts, ...props } })

describe('factList', () => {
  it('is a part named by its heading, with a term for each line and what it holds beside it', () => {
    const wrapper = draw()
    const heading = wrapper.get('h2')

    expect(heading.text()).toBe('What it met')
    expect(wrapper.get('section').attributes('aria-labelledby')).toBe(heading.attributes('id'))
    expect(wrapper.findAll('dt').map(term => term.text())).toEqual(['Gaps', 'Left out'])
    expect(wrapper.findAll('dd')[0]!.findAll('li').map(item => item.findAll('[data-shown-text]').map(line => line.text()))).toEqual([
      ['security: the file was held back as a secret', 'src/a.ts'],
      ['code-review: quota'],
    ])
    expect(wrapper.findAll('dd')[1]!.get('li').text()).toBe('bun.lock: a path review skipped the file (a lockfile)')
  })

  it('writes a path in the code\'s face, before its words or under them', () => {
    const [gaps, left] = draw().findAll('dd')

    expect(left!.findAll('.font-mono').map(path => path.text())).toEqual(['bun.lock'])
    expect(gaps!.findAll('.font-mono').map(path => path.text())).toEqual(['src/a.ts'])
  })

  it('draws what a result wrote as text, with the characters a person could not see made visible', () => {
    const hostile = `<img src=x>${String.fromCharCode(0x202E)}`
    const wrapper = draw({ facts: [{ label: 'Flags', items: [{ path: hostile, text: hostile, under: hostile }] }] })

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.html()).not.toContain(String.fromCharCode(0x202E))
    expect(wrapper.findAll('[data-shown-text]').map(line => line.text())).toEqual(['<img src=x><U+202E>', '<img src=x><U+202E>', '<img src=x><U+202E>'])
  })

  it('draws a line that has no name under a term for a screen reader alone, what it holds where the others are', () => {
    const wrapper = draw({ facts: [{ label: '', items: [{ text: 'a line this release does not know' }] }] })

    // With no term of its own, a screen reader takes it as part of the term above.
    expect(wrapper.get('dt').text()).toBe('a line with no name')
    expect(wrapper.get('dt').classes()).toContain('sr-only')
    expect(wrapper.get('dd').text()).toBe('a line this release does not know')
    expect(wrapper.get('dd').classes()).toContain('min-[58.75rem]:col-start-2')
  })

  it('makes visible in a term the characters a person could not see', () => {
    const wrapper = draw({ facts: [{ label: `Audit${String.fromCharCode(0x202E)}`, items: [{ text: 'kept' }] }] })

    expect(wrapper.get('dt').text()).toBe('Audit<U+202E>')
  })

  it('draws nothing when there is no line', () => {
    expect(draw({ facts: [] }).find('section').exists()).toBe(false)
  })
})
