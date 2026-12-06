import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import EvidenceRows from './EvidenceRows.vue'

const evidence = ' first()\n+  one()\n }'

describe('evidenceRows', () => {
  it('says which line the quote matched, and that it did not match the cited line', () => {
    const matched = mount(EvidenceRows, { props: { evidence, evidenceRow: 1, line: 88, quoteMatched: true } })
    const missed = mount(EvidenceRows, { props: { evidence, evidenceRow: 1, line: 88, quoteMatched: false } })

    expect(matched.text()).toContain('the quote matched line 88')
    expect(missed.text()).toContain('the quote did not match the cited line')
  })

  it('names no line under the evidence of a finding at line 0, and still marks the row that counts', () => {
    const matched = mount(EvidenceRows, { props: { evidence, evidenceRow: 1, line: 0, quoteMatched: true } })
    const missed = mount(EvidenceRows, { props: { evidence, evidenceRow: 1, line: 0, quoteMatched: false } })

    expect(matched.find('p').text()).toBe('the quote matched')
    expect(matched.text()).not.toContain('line 0')
    expect(missed.find('p').text()).toBe('the quote did not match')
    expect(matched.find('[aria-current="location"]').text()).toContain('one()')
    expect(matched.find('[aria-current="location"]').text()).toContain('▸')
  })
})
