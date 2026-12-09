import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import VotePip from './VotePip.vue'

describe('votePip', () => {
  it('draws a vote 10 pixels wide, aria-hidden, filled for keep, an outline for reject and crossed for failed', () => {
    const keep = mount(VotePip, { props: { kind: 'keep' } })
    const reject = mount(VotePip, { props: { kind: 'reject' } })
    const failed = mount(VotePip, { props: { kind: 'failed' } })

    for (const pip of [keep, reject, failed]) {
      expect(pip.attributes('aria-hidden')).toBe('true')
      expect(pip.classes()).toContain('size-2.5')
    }
    expect(keep.classes()).toContain('bg-foreground')
    expect(reject.classes()).not.toContain('bg-foreground')
    expect(failed.classes().some(name => name.startsWith('bg-[linear-gradient'))).toBe(true)
    expect(failed.attributes('data-pip')).toBe('failed')
  })
})
