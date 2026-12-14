import { afterEach, describe, expect, it } from 'vitest'
import { useSession } from '~/composables/useSession'
import { rolesWith } from './roles'

const roles = [
  { name: 'viewer', permissions: ['projects.read', 'runs.read'] },
  { name: 'triager', permissions: ['projects.read', 'runs.read', 'runs.upload', 'decisions.write'] },
  { name: 'admin', permissions: ['projects.read', 'runs.read', 'runs.upload', 'decisions.write', 'members.write', 'settings.read', 'settings.write'] },
]

afterEach(() => {
  useSession().reset()
})

describe('rolesWith', () => {
  it.each([
    ['runs.read', ['viewer', 'triager', 'admin']],
    ['runs.upload', ['triager', 'admin']],
    ['decisions.write', ['triager', 'admin']],
    ['members.write', ['admin']],
    ['settings.read', ['admin']],
    ['settings.write', ['admin']],
    ['proofs.view', []],
  ])('names the roles the config lists as holding %s', (permission, names) => {
    useSession().config.value = { version: '0.2.0', mode: 'oidc', quorum: { first: '', last: '' }, cspReportOnly: false, roles }

    expect(rolesWith(permission)).toEqual(names)
  })

  it('reads the config and not a table of its own: a role the config adds is a role that can', () => {
    useSession().config.value = { version: '0.2.0', mode: 'oidc', quorum: { first: '', last: '' }, cspReportOnly: false, roles: [...roles, { name: 'auditor', permissions: ['runs.upload'] }] }

    expect(rolesWith('runs.upload')).toEqual(['triager', 'admin', 'auditor'])
  })

  it('names no role before the config is loaded', () => {
    expect(rolesWith('runs.upload')).toEqual([])
  })
})
