import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import NotFoundPage from './NotFoundPage.vue'

let mounted: ReturnType<typeof mount> | undefined

async function page(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'projects', component: { render: () => null } },
      { path: '/:path(.*)*', name: 'not-found', component: NotFoundPage },
    ],
  })
  await router.push(path)
  mounted = mount(NotFoundPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('notFoundPage', () => {
  it('says nothing is at the address, shows it under, and leads back to your projects', async () => {
    const { wrapper, router } = await page('/nothing/here')

    expect(wrapper.find('h1').text()).toBe('Nothing is at this address')
    const path = wrapper.find('p')
    expect(path.text()).toBe('/nothing/here')
    expect(path.classes()).toEqual(expect.arrayContaining(['font-mono', 'wrap-anywhere']))
    expect(path.find('[data-shown-text]').exists()).toBe(true)
    const back = wrapper.find('a')
    expect(back.text()).toBe('Go to your projects')
    expect(back.attributes('href')).toBe('/')
    expect(back.classes()).toContain('min-h-13')

    await back.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('projects')
  })

  it('draws a path that holds a hidden character with its label, as the text it is', async () => {
    const { wrapper } = await page(`/a/b${encodeURIComponent(String.fromCharCode(0x202E))}c`)

    expect(wrapper.find('p').text()).toBe('/a/b<U+202E>c')
  })

  it('draws markup in a path as text', async () => {
    const { wrapper } = await page('/%3Cimg%20src=x%3E')

    expect(wrapper.find('p').text()).toBe('/<img src=x>')
    expect(wrapper.find('img').exists()).toBe(false)
  })
})
