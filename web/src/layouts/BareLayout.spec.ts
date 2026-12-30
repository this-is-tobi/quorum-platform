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
  it('draws the page alone in the main region, on the ground with no sheet, no mark and no bar', async () => {
    const wrapper = await layout()

    expect(wrapper.find('main#main').text()).toBe('the page')
    expect(wrapper.find('.qp-sheet, header, nav, svg').exists()).toBe(false)
    expect(wrapper.find('main > div').classes()).toContain('max-w-lg')
    expect(wrapper.find('main').classes()).toContain('text-center')
  })

  it('names the document by the page\'s crumbs', async () => {
    await layout()

    expect(document.title).toBe('Sign in · quorum-platform')
  })
})
