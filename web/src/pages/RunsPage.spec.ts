import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { fakePlatform, problem } from '~/test/platform'
import RunsPage from './RunsPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Row = components['schemas']['RunRow']

const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const row = (number: number, extra: Partial<Row> = {}): Row => ({ number, source: range, quorumVersion: '0.18.0', view: 'full', status: 'read', receivedAt: new Date(Date.now() - 2 * 3600 * 1000).toISOString(), kept: number, ...extra })

const platformPath = 'GET /v1/projects/example-project/runs'

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function page() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:project/runs', name: 'runs', component: RunsPage },
      { path: '/projects/:project/runs/:run', name: 'run', component: { render: () => null } },
    ],
  })
  await router.push('/projects/example-project/runs')
  mounted = mount(RunsPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('runsPage', () => {
  it('lists the runs, each leading to its run, a stored one and a refused one saying so', async () => {
    fake.answer(platformPath, { body: { rows: [row(3), row(2, { status: 'stored-unread', source: undefined, view: undefined, quorumVersion: '9.0.0', kept: 0 }), row(1, { status: 'refused' })] } })
    const { wrapper } = await page()

    expect(wrapper.findAll('li').map(li => li.text())).toEqual([
      'Run #3 · range aaaaaaa...ccccccc · quorum 0.18.0 · 2h ago · 3 kept',
      'Run #2 · quorum 9.0.0 · 2h ago · 0 kept · stored, not read',
      'Run #1 · range aaaaaaa...ccccccc · quorum 0.18.0 · 2h ago · 1 kept · refused when read',
    ])
    expect(wrapper.findAll('a').map(a => a.attributes('href'))).toEqual(['/projects/example-project/runs/3', '/projects/example-project/runs/2', '/projects/example-project/runs/1'])
    expect(wrapper.text()).not.toContain('Show more runs')
  })

  it('reads the next page with the cursor the platform gave, and draws it under the first', async () => {
    fake.answer(platformPath, () => fake.made(platformPath).length > 1
      ? { body: { rows: [row(1)] } }
      : { body: { rows: [row(3), row(2)], next: 'Mg' } })
    const { wrapper } = await page()
    expect(wrapper.findAll('li')).toHaveLength(2)

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(new URL(fake.made(platformPath)[1]!.url).searchParams.get('cursor')).toBe('Mg')
    expect(wrapper.findAll('li').map(li => li.text().slice(0, 6))).toEqual(['Run #3', 'Run #2', 'Run #1'])
    expect(wrapper.text()).not.toContain('Show more runs')
  })

  it('says there is no run yet, and how to make one', async () => {
    fake.answer(platformPath, { body: { rows: [] } })
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('No run yet. Upload one: run quorum with -f json, then drop the file on Upload.')
  })

  it('shows the problem as it was sent', async () => {
    fake.answer(platformPath, problem(404, 'project.not-found', 'No such project.'))
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('The runs did not load: No such project. Reload to try again.')
  })

  it('says a next page did not load, keeps the rows drawn, and reads the page at the next click', async () => {
    const problemTitle = 'Something went wrong on the platform\'s side; its log holds request abc.'
    fake.answer(platformPath, () => {
      const asked = fake.made(platformPath).length
      return asked === 1
        ? { body: { rows: [row(3), row(2)], next: 'Mg' } }
        : asked === 2 ? problem(500, 'internal', problemTitle) : { body: { rows: [row(1)] } }
    })
    const { wrapper } = await page()

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain(`More runs did not load: ${problemTitle} Reload to try again.`)
    expect(wrapper.findAll('li').map(li => li.text().slice(0, 6))).toEqual(['Run #3', 'Run #2'])
    expect(wrapper.find('button').attributes('disabled')).toBeUndefined()

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(wrapper.text()).not.toContain('did not load')
    expect(wrapper.findAll('li').map(li => li.text().slice(0, 6))).toEqual(['Run #3', 'Run #2', 'Run #1'])
  })

  it('draws a next page only on the list it continues: one that arrives after the project changed is dropped', async () => {
    let release = () => {}
    const held = new Promise<void>((resolve) => {
      release = resolve
    })
    platform.current = async (request) => {
      const url = new URL(request.url)
      const answer = (rows: Row[], next?: string) => new Response(JSON.stringify({ rows, next }), { headers: { 'content-type': 'application/json' } })
      if (url.pathname === '/v1/projects/example-project/runs') {
        if (url.searchParams.has('cursor')) {
          await held
          return answer([row(1)])
        }
        return answer([row(3), row(2)], 'Mg')
      }
      return url.searchParams.get('cursor') === 'OQ' ? answer([row(8)]) : answer([row(9)], 'OQ')
    }
    const { wrapper, router } = await page()

    await wrapper.find('button').trigger('click')
    await router.push('/projects/other/runs')
    await flushPromises()
    expect(wrapper.findAll('li').map(li => li.text().slice(0, 6))).toEqual(['Run #9'])

    release()
    await flushPromises()

    expect(wrapper.findAll('li').map(li => li.text().slice(0, 6))).toEqual(['Run #9'])
    expect(wrapper.text()).not.toContain('did not load')
    expect(wrapper.find('button').attributes('disabled')).toBeUndefined()

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(wrapper.findAll('li').map(li => li.text().slice(0, 6))).toEqual(['Run #9', 'Run #8'])
  })

  it('draws the list of the reading asked last: an older one that arrives after it changes neither the rows nor the next page', async () => {
    let release = () => {}
    const held = new Promise<void>((resolve) => {
      release = resolve
    })
    let readings = 0
    const answer = (rows: Row[], next?: string) => new Response(JSON.stringify({ rows, next }), { headers: { 'content-type': 'application/json' } })
    platform.current = async (request) => {
      const url = new URL(request.url)
      const cursor = url.searchParams.get('cursor')
      if (cursor !== null) {
        return cursor === 'newer' ? answer([row(7)]) : answer([row(99)])
      }
      readings += 1
      // The second reading, the older of the two that follow the first, waits.
      return readings === 2 ? held.then(() => answer([row(3)], 'older')) : answer([row(readings === 1 ? 9 : 8)], readings === 1 ? undefined : 'newer')
    }
    const { wrapper, router } = await page()

    await router.push('/projects/other/runs')
    await router.push('/projects/third/runs')
    await flushPromises()
    expect(wrapper.findAll('li').map(li => li.text().slice(0, 6))).toEqual(['Run #8'])

    release()
    await flushPromises()

    expect(wrapper.findAll('li').map(li => li.text().slice(0, 6))).toEqual(['Run #8'])

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(wrapper.findAll('li').map(li => li.text().slice(0, 6))).toEqual(['Run #8', 'Run #7'])
  })
})
