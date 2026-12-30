import type { components } from '~/types/api'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import RunProvenance from './RunProvenance.vue'

type CIClaims = components['schemas']['CIClaims']

const sha = '1f3a9c2b7e4d0a5c6b8f9e1d2c3b4a5968778695'
const repo = 'https://github.com/example/project'

const github: CIClaims = {
  forge: 'github',
  host: 'github.com',
  repository: 'example/project',
  repositoryId: 74,
  workflow: '.github/workflows/quorum.yml',
  ref: 'refs/heads/main',
  event: 'push',
  commit: sha,
  runId: 1234,
  runAttempt: 1,
}

const draw = (claims: Partial<CIClaims>) => mount(RunProvenance, { props: { claims: { ...github, ...claims } } })
const lines = (wrapper: ReturnType<typeof draw>) => wrapper.findAll('p').map(line => line.text())
const links = (wrapper: ReturnType<typeof draw>) => wrapper.findAll('a').map(link => [link.text(), link.attributes('href')])

describe('runProvenance', () => {
  it('reads a push to a branch in three lines', () => {
    const wrapper = draw({})

    expect(lines(wrapper)).toEqual([
      'example/project, quorum.yml',
      'push to main, commit 1f3a9c2',
      'run 1234 attempt 1 on github.com',
    ])
    expect(links(wrapper)).toEqual([
      ['example/project', repo],
      ['commit 1f3a9c2', `${repo}/commit/${sha}`],
      ['run 1234 attempt 1', `${repo}/actions/runs/1234/attempts/1`],
    ])
  })

  it('reads a push of a tag, a schedule and a run by hand', () => {
    expect(lines(draw({ ref: 'refs/tags/v1.2.0' }))[1]).toBe('push of tag v1.2.0, commit 1f3a9c2')
    expect(lines(draw({ event: 'schedule' }))[1]).toBe('schedule on main, commit 1f3a9c2')
    expect(lines(draw({ event: 'workflow_dispatch' }))[1]).toBe('run by hand on main, commit 1f3a9c2')
  })

  it('reads a pull request, and links it as well', () => {
    const wrapper = draw({ event: 'pull_request', ref: 'refs/pull/231/merge', pullRequest: 231 })

    expect(lines(wrapper)[1]).toBe('pull request 231, commit 1f3a9c2')
    expect(links(wrapper).map(([text]) => text)).toEqual(['example/project', 'pull request 231', 'commit 1f3a9c2', 'run 1234 attempt 1'])
    expect(links(wrapper)[1]).toEqual(['pull request 231', `${repo}/pull/231`])
  })

  it('makes every link a navigation that leaks nothing, with its host in the box it is in', () => {
    const wrapper = draw({})

    for (const link of wrapper.findAll('a')) {
      expect(link.attributes('rel')).toBe('noopener noreferrer')
      expect(link.attributes('referrerpolicy')).toBe('no-referrer')
      expect(link.attributes('target')).toBeUndefined()
      expect(link.attributes('href')).toMatch(/^https:\/\/github\.com\/example\/project/)
    }
    // One block holds every link, and it names the host they go to.
    const block = wrapper.get('[data-slot="run-provenance"]')
    expect(block.findAll('a')).toHaveLength(3)
    expect(block.text()).toContain(' on github.com')
  })

  // jsdom measures nothing: the browser suite measures the 24 px this room makes.
  it('gives each link room above and under its words, and no box of its own', () => {
    for (const link of draw({}).findAll('a')) {
      expect(link.classes()).toContain('py-1.25')
    }
  })

  it('never builds an address from the repository when the host is missing, and says no host', () => {
    const wrapper = draw({ host: '' })

    expect(lines(wrapper)).toEqual(['example/project, quorum.yml', 'push to main, commit 1f3a9c2', 'run 1234 attempt 1'])
    expect(wrapper.findAll('a')).toHaveLength(0)
  })

  it.each([
    ['a host with a port', { host: 'localhost:18080' }],
    ['a host that is a script', { host: 'javascript:alert(1)' }],
    ['a repository that is a path', { repository: '../../x' }],
    ['a forge it has no addresses of', { forge: 'gitlab' }],
  ] as Array<[string, Partial<CIClaims>]>)('draws %s as text and links none of it', (_, claims) => {
    const wrapper = draw(claims)

    expect(wrapper.findAll('a')).toHaveLength(0)
    expect(wrapper.html()).not.toContain('href')
    expect(lines(wrapper)[0]).toBe(`${claims.repository ?? 'example/project'}, quorum.yml`)
    expect(lines(wrapper)[2]).toBe(`run 1234 attempt 1 on ${claims.host ?? 'github.com'}`)
  })

  it('draws what a CI wrote as text, with the characters a person could not see made visible', () => {
    const hostile = `<img src=x onerror=alert(1)>${String.fromCharCode(0x202E)}`
    const wrapper = draw({ workflow: `.github/workflows/${hostile}.yml`, ref: `refs/heads/${hostile}`, actor: hostile })

    expect(wrapper.find('img').exists()).toBe(false)
    expect(lines(wrapper)[0]).toBe('example/project, <img src=x onerror=alert(1)><U+202E>.yml')
    expect(lines(wrapper)[1]).toBe('push to <img src=x onerror=alert(1)><U+202E>, commit 1f3a9c2')
    expect(wrapper.html()).not.toContain(String.fromCharCode(0x202E))
    expect(wrapper.findAll('[data-shown-text]').length).toBeGreaterThan(0)
  })
})
