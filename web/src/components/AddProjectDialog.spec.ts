import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { fakePlatform, problem } from '~/test/platform'
import AddProjectDialog from './AddProjectDialog.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const added = { slug: 'acme-payments', name: 'payments', repository: 'https://code.example.com/acme/payments', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function dialog(open = true) {
  const page = { render: () => null }
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/projects', name: 'projects', component: page }, { path: '/projects/:project', name: 'dashboard', component: page }] })
  await router.push('/projects')
  mounted = mount(AddProjectDialog, { props: { open }, attachTo: document.body, global: { plugins: [router] } })
  await flushPromises()
  return { wrapper: mounted, router }
}

const field = (id: string) => document.body.querySelector<HTMLInputElement>(`[role="dialog"] #${id}`)!
const content = () => document.body.querySelector('[role="dialog"]')
const button = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(candidate => candidate.textContent?.trim() === name)!

async function type(id: string, value: string) {
  const input = field(id)
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}

async function submit() {
  document.body.querySelector('[role="dialog"] form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await flushPromises()
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
  fake.answer('GET /v1/projects', { body: [] })
  fake.answer('POST /v1/projects', { status: 201, body: added })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('addProjectDialog', () => {
  it('is a dialog named Add a project, with four fields, their helps, and Cancel and Add the project', async () => {
    await dialog()

    expect(document.getElementById(content()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Add a project')
    expect([...document.body.querySelectorAll('[role="dialog"] label')].map(label => label.textContent)).toEqual(['Repository', 'Name', 'Slug', 'Default branch'])
    expect([...document.body.querySelectorAll('[role="dialog"] [data-slot="field-description"]')].map(help => help.textContent)).toEqual([
      'https, its host, owner and name; no credentials, port, query or fragment.',
      'Used in addresses and by CI. It cannot change later.',
    ])
    expect(field('add-repository').getAttribute('aria-describedby')).toContain(document.body.querySelector('[role="dialog"] [data-slot="field-description"]')!.id)
    expect(button('Cancel').getAttribute('type')).toBe('button')
    expect(button('Add the project').getAttribute('type')).toBe('submit')
    expect(field('add-branch').value).toBe('main')
  })

  it('draws the kit\'s Close, named Close', async () => {
    await dialog()
    const close = document.body.querySelector<HTMLElement>('[role="dialog"] [data-slot="dialog-close"]')!

    expect(close.tagName).toBe('BUTTON')
    expect(close.textContent?.trim()).toBe('Close')
  })

  it.each([
    ['the Close button', () => document.body.querySelector<HTMLElement>('[role="dialog"] [data-slot="dialog-close"]')!.click()],
    ['Cancel', () => button('Cancel').click()],
    ['Escape', () => content()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))],
  ])('closes on %s', async (_name, press) => {
    const { wrapper } = await dialog()

    press()
    await flushPromises()

    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
  })

  it('draws nothing while it is closed', async () => {
    await dialog(false)

    expect(content()).toBeNull()
  })

  it('prefills the name from the repository\'s name as written and the slug as <owner>-<name> in lower case, and leaves each alone once it is edited', async () => {
    await dialog()

    await type('add-repository', 'https://code.example.com/Acme/Payments')
    expect([field('add-name').value, field('add-slug').value]).toEqual(['Payments', 'acme-payments'])

    await type('add-slug', 'pay')
    await type('add-repository', 'https://code.example.com/Acme/Web')
    expect([field('add-name').value, field('add-slug').value]).toEqual(['Web', 'pay'])

    await type('add-name', 'The web')
    await type('add-repository', 'https://code.example.com/Acme/Docs')
    expect([field('add-name').value, field('add-slug').value]).toEqual(['The web', 'pay'])
  })

  it('adds the project with what the fields hold, closes, says Added <project>. and goes to the new dashboard', async () => {
    const { wrapper, router } = await dialog()
    await type('add-repository', 'https://code.example.com/acme/payments')
    await type('add-name', 'payments')
    await type('add-slug', 'acme-payments')

    await submit()

    expect(await fake.made('POST /v1/projects')[0]!.json()).toEqual({ repository: 'https://code.example.com/acme/payments', name: 'payments', slug: 'acme-payments', defaultBranch: 'main' })
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
    expect(wrapper.emitted('added')?.[0]).toEqual([added])
    expect(toast).toHaveBeenLastCalledWith('Added payments.', expect.objectContaining({ icon: expect.anything() }))
    expect(router.currentRoute.value.fullPath).toBe('/projects/acme-payments')
  })

  it('has read the list, which holds the new project, before it goes to its dashboard', async () => {
    let added_ = false
    fake.answer('POST /v1/projects', () => {
      added_ = true
      return { status: 201, body: added }
    })
    fake.answer('GET /v1/projects', () => ({ body: added_ ? [added] : [] }))
    const { router } = await dialog()
    await type('add-repository', 'https://code.example.com/acme/payments')
    let listAtTheMove: string[] | undefined
    router.beforeEach((to) => {
      if (to.name === 'dashboard') {
        listAtTheMove = useProjects().list.value?.map(project => project.slug)
      }
    })

    await submit()

    expect(listAtTheMove).toEqual(['acme-payments'])
    expect(router.currentRoute.value.name).toBe('dashboard')
  })

  it('draws a name that holds a hidden character as its labels in the toast', async () => {
    fake.answer('POST /v1/projects', { status: 201, body: { ...added, name: `pay${String.fromCharCode(0x202E)}ments` } })
    await dialog()
    await type('add-repository', 'https://code.example.com/acme/payments')

    await submit()

    expect(toast).toHaveBeenLastCalledWith('Added pay<U+202E>ments.', expect.anything())
  })

  it('shows project.slug-taken under the slug, and stays open on the page it is on', async () => {
    fake.answer('POST /v1/projects', problem(409, 'project.slug-taken', 'Another project of the organization is called acme-payments.'))
    const { wrapper, router } = await dialog()
    await type('add-repository', 'https://code.example.com/acme/payments')

    await submit()

    const error = field('add-slug').closest('[data-slot="field"]')!.querySelector('[role="alert"]')!
    expect(error.textContent).toBe('Another project of the organization is called acme-payments.')
    expect(error.querySelector('[data-shown-text]')).not.toBeNull()
    expect(field('add-slug').getAttribute('aria-invalid')).toBe('true')
    expect(field('add-slug').getAttribute('aria-describedby')).toContain(error.id)
    expect(wrapper.emitted('update:open')).toBeUndefined()
    expect(router.currentRoute.value.fullPath).toBe('/projects')
    expect(toast).not.toHaveBeenCalled()
  })

  it('shows project.repository-invalid under the repository, and clears it on the next try', async () => {
    fake.answer('POST /v1/projects', problem(422, 'project.repository-invalid', 'The repository must read https://<host>/<owner>/<name>, with no credentials, port, query or fragment.'))
    await dialog()
    await type('add-repository', 'https://code.example.com/acme/payments?x=1')

    await submit()

    expect(field('add-repository').closest('[data-slot="field"]')!.querySelector('[role="alert"]')!.textContent).toBe('The repository must read https://<host>/<owner>/<name>, with no credentials, port, query or fragment.')

    fake.answer('POST /v1/projects', { status: 201, body: added })
    await submit()

    expect(document.body.querySelector('[role="alert"]')).toBeNull()
  })

  it('shows any other refusal in an alert of its own, as the text it is', async () => {
    fake.answer('POST /v1/projects', problem(403, 'authz.denied', `Your role${String.fromCharCode(0x202E)} cannot do this.`))
    await dialog()
    await type('add-repository', 'https://code.example.com/acme/payments')

    await submit()

    expect(content()!.querySelector('form > [role="alert"]')!.textContent).toBe('Your role<U+202E> cannot do this.')
  })

  it('says a request that never reached the platform in the words of a failure', async () => {
    platform.current = async (request) => {
      if (request.method === 'POST') {
        throw new TypeError('Failed to fetch')
      }
      return fake.fetch(request)
    }
    await dialog()
    await type('add-repository', 'https://code.example.com/acme/payments')

    await submit()

    expect(content()!.querySelector('form > [role="alert"]')!.textContent).toBe('The platform did not answer: Failed to fetch. Try again.')
  })

  it('closes on Cancel, and opens again with empty fields', async () => {
    const { wrapper } = await dialog()
    await type('add-repository', 'https://code.example.com/acme/payments')

    button('Cancel').click()
    await flushPromises()
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])

    await wrapper.setProps({ open: false })
    await wrapper.setProps({ open: true })
    await flushPromises()

    expect([field('add-repository').value, field('add-name').value, field('add-slug').value]).toEqual(['', '', ''])
  })
})
