import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import ArchiveBanner from './ArchiveBanner.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Project = components['schemas']['Project']

const active: Project = { slug: 'acme-legacy', name: 'Acme legacy', repository: 'https://code.example.com/acme/legacy', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const archived: Project = { ...active, archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }
const person = (permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role: 'admin', permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

function banner(permissions: string[]) {
  useSession().me.value = person(permissions)
  mounted = mount(ArchiveBanner, { props: { project: archived }, attachTo: document.body })
  return mounted
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
  fake.answer('GET /v1/projects', { body: [archived] })
  fake.answer('POST /v1/projects/acme-legacy/restore', { body: active })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  useSession().reset()
})

describe('archiveBanner', () => {
  it('says the project reads as it was and takes no new result, with Restore for an admin', () => {
    const wrapper = banner(['projects.read', 'projects.manage'])

    expect(wrapper.text()).toBe('This project is archived: it reads as it was and takes no new result.Restore')
    expect(wrapper.find('button').text()).toBe('Restore')
    expect(wrapper.find('button').attributes('type')).toBe('button')
  })

  it('says it without a Restore to anyone else', () => {
    const wrapper = banner(['projects.read'])

    expect(wrapper.text()).toBe('This project is archived: it reads as it was and takes no new result.')
    expect(wrapper.find('button').exists()).toBe(false)
  })

  it('restores the project on Restore, says Restored <project>. and reads the projects again, which no longer hold it archived', async () => {
    const wrapper = banner(['projects.read', 'projects.manage'])
    fake.answer('GET /v1/projects', { body: [active] })

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(fake.made('POST /v1/projects/acme-legacy/restore')).toHaveLength(1)
    expect(toast).toHaveBeenLastCalledWith('Restored Acme legacy.', expect.objectContaining({ icon: expect.anything() }))
    expect(useProjects().archived.value).toEqual([])
  })

  // The page that holds the banner drops it once the shared list says the project is active again.
  const page = () => defineComponent({
    render: () => h('main', { id: 'main', tabindex: '-1' }, [
      h('h1', 'Runs'),
      h('a', { href: '#elsewhere' }, 'Elsewhere'),
      useProjects().archived.value.length > 0 ? h(ArchiveBanner, { project: archived }) : null,
    ]),
  })

  it('puts the focus on the page\'s heading when the banner and the button that held it have left', async () => {
    useSession().me.value = person(['projects.read', 'projects.manage'])
    await useProjects().load()
    mounted = mount(page(), { attachTo: document.body })
    fake.answer('GET /v1/projects', { body: [active] })
    const restore = mounted.get<HTMLButtonElement>('button')
    restore.element.focus()
    expect(document.activeElement).toBe(restore.element)

    await restore.trigger('click')
    await flushPromises()

    expect(mounted.find('[data-slot="archive-banner"]').exists()).toBe(false)
    expect(document.activeElement).toBe(mounted.get('h1').element)
    expect(mounted.get('h1').attributes('tabindex')).toBe('-1')
  })

  it('leaves the focus where the person has put it, when it was not lost', async () => {
    useSession().me.value = person(['projects.read', 'projects.manage'])
    await useProjects().load()
    mounted = mount(page(), { attachTo: document.body })
    fake.answer('GET /v1/projects', { body: [active] })
    const elsewhere = mounted.get<HTMLAnchorElement>('a')
    elsewhere.element.focus()

    await mounted.get('button').trigger('click')
    await flushPromises()

    expect(document.activeElement).toBe(elsewhere.element)
  })

  it('is a sheet of the new look, no muted box', () => {
    const classes = banner(['projects.read']).get('[data-slot="archive-banner"]').classes()

    expect(classes).toContain('qp-sheet')
    expect(classes.filter(name => /^(?:bg-muted|rounded-lg|border)$/.test(name))).toEqual([])
  })

  it('says the sentence its page gives it, as the text it is', () => {
    useSession().me.value = person(['projects.read'])
    mounted = mount(ArchiveBanner, { props: { project: archived, words: `Ac${String.fromCharCode(0x202E)}me is archived.` } })

    expect(mounted.text()).toBe('Ac<U+202E>me is archived.')
  })

  it('leaves the focus to the page that says where it goes once the project is active', async () => {
    useSession().me.value = person(['projects.read', 'projects.manage'])
    const restored = vi.fn(() => document.querySelector<HTMLElement>('a')!.focus())
    mounted = mount(defineComponent({
      render: () => h('main', { id: 'main' }, [h('h1', 'Upload'), h('a', { href: '#zone' }, 'Choose'), h(ArchiveBanner, { project: archived, restored })]),
    }), { attachTo: document.body })
    fake.answer('GET /v1/projects', { body: [active] })

    await mounted.get('button').trigger('click')
    await flushPromises()

    expect(restored).toHaveBeenCalledTimes(1)
    expect(document.activeElement).toBe(mounted.get('a').element)
  })

  it('shows the title of a refusal as the text it is, and says no restore', async () => {
    const wrapper = banner(['projects.read', 'projects.manage'])
    fake.answer('POST /v1/projects/acme-legacy/restore', problem(403, 'authz.denied', `Your role${String.fromCharCode(0x202E)} cannot do this.`))

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toBe('Your role<U+202E> cannot do this.')
    expect(wrapper.find('[role="alert"] [data-shown-text]').exists()).toBe(true)
    expect(toast).not.toHaveBeenCalled()
  })
})
