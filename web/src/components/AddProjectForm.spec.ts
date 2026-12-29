import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { fakePlatform, problem } from '~/test/platform'
import AddProjectForm from './AddProjectForm.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const added = { slug: 'acme-payments', name: 'payments', repository: 'https://code.example.com/acme/payments', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function form(props: { prefix?: string } = {}, slots: Record<string, string> = {}) {
  const component = { render: () => null }
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component }, { path: '/projects/:project', name: 'dashboard', component }] })
  await router.push('/')
  mounted = mount(AddProjectForm, { props, slots, global: { plugins: [router] } })
  await flushPromises()
  return { wrapper: mounted, router }
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
  fake.answer('GET /v1/projects', { body: [added] })
  fake.answer('POST /v1/projects', { status: 201, body: added })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
})

describe('addProjectForm', () => {
  it('names its fields from its prefix, so that two forms of a page never share an id', async () => {
    const { wrapper } = await form({ prefix: 'first' })

    expect(wrapper.findAll('input').map(input => input.attributes('id'))).toEqual(['first-repository', 'first-name', 'first-slug', 'first-branch'])
    expect((await form()).wrapper.find('input').attributes('id')).toBe('add-repository')
  })

  it('lays the fields in one column, with the submit button under them at the left unless something comes before it', async () => {
    const alone = (await form()).wrapper
    const buttons = () => alone.get('button[type="submit"]').element.parentElement!.className.split(' ')
    expect(alone.get('form').classes()).not.toContain('sm:grid-cols-2')
    expect(buttons()).toContain('items-start')
    expect(buttons()).not.toContain('sm:justify-end')

    mounted!.unmount()
    const dialog = (await form({}, { actions: '<button type="button">Cancel</button>' })).wrapper
    expect(dialog.get('button[type="submit"]').element.parentElement!.className.split(' ')).toContain('sm:justify-end')
  })

  it('shows an example in each of the three text fields, and sets the helps at 12 px', async () => {
    const { wrapper } = await form()

    expect(wrapper.findAll('input').map(input => input.attributes('placeholder'))).toEqual(['https://code.example.com/acme/payments', 'payments', 'acme-payments', undefined])
    const helps = wrapper.findAll('[data-slot="field-description"]')
    expect(helps).toHaveLength(2)
    for (const help of helps) {
      expect(help.classes()).toContain('text-xs/4')
      expect(help.classes()).not.toContain('text-sm')
    }
  })

  it('draws what the actions slot holds before the submit button', async () => {
    const { wrapper } = await form({}, { actions: '<button type="button">Cancel</button>' })

    expect(wrapper.findAll('button').map(button => button.text())).toEqual(['Cancel', 'Add the project'])
  })

  it('is busy from the submit to the end of the move to the new dashboard, and says added before it moves', async () => {
    let release: () => void = () => undefined
    const held = new Promise<void>((resolve) => { release = resolve })
    const { wrapper, router } = await form()
    router.beforeEach(async (to) => {
      if (to.name === 'dashboard') {
        await held
      }
    })
    await wrapper.find('#add-repository').setValue('https://code.example.com/acme/payments')

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(await fake.made('POST /v1/projects')[0]!.json()).toEqual({ repository: 'https://code.example.com/acme/payments', name: 'payments', slug: 'acme-payments', defaultBranch: 'main' })
    expect(wrapper.emitted('update:busy')).toEqual([[true]])
    expect(wrapper.emitted('added')?.[0]).toEqual([added])
    expect(router.currentRoute.value.fullPath).toBe('/')

    release()
    await flushPromises()

    expect(wrapper.emitted('update:busy')).toEqual([[true], [false]])
    expect(router.currentRoute.value.fullPath).toBe('/projects/acme-payments')
  })

  it('is no longer busy once the platform refused, and says why under the field that is refused', async () => {
    fake.answer('POST /v1/projects', problem(422, 'project.repository-invalid', 'The repository must read https://<host>/<owner>/<name>.'))
    const { wrapper } = await form()
    await wrapper.find('#add-repository').setValue('https://code.example.com/acme')

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.emitted('update:busy')).toEqual([[true], [false]])
    expect(wrapper.find('#add-repository').element.closest('[data-slot="field"]')!.querySelector('[role="alert"]')!.textContent).toBe('The repository must read https://<host>/<owner>/<name>.')
    expect(wrapper.emitted('added')).toBeUndefined()
  })
})
