import type { RouteLocationNormalized } from 'vue-router'
import { describe, expect, it } from 'vitest'
import { createAppRouter } from '~/router'
import { itemOf, navItems, pagesAt } from './nav'

describe('navItems', () => {
  it('lists the pages of the bar in their order, with the figure beside the findings', () => {
    expect(navItems.map(({ name, label, scope, count }) => ({ name, label, scope, count }))).toEqual([
      { name: 'overview', label: 'Overview', scope: 'org', count: undefined },
      { name: 'projects', label: 'Projects', scope: 'org', count: undefined },
      { name: 'findings', label: 'Findings', scope: 'org', count: undefined },
      { name: 'dashboard', label: 'Dashboard', scope: 'project', count: undefined },
      { name: 'queue', label: 'Findings', scope: 'project', count: 'undecided' },
      { name: 'runs', label: 'Runs', scope: 'project', count: undefined },
      { name: 'blind-labels', label: 'Blind labels', scope: 'project', count: undefined },
      { name: 'upload', label: 'Upload', scope: 'project', count: undefined },
      { name: 'project-settings', label: 'Settings', scope: 'project', count: undefined },
      { name: 'members', label: 'Members', scope: 'admin', count: undefined },
      { name: 'teams', label: 'Teams', scope: 'admin', count: undefined },
      { name: 'platform', label: 'Platform', scope: 'admin', count: undefined },
      { name: 'audit-log', label: 'Audit log', scope: 'admin', count: undefined },
    ])
  })

  it('names a route of the router for every item', () => {
    const router = createAppRouter()

    for (const item of navItems) {
      expect(router.hasRoute(item.name), item.name).toBe(true)
    }
  })

  it('needs a project for every item of a project: its route takes the project in its address', () => {
    const router = createAppRouter()

    for (const item of navItems.filter(candidate => candidate.scope === 'project')) {
      expect(() => router.resolve({ name: item.name }), item.name).toThrow()
      expect(router.resolve({ name: item.name, params: { project: 'acme' } }).href, item.name).toMatch(/^\/projects\/acme(\/|$)/)
    }
    for (const item of navItems.filter(candidate => candidate.scope !== 'project')) {
      expect(() => router.resolve({ name: item.name }), item.name).not.toThrow()
    }
  })
})

describe('pagesAt', () => {
  const router = createAppRouter()
  // `pagesAt` reads the address alone, which a resolved location carries as a navigated one does.
  const at = (path: string, { permissions = [] as string[], admin = false } = {}) => pagesAt(router.resolve(path) as RouteLocationNormalized, permission => permissions.includes(permission), admin)
  const labels = (path: string, who?: Parameters<typeof at>[1]) => at(path, who).map(item => item.label)

  it.each(['/', '/projects', '/findings', '/upload', '/no/such/page'])('gives the organization\'s pages outside a project, at %s', (path) => {
    expect(labels(path)).toEqual(['Overview', 'Projects', 'Findings'])
  })

  it('adds the administration for an admin, after the organization\'s pages', () => {
    expect(labels('/', { admin: true })).toEqual(['Overview', 'Projects', 'Findings', 'Members', 'Teams', 'Platform', 'Audit log'])
  })

  it('gives the pages of the project inside one, and no page of the organization or of the administration', () => {
    expect(labels('/projects/payments/runs', { admin: true, permissions: ['decisions.write'] })).toEqual(['Dashboard', 'Findings', 'Runs', 'Blind labels', 'Upload', 'Settings'])
    expect(at('/projects/payments', { permissions: ['decisions.write'] }).map(item => item.name)).toEqual(['dashboard', 'queue', 'runs', 'blind-labels', 'upload', 'project-settings'])
  })

  it('leaves the blind labels out for a person who may not judge on the project', () => {
    expect(labels('/projects/payments/runs', { permissions: ['projects.read'] })).toEqual(['Dashboard', 'Findings', 'Runs', 'Upload', 'Settings'])
  })
})

describe('itemOf', () => {
  it('gives a finding to the queue, a run to the runs, the upload with no project to the upload, a team to the teams and a project\'s members to its settings, and every other route to itself', () => {
    expect(itemOf('finding')).toBe('queue')
    expect(itemOf('run')).toBe('runs')
    expect(itemOf('upload-chooser')).toBe('upload')
    expect(itemOf('team')).toBe('teams')
    expect(itemOf('project-members')).toBe('project-settings')
    expect(itemOf('dashboard')).toBe('dashboard')
    expect(itemOf('not-found')).toBe('not-found')
    expect(itemOf(undefined)).toBeUndefined()
    expect(itemOf(Symbol('x'))).toBeUndefined()
  })

  it('marks Findings on a finding, Teams on a team, and Settings on a project\'s members', () => {
    const marked = (path: string) => {
      const route = createAppRouter().resolve(path) as RouteLocationNormalized
      return pagesAt(route, () => true, true).find(item => item.name === itemOf(route.name))?.label
    }

    expect(marked('/projects/payments/findings/12')).toBe('Findings')
    expect(marked('/settings/teams/payments')).toBe('Teams')
    expect(marked('/projects/payments/settings/members')).toBe('Settings')
  })

  it('does not take a name of the object\'s prototype for a route', () => {
    expect(itemOf('constructor')).toBe('constructor')
  })
})
