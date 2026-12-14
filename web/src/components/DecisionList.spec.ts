import type { components } from '~/types/api'
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import DecisionList from './DecisionList.vue'

type Decision = components['schemas']['Decision']

const decision = (extra: Partial<Decision>): Decision => ({ id: 'a', axis: 'judgement', value: 'true', createdAt: '2026-12-05T11:00:00Z', decider: { name: 'Tess' }, deciderType: 'person', ...extra })

beforeEach(() => {
  vi.useFakeTimers({ now: new Date('2026-12-05T12:00:00Z') })
})

afterEach(() => {
  vi.useRealTimers()
})

describe('decisionList', () => {
  it('says None yet. for a finding nobody decided', () => {
    const wrapper = mount(DecisionList, { props: { decisions: [] } })

    expect(wrapper.text()).toBe('None yet.')
    expect(wrapper.find('ol').exists()).toBe(false)
  })

  it('lists the decisions newest first, whatever order they come in', () => {
    const wrapper = mount(DecisionList, { props: { decisions: [
      decision({ id: 'old', axis: 'lifecycle', value: 'resolved', createdAt: '2026-12-03T11:00:00Z', decider: { name: 'Ada' } }),
      decision({ id: 'new', value: 'false', reason: 'wrong-claim', createdAt: '2026-12-05T11:30:00Z' }),
    ] } })

    expect(wrapper.findAll('li').map(li => li.text())).toEqual(['false: wrong claim · Tess · 30m ago', 'resolved · Ada · 2 days ago'])
  })

  it('says a not exploitable decision expires and a bulk decision was one of a batch, in that order', () => {
    const wrapper = mount(DecisionList, { props: { decisions: [
      decision({ value: 'not-exploitable', reason: 'mitigated', expiresAt: '2027-06-03T11:00:00Z', batch: { id: 'b', size: 10 } }),
    ] } })

    expect(wrapper.text()).toBe('not exploitable: mitigated · Tess · 1h ago · expires 2027-06-03 · in a batch of 10')
  })

  it('lists the suppressions in their own words, with their times', () => {
    const wrapper = mount(DecisionList, { props: { decisions: [
      decision({ id: 's', axis: 'suppression', value: 'suppressed', recheck: 'row', expiresAt: '2027-06-09T11:00:00Z', decider: { name: 'Ada Lovelace' }, createdAt: '2026-12-05T10:00:00Z', supersededBy: 'l' }),
      decision({ id: 'l', axis: 'suppression', value: 'none', deciderType: 'rule', recheck: 'row', run: 20, decider: { name: '' }, createdAt: '2026-12-05T11:30:00Z' }),
    ] } })

    expect(wrapper.findAll('li').map(li => li.text())).toEqual([
      'Suppression lifted by the rule: its row changed in run #20 · 30m ago',
      'Suppressed by Ada Lovelace · until 2027-06-09 · re-check when its row changes · 2h ago',
    ])
  })

  it('puts a suppression that expired on top, in one line with no time, over the decision that held it', () => {
    const wrapper = mount(DecisionList, { props: {
      decisions: [decision({ axis: 'suppression', value: 'suppressed', expiresAt: '2026-12-05T11:00:00Z', decider: { name: 'Ada Lovelace' }, createdAt: '2026-06-08T11:00:00Z' })],
      suppression: { value: 'none', expired: { on: '2026-12-05T11:00:00Z' } },
    } })

    expect(wrapper.findAll('li').map(li => li.text())).toEqual([
      'Suppression expired on 2026-12-05',
      'Suppressed by Ada Lovelace · until 2026-12-05 · 2026-06-08',
    ])
    expect(wrapper.findAll('li')[0]!.find('time').exists()).toBe(false)
  })

  it('says nothing of a suppression that holds or that none made', () => {
    const wrapper = mount(DecisionList, { props: { decisions: [decision({})], suppression: { value: 'suppressed' } } })

    expect(wrapper.findAll('li').map(li => li.text())).toEqual(['true · Tess · 1h ago'])
  })

  it('draws a decision\'s time as a time element with its moment, as every relative time of the app is', () => {
    const wrapper = mount(DecisionList, { props: { decisions: [decision({ createdAt: '2026-12-05T11:30:00Z' })] } })

    const time = wrapper.get('li time')
    expect(time.text()).toBe('30m ago')
    expect(time.attributes('datetime')).toBe('2026-12-05T11:30:00.000Z')
    expect(time.attributes('title')).toMatch(/^2026-12-05 \d\d:30 /)
  })

  it('puts the note on a line of its own and draws a name and a note as the text they are', () => {
    const hidden = String.fromCharCode(0x202E)
    const wrapper = mount(DecisionList, { props: { decisions: [decision({ decider: { name: `Te${hidden}ss` }, note: `A proxy${hidden} stops it.\nSecond line.` })] } })

    const [line, note] = wrapper.findAll('li p')
    expect(line!.text()).toBe('true · Te<U+202E>ss · 1h ago')
    expect(note!.text()).toContain('A proxy<U+202E> stops it.')
    expect(note!.classes()).toContain('whitespace-pre-wrap')
    expect(wrapper.text()).not.toContain(hidden)
  })
})
