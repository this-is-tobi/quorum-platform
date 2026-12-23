import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fakePlatform, problem } from '~/test/platform'
import DeleteTeamDialog from './DeleteTeamDialog.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const gone = 'DELETE /v1/teams/payments'
let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function dialog(name = 'Payments') {
  mounted = mount(DeleteTeamDialog, { props: { open: true, slug: 'payments', name, people: 4, projects: 2 }, attachTo: document.body })
  await flushPromises()
  return mounted
}
const content = () => document.body.querySelector('[role="alertdialog"]')!
const button = (name: string) => [...content().querySelectorAll('button')].find(candidate => candidate.textContent?.trim() === name)!

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer(gone, { status: 204 })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('deleteTeamDialog', () => {
  it('asks, naming the team and who loses what, and Keep it deletes nothing', async () => {
    const wrapper = await dialog(`Pay${String.fromCharCode(0x202E)}ments`)
    expect(document.getElementById(content().getAttribute('aria-labelledby')!)!.textContent).toBe('Delete Pay<U+202E>ments?')
    expect(document.getElementById(content().getAttribute('aria-describedby')!)!.textContent).toBe('4 people lose the role it gives them on 2 projects. The roles they hold otherwise stay.')

    button('Keep it').click()
    await flushPromises()

    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
    expect(fake.made(gone)).toHaveLength(0)
  })

  it('deletes the team, closes and says so to the page', async () => {
    const wrapper = await dialog()

    button('Delete the team').click()
    await flushPromises()

    expect(fake.made(gone)).toHaveLength(1)
    expect(wrapper.emitted('deleted')).toHaveLength(1)
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
  })

  it('stays open with the refusal in it', async () => {
    fake.answer(gone, problem(404, 'team.not-found', 'No such team.'))
    const wrapper = await dialog()

    button('Delete the team').click()
    await flushPromises()

    expect(content().querySelector('[role="alert"]')!.textContent?.trim()).toBe('No such team.')
    expect(wrapper.emitted('deleted')).toBeUndefined()
  })
})
