import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it } from 'vitest'
import { useSession } from '~/composables/useSession'
import NoRolePage from './NoRolePage.vue'

const ada = { name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada-1', mode: 'oidc' as const, role: '', permissions: [], noAdmin: false }

beforeEach(() => {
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

  it('shows nothing while no one is signed in', () => {
    expect(mount(NoRolePage).text()).toBe('')
  })
})
