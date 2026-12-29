import type { EvidenceRow } from '~/lib/words/finding'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { h } from 'vue'
import { evidenceRows } from '~/lib/words/finding'
import CodeSheet from './CodeSheet.vue'

const evidence = ' export function runQuery(params) {\n+  const text = params.name\n   return db.query(text)'
const claim = () => h('h1', 'The name reaches the query.')

function sheet(props: Partial<{ file: string, inside: string, rows: EvidenceRow[], quoted: boolean, empty: string }> = {}, slots: Record<string, () => unknown> = { default: claim }) {
  return mount(CodeSheet, { props: { file: 'src/db/query.ts', rows: evidenceRows(evidence, 1, 88), ...props }, slots })
}

function lists(wrapper: ReturnType<typeof sheet>) {
  return wrapper.findAll('ol').map(list => ({
    name: list.attributes('aria-label'),
    focusable: list.attributes('tabindex'),
    rows: list.findAll('li').map(row => row.element.textContent),
  }))
}

describe('codeSheet', () => {
  it('says the file, and the function the finding is in, over the code', () => {
    expect(sheet({ inside: 'runQuery' }).get('p').text()).toBe('src/db/query.ts in runQuery')
    expect(sheet().get('p').text()).toBe('src/db/query.ts')
  })

  it('cuts the rows after the cited one, which is marked where it is, and puts the claim between the two lists', () => {
    const wrapper = sheet()

    expect(lists(wrapper)).toEqual([
      { name: 'Evidence, up to the cited line', focusable: '0', rows: ['87 export function runQuery(params) {', '88+  const text = params.name'] },
      { name: 'Evidence, after the cited line', focusable: '0', rows: ['89   return db.query(text)'] },
    ])
    expect(wrapper.findAll('[aria-current="location"]')).toHaveLength(1)
    expect(wrapper.get('[aria-current="location"]').text()).toContain('const text = params.name')
    const order = [...wrapper.element.querySelectorAll('ol, h1')].map(element => element.getAttribute('aria-label') ?? element.tagName)
    expect(order).toEqual(['Evidence, up to the cited line', 'H1', 'Evidence, after the cited line'])
  })

  it('draws one list and no second one when the cited row is the last', () => {
    const wrapper = sheet({ rows: evidenceRows(' a\n+b', 1, 5) })

    expect(lists(wrapper).map(list => list.name)).toEqual(['Evidence, up to the cited line'])
  })

  it('draws one list named Evidence and then the claim when no row is cited', () => {
    const wrapper = sheet({ rows: evidenceRows(evidence, undefined, 88) })

    expect(lists(wrapper).map(list => [list.name, list.rows.length])).toEqual([['Evidence', 3]])
    expect(wrapper.find('[aria-current]').exists()).toBe(false)
    expect(wrapper.element.querySelector('ol')!.compareDocumentPosition(wrapper.element.querySelector('h1')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('says, where the code would be, the words its caller gives for no code, then the claim', () => {
    const wrapper = sheet({ rows: [], empty: 'The result quotes no code.' })

    expect(wrapper.find('ol').exists()).toBe(false)
    expect(wrapper.text()).toContain('The result quotes no code.')
    const words = wrapper.findAll('p').find(p => p.text() === 'The result quotes no code.')!
    expect(words.element.compareDocumentPosition(wrapper.get('h1').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('says nothing where there is no code and no words for it, and no words for it over code', () => {
    expect(sheet({ rows: [] }).findAll('p')).toHaveLength(1)
    expect(sheet({ empty: 'No code.' }).text()).not.toContain('No code.')
  })

  it('says nothing of the quote where there are no lines to hold it', () => {
    expect(sheet({ rows: [], quoted: false }).text()).not.toContain('the quoted code is')
  })

  it.each([
    [true, 'the quoted code is in these lines'],
    [false, 'the quoted code is not in these lines'],
  ])('says under the code whether the quote was found, %s, with a mark for each answer', (quoted, words) => {
    const wrapper = sheet({ quoted })

    expect(wrapper.findAll('p').at(-1)!.text()).toBe(words)
    expect(wrapper.findAll('p').at(-1)!.get('svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.findAll('p').at(-1)!.get('svg').classes()).toContain(quoted ? 'text-(--qp-good)' : 'text-(--qp-undecided)')
  })

  it('says nothing of a quote the result did not look for', () => {
    expect(sheet().text()).not.toContain('quoted code')
  })

  it('marks the cited row of a finding of a whole file, at line 0, and numbers none', () => {
    const wrapper = sheet({ rows: evidenceRows(evidence, 1, 0), quoted: true })

    expect(wrapper.get('[aria-current="location"]').text()).toContain('const text = params.name')
    expect(wrapper.findAll('li').map(row => row.element.querySelector('span')!.textContent)).toEqual(['', '', ''])
    expect(wrapper.text()).not.toContain('line 0')
  })

  it('draws the rows with no column of numbers when none has one, as the two sides of a possible match', () => {
    const wrapper = sheet({ rows: evidenceRows(evidence, undefined, 41) })

    expect(lists(wrapper)[0]!.rows).toEqual([' export function runQuery(params) {', '+  const text = params.name', '   return db.query(text)'])
  })

  it('draws every row as the text it is, with the characters a person could not see made visible', () => {
    const hostile = `+<img src=x onerror=alert(1)>${String.fromCharCode(0x202E)}`
    const wrapper = sheet({ file: `src/${String.fromCharCode(0x202E)}.ts`, inside: '<b>', rows: evidenceRows(hostile, 0, 1) })

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.find('b').exists()).toBe(false)
    expect(wrapper.get('p').text()).toBe('src/<U+202E>.ts in <b>')
    expect(wrapper.get('li').text()).toContain('<img src=x onerror=alert(1)><U+202E>')
  })

  it('lets its caller draw what stands over the code in place of the file', () => {
    const wrapper = sheet({}, { head: () => h('h3', '#130, new in run #20'), default: claim })

    expect(wrapper.find('h3').text()).toBe('#130, new in run #20')
    expect(wrapper.text()).not.toContain('src/db/query.ts')
  })
})
