import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { fakePlatform, problem } from '~/test/platform'
import ArchiveDialog from './ArchiveDialog.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Project = components['schemas']['Project']

const project: Project = { slug: 'acme-web', name: 'Acme web', repository: 'https://code.example.com/acme/web', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function dialog(open = true, named: Project = project) {
  mounted = mount(ArchiveDialog, { props: { project: named, open }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const content = () => document.body.querySelector('[role="alertdialog"]')
const button = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="alertdialog"] button')].find(candidate => candidate.textContent?.trim() === name)!

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
  fake.answer('GET /v1/projects', { body: [{ ...project, archivedAt: '2026-12-02T09:00:00Z' }] })
  fake.answer('POST /v1/projects/acme-web/archive', { body: { ...project, archivedAt: '2026-12-02T09:00:00Z' } })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('archiveDialog', () => {
  it('asks, as an alert dialog named by its title and described by what archiving does', async () => {
    await dialog()

    expect(content()).not.toBeNull()
    expect(document.getElementById(content()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Archive Acme web?')
    expect(document.getElementById(content()!.getAttribute('aria-describedby')!)?.textContent).toBe('Its findings, runs and decisions stay readable. Uploads, CI\'s submissions and runs are refused until an admin restores it.')
    expect([...document.body.querySelectorAll('[role="alertdialog"] button')].map(candidate => candidate.textContent?.trim())).toEqual(['Cancel', 'Archive'])
  })

  it('draws a name that holds a hidden character as its labels, in the title', async () => {
    await dialog(true, { ...project, name: `Ac${String.fromCharCode(0x202E)}me` })

    expect(document.getElementById(content()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Archive Ac<U+202E>me?')
    expect(document.getElementById(content()!.getAttribute('aria-labelledby')!)?.querySelector('[data-shown-text]')).not.toBeNull()
  })

  it('draws the Archive button in the destructive colour', async () => {
    await dialog()

    expect(button('Archive').classList).toContain('border-destructive')
    expect(button('Archive').classList).toContain('text-destructive')
  })

  it('archives on Archive, closes, and says Archived <project>. with an Undo', async () => {
    const wrapper = await dialog()

    button('Archive').click()
    await flushPromises()

    expect(fake.made('POST /v1/projects/acme-web/archive')).toHaveLength(1)
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
    expect(wrapper.emitted('archived')).toHaveLength(1)
    expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('Archived Acme web.')
    expect(vi.mocked(toast).mock.calls.at(-1)![1]?.action).toMatchObject({ label: 'Undo' })
  })

  it('closes on Cancel and archives nothing', async () => {
    const wrapper = await dialog()

    button('Cancel').click()
    await flushPromises()

    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
    expect(fake.made('POST /v1/projects/acme-web/archive')).toHaveLength(0)
  })

  it('stays open and shows the title of a refusal, as the text it is', async () => {
    fake.answer('POST /v1/projects/acme-web/archive', problem(403, 'authz.denied', `Your role${String.fromCharCode(0x202E)} cannot do this.`))
    const wrapper = await dialog()

    button('Archive').click()
    await flushPromises()

    expect(content()!.querySelector('[role="alert"]')!.textContent).toBe('Your role<U+202E> cannot do this.')
    expect(content()!.querySelector('[role="alert"] [data-shown-text]')).not.toBeNull()
    expect(wrapper.emitted('update:open')).toBeUndefined()
    expect(toast).not.toHaveBeenCalled()
  })
})
