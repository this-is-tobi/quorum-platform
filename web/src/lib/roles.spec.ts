import { describe, expect, it } from 'vitest'
import { rolesWith } from './roles'

describe('rolesWith', () => {
  it.each([
    ['runs.read', ['viewer', 'triager', 'admin']],
    ['runs.upload', ['triager', 'admin']],
    ['decisions.write', ['triager', 'admin']],
    ['projects.write', ['admin']],
    ['members.write', ['admin']],
    ['settings.read', ['admin']],
    ['proofs.view', []],
  ])('names the roles that hold %s', (permission, roles) => {
    expect(rolesWith(permission)).toEqual(roles)
  })
})
