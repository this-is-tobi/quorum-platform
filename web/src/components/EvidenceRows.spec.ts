import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import EvidenceRows from './EvidenceRows.vue'

const evidence = ' first()\n+  one()\n }'

describe('evidenceRows', () => {
  it('says whether the quoted code is in the rows', () => {
    const matched = mount(EvidenceRows, { props: { evidence, evidenceRow: 1, line: 88, quoteMatched: true } })
    const missed = mount(EvidenceRows, { props: { evidence, evidenceRow: 1, line: 88, quoteMatched: false } })

    expect(matched.find('p').text()).toBe('the quoted code is in these lines')
    expect(missed.find('p').text()).toBe('the quoted code is not in these lines')
  })

  it('says nothing of the quote when it is not told, as beside a finding a proposal compares', () => {
    const wrapper = mount(EvidenceRows, { props: { evidence, line: 88 } })

    expect(wrapper.findAll('li')).toHaveLength(3)
    expect(wrapper.find('p').exists()).toBe(false)
  })

  it('names no line under the evidence of a finding at line 0, and still marks the row that counts', () => {
    const matched = mount(EvidenceRows, { props: { evidence, evidenceRow: 1, line: 0, quoteMatched: true } })

    expect(matched.text()).not.toContain('line 0')
    expect(matched.find('[aria-current="location"]').text()).toContain('one()')
    expect(matched.find('[aria-current="location"]').text()).toContain('▸')
  })
})
