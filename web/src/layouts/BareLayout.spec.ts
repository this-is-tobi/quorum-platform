import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import BareLayout from './BareLayout.vue'

const page = { render: () => null }

async function layout() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/sign-in', component: page, meta: { public: true, layout: 'bare', crumbs: () => [{ label: 'Sign in' }] } }],
  })
  await router.push('/sign-in')
  const wrapper = mount(BareLayout, { slots: { default: () => h('p', 'the page') }, global: { plugins: [router] } })
  await flushPromises()
  return wrapper
}

afterEach(() => {
  document.title = ''
})

describe('bareLayout', () => {
  it('draws the page alone, in a card in the main region, with no sidebar and no header', async () => {
    const wrapper = await layout()

    expect(wrapper.find('main#main').text()).toBe('the page')
    expect(wrapper.find('main > div').classes()).toContain('qp-sheet')
    expect(wrapper.find('header, aside, nav, [data-slot="sidebar"]').exists()).toBe(false)
  })

  it('draws the platform\'s mark above the page, hidden from a screen reader', async () => {
    const wrapper = await layout()
    const mark = wrapper.find('main > div > [aria-hidden="true"]')

    expect(mark.exists()).toBe(true)
    expect(mark.text()).toBe('')
    expect(wrapper.find('main > div').element.firstElementChild).toBe(mark.element)
  })

  it('names the document by the page\'s crumbs', async () => {
    await layout()

    expect(document.title).toBe('Sign in · quorum-platform')
  })
})
