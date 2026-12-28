import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import PagerLine from './PagerLine.vue'

const page = { render: () => null }

async function line(slots: Record<string, string> = {}) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', name: 'teams', component: page }] })
  await router.push('/')
  return mount(PagerLine, { props: { back: { label: 'Teams', to: { name: 'teams' } }, here: 'payments' }, slots, global: { plugins: [router] } })
}

describe('pagerLine', () => {
  it('leads back by a link, then says where the person is', async () => {
    const wrapper = await line()

    expect(wrapper.find('a').text()).toBe('Teams')
    expect(wrapper.find('a').attributes('href')).toBe('/')
    expect(wrapper.text()).toBe('Teamspayments')
    expect(wrapper.find('a').element.compareDocumentPosition(wrapper.find('[data-here]').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(wrapper.find('[data-here]').text()).toBe('payments')
  })

  it('draws what it is given at its end, and no box for nothing', async () => {
    expect((await line()).element.querySelector('div')).toBeNull()

    const wrapper = await line({ end: '<button type="button">Next</button>' })

    expect(wrapper.find('button').text()).toBe('Next')
  })

  it('draws a place that holds a hidden character as its labels', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', name: 'teams', component: page }] })
    await router.push('/')

    const wrapper = mount(PagerLine, { props: { back: { label: 'Teams', to: { name: 'teams' } }, here: `pay${String.fromCharCode(0x202E)}ments` }, global: { plugins: [router] } })

    expect(wrapper.find('[data-here]').text()).toBe('pay<U+202E>ments')
  })
})
