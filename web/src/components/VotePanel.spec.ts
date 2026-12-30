import type { VoteLine } from '~/lib/words/finding'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { h } from 'vue'
import VotePanel from './VotePanel.vue'

const vote = (lens: string, answer: string, extra: Partial<VoteLine> = {}): VoteLine => ({ lens, answer, ...extra })
const votes = [
  vote('reachability', 'keep', { reasoning: 'It comes from the request.' }),
  vote('impact', 'keep'),
  vote('defenses', 'reject', { reasoning: 'Nothing happens.' }),
]

const panel = (given: VoteLine[] = votes, slots: Record<string, () => unknown> = {}) => mount(VotePanel, { props: { votes: given }, slots })
const counts = (wrapper: ReturnType<typeof panel>) => wrapper.findAll('[data-tally] > span').map(part => part.text())

describe('votePanel', () => {
  it('counts who keeps and who rejects over the votes', () => {
    expect(counts(panel())).toEqual(['2 keep it', '1 rejects it'])
  })

  it('counts a failed vote only when one failed, and says zero who reject', () => {
    expect(counts(panel([vote('reachability', 'keep'), vote('impact', 'failed: a timeout'), vote('defenses', 'keep')]))).toEqual(['2 keep it', '0 reject it', '1 failed'])
  })

  it('lists a lens a row under the name Votes, five lenses five rows, in the order the result lists them', () => {
    const five = ['a', 'b', 'c', 'd', 'e'].map(lens => vote(lens, 'keep'))
    const wrapper = panel(five)

    expect(wrapper.get('ol').attributes('aria-label')).toBe('Votes')
    expect(wrapper.findAll('ol > li')).toHaveLength(5)
    expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['a keeps it', 'b keeps it', 'c keeps it', 'd keeps it', 'e keeps it'])
  })

  it('draws each lens with its answer, its reasoning and a mark of its kind, which the wires end on', () => {
    const wrapper = panel([...votes, vote('security', 'failed: a timeout'), vote('absent', 'keep', { reasoning: 'No test.', coverage: 'the cited line: zero' })])
    const rows = wrapper.findAll('ol > li')

    expect(rows.map(row => row.get('h2').text())).toEqual(['reachability keeps it', 'impact keeps it', 'defenses rejects it', 'security failed: a timeout', 'absent keeps it'])
    expect(rows.map(row => row.get('[data-seat]').attributes('data-seat'))).toEqual(['keep', 'keep', 'reject', 'failed', 'keep'])
    expect(rows.map(row => row.get('[data-seat] svg').attributes('width'))).toEqual(['1.75rem', '1.75rem', '1.75rem', '1.75rem', '1.75rem'])
    expect(rows.map(row => row.get('[data-seat] svg').attributes('aria-hidden'))).toEqual(['true', 'true', 'true', 'true', 'true'])
    expect(rows[0]!.text()).toContain('It comes from the request.')
    expect(rows[1]!.find('p').exists()).toBe(false)
    expect(rows[4]!.text()).toContain('No test. · the cited line: zero')
  })

  it('takes what its caller says under the count, and works with nothing there', () => {
    const wrapper = panel(votes, { default: () => h('p', 'the public view withheld reasoning') })

    const order = [...wrapper.element.querySelectorAll('[data-tally], p, ol')].map(element => element.getAttribute('data-tally') !== null ? 'tally' : element.tagName)
    expect(order.slice(0, 3)).toEqual(['tally', 'P', 'OL'])
    expect(panel().element.querySelector('[data-tally] + p')).toBeNull()
  })

  it('draws a lens and a reasoning as the text they are', () => {
    const wrapper = panel([vote(`<b>${String.fromCharCode(0x202E)}`, 'keep', { reasoning: '<img src=x>' })])

    expect(wrapper.find('b b').exists()).toBe(false)
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.get('h2').text()).toContain('<b><U+202E>')
    expect(wrapper.text()).toContain('<img src=x>')
  })

  it('counts no vote for an unreviewed finding', () => {
    expect(counts(panel([]))).toEqual(['0 keep it', '0 reject it'])
  })
})
