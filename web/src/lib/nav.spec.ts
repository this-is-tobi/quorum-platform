import { describe, expect, it } from 'vitest'
import { createAppRouter } from '~/router'
import { itemOf, navItems } from './nav'

describe('navItems', () => {
  it('lists the sidebar\'s pages in their order, with the figure beside the findings', () => {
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

  it('gives every item an icon', () => {
    for (const item of navItems) {
      expect(item.icon, item.name).toBeDefined()
    }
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

  it('does not take a name of the object\'s prototype for a route', () => {
    expect(itemOf('constructor')).toBe('constructor')
  })
})
