import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { ApiProblem } from '~/lib/api'
import RoleSelect from './RoleSelect.vue'

const denied = { role: 'viewer', action: 'set a role', can: ['admin'] }
let mounted: VueWrapper | undefined

function select(props: Record<string, unknown> = {}) {
  mounted = mount(RoleSelect, { attachTo: document.body, props: { id: 'role-1', label: 'Role of Ada: viewer', role: 'viewer', give: async () => undefined, denied, ...props } })
  return mounted
}
const admin = (secondsLeft: number) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role: 'admin', permissions: ['members.write'], projects: 0, noAdmin: false, stepUp: { secondsLeft, how: 'provider' as const } })
const native = () => document.querySelector<HTMLSelectElement>('select')!
async function choose(wrapper: VueWrapper, word: string) {
  await wrapper.get('select').setValue(word)
  await flushPromises()
}
const refusal = (code: string, title: string) => new ApiProblem(409, code, title)

beforeEach(() => {
  useSession().me.value = admin(600)
  useStepUp().reset()
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
})

describe('roleSelect', () => {
  it('asks for the role chosen, and for nothing when it is the one held', async () => {
    const give = vi.fn(async () => undefined)
    const wrapper = select({ give })
    expect(native().getAttribute('aria-label')).toBe('Role of Ada: viewer')
    expect([...native().options].map(option => option.text)).toEqual(['viewer', 'triager', 'admin', 'no role'])

    await choose(wrapper, 'viewer')
    expect(give).not.toHaveBeenCalled()
    await choose(wrapper, 'no role')

    expect(give).toHaveBeenCalledExactlyOnceWith('none')
  })

  it('says a refusal under itself, in the platform\'s words, and shows the role held again with the focus kept', async () => {
    const wrapper = select({ give: async () => {
      throw refusal('member.own-role', 'You cannot change your own role on this project: ask another admin.')
    } })

    await choose(wrapper, 'admin')

    expect(native().value).toBe('viewer')
    expect(document.activeElement).toBe(native())
    expect(native().getAttribute('aria-invalid')).toBe('true')
    expect(document.getElementById(native().getAttribute('aria-describedby')!)!.textContent).toBe('You cannot change your own role on this project: ask another admin.')
    expect(wrapper.emitted('update:refused')).toEqual([['role-1']])
  })

  it('takes its refusal away when another select of the page is chosen', async () => {
    const wrapper = select({ refused: 'role-1', 'onUpdate:refused': () => undefined, give: async () => {
      throw new Error('Failed to fetch')
    } })
    await choose(wrapper, 'admin')
    expect(wrapper.get('[role="alert"]').text()).toBe('The role did not reach the platform: Failed to fetch. Try again.')

    await wrapper.setProps({ refused: 'role-2' })

    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(native().hasAttribute('aria-describedby')).toBe(false)
  })

  it('asks for nothing before the person has confirmed it is them, and shows the role that holds, with no refusal', async () => {
    useSession().me.value = admin(0)
    const give = vi.fn(async () => undefined)
    const wrapper = select({ give })

    await choose(wrapper, 'admin')

    expect(give).not.toHaveBeenCalled()
    expect(useStepUp().asking.value).toBe(true)
    expect(native().value).toBe('viewer')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(useStepUp().backToControl()).toBe(true)
    expect(document.activeElement).toBe(native())
  })

  it('is described by what the page names beside it, and by the refusal first when there is one', async () => {
    const held = document.createElement('p')
    held.id = 'holds-1'
    held.textContent = 'admin'
    document.body.append(held)
    const wrapper = select({ describedby: 'holds-1', give: async () => {
      throw refusal('project.archived', 'acme is archived.')
    } })
    const described = () => native().getAttribute('aria-describedby')!.split(' ').map(id => document.getElementById(id)!.textContent)
    expect(described()).toEqual(['admin'])

    await choose(wrapper, 'admin')

    expect(described()).toEqual(['acme is archived.', 'admin'])
    held.remove()
  })
})
