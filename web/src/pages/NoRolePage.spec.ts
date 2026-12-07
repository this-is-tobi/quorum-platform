import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useSession } from '~/composables/useSession'
import NoRolePage from './NoRolePage.vue'

const signOut = vi.hoisted(() => vi.fn())

vi.mock('~/composables/useSignOut', () => ({ useSignOut: () => ({ signOut }) }))

const ada = { name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada-1', mode: 'oidc' as const, role: '', permissions: [], noAdmin: false }

beforeEach(() => {
  signOut.mockReset()
  useSession().reset()
})

describe('noRolePage', () => {
  it('says who the person is signed in as and what an admin needs to give them a role', () => {
    useSession().me.value = ada

    const text = mount(NoRolePage).text()

    expect(text).toContain('You are signed in as Ada, and this organization gives you no role yet.')
    expect(text).toContain('An admin can give you one; they need your identity: keycloak.example.com · ada-1.')
    expect(text).not.toContain('No admin exists yet')
  })

  it('says how the first admin is named while no admin exists', () => {
    useSession().me.value = { ...ada, noAdmin: true }

    expect(mount(NoRolePage).text()).toContain('No admin exists yet: whoever deploys the platform names the first one with QUORUM_PLATFORM_BOOTSTRAP_ADMIN (the chart\'s bootstrapAdmin.subject).')
  })

  it('draws a name and a subject with a hidden character as their labels', () => {
    useSession().me.value = { ...ada, name: `Ada${String.fromCharCode(0x202E)}`, subject: `a${String.fromCharCode(0)}b` }

    const text = mount(NoRolePage).text()

    expect(text).toContain('signed in as Ada<U+202E>, and')
    expect(text).toContain('keycloak.example.com · a<U+0000>b.')
  })

  it('holds a Sign out that takes the shared way out, since no menu frames the page', async () => {
    useSession().me.value = ada

    const wrapper = mount(NoRolePage)
    const button = wrapper.find('button')

    expect(button.text()).toBe('Sign out')
    await button.trigger('click')
    await flushPromises()

    expect(signOut).toHaveBeenCalledTimes(1)
  })

  it('shows nothing while no one is signed in', () => {
    expect(mount(NoRolePage).text()).toBe('')
    expect(mount(NoRolePage).find('button').exists()).toBe(false)
  })
})
