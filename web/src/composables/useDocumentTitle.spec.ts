import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useDocumentTitle } from './useDocumentTitle'
import { useProjects } from './useProjects'

const project = { slug: 'acme', name: 'Acme payments', repository: 'https://github.com/example/acme', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const page = { render: () => null }

async function titled(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: page, meta: { layout: 'app', crumbs: () => [{ label: 'Overview' }] } },
      { path: '/projects/:project/runs', component: page, meta: { layout: 'app', crumbs: () => [{ label: 'Overview' }, { label: useProjects().list.value?.[0]?.name ?? 'acme', provisional: useProjects().list.value === null }, { label: 'Runs' }] } },
    ],
  })
  await router.push(path)
  mount(defineComponent({
    setup() {
      useDocumentTitle()
      return () => h('p')
    },
  }), { global: { plugins: [router] } })
  await flushPromises()
  return router
}

beforeEach(() => {
  useProjects().reset()
  document.title = ''
})

afterEach(() => {
  document.title = ''
})

describe('useDocumentTitle', () => {
  it('writes the crumbs of the route, last first, then the product, and follows the route', async () => {
    const router = await titled('/')
    expect(document.title).toBe('Overview · quorum-platform')

    useProjects().list.value = [project]
    await router.push('/projects/acme/runs')
    await flushPromises()

    expect(document.title).toBe('Runs · Acme payments · quorum-platform')
  })

  it('names the page alone until the project\'s name is known, never its slug, and follows the name once the list arrives', async () => {
    await titled('/projects/acme/runs')
    expect(document.title).toBe('Runs · quorum-platform')

    useProjects().list.value = [project]
    await flushPromises()

    expect(document.title).toBe('Runs · Acme payments · quorum-platform')
  })
})
